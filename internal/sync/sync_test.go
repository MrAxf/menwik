package sync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MrAxf/menwik/internal/store"
)

type env struct {
	*testing.T
	ctx context.Context
	s   *store.Store
	dir string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "menwik.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return &env{T: t, ctx: context.Background(), s: s, dir: filepath.Join(t.TempDir(), "docs")}
}

// save creates or updates a page.
func (e *env) save(slug, title, content string, tags ...string) {
	e.Helper()
	var v int64
	if p, err := e.s.GetPage(e.ctx, slug); err == nil {
		v = p.Version
	}
	if _, err := e.s.SavePage(e.ctx, store.PageInput{Slug: slug, Title: title, Content: content, Tags: tags}, v); err != nil {
		e.Fatal(err)
	}
}

func (e *env) page(slug string) *store.Page {
	e.Helper()
	p, err := e.s.GetPage(e.ctx, slug)
	if err != nil {
		e.Fatal(err)
	}
	return p
}

func (e *env) asset(name, data string) {
	e.Helper()
	if _, err := e.s.PutAsset(e.ctx, name, "", []byte(data)); err != nil {
		e.Fatal(err)
	}
}

func (e *env) write(p, data string) {
	e.Helper()
	full := filepath.Join(e.dir, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		e.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
		e.Fatal(err)
	}
}

func (e *env) read(p string) string {
	e.Helper()
	b, err := os.ReadFile(filepath.Join(e.dir, filepath.FromSlash(p)))
	if err != nil {
		e.Fatal(err)
	}
	return string(b)
}

func (e *env) replace(p, old, repl string) {
	e.Helper()
	s := e.read(p)
	if !strings.Contains(s, old) {
		e.Fatalf("%s lacks %q:\n%s", p, old, s)
	}
	e.write(p, strings.Replace(s, old, repl, 1))
}

func (e *env) remove(p string) {
	e.Helper()
	if err := os.Remove(filepath.Join(e.dir, filepath.FromSlash(p))); err != nil {
		e.Fatal(err)
	}
}

func (e *env) exists(p string) bool {
	_, err := os.Stat(filepath.Join(e.dir, filepath.FromSlash(p)))
	return err == nil
}

// sync syncs and checks the changes, given as "action kind name". The
// memory index, written the first time, is left out.
func (e *env) sync(want ...string) *Report {
	e.Helper()
	r, err := Folder(e.ctx, e.s, e.dir, "dir:docs", "tester")
	if err != nil {
		e.Fatal(err)
	}
	var got []string
	for _, c := range r.Changes {
		if c.Name != "memory.md" {
			got = append(got, c.Action+" "+c.Kind+" "+c.Name)
		}
	}
	if !slices.Equal(got, want) {
		e.Fatalf("changes = %q, want %q (warnings %q)", got, want, r.Warnings)
	}
	return r
}

// settled checks that syncing again does nothing.
func (e *env) settled() {
	e.Helper()
	if r := e.sync(); len(r.Changes) != 0 {
		e.Fatalf("second sync changed %v", r.Changes)
	}
}

func (e *env) warned(r *Report, text string) {
	e.Helper()
	if !strings.Contains(strings.Join(r.Warnings, "\n"), text) {
		e.Errorf("warnings %q lack %q", r.Warnings, text)
	}
}

