// Package mcpserver exposes a menwik store to coding agents as MCP tools.
package mcpserver

import (
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/MrAxf/menwik/internal/buildinfo"
	"github.com/MrAxf/menwik/internal/store"
)

// Options configures the server.
type Options struct {
	// Agent, when set (usually from $MENWIK_AGENT), is the identity recorded
	// on everything the server writes. Otherwise the client's name from the
	// MCP handshake is used.
	Agent string
}

// Instructions tells agents how to use the tools.
const Instructions = `menwik holds this project's wiki and the shared memory of its coding agents.

Workflow:
1. Search before you write: use wiki_search (pages and memory notes) and wiki_read to learn what is already known.
2. To edit a page, read it first and pass its version as expected_version to wiki_write; use expected_version 0 only to create a new page. If the write fails with a version conflict, merge your change into the current content returned with the error and retry with the current version.
3. Record what you discover or decide while you work as memory notes with memory_add (type decision, fact, progress or question), inside a goal when the work has one (goal_create, goal_list, goal_get). Use supersedes to replace notes that are no longer true.
4. Document stable knowledge (architecture, conventions, how-tos) in wiki pages. Link pages with [[slug]].
5. Pages under memory/ are generated from the goals and notes and are read-only.`

// New returns an MCP server whose tools read and write s.
func New(s *store.Store, opts Options) *mcp.Server {
	version := buildinfo.Get().Version
	if version == "" {
		version = "dev"
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "menwik", Version: version},
		&mcp.ServerOptions{Instructions: Instructions})
	t := &tools{store: s, agent: strings.TrimSpace(opts.Agent)}
	t.register(srv)
	return srv
}
