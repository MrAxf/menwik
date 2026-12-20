package agents

import "path/filepath"

// codex configures Codex CLI: [mcp_servers.menwik] in config.toml, and
// AGENTS.md.
type codex struct{}

func (codex) Name() string { return "codex" }

func (codex) Detect(env Env) bool {
	return env.hasBinary("codex") || dirExists(filepath.Join(env.Home, ".codex"))
}

func (c codex) Install(f *Files, env Env) error { return c.edit(f, env, false) }
func (c codex) Remove(f *Files, env Env) error  { return c.edit(f, env, true) }

// Note explains that Codex ignores a project's config until it is trusted.
func (codex) Note(env Env) string {
	if env.Scope == ScopeUser {
		return ""
	}
	return "Codex only reads .codex/config.toml in projects you have trusted."
}

func (codex) edit(f *Files, env Env, remove bool) error {
	home := filepath.Join(env.Home, ".codex")
	cfg := env.pick(filepath.Join(".codex", "config.toml"), filepath.Join(home, "config.toml"))
	if err := editTOMLServer(f, cfg, ServerName, serverCommand, serverArgs, remove); err != nil {
		return err
	}
	return editInstructions(f, env.pick("AGENTS.md", filepath.Join(home, "AGENTS.md")), remove)
}
