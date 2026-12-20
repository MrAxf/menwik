package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetup(t *testing.T) {
	dir := t.TempDir()
	if out, err := run(t, "init", "--project", dir); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	claudeMD := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(claudeMD, []byte("# Notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"setup", "--project", dir, "--agents", "claude,gemini"}

	out, err := run(t, append(args, "--dry-run")...)
	if err != nil {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	for _, want := range []string{"--- /dev/null", "+++ b/.mcp.json", "--- a/CLAUDE.md", "+<!-- menwik:start -->"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run output lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".mcp.json")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote .mcp.json")
	}

	out, err = run(t, args...)
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	for _, want := range []string{"created  .mcp.json", "updated  CLAUDE.md", "created  .gemini/settings.json", "created  GEMINI.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("setup output lacks %q:\n%s", want, out)
		}
	}
	if out, err = run(t, args...); err != nil || !strings.Contains(out, "Nothing to do") {
		t.Errorf("second setup: %v\n%s", err, out)
	}

	if out, err = run(t, append(args, "--remove")...); err != nil {
		t.Fatalf("remove: %v\n%s", err, out)
	}
	if data, _ := os.ReadFile(claudeMD); string(data) != "# Notes\n" {
		t.Errorf("CLAUDE.md after remove = %q", data)
	}
	for _, gone := range []string{".mcp.json", ".gemini", "GEMINI.md"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Errorf("%s still exists after remove", gone)
		}
	}

	if _, err := run(t, "setup", "--project", dir, "--agents", "cursor"); err == nil {
		t.Error("setup accepted an unknown agent")
	}
	if _, err := run(t, "setup", "--project", dir, "--scope", "global"); err == nil {
		t.Error("setup accepted an unknown scope")
	}
}
