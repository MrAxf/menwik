package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/project"
)

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "init",
		GroupID: groupStart,
		Example: "  menwik init\n" +
			"  menwik init --project ../other-repo",
		Short: "Create .menwik/ in the project directory",
		Long: "Create .menwik/ (database, config.toml and .gitignore) in the current directory,\n" +
			"or in the one given with --project. Running it again keeps the existing data.\n" +
			"If the git origin points to GitHub, its wiki URL is saved in config.toml.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			p, created, err := project.Init(projectDir(cmd))
			if err != nil {
				return err
			}
			if p.Config.GitHub.WikiURL == "" {
				if url, ok := project.DetectGitHubWiki(p.Root); ok {
					p.Config.GitHub.WikiURL = url
					if err := p.SaveConfig(); err != nil {
						return err
					}
					fmt.Fprintf(out, "GitHub wiki: %s\n", url)
				}
			}
			s, err := openStore(p)
			if err != nil {
				return err
			}
			if err := s.Close(); err != nil {
				return err
			}
			if created {
				fmt.Fprintf(out, "Initialized menwik in %s\n", p.Dir)
			} else {
				fmt.Fprintf(out, "menwik already initialized in %s\n", p.Dir)
			}
			return nil
		},
	}
}
