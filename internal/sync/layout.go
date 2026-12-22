package sync

import (
	"github.com/MrAxf/menwik/internal/markdown"
	"github.com/MrAxf/menwik/internal/store"
)

// layout says how pages are laid out as files.
type layout interface {
	// identify returns the slug of every Markdown file that is a page.
	identify(f *folder, paths []string) []named
	// path returns the file for a page that has none.
	path(slug string) string
	// parse splits a file, with its links as [[slug]].
	parse(p string, raw []byte) (markdown.Doc, error)
	// format is the inverse of parse.
	format(slug string, d markdown.Doc) (string, error)
	// canon returns the content of a page as parse would return it after
	// format.
	canon(content string) string
}

// named is a file with the slug of its page.
type named struct{ path, slug string }

// folderLayout keeps the page a/b in a/b.md, with YAML front matter.
type folderLayout struct{}

func (folderLayout) identify(f *folder, paths []string) []named {
	var out []named
	for _, p := range paths {
		slug, err := pathSlug(p)
		if err != nil {
			f.warn("%s: skipped, its name does not make a valid slug", p)
			continue
		}
		if !store.IsMemorySlug(slug) {
			out = append(out, named{p, slug})
		}
	}
	return out
}

func (folderLayout) path(slug string) string { return slug + ".md" }

func (folderLayout) parse(_ string, raw []byte) (markdown.Doc, error) {
	return markdown.ParseDoc(raw)
}

func (folderLayout) format(_ string, d markdown.Doc) (string, error) { return markdown.RenderDoc(d) }

func (folderLayout) canon(content string) string { return content }
