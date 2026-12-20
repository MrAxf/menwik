package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MrAxf/menwik/internal/project"
	"github.com/MrAxf/menwik/internal/store"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	root := NewRootCmd()
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs(args)
	err := root.Execute()
	return buf.String(), err
}

func TestInitSearchReindex(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitCfg := "[remote \"origin\"]\n\turl = https://github.com/o/r.git\n"
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte(gitCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "init", "--project", dir)
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Initialized menwik") || !strings.Contains(out, "https://github.com/o/r.wiki.git") {
		t.Errorf("init output: %s", out)
	}
	for _, name := range []string{"menwik.db", "config.toml", ".gitignore", "cache"} {
		if _, err := os.Stat(filepath.Join(dir, ".menwik", name)); err != nil {
			t.Errorf("missing .menwik/%s", name)
		}
	}
	out, err = run(t, "init", "--project", dir)
	if err != nil || !strings.Contains(out, "already initialized") {
		t.Errorf("second init: %v\n%s", err, out)
	}

	// Seed pages through the store, then find them from the CLI.
	p, err := project.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(p.DBPath(), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, in := range []store.PageInput{
		{Slug: "arch/storage", Title: "Storage", Content: "SQLite with WAL and FTS5."},
		{Slug: "home", Title: "Home", Content: "Start at [[arch/storage]]."},
	} {
		if _, err := s.CreatePage(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// --project may point to any directory inside the project.
	sub := filepath.Join(dir, "src", "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "search", "--project", sub, "fts5")
	if err != nil {
		t.Fatalf("search: %v\n%s", err, out)
	}
	if !strings.Contains(out, "arch/storage  Storage") || !strings.Contains(out, "[FTS5]") {
		t.Errorf("search output: %s", out)
	}
	out, err = run(t, "search", "--project", dir, "nothing", "here")
	if err != nil || !strings.Contains(out, "no results") {
		t.Errorf("empty search: %v\n%s", err, out)
	}

	out, err = run(t, "reindex", "--project", dir)
	if err != nil || !strings.Contains(out, "Reindexed 2 pages") {
		t.Errorf("reindex: %v\n%s", err, out)
	}
}

func TestSearchWithoutProject(t *testing.T) {
	_, err := run(t, "search", "--project", t.TempDir(), "x")
	if err == nil || !strings.Contains(err.Error(), "menwik init") {
		t.Errorf("err = %v", err)
	}
}
