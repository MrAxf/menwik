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
		// Without a subcommand menwik opens the TUI.
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runTUI(cmd)
		},
	}
	root.SetVersionTemplate(buildinfo.Get().String() + "\n")
	root.PersistentFlags().String("project", "", "project directory (default: search for .menwik from the working directory up)")
	root.Flags().String("image-protocol", "", "how the TUI draws images: auto, kitty, iterm2, sixel or halfblocks (default: $MENWIK_IMAGE_PROTOCOL, or auto)")
	root.AddCommand(newVersionCmd(), newInitCmd(), newSearchCmd(), newReindexCmd(), newGoalCmd(), newMemCmd(), newMCPCmd(), newSetupCmd(),
		newExportCmd(), newImportCmd(), newSyncCmd())
	return root
}
