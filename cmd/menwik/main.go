// Command menwik is the CLI, TUI and MCP server of menwik.
package main

import (
	"os"

	"github.com/MrAxf/menwik/internal/cli"
)

func main() {
	if err := cli.NewRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
