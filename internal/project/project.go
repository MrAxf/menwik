// Package project locates and initializes the .menwik directory of a project.
package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DirName is the name of the directory that holds a project's menwik data.
const DirName = ".menwik"

const (
	dbFile     = "menwik.db"
	configFile = "config.toml"
	ignoreFile = ".gitignore"
	cacheDir   = "cache"
)

// ErrNotFound is returned by Find when no .menwik directory exists in the
// start directory or any of its parents.
var ErrNotFound = errors.New("no .menwik directory found (run `menwik init`)")

// Project is a directory that contains a .menwik directory.
type Project struct {
	// Root is the directory that contains .menwik.
	Root string
	// Dir is the .menwik directory itself.
	Dir string
	// Config is the content of .menwik/config.toml.
	Config Config
}

// DBPath returns the path of the SQLite database.
func (p *Project) DBPath() string { return filepath.Join(p.Dir, dbFile) }

// ConfigPath returns the path of config.toml.
func (p *Project) ConfigPath() string { return filepath.Join(p.Dir, configFile) }

// CacheDir returns the path of the cache directory, which is not versioned.
func (p *Project) CacheDir() string { return filepath.Join(p.Dir, cacheDir) }

// SaveConfig writes p.Config to config.toml.
func (p *Project) SaveConfig() error { return SaveConfig(p.ConfigPath(), p.Config) }

// Find looks for a .menwik directory in start and then in each parent
// directory, and loads its configuration.
func Find(start string) (*Project, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return nil, err
	}
	for {
		candidate := filepath.Join(dir, DirName)
		if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
			return load(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, fmt.Errorf("%w from %s", ErrNotFound, start)
		}
		dir = parent
	}
}

func load(root string) (*Project, error) {
	p := &Project{Root: root, Dir: filepath.Join(root, DirName)}
	cfg, err := LoadConfig(p.ConfigPath())
	if err != nil {
		return nil, err
	}
	p.Config = cfg
	return p, nil
}

// Init creates .menwik in root with its cache directory, .gitignore and
// config.toml. Existing files are left untouched, so Init is idempotent.
// created reports whether the .menwik directory did not exist before.
func Init(root string) (p *Project, created bool, err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, false, err
	}
	dir := filepath.Join(root, DirName)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		created = true
	}
	if err := os.MkdirAll(filepath.Join(dir, cacheDir), 0o755); err != nil {
		return nil, false, err
	}
	if err := writeIfMissing(filepath.Join(dir, ignoreFile), []byte(cacheDir+"/\n")); err != nil {
		return nil, false, err
	}
	cfgPath := filepath.Join(dir, configFile)
	if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
		if err := SaveConfig(cfgPath, DefaultConfig()); err != nil {
			return nil, false, err
		}
	}
	p, err = load(root)
	return p, created, err
}

func writeIfMissing(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
