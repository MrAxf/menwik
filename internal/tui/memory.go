package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/MrAxf/menwik/internal/store"
)

// memoryScreen lists the goals next to the rendered page of the selected
// one. Row 0 is the memory index, which also holds the notes without a goal.
type memoryScreen struct {
	goals  []store.Goal
	cursor int
	page   *store.Page

	vp     viewport.Model
	md     markdownRenderer
	width  int
	height int
}

func newMemoryScreen() memoryScreen { return memoryScreen{vp: viewport.New()} }

// goal returns the selected goal, or nil on the index row.
func (ms *memoryScreen) goal() *store.Goal {
	if ms.cursor == 0 || ms.cursor > len(ms.goals) {
		return nil
	}
	return &ms.goals[ms.cursor-1]
}

// load reads the goals and the page of the selected row, keeping the
// selection on the same goal.
func (ms *memoryScreen) load(m *model) error {
	current := ""
	if g := ms.goal(); g != nil {
		current = g.Slug
	}
	goals, err := m.s.ListGoals(m.ctx, "")
	if err != nil {
		return err
	}
	ms.goals = goals
	ms.cursor = min(ms.cursor, len(goals))
	for i, g := range goals {
		if g.Slug == current {
			ms.cursor = i + 1
		}
	}
	return ms.loadPage(m)
}

func (ms *memoryScreen) loadPage(m *model) error {
	slug := store.MemorySlug
	if g := ms.goal(); g != nil {
		slug = store.GoalPageSlug(g.Slug)
	}
	p, err := m.s.GetPage(m.ctx, slug)
	if err != nil {
		return err
	}
	if ms.page == nil || ms.page.Slug != p.Slug {
		ms.vp.GotoTop()
	}
	ms.page = p
	ms.render(m)
	return nil
}

func (ms *memoryScreen) setSize(_ *model, w, h int) {
	ms.width, ms.height = w, h
	ms.vp.SetWidth(max(1, w))
	ms.vp.SetHeight(max(1, h))
}

func (ms *memoryScreen) render(m *model) {
	if ms.page == nil {
		return
	}
	yoff := ms.vp.YOffset()
	ms.vp.SetContent(ms.md.render(ms.page.Content, ms.width, m.dark))
	ms.vp.SetYOffset(yoff)
}

var statusMarks = map[store.GoalStatus]string{
	store.GoalOpen:      "○",
	store.GoalDone:      "✓",
	store.GoalAbandoned: "✗",
}

func (ms *memoryScreen) view(m *model, leftW, rightW, h int) string {
	lines := []string{m.st.title.Render("Goals"), ""}
	rows := []string{"Memory index"}
	for _, g := range ms.goals {
		rows = append(rows, statusMarks[g.Status]+" "+g.Slug)
	}
	for i, r := range rows {
		switch {
		case i == ms.cursor:
			r = m.st.selected.Render(" " + r)
		case i > 0 && ms.goals[i-1].Status != store.GoalOpen:
			r = m.st.dim.Render(" " + r)
		default:
			r = " " + r
		}
		lines = append(lines, r)
	}
	if len(ms.goals) == 0 {
		lines = append(lines, "", m.st.dim.Render(" no goals: press n"))
	}
	left := box(m.st.paneFocused, strings.Join(lines, "\n"), leftW, h)
	right := box(m.st.pane, ms.vp.View(), rightW, h)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m *model) openMemory() {
	if err := m.memory.load(m); err != nil {
		m.setError(err)
		return
	}
	m.screen = screenMemory
}

func (m *model) closeMemory() {
	m.screen = screenWiki
	if err := m.loadPages(); err != nil {
		m.setError(err)
	}
	m.showSelected()
}