// TestRoundTrip is H7's closing criterion: export and import into an empty
// wiki gives the same pages and images.
func TestRoundTrip(t *testing.T) {
	src := newEnv(t)
	src.asset("logo.png", "logo")
	src.asset("a (1) ñ.png", "other")
	pages := []store.PageInput{
		{Slug: "home", Title: "Home", Content: "# Hi\n\n![logo](assets/logo.png \"T\") [[arch/storage]]\n"},
		{Slug: "arch", Title: "Arch: \"quoted\" # x", Content: "no final newline"},
		{Slug: "arch/storage", Title: "Almacén", Tags: []string{"db", "2024"},
			Content: "---\ntitle: fake\n---\n![l](assets/logo.png) ![o](assets/a%20%281%29%20%C3%B1.png)\n\n```\n![code](assets/logo.png)\n```\n"},
		{Slug: "a/b/c", Title: "", Content: "\n\n![web](https://x.org/a.png) ![gone](assets/gone.png)\n\n"},
		{Slug: "empty", Title: "2024", Content: ""},
	}
	for _, p := range pages {
		if _, err := src.s.CreatePage(src.ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := src.s.CreateGoal(src.ctx, store.GoalInput{Slug: "auth", Title: "Auth"}); err != nil {
		t.Fatal(err)
	}
	r, err := Export(src.ctx, src.s, src.dir)
	if err != nil {
		t.Fatal(err)
	}
	src.warned(r, "gone.png is not stored")
	if r.ImagesSaved != 2 || !src.exists("memory.md") || !src.exists("memory/auth.md") {
		t.Errorf("report = %+v", r)
	}
	if got := src.read("arch/storage.md"); !strings.Contains(got, "![l](../assets/logo.png)") || !strings.Contains(got, "![code](assets/logo.png)") {
		t.Errorf("exported page:\n%s", got)
	}
	if r, err := Export(src.ctx, src.s, src.dir); err != nil || len(r.Changes) != 0 {
		t.Errorf("second export: %+v, %v", r, err)
	}

	dst := newEnv(t)
	dst.dir = src.dir
	if r, err = Import(dst.ctx, dst.s, dst.dir, "tester", Refuse); err != nil {
		t.Fatal(err)
	}
	if len(r.Changes) != len(pages) || r.ImagesStored != 2 {
		t.Errorf("import report = %+v", r)
	}
	for _, in := range pages {
		want, got := src.page(in.Slug), dst.page(in.Slug)
		if got.Title != want.Title || got.Content != want.Content || !slices.Equal(got.Tags, want.Tags) {
			t.Errorf("%s: got %q %q %q, want %q %q %q", in.Slug, got.Title, got.Tags, got.Content, want.Title, want.Tags, want.Content)
		}
	}
	a, err := dst.s.GetAsset(dst.ctx, "a (1) ñ.png")
	if err != nil || string(a.Data) != "other" {
		t.Errorf("asset: %v", err)
	}
	if goals, _ := dst.s.ListGoals(dst.ctx, ""); len(goals) != 0 {
		t.Error("the memory was imported")
	}
	if r, err := Import(dst.ctx, dst.s, dst.dir, "tester", Refuse); err != nil || len(r.Changes) != 0 {
		t.Errorf("second import: %+v, %v", r, err)
	}
}

func TestImportForeignFolder(t *testing.T) {
	e := newEnv(t)
	e.asset("logo.png", "the wiki's logo")
	e.write("Guía/Decisión Técnica.md", "# Título\r\n\r\n![x](../img/logo.png) ![y](<my pic.png>) ![z](../../secret.png)\r\n")
	e.write("Guía/my pic.png", "pic")
	e.write("img/logo.png", "another logo")
	e.write("dup page.md", "1")
	e.write("dup-page.md", "2")
	e.write("+.md", "no slug")
	e.write("bad.md", "---\ntitle: [\n---\n")
	e.write(".hidden/x.md", "hidden")
	e.write("memory/goal.md", "generated")
	r, err := Import(e.ctx, e.s, e.dir, "tester", Refuse)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Changes) != 1 {
		t.Errorf("changes = %v", r.Changes)
	}
	p := e.page("guia/decision-tecnica")
	if want := "# Título\n\n![x](assets/logo-2.png) ![y](assets/my%20pic.png) ![z](../../secret.png)\n"; p.Title != "Título" || p.Content != want || p.UpdatedBy != "tester" {
		t.Errorf("page = %+v", p)
	}
	for _, w := range []string{"outside the folder", "both are the page dup-page", "+.md: skipped", "bad.md: skipped"} {
		e.warned(r, w)
	}
}

func TestImportExisting(t *testing.T) {
	e := newEnv(t)
	e.save("b", "B", "old\n")
	e.write("a.md", "a ![n](new.png)\n")
	e.write("new.png", "new")
	e.write("b.md", "---\ntitle: B\n---\n\nnew\n")

	_, err := Import(e.ctx, e.s, e.dir, "t", Refuse)
	var differs *DiffersError
	if !errors.As(err, &differs) || !slices.Equal(differs.Slugs, []string{"b"}) {
		t.Fatalf("err = %v", err)
	}
	assets, _ := e.s.ListAssets(e.ctx)
	if _, err := e.s.GetPage(e.ctx, "a"); !errors.Is(err, store.ErrNotFound) || len(assets) != 0 {
		t.Error("a refused import wrote something")
	}

	if _, err := Import(e.ctx, e.s, e.dir, "t", Skip); err != nil {
		t.Fatal(err)
	}
	if e.page("b").Content != "old\n" || e.page("a").Version != 1 {
		t.Error("--skip")
	}
	if _, err := Import(e.ctx, e.s, e.dir, "t", Overwrite); err != nil {
		t.Fatal(err)
	}
	if p := e.page("b"); p.Content != "new\n" || p.Version != 2 || e.page("a").Version != 1 {
		t.Errorf("--overwrite: %+v", p)
	}
}

func TestSyncOneSide(t *testing.T) {
	e := newEnv(t)
	e.asset("logo.png", "logo")
	e.save("wiki/one", "One", "one ![l](assets/logo.png)\n", "x")
	e.write("Docs/File Two.md", "---\ndate: 2024-01-02\ntitle: Two\n---\ntwo ![p](../img/p.png)\r\n")
	e.write("img/p.png", "pic")
	e.sync("created page docs/file-two", "created file wiki/one.md")
	e.settled()
	if got := e.read("assets/logo.png"); got != "logo" {
		t.Errorf("logo = %q", got)
	}

	// The page changes: its file keeps its name, keys, line breaks and image.
	e.save("docs/file-two", "Two!", "two ![p](assets/p.png)\nmore\n", "t")
	e.sync("updated file Docs/File Two.md")
	want := "---\r\ndate: 2024-01-02\r\ntitle: Two!\r\ntags: [t]\r\n---\r\n\r\ntwo ![p](../img/p.png)\r\nmore\r\n"
	if got := e.read("Docs/File Two.md"); got != want {
		t.Errorf("file = %q", got)
	}
	e.settled()

	// The file changes.
	e.replace("wiki/one.md", "one !", "ONE !")
	e.sync("updated page wiki/one")
	if p := e.page("wiki/one"); p.Content != "ONE ![l](assets/logo.png)\n" || p.UpdatedBy != "tester" || p.Tags[0] != "x" {
		t.Errorf("page = %+v", p)
	}
	e.settled()

	// Only the picture changes.
	e.write("assets/logo.png", "new logo")
	e.sync("updated page wiki/one")
	if p := e.page("wiki/one"); !strings.Contains(p.Content, "assets/logo-2.png") {
		t.Errorf("page = %q", p.Content)
	}
	e.settled()

	// A new page with the old picture does not overwrite the new one.
	e.save("other", "Other", "![l](assets/logo.png)")
	e.sync("created file other.md")
	if e.read("assets/logo.png") != "new logo" || !strings.Contains(e.read("other.md"), "assets/logo-2.png") || e.read("assets/logo-2.png") != "logo" {
		t.Errorf("other.md = %q", e.read("other.md"))
	}
	e.settled()
}

func TestSyncDeletions(t *testing.T) {
	e := newEnv(t)
	for _, s := range []string{"d/page", "d2/file", "edited-page", "edited-file", "both"} {
		e.save(s, s, "text\n")
	}
	e.sync("created file both.md", "created file d/page.md", "created file d2/file.md", "created file edited-file.md", "created file edited-page.md")
	for _, s := range []string{"d/page", "edited-file", "both"} {
		if err := e.s.DeletePage(e.ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	e.remove("d2/file.md")
	e.remove("edited-page.md")
	e.remove("both.md")
	e.save("edited-page", "x", "new\n")
	e.replace("edited-file.md", "text", "new")
	r := e.sync("deleted file d/page.md", "deleted page d2/file", "created page edited-file", "created file edited-page.md")
	e.warned(r, "page restored")
	e.warned(r, "file restored")
	if e.exists("d") {
		t.Error("the empty directory was left")
	}
	bases, _ := e.s.SyncBases(e.ctx, "dir:docs")
	if len(bases) != 2 {
		t.Errorf("bases = %v", bases)
	}
	e.settled()
}

func TestSyncMerge(t *testing.T) {
	e := newEnv(t)
	e.save("p", "P", "one\ntwo\nthree\n", "keep", "gone")
	e.sync("created file p.md")
	e.save("p", "P", "ONE\ntwo\nthree\n", "keep", "gone", "wiki")
	e.write("p.md", "---\ntitle: New\ntags: [keep, folder]\n---\n\none\ntwo\nTHREE\n")
	e.sync("updated page p", "updated file p.md")
	p := e.page("p")
	if p.Title != "New" || p.Content != "ONE\ntwo\nTHREE\n" || strings.Join(p.Tags, " ") != "folder keep wiki" || p.Conflict {
		t.Errorf("page = %+v", p)
	}
	e.settled()
}

func TestSyncConflict(t *testing.T) {
	e := newEnv(t)
	e.save("p", "P", "one\ntwo\n")
	e.sync("created file p.md")
	e.save("p", "Wiki", "one\nWIKI\n")
	e.replace("p.md", "two", "FOLDER")
	e.replace("p.md", "title: P", "title: Folder")
	before := e.read("p.md")

	r := e.sync("conflict page p")
	e.warned(r, `"Wiki" in the wiki, "Folder" in the folder`)
	p := e.page("p")
	if want := "one\n<<<<<<< menwik\nWIKI\n=======\nFOLDER\n>>>>>>> folder\n"; p.Content != want || !p.Conflict || p.Title != "Wiki" {
		t.Errorf("page = %+v", p)
	}
	e.sync("unresolved page p")
	if e.read("p.md") != before {
		t.Error("the file of a page in conflict was changed")
	}

	// The file changes elsewhere before the conflict is resolved.
	e.replace("p.md", "one", "ONE")
	e.sync("unresolved page p")
	e.save("p", "Wiki", "one\nx\ny\nBOTH\n")
	if e.page("p").Conflict {
		t.Fatal("saving did not resolve the conflict")
	}
	e.sync("conflict page p") // adjacent lines
	e.save("p", "Wiki", "ONE\nBOTH\n")
	e.sync("updated file p.md")
	if got := e.read("p.md"); got != "---\ntitle: Wiki\n---\n\nONE\nBOTH\n" {
		t.Errorf("file = %q", got)
	}
	e.settled()
}

func TestSyncConflictResolvedInFile(t *testing.T) {
	e := newEnv(t)
	e.save("p", "P", "same\nwiki\n")
	e.write("p.md", "---\ntitle: P\n---\n\nsame\nfolder\n")
	e.sync("conflict page p") // never synced: any difference clashes
	e.write("p.md", "---\ntitle: P\n---\n\n"+e.page("p").Content)
	e.sync()
	if e.page("p").Conflict {
		t.Error("equal sides are still in conflict")
	}
}

func TestSyncBlockedFileIsNotADeletion(t *testing.T) {
	e := newEnv(t)
	e.save("p", "P", "text\n")
	e.save("q", "Q", "text\n")
	e.sync("created file p.md", "created file q.md")
	e.write("p.md", "---\ntitle: [\n---\n\ntext\n")
	r := e.sync()
	e.warned(r, "p.md: skipped")
	e.page("p")
	e.page("q")
}

func TestSyncEmptyFolder(t *testing.T) {
	e := newEnv(t)
	e.save("p", "P", "text\n")
	e.sync("created file p.md")
	e.remove("p.md")
	for range 2 {
		if _, err := Folder(e.ctx, e.s, e.dir, "dir:docs", "t"); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("err = %v", err)
		}
		if err := os.RemoveAll(e.dir); err != nil { // then without the folder
			t.Fatal(err)
		}
	}
	e.page("p")
	if _, err := Export(e.ctx, e.s, e.dir); err != nil {
		t.Fatal(err)
	}
	e.settled()
}

func TestSyncMemoryIsOneWay(t *testing.T) {
	e := newEnv(t)
	if _, err := e.s.CreateGoal(e.ctx, store.GoalInput{Slug: "auth", Title: "Auth"}); err != nil {
		t.Fatal(err)
	}
	e.sync("created file memory/auth.md")
	want := e.read("memory/auth.md")
	e.write("memory/auth.md", "edited")
	e.sync("updated file memory/auth.md")
	if e.read("memory/auth.md") != want {
		t.Error("memory page not written again")
	}
	e.settled()
}

// TestConcurrentChanges checks that nothing written after reading both sides
// is lost.
func TestConcurrentChanges(t *testing.T) {
	e := newEnv(t)
	e.save("p", "P", "one\n")
	e.sync("created file p.md")
	a, err := newAssets(e.ctx, e.s)
	if err != nil {
		t.Fatal(err)
	}
	f, err := openFolder(e.dir, a)
	if err != nil {
		t.Fatal(err)
	}
	defer f.root.Close()
	if err := f.scan(); err != nil {
		t.Fatal(err)
	}
	y := &syncer{ctx: e.ctx, s: e.s, f: f, r: &Report{}, target: "dir:docs", author: "t"}
	stale, fl := e.page("p"), f.files["p"]
	base, _ := pageDoc(stale).text()

	e.save("p", "P", "newer\n")
	if err := y.sync("p", &base, stale, nil); !errors.Is(err, store.ErrVersionConflict) {
		t.Errorf("delete page: %v", err)
	}
	e.write("p.md", "newer file")
	if err := y.sync("p", &base, e.page("p"), fl); !errors.Is(err, errChanged) {
		t.Errorf("write file: %v", err)
	}
	if err := y.sync("p", &base, nil, fl); !errors.Is(err, errChanged) {
		t.Errorf("delete file: %v", err)
	}
	if e.read("p.md") != "newer file" || e.page("p").Content != "newer\n" {
		t.Error("a concurrent change was lost")
	}
}

func TestDecide(t *testing.T) {
	a, b, c := "a", "b", "c"
	for _, tc := range []struct {
		base, page, file *string
		conflict         bool
		want             action
	}{
		{nil, nil, nil, false, nothing},
		{&a, nil, nil, false, forget},
		{&a, &a, &a, false, nothing},
		{nil, &a, &a, false, record},
		{&a, &b, &b, false, record},
		{&a, &a, &a, true, record},
		{nil, &a, nil, false, toFile},
		{nil, nil, &a, false, toPage},
		{nil, &a, &b, false, merge},
		{&a, &b, &a, false, toFile},
		{&a, &a, &b, false, toPage},
		{&a, nil, &a, false, deleteFile},
		{&a, &a, nil, false, deletePage},
		{&a, &b, nil, false, restoreFile},
		{&a, nil, &b, false, restorePage},
		{&a, &b, &c, false, merge},
		{&a, &b, &a, true, unresolved},
		{&a, &b, nil, true, unresolved},
	} {
		if got := decide(tc.base, tc.page, tc.file, tc.conflict); got != tc.want {
			t.Errorf("%+v: got %d", tc, got)
		}
	}
}

func TestFolderTarget(t *testing.T) {
	root := t.TempDir()
	if got, err := FolderTarget(root, filepath.Join(root, "docs", "wiki")); err != nil || got != "dir:docs/wiki" {
		t.Errorf("got %q, %v", got, err)
	}
}
