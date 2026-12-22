package sync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MrAxf/menwik/internal/store"
)

// GitHubOptions says what GitHub syncs with.
type GitHubOptions struct {
	URL    string // clone URL of the wiki
	Dir    string // where to keep the clone, which is a disposable cache
	Root   string // the project, whose git identity signs the commits
	Author string // recorded in the pages that change

	beforePush func() // for tests
}

const (
	pushAttempts = 3
	lockTimeout  = 10 * time.Minute
)

// GitHub syncs the wiki with a GitHub wiki both ways, like Folder does with
// a folder, and publishes the result. Pages in conflict are not published
// until they are resolved.
func GitHub(ctx context.Context, s *store.Store, o GitHubOptions) (*Report, error) {
	unlock, err := lock(o.Dir + ".lock")
	if err != nil {
		return nil, err
	}
	defer unlock()
	g, err := openRepo(ctx, o.Dir, o.URL, o.Root)
	if err != nil {
		return nil, err
	}
	total := &Report{}
	for i := 1; ; i++ {
		r, err := gitHubRound(ctx, s, g, o)
		total.join(r)
		if i < pushAttempts && outdated(err) {
			continue // someone published meanwhile
		}
		if err != nil {
			total.dropFiles()
			return total, explain(err, o.URL)
		}
		return total, nil
	}
}

// gitHubRound pulls, syncs and pushes once. If the push fails, what came
// from the remote stays in the wiki and the rest is left to be published.
func gitHubRound(ctx context.Context, s *store.Store, g *repo, o GitHubOptions) (*Report, error) {
	branch, err := g.head(ctx)
	if err != nil {
		return nil, err
	}
	head, err := g.pull(ctx, branch)
	if err != nil {
		return nil, err
	}
	target := "github:" + publicURL(g.url)
	bases, warning, err := gitHubBases(ctx, s, g, target)
	if err != nil {
		return nil, err
	}
	pages, err := loadPages(ctx, s)
	if err != nil {
		return nil, err
	}
	l, err := newWikiLayout(ctx, s, wikiWebURL(g.url), bases, pages)
	if err != nil {
		return nil, err
	}
	a, err := newAssets(ctx, s)
	if err != nil {
		return nil, err
	}
	f, err := openFolder(g.dir, a)
	if err != nil {
		return nil, err
	}
	defer f.root.Close()
	f.layout = l
	if warning != "" {
		f.warn("%s", warning)
	}
	if err := f.scan(); err != nil {
		return nil, err
	}
	synced := 0
	for slug := range bases {
		if pages[slug] != nil {
			synced++
		}
	}
	if len(f.files)+len(f.blocked) == 0 && synced > 0 {
		return nil, fmt.Errorf("the GitHub wiki has no pages but %d were synced with it: refusing to delete them from menwik (restore some page on GitHub and sync again)", synced)
	}

	y := &syncer{ctx: ctx, s: s, f: f, r: &Report{}, target: target, author: o.Author, other: "github", hold: true}
	err = y.run(bases, pages)
	if err == nil {
		err = l.writeSidebar(ctx, s, f, y.r)
	}
	y.r.finish(f)
	if err != nil {
		return y.r, err
	}
	changed, err := g.commit(ctx, "Sync from menwik")
	if err != nil {
		return y.r, err
	}
	if changed {
		if o.beforePush != nil {
			o.beforePush()
		}
		if err := g.push(ctx, branch); err != nil {
			return y.r, err
		}
		if head, err = g.commitID(ctx); err != nil {
			return y.r, err
		}
		y.r.Pushed = head
	}
	for _, save := range y.held {
		if err := save(); err != nil {
			return y.r, err
		}
	}
	return y.r, s.SetSyncBase(ctx, headTarget(target), "head", head)
}

func headTarget(target string) string { return target + "#head" }

// gitHubBases returns the state of the last sync, unless the history of the
// remote no longer includes it: then the wiki was made again, and pages
// missing from it were not deleted by anyone.
func gitHubBases(ctx context.Context, s *store.Store, g *repo, target string) (bases map[string]store.SyncBase, warning string, err error) {
	bases, err = s.SyncBases(ctx, target)
	if err != nil || len(bases) == 0 {
		return bases, "", err
	}
	last, err := s.SyncBases(ctx, headTarget(target))
	if err != nil {
		return nil, "", err
	}
	if h, ok := last["head"]; !ok || g.contains(ctx, h.Content) {
		return bases, "", nil
	}
	for slug := range bases {
		if err := s.DeleteSyncBase(ctx, target, slug); err != nil {
			return nil, "", err
		}
	}
	return map[string]store.SyncBase{},
		"the history of the GitHub wiki was rewritten: syncing as if it were the first time, so pages that differ will be in conflict", nil
}

func newWikiLayout(ctx context.Context, s *store.Store, web string, bases map[string]store.SyncBase, pages map[string]*store.Page) (*wikiLayout, error) {
	known := map[string]bool{}
	for slug := range bases {
		known[slug] = true
	}
	for slug := range pages {
		known[slug] = true
	}
	l := &wikiLayout{web: web, known: sortedKeys(known)}
	list, err := s.ListPages(ctx, store.MemorySlug)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		if p.ReadOnly {
			l.memory = append(l.memory, p.Slug)
		}
	}
	return l, nil
}

// join adds the report of another attempt, whose changes to files replace
// the ones that could not be published.
func (r *Report) join(next *Report) {
	if next == nil {
		return
	}
	r.dropFiles()
	r.Changes = append(r.Changes, next.Changes...)
	r.Warnings, r.Unchanged, r.Pushed = next.Warnings, next.Unchanged, next.Pushed
	r.ImagesStored += next.ImagesStored
	r.ImagesSaved = next.ImagesSaved
}

// dropFiles forgets the changes to files.
func (r *Report) dropFiles() {
	var kept []Change
	for _, c := range r.Changes {
		if c.Kind == "page" {
			kept = append(kept, c)
		}
	}
	r.Changes, r.ImagesSaved = kept, 0
}

// lock stops two syncs from using the same clone. A lock left behind by a
// sync that was killed expires.
func lock(path string) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if fi, err := os.Stat(path); err == nil && time.Since(fi.ModTime()) > lockTimeout {
		_ = os.Remove(path)
	}
	fl, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("another sync with GitHub is running (if it is not, delete %s)", path)
	}
	if err != nil {
		return nil, err
	}
	_ = fl.Close()
	return func() { _ = os.Remove(path) }, nil
}
