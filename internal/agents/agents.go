// Package agents registers the menwik MCP server and its usage instructions in
// the configuration of each supported coding agent.
//
// Adapters never write to disk directly: they edit a Files overlay, so the
// same run can be shown as a diff (dry run) or applied.
package agents

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Scope selects where an agent is configured.
type Scope string

const (
	// ScopeProject configures the agent for the current project only.
	ScopeProject Scope = "project"
	// ScopeUser configures the agent for every project of the user.
	ScopeUser Scope = "user"
)

// ParseScope validates a --scope value.
func ParseScope(s string) (Scope, error) {
	switch Scope(s) {
	case ScopeProject, ScopeUser:
		return Scope(s), nil
	}
	return "", fmt.Errorf("unknown scope %q (want project or user)", s)
}

// ServerName is the name the MCP server is registered under.
const ServerName = "menwik"

// serverCommand and serverArgs start the MCP server. menwik must be on the
// PATH; the agent starts it in the project, where it finds .menwik by itself.
var (
	serverCommand = "menwik"
	serverArgs    = []string{"mcp"}
)

// Env is the environment an agent is configured in.
type Env struct {
	// Root is the project root (the directory that holds .menwik).
	Root string
	// Home is the user's home directory.
	Home string
	// UserConfigDir is the per-user configuration directory of the OS
	// (%APPDATA% on Windows, ~/Library/Application Support on macOS,
	// ~/.config on Linux).
	UserConfigDir string
	// Scope selects project or user configuration.
	Scope Scope
	// Getenv reads an environment variable.
	Getenv func(string) string
	// LookPath finds a binary on the PATH.
	LookPath func(string) (string, error)
}

// DefaultEnv returns the environment of the running process for root.
func DefaultEnv(root string, scope Scope) (Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Env{}, err
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return Env{}, err
	}
	return Env{Root: root, Home: home, UserConfigDir: cfg, Scope: scope, Getenv: os.Getenv, LookPath: exec.LookPath}, nil
}

func (e Env) hasBinary(name string) bool {
	if e.LookPath == nil {
		return false
	}
	_, err := e.LookPath(name)
	return err == nil
}

func (e Env) getenv(key string) string {
	if e.Getenv == nil {
		return ""
	}
	return e.Getenv(key)
}

func dirExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// Agent is a coding agent that menwik can be registered in.
type Agent interface {
	// Name is the identifier used by --agents.
	Name() string
	// Detect reports whether the agent seems to be installed.
	Detect(Env) bool
	// Install registers the MCP server and the instructions in f.
	Install(f *Files, env Env) error
	// Remove takes out what Install added.
	Remove(f *Files, env Env) error
}

// Noter is implemented by agents that have something to tell the user after
// they are installed.
type Noter interface {
	Note(Env) string
}

// All returns every supported agent, in a fixed order.
func All() []Agent {
	return []Agent{claude{}, codex{}, gemini{}, copilot{}, vscode{}}
}

// Names returns the names of every supported agent.
func Names() []string {
	var names []string
	for _, a := range All() {
		names = append(names, a.Name())
	}
	return names
}

// ByName returns the agents with the given names, in the order of All.
func ByName(names []string) ([]Agent, error) {
	want := map[string]bool{}
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" {
			continue
		}
		want[n] = true
	}
	var out []Agent
	for _, a := range All() {
		if want[a.Name()] {
			out = append(out, a)
			delete(want, a.Name())
		}
	}
	for n := range want {
		return nil, fmt.Errorf("unknown agent %q (supported: %s)", n, strings.Join(Names(), ", "))
	}
	return out, nil
}

// Detected returns the agents whose Detect reports true.
func Detected(env Env) []Agent {
	var out []Agent
	for _, a := range All() {
		if a.Detect(env) {
			out = append(out, a)
		}
	}
	return out
}

// Plan runs Install (or Remove) of every agent, in order, on one overlay and
// returns it. Nothing is written to disk.
func Plan(list []Agent, env Env, remove bool) (*Files, error) {
	f := NewFiles()
	for _, a := range list {
		var err error
		if remove {
			err = a.Remove(f, env)
		} else {
			err = a.Install(f, env)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a.Name(), err)
		}
	}
	return f, nil
}

// pick returns the project or user path, depending on the scope.
func (e Env) pick(project, user string) string {
	if e.Scope == ScopeUser {
		return user
	}
	return filepath.Join(e.Root, project)
}
