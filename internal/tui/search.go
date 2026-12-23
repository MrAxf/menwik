package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/MrAxf/menwik/internal/store"
)

// searchDelay is how long the search waits after the last key press.
const searchDelay = 150 * time.Millisecond

const searchLimit = 30

type searchTickMsg struct{ seq int }

// search is the incremental full-text search over pages and notes.
type search struct {
	input   textinput.Model
	seq     int
	query   string
	results []store.SearchResult
	cursor  int
	err     error
}

func (m *model) openSearch() tea.Cmd {
	in := textinput.New()
	in.Prompt = "/ "
	in.Placeholder = "search pages and memory (word* for prefixes)"
	in.SetWidth(m.searchWidth() - 6)
	s := &search{input: in}
	m.overlay = s
	return s.input.Focus()
}

func (m *model) searchWidth() int { return max(30, min(100, m.width-8)) }

func (s *search) update(m *model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case searchTickMsg:
		if msg.seq == s.seq {
			s.run(m)
		}
		return nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			m.overlay = nil
			return nil
		case "enter":
			if s.cursor < len(s.results) {
				m.overlay = nil
				return m.openPage(s.results[s.cursor].Slug, true)
			}
			return nil
		case "up", "ctrl+p":
			s.cursor = max(0, s.cursor-1)
			return nil
		case "down", "ctrl+n":
			s.cursor = max(0, min(len(s.results)-1, s.cursor+1))
			return nil
		}
	}
	var cmd tea.Cmd
	s.input, cmd = s.input.Update(msg)
	if s.input.Value() == s.query {
		return cmd
	}
	s.query = s.input.Value()
	s.seq++
	seq := s.seq
	return tea.Batch(cmd, tea.Tick(searchDelay, func(time.Time) tea.Msg { return searchTickMsg{seq: seq} }))
}

func (s *search) run(m *model) {
	s.results, s.err = m.s.Search(m.ctx, s.query, store.SearchFilter{Limit: searchLimit})
	s.cursor = 0
}

func (s *search) view(m *model) string {
	w := m.searchWidth()
	lines := []string{s.input.View(), ""}
	room := max(1, (m.bodyHeight()-8)/2)
	switch {
	case s.err != nil:
		lines = append(lines, m.st.err.Render(s.err.Error()))
	case strings.TrimSpace(s.query) == "":
		lines = append(lines, m.st.dim.Render("type to search"))
	case len(s.results) == 0:
		lines = append(lines, m.st.dim.Render("no results"))
	}
	start := max(0, s.cursor-room+1)
	for i := start; i < len(s.results) && i < start+room; i++ {
		r := s.results[i]
		label := fmt.Sprintf("%-6s %s", r.Kind, r.Title)
		if r.Kind == store.KindPage {
			label += m.st.dim.Render("  " + r.Slug)
		} else {
			label += m.st.dim.Render(fmt.Sprintf("  #%d %s", r.MemoryID, r.MemoryType))
		}
		if i == s.cursor {
			label = m.st.selected.Render("> " + label)
		} else {
			label = "  " + label
		}
		lines = append(lines, label, "    "+highlightSnippet(m, r.Snippet))
	}
	lines = append(lines, "", m.st.dim.Render("↑/↓ select · enter open · esc close"))
	body := fit(strings.Join(lines, "\n"), w-4, len(lines))
	return m.st.dialog.Width(w).Render(body)
}

// highlightSnippet styles the [matched] terms of an FTS snippet.
func highlightSnippet(m *model, snippet string) string {
	snippet = strings.Join(strings.Fields(snippet), " ")
	var b strings.Builder
	for {
		open := strings.IndexByte(snippet, '[')
		if open < 0 {
			break
		}
		end := strings.IndexByte(snippet[open:], ']')
		if end < 0 {
			break
		}
		b.WriteString(m.st.dim.Render(snippet[:open]))
		b.WriteString(m.st.match.Render(snippet[open+1 : open+end]))
		snippet = snippet[open+end+1:]
	}
	b.WriteString(m.st.dim.Render(snippet))
	return b.String()
}
