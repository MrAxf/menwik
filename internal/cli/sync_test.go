package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportImportSync(t *testing.T) {
	a, b, docs := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "docs")
	do := func(want string, args ...string) {
		t.Helper()
		out, err := run(t, args...)
		if err != nil {
			t.Fatalf("%q: %v\n%s", args, err, out)
		}
		if !strings.Contains(out, want) {
			t.Errorf("%q: output lacks %q:\n%s", args, want, out)
		}
	}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(docs, "p.md"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	write("# Page\n\none\n")
	do("", "init", "--project", a)
	do("", "init", "--project", b)
	do("created     page  p", "import", docs, "--project", a)
	do("updated     file  p.md", "export", docs, "--project", a)
	do("1 unchanged", "sync", docs, "--project", a)
	do("created     page  p", "sync", docs, "--project", b)

	write("# Page\n\ntwo\n")
	out, err := run(t, "import", docs, "--project", a)
	if err == nil || !strings.Contains(err.Error(), "--overwrite") {
		t.Errorf("import over a different page: %v\n%s", err, out)
	}
	do("skipped     page  p", "import", docs, "--skip", "--project", a)
	do("updated     page  p", "import", docs, "--overwrite", "--project", a)
	if _, err := run(t, "import", docs, "--skip", "--overwrite", "--project", a); err == nil {
		t.Error("--skip and --overwrite together: want an error")
	}
	if _, err := run(t, "import", filepath.Join(docs, "missing"), "--project", a); err == nil {
		t.Error("missing folder: want an error")
	}
}

func TestSyncGitHub(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	if out, err := run(t, "init", "--project", dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := run(t, "sync", "github", "--project", dir); err == nil || !strings.Contains(err.Error(), "wiki_url") {
		t.Errorf("without a URL: %v", err)
	}

	// The wiki is a local repository with a page.
	remote, web := filepath.Join(t.TempDir(), "wiki.git"), t.TempDir()
	git("init", "-q", "--bare", "--initial-branch=master", remote)
	git("clone", "-q", remote, web)
	if err := os.WriteFile(filepath.Join(web, "Home.md"), []byte("Welcome\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("-C", web, "add", ".")
	git("-C", web, "-c", "user.name=w", "-c", "user.email=w@x.org", "commit", "-q", "-m", "first")
	git("-C", web, "push", "-q", "origin", "HEAD:master")
	git("init", "-q", dir)
	git("-C", dir, "config", "user.name", "Project Author")
	git("-C", dir, "config", "user.email", "p@x.org")
	cfg := "[github]\nwiki_url = '" + remote + "'\n"
	if err := os.WriteFile(filepath.Join(dir, ".menwik", "config.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "sync", "github", "--project", dir)
	if err != nil || !strings.Contains(out, "created     page  home") || !strings.Contains(out, "published to GitHub as commit") {
		t.Fatalf("%v\n%s", err, out)
	}
	author, err := exec.Command("git", "--git-dir="+remote, "log", "-1", "--format=%an").Output()
	if err != nil || strings.TrimSpace(string(author)) != "Project Author" {
		t.Errorf("author = %q, %v", author, err)
	}
	if out, err = run(t, "sync", "github", "--project", dir); err != nil || strings.Contains(out, "published") {
		t.Errorf("second sync: %v\n%s", err, out)
	}
}
