package agents

import "path/filepath"

// gemini configures Gemini CLI: mcpServers in .gemini/settings.json, and
// GEMINI.md.
type gemini struct{}

type geminiServer struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func (gemini) Name() string { return "gemini" }

func (gemini) Detect(env Env) bool {
	return env.hasBinary("gemini") || dirExists(filepath.Join(env.Home, ".gemini"))
}

func (g gemini) Install(f *Files, env Env) error { return g.edit(f, env, false) }
func (g gemini) Remove(f *Files, env Env) error  { return g.edit(f, env, true) }

func (gemini) edit(f *Files, env Env, remove bool) error {
	home := filepath.Join(env.Home, ".gemini")
	settings := env.pick(filepath.Join(".gemini", "settings.json"), filepath.Join(home, "settings.json"))
	entry := geminiServer{Command: serverCommand, Args: serverArgs}
	if err := editJSON(f, settings, "mcpServers", ServerName, entry, remove); err != nil {
		return err
	}
	return editInstructions(f, env.pick("GEMINI.md", filepath.Join(home, "GEMINI.md")), remove)
}
