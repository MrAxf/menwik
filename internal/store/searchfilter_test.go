package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func slugs(res []SearchResult) []string {
	var out []string
	for _, r := range res {
		out = append(out, r.Slug)
	}
	return out
}

func TestSearchTagsAndPrefix(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	mustCreate(t, s, PageInput{Slug: "walls/stucco", Title: "Stucco", Content: "A plain wall.", Tags: []string{"mexican", "wall"}})
	mustCreate(t, s, PageInput{Slug: "roofs/tile", Title: "Tile roof", Content: "Clay tiles.", Tags: []string{"mexican", "roof"}})
	mustCreate(t, s, PageInput{Slug: "roofs/slate", Title: "Slate roof", Content: "Not mexican at all."})
	if _, err := s.AddMemory(ctx, MemoryInput{Type: MemoryFact, Content: "mexican roofs need tiles"}); err != nil {
		t.Fatal(err)
	}
	check := func(name, query string, f SearchFilter, want ...string) {
		t.Helper()
		res, err := s.Search(ctx, query, f)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := slugs(res)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	check("tag words are searched", "mexican", SearchFilter{}, "memory", "roofs/slate", "roofs/tile", "walls/stucco")
	check("tag and title words mix", "stucco mexican", SearchFilter{}, "walls/stucco")
	check("tag filter leaves notes out", "mexican", SearchFilter{Tags: []string{"Mexican"}}, "roofs/tile", "walls/stucco")
	check("all tags are required", "", SearchFilter{Tags: []string{"mexican", "roof"}}, "roofs/tile")
	check("prefix", "mexican", SearchFilter{Prefix: "roofs/"}, "roofs/slate", "roofs/tile")
	check("prefix lists without a query", "", SearchFilter{Prefix: "roofs/", Limit: 1}, "roofs/slate")
	check("prefix is not a pattern", "", SearchFilter{Prefix: "roof%"})
	check("nothing to search", " ", SearchFilter{})

	// The index follows the tags.
	p, _ := s.GetPage(ctx, "roofs/tile")
	if _, err := s.UpdatePage(ctx, PageInput{Slug: p.Slug, Title: p.Title, Content: p.Content, Tags: []string{"spanish"}}, p.Version); err != nil {
		t.Fatal(err)
	}
	check("new tag", "spanish", SearchFilter{}, "roofs/tile")
	check("old tag", "mexican", SearchFilter{Prefix: "roofs/tile"})
	if _, err := s.Reindex(ctx); err != nil {
		t.Fatal(err)
	}
	check("after reindex", "spanish", SearchFilter{}, "roofs/tile")
}

// A database written by a version without tags in the index keeps its pages
// and gets their tags indexed.
func TestMigrateTagsIntoIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range append(slices.Clone(migrations[:3]),
		`PRAGMA user_version = 3`,
		`INSERT INTO pages (id, slug, title, content, created_at, updated_at) VALUES (1, 'a', 'A', 'body', '', ''), (2, 'b', 'B', 'other', '', '')`,
		`INSERT INTO page_tags (page_id, tag) VALUES (1, 'clay'), (1, 'roof')`,
	) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	for query, want := range map[string]string{"clay roof": "[a]", "body": "[a]", "other": "[b]"} {
		res, err := s.Search(ctx, query, SearchFilter{})
		if got := fmt.Sprint(slugs(res)); err != nil || got != want {
			t.Errorf("%s = %s, %v; want %s", query, got, err, want)
		}
	}
	if err := s.DeletePage(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO pages_fts(pages_fts, rank) VALUES ('integrity-check', 1)`); err != nil {
		t.Errorf("index out of step with the pages: %v", err)
	}
}
