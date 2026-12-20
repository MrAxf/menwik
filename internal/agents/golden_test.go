package agents

import (
	"bytes"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// A golden case lives in testdata/<name>: in/ is the starting tree and want/
// the tree after setup. Each tree has up to three roots: project/ (the
// project), home/ (the user's home) and config/ (the OS user config dir).
type goldenCase struct {
	name   string
	agents []string
	scope  Scope
	// restores reports whether --remove gives back in/ exactly. It does not
	// when in/ already had a (different) menwik entry.
	restores bool
}

var goldenCases = []goldenCase{
	{"all-project-empty", []string{"claude", "codex", "gemini", "copilot", "vscode"}, ScopeProject, true},
	{"all-user-empty", []string{"claude", "codex", "gemini", "copilot", "vscode"}, ScopeUser, true},
	{"claude-project-existing", []string{"claude"}, ScopeProject, true},
	{"claude-project-update", []string{"claude"}, ScopeProject, false},
	{"claude-user", []string{"claude"}, ScopeUser, true},
	{"codex-project-update", []string{"codex"}, ScopeProject, false},
	{"codex-user", []string{"codex"}, ScopeUser, true},
	{"gemini-project-existing", []string{"gemini"}, ScopeProject, true},
	{"copilot-user", []string{"copilot"}, ScopeUser, true},
	{"vscode-project-existing", []string{"vscode"}, ScopeProject, true},
	{"vscode-user", []string{"vscode"}, ScopeUser, true},
}

func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		tree[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return tree
}

func writeTree(t *testing.T, dir string, tree map[string]string) {
	t.Helper()
	for rel, data := range tree {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func compareTrees(t *testing.T, step string, got, want map[string]string) {
	t.Helper()
	for path, w := range want {
		g, ok := got[path]
		switch {
		case !ok:
			t.Errorf("%s: missing %s", step, path)
		case g != w:
			t.Errorf("%s: %s differs\n--- got\n%s\n--- want\n%s", step, path, g, w)
		}
	}
	for path := range got {
		if _, ok := want[path]; !ok {
			t.Errorf("%s: unexpected file %s", step, path)
		}
	}
}

// emptyDirs lists the directories under dir that have no entries.
func emptyDirs(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || path == dir {
			return nil
		}
		if entries, _ := os.ReadDir(path); len(entries) == 0 {
			out = append(out, path)
		}
		return nil
	})
	return out
}

func testEnv(base string, scope Scope) Env {
	return Env{
		Root:          filepath.Join(base, "project"),
		Home:          filepath.Join(base, "home"),
		UserConfigDir: filepath.Join(base, "config"),
		Scope:         scope,
		Getenv:        func(string) string { return "" },
		LookPath:      func(string) (string, error) { return "", errors.New("not found") },
	}
}

func run(t *testing.T, list []Agent, env Env, remove bool) []Change {
	t.Helper()
	f, err := Plan(list, env, remove)
	if err != nil {
		t.Fatal(err)
	}
	changes := f.Changes()
	if err := Apply(changes, env.Root, env.Home, env.UserConfigDir); err != nil {
		t.Fatal(err)
	}
	return changes
}

func TestGolden(t *testing.T) {
	for _, tc := range goldenCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join("testdata", tc.name)
			in := readTree(t, filepath.Join(dir, "in"))
			base := t.TempDir()
			for _, root := range []string{"project", "home", "config"} {
				if err := os.MkdirAll(filepath.Join(base, root), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			writeTree(t, base, in)
			env := testEnv(base, tc.scope)
			list, err := ByName(tc.agents)
			if err != nil {
				t.Fatal(err)
			}

			run(t, list, env, false)
			got := readTree(t, base)
			wantDir := filepath.Join(dir, "want")
			if *update {
				if err := os.RemoveAll(wantDir); err != nil {
					t.Fatal(err)
				}
				writeTree(t, wantDir, got)
			}
			compareTrees(t, "setup", got, readTree(t, wantDir))

			if changes := run(t, list, env, false); len(changes) != 0 {
				t.Errorf("second setup changed %d files, first %s", len(changes), changes[0].Path)
			}

			run(t, list, env, true)
			if tc.restores {
				compareTrees(t, "remove", readTree(t, base), in)
				for _, d := range emptyDirs(t, base) {
					if !strings.HasSuffix(d, "project") && !strings.HasSuffix(d, "home") && !strings.HasSuffix(d, "config") {
						t.Errorf("remove left the empty directory %s", d)
					}
				}
			}
			if changes := run(t, list, env, true); len(changes) != 0 {
				t.Errorf("second remove changed %d files", len(changes))
			}
		})
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	base := t.TempDir()
	env := testEnv(base, ScopeProject)
	f, err := Plan(All(), env, false)
	if err != nil {
		t.Fatal(err)
	}
	changes := f.Changes()
	if len(changes) == 0 {
		t.Fatal("no changes planned")
	}
	for _, c := range changes {
		if c.Action != Created {
			t.Errorf("%s: action %s, want created", c.Path, c.Action)
		}
		if d := c.Diff("x"); !strings.HasPrefix(d, "--- /dev/null\n+++ b/x\n@@ -0,0 +1,") {
			t.Errorf("diff of a new file:\n%s", d)
		}
	}
	if tree := readTree(t, base); len(tree) != 0 {
		t.Errorf("planning wrote files: %v", tree)
	}
}

func TestSharedInstructionsFile(t *testing.T) {
	base := t.TempDir()
	env := testEnv(base, ScopeProject)
	run(t, All(), env, false)
	data, err := os.ReadFile(filepath.Join(env.Root, ".github", "copilot-instructions.md"))
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(data, []byte(markerStart)); n != 1 {
		t.Errorf("copilot-instructions.md has %d menwik blocks, want 1", n)
	}
}

func TestBrokenJSONIsLeftAlone(t *testing.T) {
	base := t.TempDir()
	env := testEnv(base, ScopeProject)
	writeTree(t, base, map[string]string{"project/.vscode/mcp.json": "{\n  // a comment\n  \"servers\": {}\n}\n"})
	_, err := Plan([]Agent{vscode{}}, env, false)
	if err == nil || !strings.Contains(err.Error(), "mcp.json") {
		t.Fatalf("err = %v, want an error naming mcp.json", err)
	}
}

func TestByName(t *testing.T) {
	list, err := ByName([]string{"vscode", " Claude "})
	if err != nil || len(list) != 2 || list[0].Name() != "claude" || list[1].Name() != "vscode" {
		t.Errorf("ByName = %v, %v", list, err)
	}
	if _, err := ByName([]string{"cursor"}); err == nil {
		t.Error("ByName accepted an unknown agent")
	}
}
