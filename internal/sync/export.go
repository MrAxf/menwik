package sync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/MrAxf/menwik/internal/store"
)

// Change is something done to a page or to a file.
type Change struct {
	Action string // "created", "updated", "deleted", "conflict"...
	Kind   string // "page" or "file"
	Name   string // the slug or the path
}

// Report tells what an operation did.
type Report struct {
	Changes      []Change
	Warnings     []string
	Unchanged    int // pages that were already the same
	ImagesStored int // new assets in the wiki
	ImagesSaved  int // image files written to the folder
	// Pushed is the commit published to GitHub, or "".
	Pushed string
}

func (r *Report) add(action, kind, name string) {
	r.Changes = append(r.Changes, Change{action, kind, name})
}

// finish copies what the folder and its assets counted.
func (r *Report) finish(f *folder) *Report {
	r.Warnings = append(r.Warnings, f.warnings...)
	f.warnings = nil
	r.ImagesStored, r.ImagesSaved = f.assets.stored, f.assets.written
	return r
}

// Export writes every page, its images and the shared memory to dir, which
// is created if needed. Files of the same name are replaced; others are left
// alone.
func Export(ctx context.Context, s *store.Store, dir string) (*Report, error) {
	f, err := createFolder(ctx, s, dir)
	if err != nil {
		return nil, err
	}
	defer f.root.Close()
	r := &Report{}
	pages, err := loadPages(ctx, s)
	if err != nil {
		return nil, err
	}
	for _, slug := range sortedKeys(pages) {
		p := f.layout.path(slug)
		warnings := f.warnings
		old, err := f.read(p, slug)
		if err != nil {
			old = nil // missing or unusable: written from scratch
		}
		f.warnings = warnings // the old file is being replaced: ignore its problems
		if err := f.export(r, p, slug, f.pageDoc(pages[slug]), old); err != nil {
			return r.finish(f), err
		}
	}
	err = f.exportMemory(ctx, s, r)
	return r.finish(f), err
}

func createFolder(ctx context.Context, s *store.Store, dir string) (*folder, error) {
	a, err := newAssets(ctx, s)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return openFolder(dir, a)
}

// export writes d to the file at p unless it already has that content.
func (f *folder) export(r *Report, p, slug string, d *doc, old *file) error {
	data, err := f.render(p, slug, d, old)
	if err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	return f.put(r, p, data)
}

// put writes the file at p unless it already has that content.
func (f *folder) put(r *Report, p string, data []byte) error {
	cur, err := f.root.ReadFile(p)
	action := "updated"
	switch {
	case errors.Is(err, fs.ErrNotExist):
		action = "created"
	case err != nil:
		return err
	case bytes.Equal(cur, data):
		r.Unchanged++
		return nil
	}
	if err := f.write(p, data); err != nil {
		return err
	}
	r.add(action, "file", p)
	return nil
}

// exportMemory writes the read-only memory pages.
func (f *folder) exportMemory(ctx context.Context, s *store.Store, r *Report) error {
	list, err := s.ListPages(ctx, store.MemorySlug)
	if err != nil {
		return err
	}
	unchanged := r.Unchanged // counts the wiki's own pages only
	defer func() { r.Unchanged = unchanged }()
	for _, sum := range list {
		if !sum.ReadOnly {
			continue
		}
		p, err := s.GetPage(ctx, sum.Slug)
		if err != nil {
			return err
		}
		if err := f.export(r, f.layout.path(p.Slug), p.Slug, f.pageDoc(p), nil); err != nil {
			return err
		}
	}
	return nil
}

// loadPages returns the editable pages by slug.
func loadPages(ctx context.Context, s *store.Store) (map[string]*store.Page, error) {
	list, err := s.ListPages(ctx, "")
	if err != nil {
		return nil, err
	}
	out := map[string]*store.Page{}
	for _, sum := range list {
		if sum.ReadOnly {
			continue
		}
		p, err := s.GetPage(ctx, sum.Slug)
		if errors.Is(err, store.ErrNotFound) {
			continue // deleted meanwhile
		}
		if err != nil {
			return nil, err
		}
		out[p.Slug] = p
	}
	return out, nil
}
