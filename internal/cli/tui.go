package cli

import (
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/tui"
)

// runTUI opens the TUI on the project found from --project or the working
// directory. Writes are recorded under $MENWIK_AGENT, or "tui".
func runTUI(cmd *cobra.Command) error {
	proto, err := imageProtocol(cmd)
	if err != nil {
		return err
	}
	p, s, err := openProject(cmd)
	if err != nil {
		return err
	}
	defer s.Close()
	author := strings.TrimSpace(os.Getenv("MENWIK_AGENT"))
	return tui.Run(s, tui.Options{Author: author, Name: filepath.Base(p.Root), ImageProtocol: proto})
}

// imageProtocol reads --image-protocol, or $MENWIK_IMAGE_PROTOCOL when the
// flag is not given. With neither, it is detected, see tui.DetectImageProtocol.
func imageProtocol(cmd *cobra.Command) (tea.ImageProtocol, error) {
	v, _ := cmd.Flags().GetString("image-protocol")
	if !cmd.Flags().Changed("image-protocol") {
		v = os.Getenv("MENWIK_IMAGE_PROTOCOL")
	}
	p, err := tui.ParseImageProtocol(v)
	if err != nil || p != tea.ImageProtocolAuto {
		return p, err
	}
	return tui.DetectImageProtocol(os.Getenv), nil
}
