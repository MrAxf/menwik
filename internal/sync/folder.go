// Package sync exchanges the wiki with a folder of Markdown files (export,
// import and two-way sync) and with a GitHub wiki.
package sync

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/MrAxf/menwik/internal/markdown"
	"github.com/MrAxf/menwik/internal/store"
)

// doc is a page in the form both sides are compared in: LF line breaks and
// images as assets/<name>.
type doc struct {
	title   string
	tags    []string
	content string
}

// text serializes d; two docs are equal if their texts are.
func (d *doc) text() (string, error) {
	return markdown.RenderDoc(markdown.Doc{Title: d.title, Tags: d.tags, Body: d.content})
}

func parseText(s string) (*doc, error) {
	d, err := markdown.ParseDoc([]byte(s))
	if err != nil {
		return nil, err
	}
	return &doc{title: d.Title, tags: d.Tags, content: d.Body}, nil
}

// pageDoc returns the form of a stored page that is comparable with the files
// of the folder.
func (f *folder) pageDoc(p *store.Page) *doc {
	d := pageDoc(p)
	d.content = f.layout.canon(d.content)
	return d
}

// pageDoc returns the comparable form of a stored page.
func pageDoc(p *store.Page) *doc {
	content := markdown.ReplaceImages(markdown.NormalizeNewlines(p.Content), func(im markdown.Image) string {
		if name, ok := markdown.AssetName(im.Dest); ok {
			return im.WithDest(assetDest(name))
		}
		return im.Raw
	})
	return &doc{title: p.Title, tags: p.Tags, content: content}
}

func assetDest(name string) string { return markdown.EscapeDest(markdown.AssetPrefix + name) }

// file is a Markdown file of the folder.
type file struct {
	path string // slash-separated, relative to the folder
	raw  []byte
	doc  *doc
	meta markdown.Doc // for the front matter keys menwik does not use
	// dests maps the assets the file shows to the destination it used.
	dests map[string]string
}

// folder is a directory of Markdown files. Nothing outside it is read or
// written, not even through symbolic links.
type folder struct {
	root     *os.Root
	layout   layout
	assets   *assets
	files    map[string]*file // by slug
	blocked  map[string]bool  // slugs whose file exists but cannot be used
	warnings []string
}

func openFolder(dir string, a *assets) (*folder, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &folder{root: root, layout: folderLayout{}, assets: a, files: map[string]*file{}, blocked: map[string]bool{}}, nil
}

func (f *folder) warn(format string, args ...any) {
	f.warnings = append(f.warnings, fmt.Sprintf(format, args...))
}

// pathSlug returns the slug of a Markdown file: its path without the
// extension, lowercased, without accents and with dashes for spaces.
func pathSlug(p string) (string, error) {
	p = strings.TrimSuffix(p, path.Ext(p))
	var b strings.Builder
	for _, r := range norm.NFD.String(p) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return store.NormalizeSlug(b.String())
}

