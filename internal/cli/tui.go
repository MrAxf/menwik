package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/tui"
)

// runTUI opens the TUI on the project found from --project or the working
// directory. Writes are recorded under $MENWIK_AGENT, or "tui".
func runTUI(cmd *cobra.Command) error {
	p, s, err := openProject(cmd)
	if err != nil {
		return err
	}
	defer s.Close()
	author := strings.TrimSpace(os.Getenv("MENWIK_AGENT"))
	return tui.Run(s, tui.Options{Author: author, Name: filepath.Base(p.Root)})
}
