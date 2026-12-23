package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func openTest(t *testing.T, opts Options) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "menwik.db")
	s, err := Open(path, opts)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func mustCreate(t *testing.T, s *Store, in PageInput) *Page {
	t.Helper()
	p, err := s.CreatePage(context.Background(), in)
	if err != nil {
		t.Fatalf("create %q: %v", in.Slug, err)
	}
	return p
}

func TestOpenPragmasAndMigrations(t *testing.T) {
	s, path := openTest(t, Options{})
	ctx := context.Background()

	var mode string
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Errorf("journal_mode = %s", mode)
	}
	var fk int
	if err := s.db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Errorf("foreign_keys = %d, %v", fk, err)
	}

	// Reopening an up-to-date database is a no-op.
	s2, err := Open(path, Options{})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	var v int
	if err := s2.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil || v != SchemaVersion {
		t.Errorf("user_version = %d, %v; want %d", v, err, SchemaVersion)
	}
}

func TestFTS5Available(t *testing.T) {
	s, _ := openTest(t, Options{})
	if _, err := s.db.Exec("CREATE VIRTUAL TABLE t USING fts5(x)"); err != nil {
		t.Fatalf("fts5 not available: %v", err)
	}
}

func TestNormalizeSlug(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"arch/storage", "arch/storage", true},
		{"  Arch/Storage ", "arch/storage", true},
		{"getting started", "getting-started", true},
		{"v1.2_notes", "v1.2_notes", true},
		{"", "", false},
		{"/abs", "", false},
		{"trailing/", "", false},
		{"a//b", "", false},
		{"../x", "", false},
		{"a/.hidden", "", false},
		{"ñandú", "", false},
	}
	for _, tt := range tests {
		got, err := NormalizeSlug(tt.in)
		if tt.ok && (err != nil || got != tt.want) {
			t.Errorf("NormalizeSlug(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
		if !tt.ok && !errors.Is(err, ErrInvalidSlug) {
			t.Errorf("NormalizeSlug(%q) = %q, %v; want ErrInvalidSlug", tt.in, got, err)
		}
	}
}

func TestPageLifecycle(t *testing.T) {
	s, _ := openTest(t, Options{MaxRevisions: 3})
	ctx := context.Background()

	p := mustCreate(t, s, PageInput{Slug: "Arch/Storage", Content: "v1 [[home]]", Tags: []string{"DB", "db", " core "}, Author: "claude"})
	if p.Slug != "arch/storage" || p.Title != "storage" || p.Version != 1 || p.UpdatedBy != "claude" {
		t.Errorf("created %+v", p)
	}
	if !slices.Equal(p.Tags, []string{"core", "db"}) {
		t.Errorf("tags = %q", p.Tags)
	}
	if _, err := s.CreatePage(ctx, PageInput{Slug: "arch/storage"}); !errors.Is(err, ErrExists) {
		t.Errorf("duplicate create: %v", err)
	}

	tests := []struct {
		name     string
		expected int64
		wantErr  error
		wantVer  int64
	}{
		{"update v1", 1, nil, 2},
		{"stale v1", 1, ErrVersionConflict, 2},
		{"update v2", 2, nil, 3},
		{"future v9", 9, ErrVersionConflict, 3},
		{"update v3", 3, nil, 4},
		{"update v4", 4, nil, 5},
		{"update v5", 5, nil, 6},
	}
	for _, tt := range tests {
		got, err := s.SavePage(ctx, PageInput{Slug: "arch/storage", Title: "Storage", Content: "content " + tt.name, Tags: []string{"db"}}, tt.expected)
		if !errors.Is(err, tt.wantErr) {
			t.Fatalf("%s: err = %v, want %v", tt.name, err, tt.wantErr)
		}
		if err != nil {
			var ce *ConflictError
			if !errors.As(err, &ce) || ce.Current.Version != tt.wantVer {
				t.Fatalf("%s: conflict error %#v", tt.name, err)
			}
			continue
		}
		if got.Version != tt.wantVer || got.Title != "Storage" {
			t.Fatalf("%s: got %+v", tt.name, got)
		}
	}

	revs, err := s.Revisions(ctx, "arch/storage")
	if err != nil {
		t.Fatal(err)
	}
	var vers []int64
	for _, r := range revs {
		vers = append(vers, r.Version)
	}
	if !slices.Equal(vers, []int64{5, 4, 3}) {
		t.Errorf("revisions = %v, want [5 4 3]", vers)
	}

	if _, err := s.UpdatePage(ctx, PageInput{Slug: "missing"}, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("update missing: %v", err)
	}
	if err := s.DeletePage(ctx, "arch/storage"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetPage(ctx, "arch/storage"); !errors.Is(err, ErrNotFound) {
		t.Errorf("get deleted: %v", err)
	}
	if err := s.DeletePage(ctx, "arch/storage"); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete twice: %v", err)
	}
	var n int
	_ = s.db.QueryRow("SELECT count(*) FROM page_revisions").Scan(&n)
	if n != 0 {
		t.Errorf("%d revisions left after delete", n)
	}
}

func TestListAndBacklinks(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	mustCreate(t, s, PageInput{Slug: "home", Content: "start at [[arch/storage]] or [[arch/tui|the TUI]]"})
	mustCreate(t, s, PageInput{Slug: "arch/storage", Content: "back to [[Home]]"})
	tui := mustCreate(t, s, PageInput{Slug: "arch/tui", Content: "see [[arch/storage#schema]]"})
	mustCreate(t, s, PageInput{Slug: "archive", Content: "`[[home]]` is code"})

	list, err := s.ListPages(ctx, "arch/")
	if err != nil {
		t.Fatal(err)
	}
	var slugs []string
	for _, p := range list {
		slugs = append(slugs, p.Slug)
	}
	if !slices.Equal(slugs, []string{"arch/storage", "arch/tui"}) {
		t.Errorf("list arch/ = %q", slugs)
	}
	all, _ := s.ListPages(ctx, "")
	if len(all) != 5 || all[4].Slug != "memory" || !all[4].ReadOnly { // 4 pages + the memory index
		t.Errorf("list all = %+v", all)
	}

	backlinks := func(slug string) []string {
		refs, err := s.Backlinks(ctx, slug)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range refs {
			out = append(out, r.Slug)
		}
		return out
	}
	if got := backlinks("arch/storage"); !slices.Equal(got, []string{"arch/tui", "home"}) {
		t.Errorf("backlinks(arch/storage) = %q", got)
	}
	if got := backlinks("home"); !slices.Equal(got, []string{"arch/storage"}) {
		t.Errorf("backlinks(home) = %q", got)
	}

	// Updating a page replaces its links.
	if _, err := s.UpdatePage(ctx, PageInput{Slug: "arch/tui", Content: "no links"}, tui.Version); err != nil {
		t.Fatal(err)
	}
	if got := backlinks("arch/storage"); !slices.Equal(got, []string{"home"}) {
		t.Errorf("backlinks after update = %q", got)
	}
}

func TestSearch(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	mustCreate(t, s, PageInput{Slug: "arch/storage", Title: "Storage", Content: "SQLite with WAL and a full-text index."})
	mustCreate(t, s, PageInput{Slug: "notes", Title: "Notes", Content: "The storage layer is described elsewhere."})
	mustCreate(t, s, PageInput{Slug: "es/decision", Title: "Decisión", Content: "Usamos la migración versionada con user_version."})

	tests := []struct {
		query string
		want  []string
	}{
		{"storage", []string{"arch/storage", "notes"}}, // title match ranks first
		{"sqlite wal", []string{"arch/storage"}},
		{"decision", []string{"es/decision"}}, // remove_diacritics
		{"MIGRACION", []string{"es/decision"}},
		{"migr*", []string{"es/decision"}},
		{"full-text", []string{"arch/storage"}},
		{`"unbalanced`, nil},
		{"a:b (c) OR NOT", nil},
		{"   ", nil},
		{"nothing-matches-this", nil},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			res, err := s.Search(ctx, tt.query, SearchFilter{Limit: 10})
			if err != nil {
				t.Fatalf("search: %v", err)
			}
			var got []string
			for _, r := range res {
				got = append(got, r.Slug)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	res, _ := s.Search(ctx, "wal", SearchFilter{Limit: 10})
	if len(res) != 1 || !strings.Contains(res[0].Snippet, "[WAL]") {
		t.Errorf("snippet = %+v", res)
	}

	// The index follows updates and deletes.
	p, _ := s.GetPage(ctx, "notes")
	if _, err := s.UpdatePage(ctx, PageInput{Slug: "notes", Content: "now about kittens"}, p.Version); err != nil {
		t.Fatal(err)
	}
	if res, _ := s.Search(ctx, "kittens", SearchFilter{Limit: 10}); len(res) != 1 {
		t.Errorf("after update: %+v", res)
	}
	if err := s.DeletePage(ctx, "notes"); err != nil {
		t.Fatal(err)
	}
	if res, _ := s.Search(ctx, "kittens", SearchFilter{Limit: 10}); len(res) != 0 {
		t.Errorf("after delete: %+v", res)
	}
}

func TestReindex(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	mustCreate(t, s, PageInput{Slug: "a", Content: "alpha [[b]]"})
	mustCreate(t, s, PageInput{Slug: "b", Content: "beta"})
	if _, err := s.AddMemory(ctx, MemoryInput{Type: MemoryFact, Content: "alpha is a page"}); err != nil {
		t.Fatal(err)
	}

	// Break the indexes and the links behind the store's back.
	for _, q := range []string{
		`INSERT INTO pages_fts(pages_fts) VALUES ('delete-all')`,
		`INSERT INTO memories_fts(memories_fts) VALUES ('delete-all')`,
		`DELETE FROM links`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if res, _ := s.Search(ctx, "alpha", SearchFilter{Limit: 10}); len(res) != 0 {
		t.Fatalf("index not broken: %+v", res)
	}

	stats, err := s.Reindex(ctx)
	if err != nil || stats != (ReindexStats{Pages: 2, Memories: 1}) {
		t.Fatalf("reindex = %+v, %v", stats, err)
	}
	if res, _ := s.Search(ctx, "alpha", SearchFilter{Limit: 10}); len(res) != 2 {
		t.Errorf("search after reindex: %+v", res)
	}
	if refs, _ := s.Backlinks(ctx, "b"); len(refs) != 1 {
		t.Errorf("backlinks after reindex: %+v", refs)
	}
}

func TestAssets(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	png := []byte("\x89PNG\r\n\x1a\nfake")

	a, err := s.PutAsset(ctx, "logo.png", "", png)
	if err != nil {
		t.Fatal(err)
	}
	if a.MIME != "image/png" || a.Size != int64(len(png)) || len(a.SHA256) != 64 {
		t.Errorf("asset = %+v", a)
	}

	// Same content under another name is deduplicated.
	dup, err := s.PutAsset(ctx, "copy.png", "", png)
	if err != nil || dup.ID != a.ID || dup.Name != "logo.png" {
		t.Errorf("dedupe = %+v, %v", dup, err)
	}
	// Same name, different content.
	if _, err := s.PutAsset(ctx, "logo.png", "", []byte("other")); !errors.Is(err, ErrAssetNameTaken) {
		t.Errorf("name taken: %v", err)
	}
	for _, name := range []string{"", "a/b.png", `a\b.png`, ".."} {
		if _, err := s.PutAsset(ctx, name, "", []byte("x")); !errors.Is(err, ErrInvalidName) {
			t.Errorf("PutAsset(%q): %v", name, err)
		}
	}

	path := filepath.Join(t.TempDir(), "diagram.svg")
	if err := os.WriteFile(path, []byte("<svg></svg>"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := s.PutAssetFile(ctx, path)
	if err != nil || f.Name != "diagram.svg" || !strings.HasPrefix(f.MIME, "image/svg") {
		t.Errorf("from file = %+v, %v", f, err)
	}

	got, err := s.GetAsset(ctx, "logo.png")
	if err != nil || string(got.Data) != string(png) {
		t.Errorf("get = %+v, %v", got, err)
	}
	if _, err := s.GetAsset(ctx, "missing.png"); !errors.Is(err, ErrNotFound) {
		t.Errorf("get missing: %v", err)
	}
	list, err := s.ListAssets(ctx)
	if err != nil || len(list) != 2 || list[0].Name != "diagram.svg" || list[0].Data != nil {
		t.Errorf("list = %+v, %v", list, err)
	}
}

// Two stores on the same file stand for two processes (two agents). All
// writers read version 1 and try to write with expected_version 1: exactly
// one wins and the others get a version conflict, never SQLITE_BUSY.
func TestConcurrentWritersSameExpectedVersion(t *testing.T) {
	s1, path := openTest(t, Options{})
	s2, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	ctx := context.Background()
	mustCreate(t, s1, PageInput{Slug: "shared", Content: "v1"})

	tests := []struct {
		name    string
		writers int
	}{
		{"two writers", 2},
		{"many writers", 16},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cur, err := s1.GetPage(ctx, "shared")
			if err != nil {
				t.Fatal(err)
			}
			var (
				wg       sync.WaitGroup
				start    = make(chan struct{})
				errs     = make([]error, tt.writers)
				stores   = []*Store{s1, s2}
				expected = cur.Version
			)
			for i := range tt.writers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					_, errs[i] = stores[i%2].UpdatePage(ctx, PageInput{Slug: "shared", Content: "writer"}, expected)
				}()
			}
			close(start)
			wg.Wait()

			wins := 0
			for i, err := range errs {
				switch {
				case err == nil:
					wins++
				case errors.Is(err, ErrVersionConflict):
				default:
					t.Errorf("writer %d: unexpected error %v", i, err)
				}
			}
			if wins != 1 {
				t.Errorf("%d writers succeeded, want 1", wins)
			}
			after, _ := s2.GetPage(ctx, "shared")
			if after.Version != expected+1 {
				t.Errorf("final version = %d, want %d", after.Version, expected+1)
			}
		})
	}
}

// Two processes opening a new database at once must not both migrate it.
func TestConcurrentOpenMigratesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "menwik.db")
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := Open(path, Options{})
			if err == nil {
				err = s.Close()
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("open %d: %v", i, err)
		}
	}
}
