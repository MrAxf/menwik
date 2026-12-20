package tui

import (
	"slices"
	"strings"

	"github.com/MrAxf/menwik/internal/store"
)

// treeItem is a row of the page tree: a page, or a folder that only exists
// because pages live under it.
type treeItem struct {
	Slug     string
	Label    string // last segment of the slug
	Depth    int
	Page     bool // false for folders without a page of their own
	Conflict bool
	ReadOnly bool
}

// buildTree turns the page list into indented tree rows: wiki pages first,
// sorted segment by segment, then the virtual Memory section. With
// conflictsOnly, only the pages in conflict (and their folders) are kept.
func buildTree(pages []store.PageSummary, conflictsOnly bool) []treeItem {
	var wiki, memory []store.PageSummary
	for _, p := range pages {
		if conflictsOnly && !p.Conflict {
			continue
		}
		if store.IsMemorySlug(p.Slug) {
			memory = append(memory, p)
		} else {
			wiki = append(wiki, p)
		}
	}
	bySegments := func(a, b store.PageSummary) int {
		return slices.Compare(strings.Split(a.Slug, "/"), strings.Split(b.Slug, "/"))
	}
	slices.SortFunc(wiki, bySegments)
	slices.SortFunc(memory, bySegments)

	var out []treeItem
	seen := map[string]bool{}
	for _, p := range append(wiki, memory...) {
		segs := strings.Split(p.Slug, "/")
		for i := 1; i < len(segs); i++ {
			parent := strings.Join(segs[:i], "/")
			if !seen[parent] {
				seen[parent] = true
				out = append(out, treeItem{Slug: parent, Label: segs[i-1], Depth: i - 1, ReadOnly: store.IsMemorySlug(parent)})
			}
		}
		seen[p.Slug] = true
		out = append(out, treeItem{
			Slug:     p.Slug,
			Label:    segs[len(segs)-1],
			Depth:    len(segs) - 1,
			Page:     true,
			Conflict: p.Conflict,
			ReadOnly: p.ReadOnly,
		})
	}
	return out
}

// folderOf returns the folder a new page next to slug would go in, with a
// trailing slash, or "" at the top level.
func folderOf(item treeItem) string {
	if !item.Page {
		return item.Slug + "/"
	}
	if i := strings.LastIndex(item.Slug, "/"); i >= 0 {
		return item.Slug[:i+1]
	}
	return ""
}
