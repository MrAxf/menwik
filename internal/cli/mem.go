package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/store"
)

func newMemCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mem",
		Short: "Add and search shared memory notes",
		Long: "Notes are short facts, decisions, progress reports and questions that the agents of a\n" +
			"project leave for each other. They are not edited: a new note supersedes an old one.",
		GroupID: groupContent,
		Example: "  menwik mem add --type decision \"Sessions are stored in Redis\"\n" +
			"  menwik mem search redis",
	}
	addAgentFlag(cmd)
	cmd.AddCommand(newMemAddCmd(), newMemSearchCmd())
	return cmd
}

func newMemAddCmd() *cobra.Command {
	var (
		goal, typ  string
		tags       []string
		supersedes []int64
	)
	cmd := &cobra.Command{
		Use:   "add <text>... | -",
		Short: "Add a note to the shared memory",
		Long: "Add a note of type fact, decision, progress or question, optionally to a goal.\n" +
			"The text is the arguments joined by spaces, or standard input when it is \"-\".\n" +
			"--supersedes marks older notes as obsolete.",
		Example: "  menwik mem add \"The staging database is read-only\"\n" +
			"  menwik mem add -g auth-refactor -t decision --tag auth \"Use JWT for sessions\"\n" +
			"  menwik mem add -t decision --supersedes 12 \"Use opaque tokens instead of JWT\"\n" +
			"  git log -5 --oneline | menwik mem add -t progress -",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			content := strings.Join(args, " ")
			if len(args) == 1 && args[0] == "-" {
				b, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return err
				}
				content = string(b)
			}
			mt, err := store.ParseMemoryType(typ)
			if err != nil {
				return err
			}
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			m, err := s.AddMemory(cmd.Context(), store.MemoryInput{
				Goal: goal, Type: mt, Content: content, Tags: tags, Agent: agentName(cmd), Supersedes: supersedes,
			})
			if err != nil {
				return err
			}
			where := store.MemorySlug
			if m.Goal != "" {
				where = store.GoalPageSlug(m.Goal)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Added %s #%d to %s\n", m.Type, m.ID, where)
			return nil
		},
	}
	cmd.Flags().StringVarP(&goal, "goal", "g", "", "goal slug")
	cmd.Flags().StringVarP(&typ, "type", "t", string(store.MemoryFact), "fact, decision, progress or question")
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "tag (repeatable or comma-separated)")
	cmd.Flags().Int64SliceVar(&supersedes, "supersedes", nil, "id of a note this one makes obsolete (repeatable)")
	return cmd
}

func newMemSearchCmd() *cobra.Command {
	var (
		f   store.MemoryFilter
		typ string
	)
	cmd := &cobra.Command{
		Use:   "search [query]...",
		Short: "Search memory notes",
		Long: "Full-text search over the notes, sorted by relevance. Without a query, list the\n" +
			"notes that pass the filters, newest first. Superseded notes are hidden unless --all.",
		Example: "  menwik mem search tokens\n" +
			"  menwik mem search --goal auth-refactor --type decision\n" +
			"  menwik mem search --all --limit 50",
		RunE: func(cmd *cobra.Command, args []string) error {
			f.Type = store.MemoryType(typ)
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			results, err := s.SearchMemories(cmd.Context(), strings.Join(args, " "), f)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(results) == 0 {
				fmt.Fprintln(out, "no notes")
				return nil
			}
			for _, r := range results {
				goal := r.Goal
				if goal == "" {
					goal = "-"
				}
				fmt.Fprintf(out, "#%d  %-8s  %s  %s  %s", r.ID, r.Type, goal, r.Agent, r.CreatedAt.Local().Format(time.DateTime))
				if len(r.Tags) > 0 {
					fmt.Fprintf(out, "  [%s]", strings.Join(r.Tags, ", "))
				}
				if r.SupersededBy != 0 {
					fmt.Fprintf(out, "  (superseded by #%d)", r.SupersededBy)
				}
				fmt.Fprintln(out)
				text := r.Snippet
				if text == "" {
					text = r.Content
				}
				fmt.Fprintf(out, "    %s\n", strings.Join(strings.Fields(text), " "))
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&f.Goal, "goal", "g", "", "only notes of this goal")
	cmd.Flags().StringVarP(&typ, "type", "t", "", "only notes of this type")
	cmd.Flags().StringVar(&f.Tag, "tag", "", "only notes with this tag")
	cmd.Flags().BoolVarP(&f.IncludeSuperseded, "all", "a", false, "include superseded notes")
	cmd.Flags().IntVarP(&f.Limit, "limit", "n", 20, "maximum number of results")
	return cmd
}
