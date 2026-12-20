package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MrAxf/menwik/internal/store"
)

func TestBuildTree(t *testing.T) {
	pages := []store.PageSummary{
		{Slug: "memory", ReadOnly: true},
		{Slug: "arch-notes"},
		{Slug: "arch/storage", Conflict: true},
		{Slug: "memory/release", ReadOnly: true},
		{Slug: "home"},
		{Slug: "arch/tui/keys"},
		{Slug: "zeta"},
	}
	render := func(items []treeItem) string {
		var b strings.Builder
		for _, it := range items {
			flags := ""
			if !it.Page {
				flags += " dir"
			}
			if it.Conflict {
				flags += " !"
			}
			if it.ReadOnly {
				flags += " ro"
			}
			fmt.Fprintf(&b, "%s%s%s\n", strings.Repeat("  ", it.Depth), it.Label, flags)
		}
		return b.String()
	}
	want := `arch dir
  storage !
  tui dir
    keys
arch-notes
home
zeta
memory ro
  release ro
`
	if got := render(buildTree(pages, false)); got != want {
		t.Errorf("tree:\n%s\nwant:\n%s", got, want)
	}
	wantConflicts := "arch dir\n  storage !\n"
	if got := render(buildTree(pages, true)); got != wantConflicts {
		t.Errorf("conflicts only:\n%s\nwant:\n%s", got, wantConflicts)
	}
}

func TestFolderOf(t *testing.T) {
	for _, tt := range []struct {
		item treeItem
		want string
	}{
		{treeItem{Slug: "home", Page: true}, ""},
		{treeItem{Slug: "arch/storage", Page: true}, "arch/"},
		{treeItem{Slug: "arch"}, "arch/"},
	} {
		if got := folderOf(tt.item); got != tt.want {
			t.Errorf("folderOf(%q) = %q, want %q", tt.item.Slug, got, tt.want)
		}
	}
}
