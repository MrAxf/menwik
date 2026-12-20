package project

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

// DefaultMaxRevisions is how many old revisions are kept per page by default.
const DefaultMaxRevisions = 20

// Config is the content of .menwik/config.toml.
type Config struct {
	Wiki   WikiConfig   `toml:"wiki"`
	GitHub GitHubConfig `toml:"github"`
}

// WikiConfig holds the wiki settings.
type WikiConfig struct {
	// MaxRevisions is how many old revisions are kept per page.
	MaxRevisions int `toml:"max_revisions"`
}

// GitHubConfig holds the settings of the GitHub wiki sync.
type GitHubConfig struct {
	// WikiURL is the clone URL of the GitHub wiki (https://github.com/o/r.wiki.git).
	WikiURL string `toml:"wiki_url"`
}

// DefaultConfig returns the configuration written by Init.
func DefaultConfig() Config {
	return Config{Wiki: WikiConfig{MaxRevisions: DefaultMaxRevisions}}
}

// LoadConfig reads a config file. A missing file yields the defaults, and
// keys missing from the file keep their default values.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}
	if cfg.Wiki.MaxRevisions <= 0 {
		cfg.Wiki.MaxRevisions = DefaultMaxRevisions
	}
	return cfg, nil
}

// SaveConfig writes cfg to path.
func SaveConfig(path string, cfg Config) error {
	var buf bytes.Buffer
	buf.WriteString("# menwik project configuration\n\n")
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
