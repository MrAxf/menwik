package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/store"
)

// addAgentFlag adds --agent, the author recorded on goals and notes.
func addAgentFlag(cmd *cobra.Command) {
	cmd.PersistentFlags().String("agent", "", "author recorded on what is written (default: $MENWIK_AGENT, or \"cli\")")
}

func agentName(cmd *cobra.Command) string {
	if a, _ := cmd.Flags().GetString("agent"); strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	if a := strings.TrimSpace(os.Getenv("MENWIK_AGENT")); a != "" {
		return a
	}
	return "cli"
}

func newGoalCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "goal",
		Short: "Manage the goals that group memory notes",
		Long: "A goal groups the notes of one piece of work, so that the agents working on it share\n" +
			"what they find out and decide. Its notes are shown in the read-only page memory/<slug>.",
		GroupID: groupContent,
		Example: "  menwik goal create auth-refactor --title \"Refactor the auth module\"\n" +
			"  menwik goal show auth-refactor\n" +
			"  menwik goal status auth-refactor done",
	}
	addAgentFlag(cmd)
	cmd.AddCommand(newGoalCreateCmd(), newGoalListCmd(), newGoalShowCmd(), newGoalStatusCmd())
	return cmd
}

func newGoalCreateCmd() *cobra.Command {
	var title, description string
	cmd := &cobra.Command{
		Use:   "create <slug>",
		Short: "Create an open goal",
		Example: "  menwik goal create auth-refactor\n" +
			"  menwik goal create auth-refactor -t \"Refactor auth\" -d \"Done when the old middleware is gone\"",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			g, err := s.CreateGoal(cmd.Context(), store.GoalInput{
				Slug: args[0], Title: title, Description: description, Author: agentName(cmd),
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created goal %s (page %s)\n", g.Slug, store.GoalPageSlug(g.Slug))
			return nil
		},
	}
	cmd.Flags().StringVarP(&title, "title", "t", "", "goal title (default: the slug)")
	cmd.Flags().StringVarP(&description, "description", "d", "", "what the goal is about")
	return cmd
}

func newGoalListCmd() *cobra.Command {
	var status string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List goals",
		Example: "  menwik goal list\n" +
			"  menwik goal list --status all",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var st store.GoalStatus
			if status != "all" {
				var err error
				if st, err = store.ParseGoalStatus(status); err != nil {
					return err
				}
			}
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			goals, err := s.ListGoals(cmd.Context(), st)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(goals) == 0 {
				fmt.Fprintln(out, "no goals")
				return nil
			}
			for _, g := range goals {
				fmt.Fprintf(out, "%-10s %s  %s\n", g.Status, g.Slug, g.Title)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&status, "status", "s", "open", "open, done, abandoned or all")
	return cmd
}

func newGoalShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "show <slug>",
		Short:   "Print the memory page of a goal (memory/<slug>) as Markdown",
		Example: "  menwik goal show auth-refactor",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			p, err := s.GetPage(cmd.Context(), store.GoalPageSlug(args[0]))
			if err != nil {
				return err
			}
			fmt.Fprint(cmd.OutOrStdout(), p.Content)
			return nil
		},
	}
}

func newGoalStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "status <slug> <open|done|abandoned>",
		Short:   "Change the status of a goal",
		Example: "  menwik goal status auth-refactor done",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := store.ParseGoalStatus(args[1])
			if err != nil {
				return err
			}
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			g, err := s.SetGoalStatus(cmd.Context(), args[0], st)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Goal %s is %s\n", g.Slug, g.Status)
			return nil
		},
	}
}
