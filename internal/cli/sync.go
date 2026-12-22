package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/sync"
)

func newExportCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "export <dir>",
		Short: "Write the wiki to a folder of Markdown files",
		Long: "Write every page to <dir>/<slug>.md, with its title and tags as YAML front matter,\n" +
			"its images to <dir>/assets/ and the shared memory to <dir>/memory/ (which import\n" +
			"and sync never read back). Files with those names are replaced; others are left alone.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			r, err := sync.Export(cmd.Context(), s, args[0])
			printReport(cmd.OutOrStdout(), r)
			return err
		},
	}
}

func newImportCmd() *cobra.Command {
	var overwrite, skip bool
	cmd := &cobra.Command{
		Use:   "import <dir>",
		Short: "Create pages from a folder of Markdown files",
		Long: "Create a page from every .md file of <dir>, with the images it shows. The slug is the\n" +
			"path without .md, lowercased, without accents and with dashes for spaces. The title is\n" +
			"the one in the front matter, the first heading or the file name. Other front matter\n" +
			"keys are not kept.\n\n" +
			"If some page already exists with different content nothing is imported, unless\n" +
			"--overwrite or --skip is given.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			existing := sync.Refuse
			switch {
			case overwrite:
				existing = sync.Overwrite
			case skip:
				existing = sync.Skip
			}
			r, err := sync.Import(cmd.Context(), s, args[0], agentName(cmd), existing)
			var differs *sync.DiffersError
			if errors.As(err, &differs) {
				return fmt.Errorf("%w (use --overwrite to replace them or --skip to keep them)", err)
			}
			printReport(cmd.OutOrStdout(), r)
			return err
		},
	}
	addAgentFlag(cmd)
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "replace pages that exist with different content")
	cmd.Flags().BoolVar(&skip, "skip", false, "keep pages that exist with different content")
	cmd.MarkFlagsMutuallyExclusive("overwrite", "skip")
	return cmd
}

func newSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync <dir>",
		Short: "Sync the wiki with a folder of Markdown files, both ways",
		Long: "Copy to each side what changed on the other since the last sync, deletions included.\n" +
			"Pages changed on both sides are merged. If the changes clash, the page keeps both\n" +
			"between conflict markers and its file is not touched: edit the page and sync again.\n" +
			"The shared memory is written to <dir>/memory/ and never read back.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] == "github" {
				return errors.New("syncing with the GitHub wiki is not available yet (for a folder with that name use ./github)")
			}
			p, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			target, err := sync.FolderTarget(p.Root, args[0])
			if err != nil {
				return err
			}
			r, err := sync.Folder(cmd.Context(), s, args[0], target, agentName(cmd))
			printReport(cmd.OutOrStdout(), r)
			return err
		},
	}
	addAgentFlag(cmd)
	return cmd
}

func printReport(w io.Writer, r *sync.Report) {
	if r == nil {
		return
	}
	conflicts := 0
	for _, c := range r.Changes {
		fmt.Fprintf(w, "%-10s  %s  %s\n", c.Action, c.Kind, c.Name)
		if c.Action == "conflict" || c.Action == "unresolved" {
			conflicts++
		}
	}
	for _, m := range r.Warnings {
		fmt.Fprintf(w, "warning: %s\n", m)
	}
	fmt.Fprintf(w, "%s, %d unchanged", count(len(r.Changes), "change"), r.Unchanged)
	if r.ImagesStored > 0 {
		fmt.Fprintf(w, ", %s stored", count(r.ImagesStored, "image"))
	}
	if r.ImagesSaved > 0 {
		fmt.Fprintf(w, ", %s written", count(r.ImagesSaved, "image"))
	}
	fmt.Fprintln(w)
	if conflicts > 0 {
		fmt.Fprintf(w, "%s in conflict: edit the page to resolve it and sync again\n", count(conflicts, "page"))
	}
}

func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