// scan reads every Markdown file of the folder that is a page. Directories
// starting with a dot are ignored. Files that cannot be used block their
// slug, so that nobody takes them for deleted.
func (f *folder) scan() error {
	var paths []string
	err := fs.WalkDir(f.root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.EqualFold(path.Ext(p), ".md") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	found := map[string]string{}
	for _, n := range f.layout.identify(f, paths) {
		if other, ok := found[n.slug]; ok {
			f.warn("%s and %s: skipped, both are the page %s", other, n.path, n.slug)
			f.blocked[n.slug] = true
			continue
		}
		found[n.slug] = n.path
	}
	for _, slug := range sortedKeys(found) {
		if f.blocked[slug] {
			continue
		}
		fl, err := f.read(found[slug], slug)
		if err != nil {
			f.warn("%s: skipped: %v", found[slug], err)
			f.blocked[slug] = true
			continue
		}
		f.files[slug] = fl
	}
	return nil
}

func (f *folder) read(p, slug string) (*file, error) {
	raw, err := f.root.ReadFile(p)
	if err != nil {
		return nil, err
	}
	meta, err := f.layout.parse(p, raw)
	if err != nil {
		return nil, err
	}
	fl := &file{path: p, raw: raw, meta: meta, dests: map[string]string{}}
	title := meta.Title
	if title == "" {
		title = markdown.FirstHeading(meta.Body)
	}
	if title == "" {
		title = path.Base(slug)
	}
	fl.doc = &doc{title: title, tags: cleanTags(meta.Tags)}
	fl.doc.content = markdown.ReplaceImages(meta.Body, func(im markdown.Image) string {
		name, ok := f.imageAsset(p, im.Dest)
		if !ok {
			return im.Raw
		}
		if _, seen := fl.dests[name]; !seen {
			fl.dests[name] = im.Dest
		}
		return im.WithDest(assetDest(name))
	})
	return fl, nil
}

// cleanTags leaves tags the way the store does.
func cleanTags(tags []string) []string {
	var out []string
	for _, t := range tags {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// imageAsset returns the name of the asset for the image that the file at
// from shows as dest, or false to leave the reference as it is.
func (f *folder) imageAsset(from, dest string) (string, bool) {
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return "", false
	}
	p := path.Join(path.Dir(from), u.Path)
	if strings.HasPrefix(u.Path, "/") {
		p = strings.TrimPrefix(path.Clean(u.Path), "/")
	}
	if !fs.ValidPath(p) || p == "." {
		f.warn("%s: image %s is outside the folder, left as it is", from, dest)
		return "", false
	}
	data, err := f.root.ReadFile(p)
	if err != nil {
		// A reference to an asset survives a round trip without its file.
		if name, ok := markdown.AssetName(p); ok && errors.Is(err, fs.ErrNotExist) {
			if !f.assets.has(name) {
				f.warn("%s: image %s not found", from, dest)
			}
			return name, true
		}
		f.warn("%s: image %s cannot be read, left as it is", from, dest)
		return "", false
	}
	return f.assets.nameFor(path.Base(p), data), true
}

// errChanged is returned when a file is not as it was when it was scanned.
var errChanged = errors.New("the file changed meanwhile")

// render returns the content for the file p of the page slug. old is the
// current file, or nil. The images it needs are written to the folder.
func (f *folder) render(p, slug string, d *doc, old *file) ([]byte, error) {
	out := markdown.Doc{Title: d.title, Tags: d.tags}
	if old != nil {
		out.Meta = old.meta.Meta
	}
	var failed error
	out.Body = markdown.ReplaceImages(d.content, func(im markdown.Image) string {
		name, ok := markdown.AssetName(im.Dest)
		if !ok || failed != nil {
			return im.Raw
		}
		if old != nil {
			if dest, ok := old.dests[name]; ok {
				if strings.ContainsAny(dest, " ()") {
					dest = "<" + dest + ">"
				}
				return im.WithDest(dest)
			}
		}
		at, err := f.placeAsset(name)
		if errors.Is(err, store.ErrNotFound) {
			f.warn("%s: image %s is not stored", p, name)
		} else if err != nil {
			failed = fmt.Errorf("image %s: %w", name, err)
			return im.Raw
		}
		return im.WithDest(strings.Repeat("../", strings.Count(p, "/")) + markdown.EscapeDest(at))
	})
	if failed != nil {
		return nil, failed
	}
	s, err := f.layout.format(slug, out)
	if err != nil {
		return nil, err
	}
	if old != nil && bytes.Contains(old.raw, []byte("\r\n")) {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return []byte(s), nil
}

// placeAsset makes sure the folder holds the asset and returns its path. A
// different picture that already has its name is not overwritten.
func (f *folder) placeAsset(name string) (string, error) {
	if p, ok := f.assets.placed[name]; ok {
		return p, nil
	}
	data, err := f.assets.load(name)
	if err != nil {
		return markdown.AssetPrefix + name, err
	}
	for i := 1; ; i++ {
		p := markdown.AssetPrefix + numbered(name, i)
		cur, err := f.root.ReadFile(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := f.write(p, data); err != nil {
				return "", err
			}
			f.assets.written++
		case err != nil:
			return "", err
		case !bytes.Equal(cur, data):
			continue
		}
		f.assets.placed[name] = p
		return p, nil
	}
}

// unchanged checks that the file at p is still old, or still missing if old
// is nil.
func (f *folder) unchanged(p string, old *file) error {
	cur, err := f.root.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		if old == nil {
			return nil
		}
		return errChanged
	}
	if err != nil {
		return err
	}
	if old == nil || !bytes.Equal(cur, old.raw) {
		return errChanged
	}
	return nil
}

// write replaces the file at p in one step, creating its directories.
func (f *folder) write(p string, data []byte) error {
	if dir := path.Dir(p); dir != "." {
		if err := f.root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path.Join(path.Dir(p), ".menwik-"+path.Base(p)+".tmp")
	if err := f.root.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := f.root.Rename(tmp, p); err != nil {
		_ = f.root.Remove(tmp)
		return err
	}
	return nil
}

// remove deletes the file at p and the directories it leaves empty.
func (f *folder) remove(p string) error {
	if err := f.root.Remove(p); err != nil {
		return err
	}
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		if f.root.Remove(dir) != nil {
			break // not empty
		}
	}
	return nil
}
