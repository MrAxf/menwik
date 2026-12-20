package mcpserver

import (
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fallbackAgent is recorded when neither $MENWIK_AGENT nor the client name is
// known.
const fallbackAgent = "mcp"

// agentFor returns the identity recorded on what a request writes: the
// configured agent, else the client's name from the MCP handshake.
func (t *tools) agentFor(req *mcp.CallToolRequest) string {
	if t.agent != "" {
		return t.agent
	}
	if req != nil && req.Session != nil {
		if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil {
			if name := strings.TrimSpace(p.ClientInfo.Name); name != "" {
				return name
			}
		}
	}
	return fallbackAgent
}