func (m *model) memoryKey(k tea.KeyPressMsg) tea.Cmd {
	ms := &m.memory
	keys := m.keys
	switch {
	case key.Matches(k, keys.Quit):
		return tea.Quit
	case key.Matches(k, keys.Help):
		m.help.ShowAll = !m.help.ShowAll
		m.layout()
	case key.Matches(k, keys.Close), key.Matches(k, keys.Memory):
		m.closeMemory()
	case key.Matches(k, keys.Search):
		return m.openSearch()
	case key.Matches(k, keys.Up), key.Matches(k, keys.Down):
		prev := ms.cursor
		if key.Matches(k, keys.Up) {
			ms.cursor = max(0, ms.cursor-1)
		} else {
			ms.cursor = min(len(ms.goals), ms.cursor+1)
		}
		if ms.cursor != prev {
			if err := ms.loadPage(m); err != nil {
				m.setError(err)
			}
		}
	case key.Matches(k, keys.PageUp):
		ms.vp.PageUp()
	case key.Matches(k, keys.PageDown):
		ms.vp.PageDown()
	case key.Matches(k, keys.Status):
		m.cycleGoalStatus()
	case key.Matches(k, keys.AddNote):
		goal := ""
		if g := ms.goal(); g != nil {
			goal = g.Slug
		}
		f := newNoteForm(goal, m.dark)
		m.overlay = f
		return f.focus(1)
	case key.Matches(k, keys.NewGoal):
		f := newGoalForm()
		m.overlay = f
		return f.focus(0)
	}
	return nil
}

func (m *model) cycleGoalStatus() {
	g := m.memory.goal()
	if g == nil {
		m.setError(fmt.Errorf("select a goal to change its status"))
		return
	}
	next := store.GoalStatuses[0]
	for i, st := range store.GoalStatuses {
		if st == g.Status {
			next = store.GoalStatuses[(i+1)%len(store.GoalStatuses)]
		}
	}
	if _, err := m.s.SetGoalStatus(m.ctx, g.Slug, next); err != nil {
		m.setError(err)
		return
	}
	slug := g.Slug
	if err := m.memory.load(m); err != nil {
		m.setError(err)
		return
	}
	m.setStatus("goal %s is now %s", slug, next)
}

// noteForm adds a note to the shared memory.
type noteForm struct {
	goal    string
	typ     int
	content textarea.Model
	tags    textinput.Model
	field   int // 0 type, 1 content, 2 tags
	err     error
}

func newNoteForm(goal string, dark bool) *noteForm {
	f := &noteForm{goal: goal, content: textarea.New(), tags: textinput.New()}
	f.content.ShowLineNumbers = false
	f.content.SetStyles(textarea.DefaultStyles(dark))
	f.content.SetWidth(dialogWidth - 4)
	f.content.SetHeight(6)
	f.tags.Prompt = "Tags: "
	f.tags.SetWidth(dialogWidth - 12)
	return f
}

func (f *noteForm) focus(field int) tea.Cmd {
	f.field = (field + 3) % 3
	f.content.Blur()
	f.tags.Blur()
	switch f.field {
	case 1:
		return f.content.Focus()
	case 2:
		return f.tags.Focus()
	}
	return nil
}

func (f *noteForm) update(m *model, msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(k, m.keys.Cancel):
			m.overlay = nil
			return nil
		case key.Matches(k, m.keys.Save):
			return f.submit(m)
		case key.Matches(k, m.keys.NextField):
			return f.focus(f.field + 1)
		case key.Matches(k, m.keys.PrevField):
			return f.focus(f.field - 1)
		case f.field == 0 && key.Matches(k, m.keys.PrevType):
			f.typ = (f.typ + len(store.MemoryTypes) - 1) % len(store.MemoryTypes)
			return nil
		case f.field == 0 && (key.Matches(k, m.keys.NextType) || k.String() == "space"):
			f.typ = (f.typ + 1) % len(store.MemoryTypes)
			return nil
		}
	}
	var cmd tea.Cmd
	switch f.field {
	case 1:
		f.content, cmd = f.content.Update(msg)
	case 2:
		f.tags, cmd = f.tags.Update(msg)
	}
	return cmd
}

