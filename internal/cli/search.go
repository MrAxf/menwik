package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/store"
)

func newSearchCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:     "search <query>...",
		GroupID: groupContent,
		Example: "  menwik search storage\n" +
			"  menwik search sqlite migr* --limit 5",
		Short: "Full-text search over the wiki and the shared memory",
		Long: "Search page titles and contents and the current memory notes. Every word must\n" +
			"match; end a word with * to match it as a prefix. Results are sorted by relevance;\n" +
			"a note is shown with the memory page of its goal.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			results, err := s.Search(cmd.Context(), strings.Join(args, " "), limit)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(results) == 0 {
				fmt.Fprintln(out, "no results")
				return nil
			}
			for _, r := range results {
				fmt.Fprintf(out, "%-6s  %s  %s", r.Kind, r.Slug, r.Title)
				if r.Kind == store.KindMemory {
					fmt.Fprintf(out, "  #%d %s", r.MemoryID, r.MemoryType)
				}
				fmt.Fprintln(out)
				if snippet := strings.Join(strings.Fields(r.Snippet), " "); snippet != "" {
					fmt.Fprintf(out, "    %s\n", snippet)
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&limit, "limit", "n", 20, "maximum number of results")
	return cmd
}
