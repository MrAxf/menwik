package store

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestRenamePage(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t, Options{})
	mustCreate(t, s, PageInput{Slug: "home", Content: "start", Tags: []string{"x"}})
	mustCreate(t, s, PageInput{Slug: "arch/storage", Content: "back to [[home|start]] and [[Home#top]]\n`[[home]]`"})
	mustCreate(t, s, PageInput{Slug: "other", Title: "Other", Content: "no links"})

	page, touched, err := s.RenamePage(ctx, "home", "Index", "tester")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if page.Slug != "index" || page.Title != "index" || page.Version != 1 || !slices.Equal(page.Tags, []string{"x"}) {
		t.Errorf("renamed page = %+v", page)
	}
	if !slices.Equal(touched, []string{"arch/storage"}) {
		t.Errorf("touched = %q", touched)
	}
	if _, err := s.GetPage(ctx, "home"); !errors.Is(err, ErrNotFound) {
		t.Errorf("old slug: err = %v, want ErrNotFound", err)
	}
	linking, err := s.GetPage(ctx, "arch/storage")
	if err != nil {
		t.Fatal(err)
	}
	want := "back to [[index|start]] and [[index#top]]\n`[[home]]`"
	if linking.Content != want || linking.Version != 2 || linking.UpdatedBy != "tester" {
		t.Errorf("linking page = %q v%d by %q", linking.Content, linking.Version, linking.UpdatedBy)
	}
	if revs, _ := s.Revisions(ctx, "arch/storage"); len(revs) != 1 {
		t.Errorf("revisions = %d, want 1", len(revs))
	}
	if refs, _ := s.Backlinks(ctx, "index"); len(refs) != 1 || refs[0].Slug != "arch/storage" {
		t.Errorf("backlinks of index = %+v", refs)
	}
	if refs, _ := s.Backlinks(ctx, "home"); len(refs) != 0 {
		t.Errorf("backlinks of home = %+v", refs)
	}
	if res, _ := s.SearchPages(ctx, "start", SearchFilter{Limit: 10}); len(res) == 0 || res[0].Slug != "index" {
		t.Errorf("search after rename = %+v", res)
	}

	if _, _, err := s.RenamePage(ctx, "index", "other", "tester"); !errors.Is(err, ErrExists) {
		t.Errorf("rename onto existing: err = %v, want ErrExists", err)
	}
	if p, _ := s.GetPage(ctx, "other"); p.Title != "Other" {
		t.Errorf("custom title changed: %q", p.Title)
	}
	if _, _, err := s.RenamePage(ctx, "missing", "x", "tester"); !errors.Is(err, ErrNotFound) {
		t.Errorf("rename missing: err = %v, want ErrNotFound", err)
	}
	if _, _, err := s.RenamePage(ctx, "index", "memory/x", "tester"); !errors.Is(err, ErrReadOnly) {
		t.Errorf("rename into memory: err = %v, want ErrReadOnly", err)
	}
}

func TestSaveClearsConflict(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t, Options{})
	mustCreate(t, s, PageInput{Slug: "a", Content: "x"})
	if err := s.SetConflict(ctx, "a", true); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.GetPage(ctx, "a"); !p.Conflict {
		t.Fatal("conflict not set")
	}
	if list, _ := s.ListPages(ctx, "a"); len(list) != 1 || !list[0].Conflict {
		t.Errorf("list = %+v", list)
	}
	p, err := s.UpdatePage(ctx, PageInput{Slug: "a", Content: "resolved"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.Conflict {
		t.Error("conflict still set after saving")
	}
	if err := s.SetConflict(ctx, "missing", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestWatcher(t *testing.T) {
	ctx := context.Background()
	s, path := openTest(t, Options{})
	w, err := s.NewWatcher(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if changed, err := w.Changed(ctx); err != nil || changed {
		t.Fatalf("initial Changed = %v, %v", changed, err)
	}
	other, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	mustCreate(t, other, PageInput{Slug: "from-other", Content: "x"})
	if changed, err := w.Changed(ctx); err != nil || !changed {
		t.Errorf("after external write Changed = %v, %v", changed, err)
	}
	if changed, _ := w.Changed(ctx); changed {
		t.Error("Changed twice for one write")
	}
	mustCreate(t, s, PageInput{Slug: "from-self", Content: "x"})
	if changed, _ := w.Changed(ctx); !changed {
		t.Error("write through the same store not seen")
	}
}