func (f *noteForm) submit(m *model) tea.Cmd {
	mem, err := m.s.AddMemory(m.ctx, store.MemoryInput{
		Goal:    f.goal,
		Type:    store.MemoryTypes[f.typ],
		Content: f.content.Value(),
		Tags:    strings.Fields(strings.ReplaceAll(f.tags.Value(), ",", " ")),
		Agent:   m.opts.Author,
	})
	if err != nil {
		f.err = err
		return nil
	}
	m.overlay = nil
	if err := m.memory.load(m); err != nil {
		m.setError(err)
		return nil
	}
	m.setStatus("added note #%d (%s)", mem.ID, mem.Type)
	return nil
}

func (f *noteForm) view(m *model) string {
	where := "without a goal"
	if f.goal != "" {
		where = "to goal " + f.goal
	}
	var types []string
	for i, t := range store.MemoryTypes {
		s := string(t)
		if i == f.typ {
			s = m.st.selected.Render(" " + s + " ")
		} else {
			s = " " + s + " "
		}
		types = append(types, s)
	}
	typeLine := "Type: " + strings.Join(types, "")
	if f.field == 0 {
		typeLine = m.st.accent.Render("> ") + typeLine + m.st.dim.Render("  ←/→")
	} else {
		typeLine = "  " + typeLine
	}
	lines := []string{
		m.st.title.Render("Add note " + where), "",
		typeLine, "",
		f.content.View(), "",
		f.tags.View(),
	}
	if f.err != nil {
		lines = append(lines, "", m.st.err.Render(f.err.Error()))
	}
	lines = append(lines, "", m.st.dim.Render("tab next field · ctrl+s save · esc cancel"))
	return m.st.dialog.Width(dialogWidth).Render(strings.Join(lines, "\n"))
}

// goalForm creates a goal.
type goalForm struct {
	inputs []textinput.Model // slug, title, description
	field  int
	err    error
}

func newGoalForm() *goalForm {
	f := &goalForm{}
	for _, p := range []string{"Slug:        ", "Title:       ", "Description: "} {
		in := textinput.New()
		in.Prompt = p
		in.SetWidth(dialogWidth - 4 - len(p))
		f.inputs = append(f.inputs, in)
	}
	return f
}

func (f *goalForm) focus(field int) tea.Cmd {
	f.field = (field + len(f.inputs)) % len(f.inputs)
	for i := range f.inputs {
		f.inputs[i].Blur()
	}
	return f.inputs[f.field].Focus()
}

func (f *goalForm) update(m *model, msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(k, m.keys.Cancel):
			m.overlay = nil
			return nil
		case key.Matches(k, m.keys.Save):
			return f.submit(m)
		case k.String() == "enter":
			if f.field == len(f.inputs)-1 {
				return f.submit(m)
			}
			return f.focus(f.field + 1)
		case key.Matches(k, m.keys.NextField):
			return f.focus(f.field + 1)
		case key.Matches(k, m.keys.PrevField):
			return f.focus(f.field - 1)
		}
	}
	var cmd tea.Cmd
	f.inputs[f.field], cmd = f.inputs[f.field].Update(msg)
	return cmd
}

func (f *goalForm) submit(m *model) tea.Cmd {
	g, err := m.s.CreateGoal(m.ctx, store.GoalInput{
		Slug:        f.inputs[0].Value(),
		Title:       f.inputs[1].Value(),
		Description: f.inputs[2].Value(),
		Author:      m.opts.Author,
	})
	if err != nil {
		f.err = err
		return nil
	}
	m.overlay = nil
	if err := m.memory.load(m); err != nil {
		m.setError(err)
		return nil
	}
	for i, x := range m.memory.goals {
		if x.Slug == g.Slug {
			m.memory.cursor = i + 1
		}
	}
	if err := m.memory.loadPage(m); err != nil {
		m.setError(err)
	}
	m.setStatus("created goal %s", g.Slug)
	return nil
}

func (f *goalForm) view(m *model) string {
	lines := []string{m.st.title.Render("New goal"), ""}
	for _, in := range f.inputs {
		lines = append(lines, in.View())
	}
	if f.err != nil {
		lines = append(lines, "", m.st.err.Render(f.err.Error()))
	}
	lines = append(lines, "", m.st.dim.Render("enter next/save · ctrl+s save · esc cancel"))
	return m.st.dialog.Width(dialogWidth).Render(strings.Join(lines, "\n"))
}
