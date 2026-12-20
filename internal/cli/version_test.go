package cli

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var buf bytes.Buffer
			root := NewRootCmd()
			root.SetOut(&buf)
			root.SetErr(&buf)
			root.SetArgs(args)
			if err := root.Execute(); err != nil {
				t.Fatalf("execute: %v", err)
			}
			out := buf.String()
			if !strings.HasPrefix(out, "menwik ") {
				t.Errorf("output %q does not start with %q", out, "menwik ")
			}
			if want := runtime.GOOS + "/" + runtime.GOARCH; !strings.Contains(out, want) {
				t.Errorf("output %q does not contain %q", out, want)
			}
		})
	}
}
