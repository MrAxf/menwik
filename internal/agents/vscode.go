package agents

import "path/filepath"

// vscode configures VS Code (Copilot agent mode): servers in mcp.json, and
// .github/copilot-instructions.md in project scope.
type vscode struct{}

type vscodeServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func (vscode) Name() string { return "vscode" }

func (vscode) userDir(env Env) string { return filepath.Join(env.UserConfigDir, "Code", "User") }

func (v vscode) Detect(env Env) bool {
	return env.hasBinary("code") || (env.UserConfigDir != "" && dirExists(v.userDir(env)))
}

func (v vscode) Install(f *Files, env Env) error { return v.edit(f, env, false) }
func (v vscode) Remove(f *Files, env Env) error  { return v.edit(f, env, true) }

func (v vscode) edit(f *Files, env Env, remove bool) error {
	cfg := env.pick(filepath.Join(".vscode", "mcp.json"), filepath.Join(v.userDir(env), "mcp.json"))
	entry := vscodeServer{Type: "stdio", Command: serverCommand, Args: serverArgs}
	if err := editJSON(f, cfg, "servers", ServerName, entry, remove); err != nil {
		return err
	}
	if env.Scope == ScopeUser {
		return nil // VS Code has no user instructions file.
	}
	return editInstructions(f, filepath.Join(env.Root, ".github", "copilot-instructions.md"), remove)
}
