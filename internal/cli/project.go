package cli

import (
	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/project"
	"github.com/MrAxf/menwik/internal/store"
)

// projectDir returns the value of --project, or "." when it is not set.
func projectDir(cmd *cobra.Command) string {
	dir, _ := cmd.Flags().GetString("project")
	if dir == "" {
		return "."
	}
	return dir
}

// openProject finds the project from --project (or the working directory)
// and opens its database.
func openProject(cmd *cobra.Command) (*project.Project, *store.Store, error) {
	p, err := project.Find(projectDir(cmd))
	if err != nil {
		return nil, nil, err
	}
	s, err := openStore(p)
	if err != nil {
		return nil, nil, err
	}
	return p, s, nil
}

func openStore(p *project.Project) (*store.Store, error) {
	return store.Open(p.DBPath(), store.Options{MaxRevisions: p.Config.Wiki.MaxRevisions})
}
