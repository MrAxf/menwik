package sync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/MrAxf/menwik/internal/store"
	"github.com/MrAxf/menwik/internal/textdiff"
)

// action is what to do with a page and its file.
type action int

const (
	nothing     action = iota
	record             // both sides are equal
	forget             // both sides are gone
	toFile             // the page changed: write the file
	toPage             // the file changed: write the page
	deleteFile         // the page was deleted
	deletePage         // the file was deleted
	restoreFile        // the file was deleted but the page was edited
	restorePage        // the page was deleted but the file was edited
	merge              // both changed
	unresolved         // the page still has a conflict
)

// decide compares a page and its file with their content after the last
// sync. nil means missing. conflict is the page's conflict mark.
func decide(base, page, file *string, conflict bool) action {
	same := func(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }
	switch {
	case page == nil && file == nil:
		if base == nil {
			return nothing
		}
		return forget
	case same(page, file):
		if same(base, page) && !conflict {
			return nothing
		}
		return record
	case conflict:
		return unresolved
	case base == nil && file == nil:
		return toFile
	case base == nil && page == nil:
		return toPage
	case same(base, file):
		if page == nil {
			return deleteFile
		}
		return toFile
	case same(base, page):
		if file == nil {
			return deletePage
		}
		return toPage
	case file == nil:
		return restoreFile
	case page == nil:
		return restorePage
	}
	return merge
}

// FolderTarget returns the sync state key of dir: its path relative to the
// project, so that it does not depend on where the project is checked out.
func FolderTarget(projectRoot, dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(projectRoot, abs); err == nil {
		abs = rel
	}
	return "dir:" + filepath.ToSlash(abs), nil
}

// Folder syncs the wiki with dir both ways. target identifies the folder in
// the sync state (see FolderTarget). When both sides changed they are
// merged; if the changes clash, the page keeps both between conflict markers
// and is marked as in conflict, and the file is left alone until the page is
// resolved. The shared memory is only written to the folder.
func Folder(ctx context.Context, s *store.Store, dir, target, author string) (*Report, error) {
	bases, err := s.SyncBases(ctx, target)
	if err != nil {
		return nil, err
	}
	pages, err := loadPages(ctx, s)
	if err != nil {
		return nil, err
	}
	var synced int // pages an empty folder would delete
	for slug := range bases {
		if pages[slug] != nil {
			synced++
		}
	}
	emptyErr := fmt.Errorf("%s has no pages but %d were synced with it: refusing to delete them from the wiki (run `menwik export` to fill the folder again)", dir, synced)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) && synced > 0 {
		return nil, emptyErr
	}
	f, err := createFolder(ctx, s, dir)
	if err != nil {
		return nil, err
	}
	defer f.root.Close()
	if err := f.scan(); err != nil {
		return nil, err
	}
	if len(f.files)+len(f.blocked) == 0 && synced > 0 {
		return nil, emptyErr
	}

	y := &syncer{ctx: ctx, s: s, f: f, r: &Report{}, target: target, author: author, other: "folder"}
	err = y.run(bases, pages)
	return y.r.finish(f), err
}

// run syncs every page and writes the shared memory.
func (y *syncer) run(bases map[string]store.SyncBase, pages map[string]*store.Page) error {
	f := y.f
	slugs := map[string]bool{}
	for k := range bases {
		slugs[k] = true
	}
	for k := range pages {
		slugs[k] = true
	}
	for k := range f.files {
		slugs[k] = true
	}
	for _, slug := range sortedKeys(slugs) {
		if f.blocked[slug] {
			continue // already warned about
		}
		var base *string
		if b, ok := bases[slug]; ok {
			base = &b.Content
		}
		err := y.sync(slug, base, pages[slug], f.files[slug])
		if errors.Is(err, store.ErrVersionConflict) || errors.Is(err, store.ErrExists) ||
			errors.Is(err, store.ErrNotFound) || errors.Is(err, errChanged) {
			f.warn("%s: skipped, it changed during the sync; run it again", slug)
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", slug, err)
		}
	}
	return f.exportMemory(y.ctx, y.s, y.r)
}

type syncer struct {
	ctx            context.Context
	s              *store.Store
	f              *folder
	r              *Report
	target, author string
	other          string // name of the other side in messages and markers
	// hold leaves in held the sync state of what was written to the folder,
	// to be saved once it is published.
	hold bool
	held []func() error
}

// published records that the file of slug now has the content of d, or no
// longer exists if d is nil.
func (y *syncer) published(slug string, d *doc) error {
	fn := func() error {
		if d == nil {
			return y.s.DeleteSyncBase(y.ctx, y.target, slug)
		}
		return y.setBase(slug, d)
	}
	if y.hold {
		y.held = append(y.held, fn)
		return nil
	}
	return fn()
}

