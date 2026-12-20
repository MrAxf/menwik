package agents

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
)

type fileState struct {
	data   []byte
	exists bool
}

// Files is an in-memory overlay over the files on disk. Reads see earlier
// writes, so several agents that share a file compose their edits.
type Files struct {
	orig map[string]fileState
	cur  map[string]fileState
}

// NewFiles returns an empty overlay.
func NewFiles() *Files {
	return &Files{orig: map[string]fileState{}, cur: map[string]fileState{}}
}

func (f *Files) load(path string) (fileState, error) {
	path = filepath.Clean(path)
	if st, ok := f.cur[path]; ok {
		return st, nil
	}
	data, err := os.ReadFile(path)
	var st fileState
	switch {
	case err == nil:
		st = fileState{data: data, exists: true}
	case errors.Is(err, os.ErrNotExist):
	default:
		return fileState{}, err
	}
	f.orig[path] = st
	f.cur[path] = st
	return st, nil
}

// Read returns the current content of path and whether it exists.
func (f *Files) Read(path string) ([]byte, bool, error) {
	st, err := f.load(path)
	return st.data, st.exists, err
}

// Write sets the content of path.
func (f *Files) Write(path string, data []byte) error {
	if _, err := f.load(path); err != nil {
		return err
	}
	f.cur[filepath.Clean(path)] = fileState{data: data, exists: true}
	return nil
}

// Delete removes path.
func (f *Files) Delete(path string) error {
	if _, err := f.load(path); err != nil {
		return err
	}
	f.cur[filepath.Clean(path)] = fileState{}
	return nil
}

// Action is what a Change does to a file.
type Action string

// The actions of a Change.
const (
	Created Action = "created"
	Updated Action = "updated"
	Removed Action = "removed"
)

// Change is a file whose content differs from the one on disk.
type Change struct {
	Path   string
	Old    []byte
	New    []byte
	Action Action
}

// Changes returns the files that differ from disk, sorted by path.
func (f *Files) Changes() []Change {
	var out []Change
	for path, cur := range f.cur {
		orig := f.orig[path]
		if cur.exists == orig.exists && bytes.Equal(cur.data, orig.data) {
			continue
		}
		c := Change{Path: path, Old: orig.data, New: cur.data, Action: Updated}
		switch {
		case !orig.exists:
			c.Action = Created
		case !cur.exists:
			c.Action = Removed
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// Apply writes the changes to disk. Directories are created as needed, and a
// directory left empty by a removal is removed too, unless it is one of keep.
func Apply(changes []Change, keep ...string) error {
	protected := map[string]bool{}
	for _, k := range keep {
		protected[filepath.Clean(k)] = true
	}
	for _, c := range changes {
		if c.Action == Removed {
			if err := os.Remove(c.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			for dir := filepath.Dir(c.Path); !protected[dir] && removeIfEmpty(dir); dir = filepath.Dir(dir) {
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(c.Path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(c.Path, c.New, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// removeIfEmpty removes dir if it has no entries, and reports whether it did.
func removeIfEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > 0 {
		return false
	}
	return os.Remove(dir) == nil
}
