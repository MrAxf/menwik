package agents

import "path/filepath"

// copilot configures GitHub Copilot CLI: .github/mcp.json or
// ~/.copilot/mcp-config.json, and copilot-instructions.md.
type copilot struct{}

type copilotServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Tools   []string `json:"tools"`
}

func (copilot) Name() string { return "copilot" }

// home is $COPILOT_HOME, or ~/.copilot.
func (copilot) home(env Env) string {
	if h := env.getenv("COPILOT_HOME"); h != "" {
		return h
	}
	return filepath.Join(env.Home, ".copilot")
}

func (c copilot) Detect(env Env) bool {
	return env.hasBinary("copilot") || dirExists(c.home(env))
}

func (c copilot) Install(f *Files, env Env) error { return c.edit(f, env, false) }
func (c copilot) Remove(f *Files, env Env) error  { return c.edit(f, env, true) }

func (c copilot) edit(f *Files, env Env, remove bool) error {
	home := c.home(env)
	cfg := env.pick(filepath.Join(".github", "mcp.json"), filepath.Join(home, "mcp-config.json"))
	entry := copilotServer{Type: "local", Command: serverCommand, Args: serverArgs, Tools: []string{"*"}}
	if err := editJSON(f, cfg, "mcpServers", ServerName, entry, remove); err != nil {
		return err
	}
	md := env.pick(filepath.Join(".github", "copilot-instructions.md"), filepath.Join(home, "copilot-instructions.md"))
	return editInstructions(f, md, remove)
}
