package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"strings"

	"github.com/MrAxf/menwik/internal/markdown"
	"github.com/MrAxf/menwik/internal/store"
)

// assets names the images found in a folder without storing them, so pages
// can be compared before anything is written.
type assets struct {
	ctx     context.Context
	s       *store.Store
	byHash  map[string]string // sha256 → name
	names   map[string]bool
	pending map[string][]byte // named but not stored yet
	placed  map[string]string // name → path in the folder
	stored  int
	written int
}

func newAssets(ctx context.Context, s *store.Store) (*assets, error) {
	list, err := s.ListAssets(ctx)
	if err != nil {
		return nil, err
	}
	a := &assets{ctx: ctx, s: s, byHash: map[string]string{}, names: map[string]bool{},
		pending: map[string][]byte{}, placed: map[string]string{}}
	for _, as := range list {
		a.byHash[as.SHA256] = as.Name
		a.names[as.Name] = true
	}
	return a, nil
}

func (a *assets) has(name string) bool { return a.names[name] }

// nameFor returns the asset name of a picture: the one it is stored under,
// or base, numbered if another picture has it.
func (a *assets) nameFor(base string, data []byte) string {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	if name, ok := a.byHash[hash]; ok {
		return name
	}
	name := base
	for i := 2; a.names[name]; i++ {
		name = numbered(base, i)
	}
	a.byHash[hash], a.names[name], a.pending[name] = name, true, data
	return name
}

// numbered returns name for i = 1 and stem-i.ext otherwise.
func numbered(name string, i int) string {
	if i == 1 {
		return name
	}
	ext := path.Ext(name)
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), i, ext)
}

// store saves the pending images that content shows.
func (a *assets) store(content string) error {
	for _, im := range markdown.ExtractImages(content) {
		name, ok := markdown.AssetName(im.Dest)
		if !ok {
			continue
		}
		data, ok := a.pending[name]
		if !ok {
			continue
		}
		got, err := a.s.PutAsset(a.ctx, name, "", data)
		if err != nil {
			return fmt.Errorf("image %s: %w", name, err)
		}
		if got.Name != name {
			return fmt.Errorf("image %s was stored meanwhile as %s, run the command again", name, got.Name)
		}
		delete(a.pending, name)
		a.stored++
	}
	return nil
}

func (a *assets) load(name string) ([]byte, error) {
	if data, ok := a.pending[name]; ok {
		return data, nil
	}
	as, err := a.s.GetAsset(a.ctx, name)
	if err != nil {
		return nil, err
	}
	return as.Data, nil
}
