package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newReindexCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reindex",
		Short: "Rebuild the full-text index and the page links",
		Long: "Rebuild the full-text index and the page links from the stored pages and notes. They\n" +
			"are kept up to date on every write, so this is only a repair tool.",
		GroupID: groupTools,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			stats, err := s.Reindex(cmd.Context())
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Reindexed %d pages and %d notes\n", stats.Pages, stats.Memories)
			return nil
		},
	}
}
