package sync

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MrAxf/menwik/internal/store"
)

// TestMain isolates git from the configuration of the user.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "menwik-git")
	if err != nil {
		panic(err)
	}
	cfg := filepath.Join(dir, "config")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = Tester\n\temail = t@example.org\n[core]\n\tautocrlf = true\n"), 0o644); err != nil {
		panic(err)
	}
	_ = os.Setenv("GIT_CONFIG_GLOBAL", cfg)
	_ = os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// wikiEnv is a project and a GitHub wiki. The embedded env's dir is a second
// clone, where the wiki is edited as if it were the web.
type wikiEnv struct {
	*env
	project, remote string
	opts            GitHubOptions
}

func newWikiEnv(t *testing.T) *wikiEnv {
	t.Helper()
	t.Parallel()
	e := &wikiEnv{env: newEnv(t), project: t.TempDir(), remote: filepath.Join(t.TempDir(), "wiki.git")}
	e.git(e.project, "init", "-q")
	e.git(e.project, "init", "-q", "--bare", "--initial-branch=master", e.remote)
	e.git(e.project, "clone", "-q", "-c", "core.autocrlf=false", e.remote, e.dir)
	e.opts = GitHubOptions{URL: e.remote, Dir: filepath.Join(e.project, ".menwik", "cache", "github-wiki"), Root: e.project, Author: "tester"}
	return e
}

