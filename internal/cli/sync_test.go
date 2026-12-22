package cli

import (
	"os"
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
	if _, err := run(t, "sync", "github", "--project", a); err == nil {
		t.Error("sync github: want an error")
	}
}
