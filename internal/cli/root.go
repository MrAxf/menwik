// Package cli wires the menwik command line.
package cli

import (
	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/buildinfo"
)

// NewRootCmd builds the menwik root command with all its subcommands.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:          "menwik",
		Short:        "Project wiki and shared memory for coding agents",
		Long:         "menwik keeps a project's wiki and the shared memory of its coding agents in .menwik/,\nreachable from a TUI and from an MCP server.",
		Version:      buildinfo.Get().Version,
		SilenceUsage: true,
		// Without arguments menwik will open the TUI (H5); for now, show help.
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.SetVersionTemplate(buildinfo.Get().String() + "\n")
	root.PersistentFlags().String("project", "", "project directory (default: search for .menwik from the working directory up)")
	root.AddCommand(newVersionCmd(), newInitCmd(), newSearchCmd(), newReindexCmd(), newGoalCmd(), newMemCmd(), newMCPCmd(), newSetupCmd())
	return root
}