func (e *wikiEnv) git(dir string, args ...string) string {
	e.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// publish pushes what was edited on the web.
func (e *wikiEnv) publish() {
	e.Helper()
	e.git(e.dir, "add", "-A")
	e.git(e.dir, "commit", "-q", "-m", "web edit")
	e.git(e.dir, "push", "-q", "origin", "HEAD:master")
}

// hub syncs, checks the changes without the sidebar and the memory index,
// and updates the web clone.
func (e *wikiEnv) hub(want ...string) *Report {
	e.Helper()
	r, err := GitHub(e.ctx, e.s, e.opts)
	if err != nil {
		e.Fatal(err)
	}
	var got []string
	for _, c := range r.Changes {
		if c.Name != sidebarFile && c.Name != "Memory.md" {
			got = append(got, c.Action+" "+c.Kind+" "+c.Name)
		}
	}
	if !slices.Equal(got, want) {
		e.Fatalf("changes = %q, want %q (warnings %q)", got, want, r.Warnings)
	}
	e.git(e.dir, "pull", "-q", "origin", "master")
	return r
}

func (e *wikiEnv) idle() {
	e.Helper()
	if r := e.hub(); len(r.Changes) != 0 || r.Pushed != "" {
		e.Fatalf("second sync: %+v", r)
	}
}

// start gives the wiki its first page, as GitHub requires.
func (e *wikiEnv) start() {
	e.Helper()
	e.write("Home.md", "Welcome\n")
	e.publish()
}

// TestGitHubBothSides is H8's closing criterion.
func TestGitHubBothSides(t *testing.T) {
	e := newWikiEnv(t)
	e.start()
	e.asset("logo.png", "logo")
	e.save("arch/storage", "Storage", "one\ntwo\nthree\n![l](assets/logo.png) [[home]] [[missing/page|later]]\n", "db")
	r := e.hub("created file arch-storage.md", "created page home")
	if r.Pushed == "" || e.read("assets/logo.png") != "logo" || e.page("home").Content != "Welcome\n" {
		t.Errorf("report = %+v", r)
	}
	want := `<!-- menwik {"slug":"arch/storage","title":"Storage","tags":["db"],"links":{"home":"home","missing-page":"missing/page"}} -->` +
		"\none\ntwo\nthree\n![l](assets/logo.png) [home](Home) [later](missing-page)\n"
	if got := e.read("arch-storage.md"); got != want {
		t.Errorf("file = %s", got)
	}
	e.idle()

	e.replace("arch-storage.md", "three", "THREE")
	e.write("New-Page.md", "from the web, see [[arch-storage]] and [it](arch-storage#Top)\r\n")
	e.publish()
	p := e.page("arch/storage")
	e.save("arch/storage", "Storage", strings.Replace(p.Content, "one", "ONE", 1), "db")
	e.save("home", "Home", "Hello\n")
	e.hub("updated page arch/storage", "updated file arch-storage.md", "updated file Home.md", "created page new-page")
	if got := e.page("arch/storage").Content; !strings.HasPrefix(got, "ONE\ntwo\nTHREE\n") || !strings.Contains(got, "[[home]] [[missing/page|later]]") {
		t.Errorf("page = %q", got)
	}
	if got := e.read("arch-storage.md"); !strings.Contains(got, "\nONE\ntwo\nTHREE\n") {
		t.Errorf("file = %q", got)
	}
	if p := e.page("new-page"); p.Title != "New Page" || p.Content != "from the web, see [[arch/storage|arch-storage]] and [[arch/storage#Top|it]]\n" {
		t.Errorf("page = %+v", p)
	}
	e.idle()

	// The web's line breaks are kept.
	e.save("new-page", "New Page", "edited\n")
	e.hub("updated file New-Page.md")
	if got := e.read("New-Page.md"); !strings.HasSuffix(got, "-->\r\nedited\r\n") {
		t.Errorf("file = %q", got)
	}
	e.idle()

	if got := e.git(e.project, "status", "--porcelain"); got != "?? .menwik/" {
		t.Errorf("the project was touched: %q", got)
	}
	// The clone is only a cache, even if it breaks.
	if err := os.WriteFile(filepath.Join(e.opts.Dir, ".git", "index"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.idle()
	if err := os.RemoveAll(e.opts.Dir); err != nil {
		t.Fatal(err)
	}
	e.idle()
}

func TestGitHubNames(t *testing.T) {
	e := newWikiEnv(t)
	e.start()
	if _, err := e.s.CreateGoal(e.ctx, store.GoalInput{Slug: "auth", Title: "Auth"}); err != nil {
		t.Fatal(err)
	}
	e.save("a/b", "Slash", "[[a-b]] [[a/b]]\n")
	e.save("a-b", "Dash", "[[a/b|x]] [[memory/auth]]\n")
	e.save("memory-auth", "Not the memory", "x\n")
	e.hub("created file a-b.md", "created file a-b-2.md", "created page home", "created file memory-auth-2.md", "created file Memory-auth.md")
	if got := e.read("a-b-2.md"); !strings.Contains(got, `"slug":"a/b"`) || !strings.Contains(got, "[a-b](a-b) [a/b](a-b-2)") {
		t.Errorf("a/b = %q", got)
	}
	e.idle()

	// Without its comment a page is still the same one.
	e.save("x/y", "XY", "text\n")
	e.hub("created file x-y.md")
	e.write("x-y.md", "text\nmore\n")
	// Editing the memory on GitHub does nothing.
	memory := e.read("Memory-auth.md")
	e.write("Memory-auth.md", "edited\n")
	e.write("_Footer.md", "footer\n")
	e.git(e.dir, "mv", "a-b-2.md", "Renamed.md")
	e.publish()
	e.hub("updated page x/y", "updated file Memory-auth.md")
	if e.read("Memory-auth.md") != memory || e.page("x/y").Content != "text\nmore\n" {
		t.Error("memory or x/y are wrong")
	}
	e.save("a/b", "Slash", "new\n")
	e.hub("updated file Renamed.md")
	e.idle()
}

func TestGitHubDeletions(t *testing.T) {
	e := newWikiEnv(t)
	e.start()
	for _, s := range []string{"d/local", "d/web", "stays"} {
		e.save(s, s, "[[d/web]]\n")
	}
	e.hub("created file d-local.md", "created file d-web.md", "created page home", "created file stays.md")
	if err := e.s.DeletePage(e.ctx, "d/local"); err != nil {
		t.Fatal(err)
	}
	e.remove("d-web.md")
	e.publish()
	e.hub("deleted file d-local.md", "deleted page d/web")
	if e.page("stays").Content != "[[d/web]]\n" || e.exists("d-local.md") {
		t.Error("wrong result")
	}
	e.idle()

	// All the pages at once is more likely a mistake.
	for _, p := range []string{"Home.md", "stays.md", "Memory.md"} {
		e.remove(p)
	}
	e.publish()
	if _, err := GitHub(e.ctx, e.s, e.opts); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Errorf("err = %v", err)
	}
	e.page("stays")
}

func TestGitHubConflict(t *testing.T) {
	e := newWikiEnv(t)
	e.start()
	e.save("p", "P", "one\ntwo\n")
	e.hub("created page home", "created file p.md")
	e.save("p", "P", "one\nLOCAL\n")
	e.save("other", "Other", "x\n")
	e.replace("p.md", "two", "WEB")
	e.publish()
	before := e.read("p.md")
	e.hub("created file other.md", "conflict page p") // the rest is published
	if p := e.page("p"); !p.Conflict || p.Content != "one\n<<<<<<< menwik\nLOCAL\n=======\nWEB\n>>>>>>> github\n" {
		t.Errorf("page = %+v", p)
	}
	if e.read("p.md") != before {
		t.Error("the conflict was published")
	}
	e.hub("unresolved page p")
	e.save("p", "P", "one\nBOTH\n")
	e.hub("updated file p.md")
	if !strings.HasSuffix(e.read("p.md"), "\none\nBOTH\n") {
		t.Errorf("file = %q", e.read("p.md"))
	}
	e.idle()
}

func TestGitHubPushRace(t *testing.T) {
	e := newWikiEnv(t)
	e.start()
	e.save("p", "P", "one\ntwo\nthree\n")
	e.hub("created page home", "created file p.md")
	e.save("p", "P", "ONE\ntwo\nthree\n")
	times := 0
	e.opts.beforePush = func() {
		if times++; times == 1 {
			e.replace("p.md", "three", "THREE")
			e.publish()
		}
	}
	e.hub("updated page p", "updated file p.md")
	if times != 2 || e.page("p").Content != "ONE\ntwo\nTHREE\n" || !strings.HasSuffix(e.read("p.md"), "\nONE\ntwo\nTHREE\n") {
		t.Errorf("times = %d, page = %q, file = %q", times, e.page("p").Content, e.read("p.md"))
	}
	e.idle()
}

// TestGitHubPushFails checks that what could not be published is not taken
// for published, or the next sync would undo it.
func TestGitHubPushFails(t *testing.T) {
	e := newWikiEnv(t)
	e.start()
	for _, s := range []string{"edited", "merged", "removed"} {
		e.save(s, s, "one\ntwo\nthree\n")
	}
	e.hub("created file edited.md", "created page home", "created file merged.md", "created file removed.md")
	e.save("edited", "edited", "new\n")
	e.save("merged", "merged", "ONE\ntwo\nthree\n")
	e.save("added", "added", "added\n")
	if err := e.s.DeletePage(e.ctx, "removed"); err != nil {
		t.Fatal(err)
	}
	e.replace("merged.md", "three", "THREE")
	e.publish()
	hook := filepath.Join(e.remote, "hooks", "pre-receive")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := GitHub(e.ctx, e.s, e.opts)
	if err == nil || len(r.Changes) != 1 || r.Changes[0].Name != "merged" || r.Pushed != "" {
		t.Fatalf("report = %+v, err = %v", r, err)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	e.hub("created file added.md", "updated file edited.md", "updated file merged.md", "deleted file removed.md")
	if e.page("edited").Content != "new\n" || e.page("merged").Content != "ONE\ntwo\nTHREE\n" {
		t.Error("a change was lost")
	}
	e.idle()
}

func TestGitHubRewrittenHistory(t *testing.T) {
	e := newWikiEnv(t)
	e.start()
	e.save("p", "P", "text\n")
	e.hub("created page home", "created file p.md")
	e.git(e.dir, "checkout", "-q", "--orphan", "again")
	e.remove("p.md")
	e.git(e.dir, "add", "-A")
	e.git(e.dir, "commit", "-q", "-m", "again")
	e.git(e.dir, "push", "-q", "--force", "origin", "HEAD:master")
	r := e.hub("created file p.md")
	e.warned(r, "rewritten")
	e.page("p")
	e.idle()
}

func TestGitHubSidebar(t *testing.T) {
	e := newWikiEnv(t)
	e.start()
	for _, s := range []string{"a", "a-b", "a/c", "x/y/z"} {
		e.save(s, "T "+s, "")
	}
	e.hub("created file a.md", "created file a-b.md", "created file a-c.md", "created page home", "created file x-y-z.md")
	want := sidebarMark + `
- [Home](Home)
- [T a](a)
  - [T a/c](a-c)
- [T a-b](a-b)
- x
  - y
    - [T x/y/z](x-y-z)
- [Memory](Memory)
`
	if got := e.read(sidebarFile); got != want {
		t.Errorf("sidebar:\n%s", got)
	}
	e.write(sidebarFile, "mine\n")
	e.publish()
	r := e.hub()
	e.warned(r, "left as it is")
	if e.read(sidebarFile) != "mine\n" {
		t.Error("the user's sidebar was replaced")
	}
}

func TestGitHubErrors(t *testing.T) {
	e := newWikiEnv(t)
	fails := func(want string) {
		t.Helper()
		if _, err := GitHub(e.ctx, e.s, e.opts); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	fails("create its first page")
	e.opts.URL = filepath.Join(e.project, "missing.git")
	fails("was not found")
	lockFile := e.opts.Dir + ".lock"
	if err := os.WriteFile(lockFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	fails("another sync")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lockFile, old, old); err != nil {
		t.Fatal(err)
	}
	fails("was not found")

	const url = "https://github.com/o/r.wiki.git"
	for out, want := range map[string]string{
		"remote: Repository not found.\nfatal: repository 'x' not found":                                "create its first page at https://github.com/o/r/wiki",
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled":            "sign in",
		"remote: Permission to o/r.wiki.git denied to x.\nfatal: The requested URL returned error: 403": "sign in",
	} {
		if err := explain(&gitError{"push", out}, url); !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", out, err)
		}
	}
}

func TestWikiURLs(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/r.wiki.git":          "https://github.com/o/r/wiki",
		"https://u:secret@github.com/o/r.wiki.git": "https://github.com/o/r/wiki",
		"git@github.com:o/r.wiki.git":              "https://github.com/o/r/wiki",
		"ssh://git@github.com/o/r.wiki.git":        "https://github.com/o/r/wiki",
		"/tmp/wiki.git":                            "",
		`C:\tmp\wiki.git`:                          "",
	} {
		if got := wikiWebURL(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
	if got := publicURL("https://u:secret@github.com/o/r.wiki.git"); got != "https://github.com/o/r.wiki.git" {
		t.Errorf("publicURL = %q", got)
	}
}

func TestWikiLinks(t *testing.T) {
	const web = "https://github.com/o/r/wiki"
	l := &wikiLayout{web: web,
		names:  map[string]string{"home": "Home.md", "a/b": "a-b.md", "a-b": "a-b-2.md", "guia": "Guía (1).md"},
		bySlug: map[string]string{"home": "home", "a-b": "a/b", "a-b-2": "a-b", "guía-(1)": "guia"}}
	for in, want := range map[string]string{
		"[[home]]":             "[home](" + web + "/Home)",
		"[[a/b#My (x)|T]]":     "[T](" + web + "/a-b#My%20%28x%29)",
		"[[none/such|T]]":      "[T](" + web + "/none-such)",
		"`[[home]]` [[#here]]": "`[[home]]` [[#here]]",
		"[[guia]]":             "[guia](" + web + "/Gu%C3%ADa%20%281%29)",
	} {
		if got, _ := l.encodeLinks(in); got != want {
			t.Errorf("encode %q = %q", in, got)
		}
	}
	for in, want := range map[string]string{
		"[[Home]] [[New Page]]":                                  "[[home]] [[new-page|New Page]]",
		"[[Text|Home]] [[Home|Text]]":                            "[[home|Text]] [[home|Text]]",
		"[[What|Ever]]":                                          "[[What|Ever]]",
		"[[Docs|https://x.org/a]]":                               "[Docs](https://x.org/a)",
		"[T](Home) [T](other) [T](docs/Home)":                    "[[home|T]] [T](other) [T](docs/Home)",
		"[T](" + web + "/Other-One) [w](" + web + ") ![i](Home)": "[[other-one|T]] [w](" + web + ") ![i](Home)",
		"[T](https://x.org/Home) [T](#here)":                     "[T](https://x.org/Home) [T](#here)",
	} {
		if got := l.decodeLinks(in, nil); got != want {
			t.Errorf("decode %q = %q", in, got)
		}
	}
	// The form pages are compared in is stable, and canonical links survive.
	for _, in := range []string{
		"[[home]]", "[[a/b]] [[a-b]]", "[[a/b#x|T]]", "[[none/such]] [[none/such|T]]", "[[a|b|c]]", "[[guia#ñ y|T #1]]",
		"[[ Home | home ]]", "[[My Page]]", "[[¿qué?|home]]", "[[home#]]", "[[Docs|https://x.org]]", "[x](Home#a%20b)", "[[home|a\\]]",
	} {
		once := l.canon(in)
		if twice := l.canon(once); twice != once {
			t.Errorf("%q → %q → %q", in, once, twice)
		}
		if strings.HasPrefix(in, "[[a") || strings.HasPrefix(in, "[[g") || strings.HasPrefix(in, "[[n") {
			if once != in {
				t.Errorf("%q became %q", in, once)
			}
		}
		// Through a file, as sync does it.
		for _, layout := range []*wikiLayout{l, {names: l.names, bySlug: l.bySlug}} {
			d, _ := parseText("---\ntitle: '--> x'\n---\n\n" + layout.canon(in))
			out, links := layout.encodeLinks(d.content)
			if got := layout.decodeLinks(out, links); got != d.content {
				t.Errorf("round trip of %q (web %q) = %q", d.content, layout.web, got)
			}
		}
	}
}
