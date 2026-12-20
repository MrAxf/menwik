package agents

import "path/filepath"

// claude configures Claude Code: .mcp.json or ~/.claude.json, and CLAUDE.md.
type claude struct{}

type claudeServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func (claude) Name() string { return "claude" }

func (claude) Detect(env Env) bool {
	return env.hasBinary("claude") || dirExists(filepath.Join(env.Home, ".claude"))
}

func (c claude) Install(f *Files, env Env) error { return c.edit(f, env, false) }
func (c claude) Remove(f *Files, env Env) error  { return c.edit(f, env, true) }

func (claude) edit(f *Files, env Env, remove bool) error {
	mcp := env.pick(".mcp.json", filepath.Join(env.Home, ".claude.json"))
	entry := claudeServer{Type: "stdio", Command: serverCommand, Args: serverArgs}
	if err := editJSON(f, mcp, "mcpServers", ServerName, entry, remove); err != nil {
		return err
	}
	return editInstructions(f, env.pick("CLAUDE.md", filepath.Join(env.Home, ".claude", "CLAUDE.md")), remove)
}
