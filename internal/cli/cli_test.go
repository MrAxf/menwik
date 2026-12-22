package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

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

// TestMemoryFlow is H2's closing criterion: a note added with "mem add"
// shows up in "search" and in the memory/<goal> page.
func TestMemoryFlow(t *testing.T) {
	dir := t.TempDir()
	if out, err := run(t, "init", "--project", dir); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	t.Setenv("MENWIK_AGENT", "tester")

	steps := []struct {
		args []string
		want []string
	}{
		{[]string{"goal", "create", "auth", "--title", "Authentication"}, []string{"Created goal auth (page memory/auth)"}},
		{[]string{"mem", "add", "--goal", "auth", "--type", "decision", "--tag", "security", "Use", "JWT", "tokens"},
			[]string{"Added decision #1 to memory/auth"}},
		{[]string{"mem", "add", "--agent", "codex", "Loose", "tokens", "fact"}, []string{"Added fact #2 to memory"}},
		{[]string{"search", "jwt"}, []string{"memory  memory/auth  Authentication  #1 decision", "[JWT]"}},
		{[]string{"goal", "show", "auth"}, []string{"# Authentication", "## Decisions", "- Use JWT tokens", "tester", "`security`"}},
		{[]string{"mem", "search", "--goal", "auth"}, []string{"#1  decision  auth  tester", "[security]", "Use JWT tokens"}},
		{[]string{"mem", "search", "tokens"}, []string{"#1", "#2  fact      -  codex"}},
		{[]string{"mem", "add", "--goal", "auth", "--type", "decision", "--supersedes", "1", "Use", "opaque", "tokens"},
			[]string{"Added decision #3"}},
		{[]string{"search", "jwt"}, []string{"no results"}},
		{[]string{"mem", "search", "--all", "jwt"}, []string{"(superseded by #3)"}},
		{[]string{"goal", "list"}, []string{"open       auth  Authentication"}},
		{[]string{"goal", "status", "auth", "done"}, []string{"Goal auth is done"}},
		{[]string{"goal", "list"}, []string{"no goals"}},
		{[]string{"goal", "list", "--status", "all"}, []string{"done       auth"}},
		{[]string{"reindex"}, []string{"Reindexed 0 pages and 3 notes"}},
	}
	for _, st := range steps {
		out, err := run(t, append(st.args, "--project", dir)...)
		if err != nil {
			t.Fatalf("%q: %v\n%s", st.args, err, out)
		}
		for _, w := range st.want {
			if !strings.Contains(out, w) {
				t.Errorf("%q: output lacks %q:\n%s", st.args, w, out)
			}
		}
	}

	for _, args := range [][]string{
		{"mem", "add", "--type", "todo", "x"},
		{"mem", "add", "--goal", "missing", "x"},
		{"goal", "status", "auth", "closed"},
		{"goal", "show", "missing"},
	} {
		if out, err := run(t, append(args, "--project", dir)...); err == nil {
			t.Errorf("%q succeeded:\n%s", args, out)
		}
	}
}

func TestMemAddFromStdin(t *testing.T) {
	t.Setenv("MENWIK_AGENT", "")
	dir := t.TempDir()
	if out, err := run(t, "init", "--project", dir); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	var buf bytes.Buffer
	root := NewRootCmd()
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetIn(strings.NewReader("line one\nline two\n"))
	root.SetArgs([]string{"mem", "add", "--project", dir, "-"})
	if err := root.Execute(); err != nil {
		t.Fatalf("mem add -: %v\n%s", err, buf.String())
	}
	p, _ := project.Find(dir)
	s, err := store.Open(p.DBPath(), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m, err := s.GetMemory(context.Background(), 1)
	if err != nil || m.Content != "line one\nline two" || m.Agent != "cli" {
		t.Errorf("note = %+v, %v", m, err)
	}
}

func TestMCPCommand(t *testing.T) {
	out, err := run(t, "mcp", "--help")
	if err != nil {
		t.Fatalf("mcp --help: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Model Context") || !strings.Contains(out, "MENWIK_AGENT") {
		t.Errorf("help = %q", out)
	}
	// Without a project the server must fail before touching stdio.
	if _, err := run(t, "mcp", "--project", t.TempDir()); err == nil {
		t.Error("mcp without .menwik: want an error")
	}
}

func TestImageProtocolFlag(t *testing.T) {
	if _, err := run(t, "--image-protocol", "bogus", "--project", t.TempDir()); err == nil || !strings.Contains(err.Error(), "unknown image protocol") {
		t.Fatalf("bogus protocol: %v", err)
	}

	t.Setenv("TERM_PROGRAM", "axfterm")
	t.Setenv("TMUX", "")
	t.Setenv("STY", "")
	if got, err := imageProtocol(NewRootCmd()); err != nil || got != tea.ImageProtocolKitty {
		t.Errorf("auto in Axfterm: %v, %v", got, err)
	}

	t.Setenv("MENWIK_IMAGE_PROTOCOL", "sixel")
	root := NewRootCmd()
	if got, err := imageProtocol(root); err != nil || got != tea.ImageProtocolSixel {
		t.Errorf("from env: %v, %v", got, err)
	}
	if err := root.Flags().Set("image-protocol", "halfblocks"); err != nil {
		t.Fatal(err)
	}
	if got, err := imageProtocol(root); err != nil || got != tea.ImageProtocolHalfBlocks {
		t.Errorf("flag over env: %v, %v", got, err)
	}
}
