package sync

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/MrAxf/menwik/internal/store"
)

// Existing says what Import does with pages that exist with other content.
type Existing int

// What Import does with pages that exist with other content.
const (
	Refuse    Existing = iota // import nothing and return a *DiffersError
	Overwrite                 // replace them; the old content is kept as a revision
	Skip                      // leave them as they are
)

// DiffersError lists the pages that stopped an import.
type DiffersError struct{ Slugs []string }

func (e *DiffersError) Error() string {
	return fmt.Sprintf("nothing imported: %d pages already exist with different content: %s",
		len(e.Slugs), strings.Join(e.Slugs, ", "))
}

// Import creates a page for every Markdown file of dir, with the images it
// shows.
func Import(ctx context.Context, s *store.Store, dir, author string, existing Existing) (*Report, error) {
	a, err := newAssets(ctx, s)
	if err != nil {
		return nil, err
	}
	f, err := openFolder(dir, a)
	if err != nil {
		return nil, err
	}
	defer f.root.Close()
	if err := f.scan(); err != nil {
		return nil, err
	}
	pages, err := loadPages(ctx, s)
	if err != nil {
		return nil, err
	}

	r := &Report{}
	var differ, todo []string
	for _, slug := range sortedKeys(f.files) {
		if p := pages[slug]; p != nil {
			same, err := equal(f.pageDoc(p), f.files[slug].doc)
			if err != nil {
				return nil, err
			}
			if same {
				r.Unchanged++
				continue
			}
			differ = append(differ, slug)
			if existing == Skip {
				r.add("skipped", "page", slug)
				continue
			}
		}
		todo = append(todo, slug)
	}
	if existing == Refuse && len(differ) > 0 {
		return r.finish(f), &DiffersError{Slugs: differ}
	}
	for _, slug := range todo {
		if err := savePage(ctx, s, a, slug, f.files[slug].doc, pages[slug], author, false); err != nil {
			return r.finish(f), err
		}
		if pages[slug] == nil {
			r.add("created", "page", slug)
		} else {
			r.add("updated", "page", slug)
		}
	}
	return r.finish(f), nil
}

func equal(a, b *doc) (bool, error) {
	x, err := a.text()
	if err != nil {
		return false, err
	}
	y, err := b.text()
	return x == y, err
}

// savePage writes d over cur, or as a new page if cur is nil, storing first
// the images it shows.
func savePage(ctx context.Context, s *store.Store, a *assets, slug string, d *doc, cur *store.Page, author string, conflict bool) error {
	if err := a.store(d.content); err != nil {
		return fmt.Errorf("page %q: %w", slug, err)
	}
	var version int64
	if cur != nil {
		version = cur.Version
	}
	_, err := s.SavePage(ctx, store.PageInput{
		Slug: slug, Title: d.title, Content: d.content, Tags: d.tags, Author: author, Conflict: conflict,
	}, version)
	return err
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
