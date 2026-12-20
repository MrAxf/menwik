package project

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInitAndFind(t *testing.T) {
	root := t.TempDir()

	p, created, err := Init(root)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if !created {
		t.Error("first init: created = false")
	}
	for _, name := range []string{"config.toml", ".gitignore", "cache"} {
		if _, err := os.Stat(filepath.Join(p.Dir, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	if p.Config.Wiki.MaxRevisions != DefaultMaxRevisions {
		t.Errorf("max_revisions = %d", p.Config.Wiki.MaxRevisions)
	}

	// A second init keeps the existing config.
	p.Config.GitHub.WikiURL = "https://github.com/o/r.wiki.git"
	if err := p.SaveConfig(); err != nil {
		t.Fatal(err)
	}
	p2, created, err := Init(root)
	if err != nil {
		t.Fatalf("second init: %v", err)
	}
	if created {
		t.Error("second init: created = true")
	}
	if p2.Config.GitHub.WikiURL != p.Config.GitHub.WikiURL {
		t.Errorf("config overwritten: %+v", p2.Config)
	}

	deep := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := Find(deep)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if found.Root != p.Root {
		t.Errorf("find root = %s, want %s", found.Root, p.Root)
	}
	if found.Config.GitHub.WikiURL != p.Config.GitHub.WikiURL {
		t.Errorf("find config = %+v", found.Config)
	}
}

func TestFindNotFound(t *testing.T) {
	if _, err := Find(t.TempDir()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[github]\nwiki_url = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Wiki.MaxRevisions != DefaultMaxRevisions || cfg.GitHub.WikiURL != "x" {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestGitHubWikiURL(t *testing.T) {
	const want = "https://github.com/MrAxf/menwik.wiki.git"
	tests := []struct {
		remote string
		want   string
		ok     bool
	}{
		{"git@github.com:MrAxf/menwik.git", want, true},
		{"git@github.com:MrAxf/menwik", want, true},
		{"https://github.com/MrAxf/menwik.git", want, true},
		{"https://github.com/MrAxf/menwik", want, true},
		{"https://github.com/MrAxf/menwik/", want, true},
		{"https://token@github.com/MrAxf/menwik.git", want, true},
		{"ssh://git@github.com/MrAxf/menwik.git", want, true},
		{"https://gitlab.com/MrAxf/menwik.git", "", false},
		{"https://github.com/MrAxf", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.remote, func(t *testing.T) {
			got, ok := githubWikiURL(tt.remote)
			if got != tt.want || ok != tt.ok {
				t.Errorf("got (%q, %v), want (%q, %v)", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestDetectGitHubWiki(t *testing.T) {
	root := t.TempDir()
	if _, ok := DetectGitHubWiki(root); ok {
		t.Error("detected a wiki without .git")
	}
	gitDir := filepath.Join(root, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "[core]\n\tbare = false\n[remote \"upstream\"]\n\turl = git@github.com:other/repo.git\n" +
		"[remote \"origin\"]\n\turl = git@github.com:o/r.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n"
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := DetectGitHubWiki(root)
	if !ok || got != "https://github.com/o/r.wiki.git" {
		t.Errorf("got (%q, %v)", got, ok)
	}

	// A worktree: .git is a file that points to the gitdir.
	wt := t.TempDir()
	wtGit := filepath.Join(gitDir, "worktrees", "wt")
	if err := os.MkdirAll(wtGit, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtGit, "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+wtGit+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok = DetectGitHubWiki(wt)
	if !ok || got != "https://github.com/o/r.wiki.git" {
		t.Errorf("worktree: got (%q, %v)", got, ok)
	}
}
