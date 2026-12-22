// Package cli wires the menwik command line.
package cli

import (
	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/buildinfo"
)

// Groups of the commands in the help of the root command.
const (
	groupStart   = "start"
	groupContent = "content"
	groupSync    = "sync"
	groupTools   = "tools"
)

const rootLong = `menwik keeps a project's wiki and the shared memory of its coding agents in .menwik/,
reachable from a TUI and from an MCP server.

Run it without a command to open the TUI. To start using it in a project, create
.menwik/ with "menwik init" and connect your coding agents with "menwik setup".

Environment variables:
  MENWIK_AGENT           author recorded on what is written (the MCP server defaults to
                         the client name, the TUI to "tui" and the commands to "cli")
  MENWIK_IMAGE_PROTOCOL  default of --image-protocol
  VISUAL, EDITOR         external editor of the TUI, in that order`

// NewRootCmd builds the menwik root command with all its subcommands.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "menwik",
		Short: "Project wiki and shared memory for coding agents",
		Long:  rootLong,
		Example: "  menwik init\n" +
			"  menwik setup --agents claude\n" +
			"  menwik\n" +
			"  menwik --project ../other-repo --image-protocol kitty",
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
	root.AddGroup(
		&cobra.Group{ID: groupStart, Title: "Getting started:"},
		&cobra.Group{ID: groupContent, Title: "Wiki and memory:"},
		&cobra.Group{ID: groupSync, Title: "Import, export and sync:"},
		&cobra.Group{ID: groupTools, Title: "Agents and maintenance:"},
	)
	root.SetHelpCommandGroupID(groupTools)
	root.SetCompletionCommandGroupID(groupTools)
	root.AddCommand(newVersionCmd(), newInitCmd(), newSearchCmd(), newReindexCmd(), newGoalCmd(), newMemCmd(), newMCPCmd(), newSetupCmd(),
		newExportCmd(), newImportCmd(), newSyncCmd())
	return root
}
