package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/store"
)

func newSearchCmd() *cobra.Command {
	var f store.SearchFilter
	cmd := &cobra.Command{
		Use:     "search <query>...",
		GroupID: groupContent,
		Example: "  menwik search storage\n" +
			"  menwik search sqlite migr* --limit 5\n" +
			"  menwik search wal --prefix arch/ --tag db",
		Short: "Full-text search over the wiki and the shared memory",
		Long: "Search page titles, tags and contents and the current memory notes. Every word must\n" +
			"match; end a word with * to match it as a prefix. Results are sorted by relevance;\n" +
			"a note is shown with the memory page of its goal. --prefix and --tag search only\n" +
			"pages, and with them the query may be left out to list every page that matches.",
		Args: func(cmd *cobra.Command, args []string) error {
			if f.Prefix != "" || len(f.Tags) > 0 {
				return nil
			}
			return cobra.MinimumNArgs(1)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			results, err := s.Search(cmd.Context(), strings.Join(args, " "), f)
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
	cmd.Flags().StringVar(&f.Prefix, "prefix", "", "only pages whose slug starts with this")
	cmd.Flags().StringSliceVar(&f.Tags, "tag", nil, "only pages with this tag (repeat it to require several)")
	cmd.Flags().IntVarP(&f.Limit, "limit", "n", 20, "maximum number of results")
	return cmd
}
