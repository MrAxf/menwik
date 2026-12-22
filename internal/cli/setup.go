package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/agents"
	"github.com/MrAxf/menwik/internal/project"
)

func newSetupCmd() *cobra.Command {
	var (
		names  []string
		scope  string
		remove bool
		dryRun bool
	)
	cmd := &cobra.Command{
		Use:     "setup",
		GroupID: groupStart,
		Example: "  menwik setup --dry-run\n" +
			"  menwik setup --agents claude,codex\n" +
			"  menwik setup --scope user\n" +
			"  menwik setup --remove",
		Short: "Register the menwik MCP server in your coding agents",
		Long: "Register `menwik mcp` as an MCP server in each coding agent and add a menwik section,\n" +
			"between <!-- menwik:start --> and <!-- menwik:end --> markers, to its instructions file.\n" +
			"Running it again changes nothing; --remove takes everything out again.\n\n" +
			"Without --agents, only the agents found on this machine are configured.\n" +
			"Supported agents: " + strings.Join(agents.Names(), ", ") + ".\n" +
			"menwik must be on the PATH for the agents to start it.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			sc, err := agents.ParseScope(scope)
			if err != nil {
				return err
			}
			// User scope does not need a project: nothing is written to it.
			root, err := filepath.Abs(projectDir(cmd))
			if err != nil {
				return err
			}
			if p, err := project.Find(projectDir(cmd)); err == nil {
				root = p.Root
			} else if sc == agents.ScopeProject {
				return err
			}
			env, err := agents.DefaultEnv(root, sc)
			if err != nil {
				return err
			}
			return runSetup(cmd, env, names, remove, dryRun)
		},
	}
	cmd.Flags().StringSliceVar(&names, "agents", nil, "agents to configure (default: the detected ones)")
	cmd.Flags().StringVar(&scope, "scope", string(agents.ScopeProject), "where to configure them: project or user")
	cmd.Flags().BoolVar(&remove, "remove", false, "remove the menwik configuration instead")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show the changes as a diff without writing them")
	return cmd
}

func runSetup(cmd *cobra.Command, env agents.Env, names []string, remove, dryRun bool) error {
	out := cmd.OutOrStdout()
	list := agents.Detected(env)
	if len(names) > 0 {
		var err error
		if list, err = agents.ByName(names); err != nil {
			return err
		}
	} else if len(list) == 0 {
		return fmt.Errorf("no supported agent found; choose them with --agents (%s)", strings.Join(agents.Names(), ","))
	}
	var picked []string
	for _, a := range list {
		picked = append(picked, a.Name())
	}
	fmt.Fprintf(out, "Agents: %s (scope %s)\n", strings.Join(picked, ", "), env.Scope)

	files, err := agents.Plan(list, env, remove)
	if err != nil {
		return err
	}
	changes := files.Changes()
	if len(changes) == 0 {
		fmt.Fprintln(out, "Nothing to do.")
		return nil
	}
	for _, c := range changes {
		if dryRun {
			fmt.Fprint(out, c.Diff(displayPath(env, c.Path)))
		} else {
			fmt.Fprintf(out, "%-8s %s\n", c.Action, displayPath(env, c.Path))
		}
	}
	if dryRun {
		return nil
	}
	if err := agents.Apply(changes, env.Root, env.Home, env.UserConfigDir); err != nil {
		return err
	}
	if !remove {
		for _, a := range list {
			if n, ok := a.(agents.Noter); ok {
				if note := n.Note(env); note != "" {
					fmt.Fprintln(out, "Note: "+note)
				}
			}
		}
	}
	return nil
}

// displayPath shows path relative to the project root (project scope) or as
// ~/... (user scope), when it can.
func displayPath(env agents.Env, path string) string {
	base, prefix := env.Root, ""
	if env.Scope == agents.ScopeUser {
		base, prefix = env.Home, "~/"
	}
	if rel, err := filepath.Rel(base, path); err == nil && !strings.HasPrefix(rel, "..") {
		return prefix + filepath.ToSlash(rel)
	}
	return path
}
