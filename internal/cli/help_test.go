package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// walk calls f on cmd and on every command below it.
func walk(cmd *cobra.Command, f func(*cobra.Command)) {
	f(cmd)
	for _, c := range cmd.Commands() {
		walk(c, f)
	}
}

func TestHelpIsComplete(t *testing.T) {
	root := NewRootCmd()
	walk(root, func(c *cobra.Command) {
		t.Run(c.CommandPath(), func(t *testing.T) {
			if c.Short == "" {
				t.Error("no Short")
			}
			if c.Parent() == root && c.GroupID == "" {
				t.Error("no GroupID")
			}
			hasFlags := false
			c.LocalNonPersistentFlags().VisitAll(func(*pflag.Flag) { hasFlags = true })
			takesArgs := strings.Contains(c.Use, " ")
			if (hasFlags || takesArgs) && c.Example == "" {
				t.Error("takes arguments or flags but has no Example")
			}
		})
	})
}

// TestHelpExamples checks that the examples use commands, flags and
// arguments that exist, without running them.
func TestHelpExamples(t *testing.T) {
	walk(NewRootCmd(), func(c *cobra.Command) {
		if c.Example == "" {
			return
		}
		for _, line := range strings.Split(c.Example, "\n") {
			t.Run(strings.TrimSpace(line), func(t *testing.T) {
				if i := strings.LastIndex(line, "| "); i >= 0 {
					line = line[i+2:]
				}
				args := splitArgs(line)
				if len(args) == 0 || args[0] != "menwik" {
					t.Fatalf("does not run menwik: %q", line)
				}
				// A fresh tree, because parsing leaves the flags set.
				cmd, rest, err := NewRootCmd().Find(args[1:])
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(cmd.CommandPath(), c.CommandPath()) {
					t.Errorf("runs %q in the help of %q", cmd.CommandPath(), c.CommandPath())
				}
				if !cmd.Runnable() {
					t.Fatalf("%q does nothing by itself", cmd.CommandPath())
				}
				if err := cmd.ParseFlags(rest); err != nil {
					t.Fatal(err)
				}
				if err := cmd.ValidateArgs(cmd.Flags().Args()); err != nil {
					t.Error(err)
				}
			})
		}
	})
}

// splitArgs splits a command line on spaces, keeping "quoted text" together.
func splitArgs(line string) []string {
	var args []string
	for i, part := range strings.Split(line, `"`) {
		if i%2 == 1 {
			args = append(args, part)
		} else {
			args = append(args, strings.Fields(part)...)
		}
	}
	return args
}
