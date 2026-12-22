package cli

import (
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/MrAxf/menwik/internal/mcpserver"
)

func newMCPCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "mcp",
		GroupID: groupTools,
		Example: "  menwik mcp\n" +
			"  menwik mcp --project /path/to/repo",
		Short: "Run the MCP server over stdio",
		Long: "Serve the project's wiki and shared memory to a coding agent over the Model Context\n" +
			"Protocol, on standard input and output. Writes are recorded under $MENWIK_AGENT, or\n" +
			"else under the client name the agent sends when it connects.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, s, err := openProject(cmd)
			if err != nil {
				return err
			}
			defer s.Close()
			srv := mcpserver.New(s, mcpserver.Options{Agent: os.Getenv("MENWIK_AGENT")})
			return srv.Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}
}
