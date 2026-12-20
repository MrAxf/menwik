package tui

import (
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/MrAxf/menwik/internal/store"
)

// reloadInterval is how often the TUI checks for writes from other
// processes (agents through the MCP server, the CLI, another TUI).
const reloadInterval = 2 * time.Second

type reloadTickMsg struct{}

func reloadTick() tea.Cmd {
	return tea.Tick(reloadInterval, func(time.Time) tea.Msg { return reloadTickMsg{} })
}

// checkReload reloads what is on screen when the database changed.
func (m *model) checkReload() {
	if m.watcher == nil {
		return
	}
	changed, err := m.watcher.Changed(m.ctx)
	if err != nil {
		m.setError(err)
		return
	}
	if changed {
		m.reloadAll()
	}
}

// reloadAll rereads the tree, the page in the viewer and the memory screen.
// An open editor is left alone: if its page moved on, the status bar says so
// and saving will report the conflict.
func (m *model) reloadAll() {
	if err := m.loadPages(); err != nil {
		m.setError(err)
		return
	}
	if slug := m.viewer.slug(); slug != "" {
		err := m.viewer.load(m, slug)
		switch {
		case errors.Is(err, store.ErrNotFound):
			m.setStatus("%s was deleted or renamed elsewhere", slug)
			m.showSelected()
		case err != nil:
			m.setError(err)
		default:
			m.viewer.render(m)
		}
	} else {
		m.showSelected()
	}
	if m.screen == screenMemory {
		if err := m.memory.load(m); err != nil {
			m.setError(err)
		}
	}
	if e := m.editor; e != nil && e.version > 0 {
		if p, err := m.s.GetPage(m.ctx, e.slug); err == nil && p.Version != e.version {
			by := p.UpdatedBy
			if by == "" {
				by = "someone"
			}
			m.setStatus("%s changed while you edit: now v%d by %s; saving will ask what to do", e.slug, p.Version, by)
		}
	}
}