func (y *syncer) sync(slug string, base *string, page *store.Page, fl *file) error {
	var (
		pd, fd             *doc
		pageText, fileText *string
	)
	if page != nil {
		pd = y.f.pageDoc(page)
		t, err := pd.text()
		if err != nil {
			return err
		}
		pageText = &t
	}
	if fl != nil {
		fd = fl.doc
		t, err := fd.text()
		if err != nil {
			return err
		}
		fileText = &t
	}

	act := decide(base, pageText, fileText, page != nil && page.Conflict)
	switch act {
	case nothing:
		y.r.Unchanged++
		return nil
	case forget:
		return y.s.DeleteSyncBase(y.ctx, y.target, slug)
	case record:
		y.r.Unchanged++
		if page.Conflict { // resolved by making both sides equal
			if err := y.s.SetConflict(y.ctx, slug, false); err != nil {
				return err
			}
		}
		return y.setBase(slug, pd)
	case unresolved:
		y.r.add("unresolved", "page", slug)
		return nil
	case toFile, restoreFile:
		if act == restoreFile {
			y.f.warn("%s: its file was deleted but the page was edited: file restored", slug)
		}
		if err := y.writeFile(slug, pd, fl); err != nil {
			return err
		}
		return y.published(slug, pd)
	case toPage, restorePage:
		if act == restorePage {
			y.f.warn("%s: the page was deleted but its file was edited: page restored", slug)
		}
		if err := y.writePage(slug, fd, page, false); err != nil {
			return err
		}
		return y.setBase(slug, fd)
	case deleteFile:
		if err := y.f.unchanged(fl.path, fl); err != nil {
			return err
		}
		if err := y.f.remove(fl.path); err != nil {
			return err
		}
		y.r.add("deleted", "file", fl.path)
		return y.published(slug, nil)
	case deletePage:
		if err := y.s.DeletePageVersion(y.ctx, slug, page.Version); err != nil {
			return err
		}
		y.r.add("deleted", "page", slug)
		return y.s.DeleteSyncBase(y.ctx, y.target, slug)
	}

	var bd *doc
	if base != nil {
		var err error
		if bd, err = parseText(*base); err != nil {
			return err
		}
	}
	merged, conflict, titleClash := mergeDocs(bd, pd, fd, y.other)
	if titleClash {
		y.f.warn("%s: the title changed on both sides: %q in the wiki, %q in the %s", slug, pd.title, fd.title, y.other)
	}
	if conflict {
		if err := y.writePage(slug, merged, page, true); err != nil {
			return err
		}
		// The file is what the page will be compared with once resolved.
		return y.setBase(slug, fd)
	}
	if same, err := equal(merged, pd); err != nil {
		return err
	} else if !same {
		if err := y.writePage(slug, merged, page, false); err != nil {
			return err
		}
	}
	// The page now includes the changes of the file, so the file as it is
	// becomes the base until the merged one is written and published.
	if err := y.setBase(slug, fd); err != nil {
		return err
	}
	if same, err := equal(merged, fd); err != nil || same {
		return err
	}
	if err := y.writeFile(slug, merged, fl); err != nil {
		return err
	}
	return y.published(slug, merged)
}

func (y *syncer) setBase(slug string, d *doc) error {
	t, err := d.text()
	if err != nil {
		return err
	}
	return y.s.SetSyncBase(y.ctx, y.target, slug, t)
}

func (y *syncer) writePage(slug string, d *doc, cur *store.Page, conflict bool) error {
	if err := savePage(y.ctx, y.s, y.f.assets, slug, d, cur, y.author, conflict); err != nil {
		return err
	}
	switch {
	case conflict:
		y.r.add("conflict", "page", slug)
	case cur == nil:
		y.r.add("created", "page", slug)
	default:
		y.r.add("updated", "page", slug)
	}
	return nil
}

func (y *syncer) writeFile(slug string, d *doc, old *file) error {
	p, action := y.f.layout.path(slug), "created"
	if old != nil {
		p, action = old.path, "updated"
	}
	data, err := y.f.render(p, slug, d, old)
	if err != nil {
		return err
	}
	if err := y.f.unchanged(p, old); err != nil {
		return err
	}
	if err := y.f.write(p, data); err != nil {
		return err
	}
	y.r.add(action, "file", p)
	return nil
}

// mergeDocs merges a page and its file, with the content of the last sync as
// base (nil if they were never synced). Tags never clash. If the titles do,
// the page's is kept.
func mergeDocs(base, page, file *doc, other string) (merged *doc, conflict, titleClash bool) {
	labels := textdiff.Labels{Ours: "menwik", Theirs: other}
	merged = &doc{title: page.title}
	var baseTags []string
	if base == nil {
		merged.content, conflict = textdiff.Merge2(page.content, file.content, labels)
		titleClash = page.title != file.title
	} else {
		merged.content, conflict = textdiff.Merge3(base.content, page.content, file.content, labels)
		baseTags = base.tags
		switch {
		case page.title == base.title:
			merged.title = file.title
		case file.title != base.title && file.title != page.title:
			titleClash = true
		}
	}
	for _, t := range slices.Concat(page.tags, file.tags) {
		both := slices.Contains(page.tags, t) && slices.Contains(file.tags, t)
		if both || !slices.Contains(baseTags, t) {
			merged.tags = append(merged.tags, t)
		}
	}
	merged.tags = cleanTags(merged.tags)
	return merged, conflict || titleClash, titleClash
}
