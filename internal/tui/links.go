package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/MrAxf/menwik/internal/markdown"
)

// linkEntry is a page the links picker can open.
type linkEntry struct {
	slug     string
	exists   bool
	incoming bool // a backlink rather than a link of the page
}

// linksPicker lists the [[links]] of the current page and its backlinks.
type linksPicker struct {
	entries []linkEntry
	cursor  int
}

func (m *model) openLinks() {
	p, ok := m.currentPage(false)
	if !ok {
		return
	}
	lp := &linksPicker{}
	for _, slug := range markdown.ExtractLinks(p.Content) {
		_, err := m.s.GetPage(m.ctx, slug)
		lp.entries = append(lp.entries, linkEntry{slug: slug, exists: err == nil})
	}
	for _, r := range m.viewer.backlinks {
		lp.entries = append(lp.entries, linkEntry{slug: r.Slug, exists: true, incoming: true})
	}
	if len(lp.entries) == 0 {
		m.setStatus("%s has no links or backlinks", p.Slug)
		return
	}
	m.overlay = lp
}

func (lp *linksPicker) update(m *model, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch k.String() {
	case "esc", "l", "q":
		m.overlay = nil
	case "up", "k":
		lp.cursor = max(0, lp.cursor-1)
	case "down", "j":
		lp.cursor = min(len(lp.entries)-1, lp.cursor+1)
	case "enter":
		m.overlay = nil
		return m.openPage(lp.entries[lp.cursor].slug, true)
	}
	return nil
}

func (lp *linksPicker) view(m *model) string {
	var lines []string
	section := ""
	for i, e := range lp.entries {
		want := "Links"
		if e.incoming {
			want = "Backlinks"
		}
		if want != section {
			if section != "" {
				lines = append(lines, "")
			}
			lines = append(lines, m.st.title.Render(want))
			section = want
		}
		label := e.slug
		if !e.exists {
			label += m.st.dim.Render("  (missing: enter to create)")
		}
		if i == lp.cursor {
			label = m.st.selected.Render("> "+e.slug) + strings.TrimPrefix(label, e.slug)
		} else {
			label = "  " + label
		}
		lines = append(lines, label)
	}
	lines = append(lines, "", m.st.dim.Render("↑/↓ select · enter open · esc close"))
	return m.st.dialog.Width(dialogWidth).Render(strings.Join(lines, "\n"))
}
