// Package tui is menwik's terminal interface: a page tree next to a rendered
// view of the selected page, with search, editing, link navigation and the
// shared memory.
package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/MrAxf/menwik/internal/store"
)

// Options configures the TUI.
type Options struct {
	// Author is recorded as updated_by on pages and as the agent of notes.
	Author string
	// Editor is the external editor command; empty means $VISUAL, then
	// $EDITOR, then notepad on Windows or vi elsewhere.
	Editor string
	// Name is shown in the status bar, usually the project directory.
	Name string
	// ImageProtocol forces how images are drawn; the zero value detects what
	// the terminal supports.
	ImageProtocol tea.ImageProtocol
}

// Run opens the TUI on s and blocks until the user quits.
func Run(s *store.Store, opts Options) error {
	m, err := newModel(context.Background(), s, opts)
	if err != nil {
		return err
	}
	defer m.close()
	var popts []tea.ProgramOption
	if opts.ImageProtocol != tea.ImageProtocolAuto {
		popts = append(popts, tea.WithImageProtocol(opts.ImageProtocol))
	}
	_, err = tea.NewProgram(m, popts...).Run()
	return err
}

type screen int

const (
	screenWiki screen = iota
	screenEditor
	screenMemory
)

type focus int

const (
	focusTree focus = iota
	focusViewer
)

// overlay is a dialog drawn over the current screen that takes every key
// while it is open.
type overlay interface {
	update(m *model, msg tea.Msg) tea.Cmd
	view(m *model) string
}

type model struct {
	ctx     context.Context
	s       *store.Store
	opts    Options
	watcher *store.Watcher

	keys   keyMap
	st     styles
	dark   bool
	help   help.Model
	width  int
	height int

	screen screen
	focus  focus

	pages         []store.PageSummary
	items         []treeItem
	cursor        int
	treeOffset    int
	conflictsOnly bool

	viewer  viewer
	history []string

	editor   *editor
	external *externalEdit
	memory   memoryScreen
	overlay  overlay

	status    string
	statusErr bool

	// imageSupport is how the terminal draws images, once it told.
	imageSupport *tea.ImageSupportMsg
}

func newModel(ctx context.Context, s *store.Store, opts Options) (*model, error) {
	if strings.TrimSpace(opts.Author) == "" {
		opts.Author = "tui"
	}
	m := &model{
		ctx:    ctx,
		s:      s,
		opts:   opts,
		keys:   newKeyMap(),
		dark:   true,
		help:   help.New(),
		width:  80,
		height: 24,
	}
	m.setStyles(true)
	m.viewer = newViewer()
	m.memory = newMemoryScreen()
	w, err := s.NewWatcher(ctx)
	if err != nil {
		return nil, err
	}
	m.watcher = w
	if err := m.loadPages(); err != nil {
		m.close()
		return nil, err
	}
	m.showSelected()
	m.layout()
	return m, nil
}

func (m *model) close() {
	if m.watcher != nil {
		_ = m.watcher.Close()
		m.watcher = nil
	}
}

func (m *model) setStyles(dark bool) {
	m.dark = dark
	m.st = newStyles(dark)
	m.help.Styles = help.DefaultStyles(dark)
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tea.RequestImageSupport, reloadTick())
}

func (m *model) setStatus(format string, args ...any) {
	m.status, m.statusErr = fmt.Sprintf(format, args...), false
}

func (m *model) setError(err error) {
	m.status, m.statusErr = err.Error(), true
}

// Update routes a message to the open overlay, the editor or the current
// screen.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil
	case tea.BackgroundColorMsg:
		m.setStyles(msg.IsDark())
		m.viewer.render(m)
		m.memory.render(m)
		return m, nil
	case reloadTickMsg:
		m.checkReload()
		return m, reloadTick()
	case externalDoneMsg:
		return m, m.externalDone(msg)
	case tea.ImageSupportMsg:
		m.imageSupport = &msg
		return m, nil
	}
	if m.overlay != nil {
		return m, m.overlay.update(m, msg)
	}
	if k, ok := msg.(tea.KeyPressMsg); ok {
		return m, m.handleKey(k)
	}
	if m.screen == screenEditor && m.editor != nil {
		return m, m.editor.update(msg)
	}
	return m, nil
}

func (m *model) handleKey(k tea.KeyPressMsg) tea.Cmd {
	switch m.screen {
	case screenEditor:
		return m.editorKey(k)
	case screenMemory:
		return m.memoryKey(k)
	}
	return m.wikiKey(k)
}

func (m *model) wikiKey(k tea.KeyPressMsg) tea.Cmd {
	keys := m.keys
	switch {
	case key.Matches(k, keys.Quit):
		return tea.Quit
	case key.Matches(k, keys.Help):
		m.help.ShowAll = !m.help.ShowAll
		m.layout()
	case key.Matches(k, keys.Focus):
		if m.focus == focusTree {
			m.focus = focusViewer
		} else {
			m.focus = focusTree
		}
	case key.Matches(k, keys.Open):
		m.focus = focusViewer
	case key.Matches(k, keys.Back):
		m.goBack()
	case key.Matches(k, keys.Search):
		return m.openSearch()
	case key.Matches(k, keys.Links):
		m.openLinks()
	case key.Matches(k, keys.New):
		return m.promptNewPage()
	case key.Matches(k, keys.Edit):
		return m.editCurrent()
	case key.Matches(k, keys.ExtEdit):
		return m.editCurrentExternal()
	case key.Matches(k, keys.Rename):
		return m.promptRename()
	case key.Matches(k, keys.Delete):
		m.confirmDelete()
	case key.Matches(k, keys.Conflicts):
		m.toggleConflicts()
	case key.Matches(k, keys.Memory):
		m.openMemory()
	case key.Matches(k, keys.Images):
		m.openImages()
	case key.Matches(k, keys.AddImage):
		return m.promptAddImage()
	default:
		if m.focus == focusViewer {
			m.viewer.scroll(k, keys)
		} else {
			m.moveCursor(k)
		}
	}
	return nil
}

func (m *model) moveCursor(k tea.KeyPressMsg) {
	prev := m.cursor
	page := max(1, m.bodyHeight()-2)
	switch {
	case key.Matches(k, m.keys.Up):
		m.cursor--
	case key.Matches(k, m.keys.Down):
		m.cursor++
	case key.Matches(k, m.keys.PageUp):
		m.cursor -= page
	case key.Matches(k, m.keys.PageDown):
		m.cursor += page
	case key.Matches(k, m.keys.Top):
		m.cursor = 0
	case key.Matches(k, m.keys.Bottom):
		m.cursor = len(m.items) - 1
	}
	m.cursor = max(0, min(m.cursor, len(m.items)-1))
	if m.cursor != prev {
		m.showSelected()
	}
}

// loadPages reads the page list and rebuilds the tree, keeping the cursor on
// the same slug when it still exists.
func (m *model) loadPages() error {
	pages, err := m.s.ListPages(m.ctx, "")
	if err != nil {
		return err
	}
	m.pages = pages
	m.rebuildTree()
	return nil
}

func (m *model) rebuildTree() {
	current := ""
	if it, ok := m.selected(); ok {
		current = it.Slug
	}
	m.items = buildTree(m.pages, m.conflictsOnly)
	m.cursor = max(0, min(m.cursor, len(m.items)-1))
	if current != "" {
		m.selectSlug(current)
	}
}

func (m *model) selected() (treeItem, bool) {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return treeItem{}, false
	}
	return m.items[m.cursor], true
}

// selectSlug moves the tree cursor to slug and reports whether it is listed.
func (m *model) selectSlug(slug string) bool {
	for i, it := range m.items {
		if it.Slug == slug {
			m.cursor = i
			return true
		}
	}
	return false
}

// showSelected shows the selected tree row in the viewer.
func (m *model) showSelected() {
	it, ok := m.selected()
	switch {
	case !ok:
		m.viewer.clear()
		m.viewer.empty = true
	case it.Page:
		if err := m.viewer.load(m, it.Slug); err != nil {
			m.setError(err)
		}
	default:
		m.viewer.showFolder(it.Slug, m.pages)
	}
	m.viewer.render(m)
}

// openPage shows slug in the viewer, selecting it in the tree. A missing
// page offers to create it.
func (m *model) openPage(slug string, remember bool) tea.Cmd {
	n, err := store.NormalizeSlug(slug)
	if err != nil {
		m.setError(err)
		return nil
	}
	prev := m.viewer.slug()
	if _, err := m.s.GetPage(m.ctx, n); errors.Is(err, store.ErrNotFound) {
		m.overlay = newConfirm(fmt.Sprintf("Page %q does not exist. Create it?", n), func(m *model) tea.Cmd {
			return m.startEditor(n, nil)
		})
		return nil
	} else if err != nil {
		m.setError(err)
		return nil
	}
	if m.screen == screenMemory {
		m.screen = screenWiki
		if err := m.loadPages(); err != nil {
			m.setError(err)
		}
	}
	if m.conflictsOnly && !m.selectSlug(n) {
		m.conflictsOnly = false
		m.rebuildTree()
	}
	m.selectSlug(n)
	if err := m.viewer.load(m, n); err != nil {
		m.setError(err)
		return nil
	}
	m.viewer.render(m)
	if remember && prev != "" && prev != n {
		m.history = append(m.history, prev)
	}
	return nil
}

func (m *model) goBack() {
	if len(m.history) == 0 {
		m.setStatus("no previous page")
		return
	}
	slug := m.history[len(m.history)-1]
	m.history = m.history[:len(m.history)-1]
	m.openPage(slug, false)
}

func (m *model) toggleConflicts() {
	m.conflictsOnly = !m.conflictsOnly
	m.rebuildTree()
	if m.conflictsOnly {
		m.setStatus("showing pages in conflict (%d)", len(m.items))
	} else {
		m.setStatus("showing all pages")
	}
	m.showSelected()
}

// currentPage returns the page in the viewer, or reports why there is none
// that can be changed.
func (m *model) currentPage(write bool) (*store.Page, bool) {
	p := m.viewer.page
	if p == nil {
		m.setError(errors.New("select a page first"))
		return nil, false
	}
	if write && p.ReadOnly {
		m.setError(fmt.Errorf("%s is read-only: the memory section is generated from goals and notes", p.Slug))
		return nil, false
	}
	return p, true
}

func (m *model) promptNewPage() tea.Cmd {
	prefix := ""
	if it, ok := m.selected(); ok && !it.ReadOnly {
		prefix = folderOf(it)
	}
	p := newPrompt("New page slug", prefix, func(m *model, v string) tea.Cmd {
		slug, err := store.NormalizeSlug(v)
		if err != nil {
			m.setError(err)
			return nil
		}
		if store.IsMemorySlug(slug) {
			m.setError(fmt.Errorf("%q is reserved for the memory section", slug))
			return nil
		}
		if _, err := m.s.GetPage(m.ctx, slug); err == nil {
			m.setError(fmt.Errorf("page %q already exists", slug))
			return nil
		}
		return m.startEditor(slug, nil)
	})
	m.overlay = p
	return p.input.Focus()
}

func (m *model) promptRename() tea.Cmd {
	p, ok := m.currentPage(true)
	if !ok {
		return nil
	}
	from := p.Slug
	d := newPrompt(fmt.Sprintf("Rename %s to", from), from, func(m *model, v string) tea.Cmd {
		page, touched, err := m.s.RenamePage(m.ctx, from, v, m.opts.Author)
		if err != nil {
			m.setError(err)
			return nil
		}
		for i, h := range m.history {
			if h == from {
				m.history[i] = page.Slug
			}
		}
		if err := m.loadPages(); err != nil {
			m.setError(err)
			return nil
		}
		m.openPage(page.Slug, false)
		m.setStatus("renamed %s to %s; links updated in %d page(s)", from, page.Slug, len(touched))
		return nil
	})
	m.overlay = d
	return d.input.Focus()
}

func (m *model) confirmDelete() {
	p, ok := m.currentPage(true)
	if !ok {
		return
	}
	slug := p.Slug
	m.overlay = newConfirm(fmt.Sprintf("Delete page %q? This cannot be undone.", slug), func(m *model) tea.Cmd {
		if err := m.s.DeletePage(m.ctx, slug); err != nil {
			m.setError(err)
			return nil
		}
		if err := m.loadPages(); err != nil {
			m.setError(err)
			return nil
		}
		m.showSelected()
		m.setStatus("deleted %s", slug)
		return nil
	})
}

// bodyHeight is the height left for the panes after the help and status
// lines.
func (m *model) bodyHeight() int {
	return max(3, m.height-1-lipgloss.Height(m.helpView()))
}

func (m *model) treeWidth() int {
	return max(20, min(40, m.width/3))
}

func (m *model) layout() {
	m.help.SetWidth(m.width)
	h := m.bodyHeight()
	m.viewer.setSize(m.width-m.treeWidth()-2, h-2)
	if m.editor != nil {
		m.editor.setSize(m.width-2, h-2)
	}
	m.memory.setSize(m, m.width-m.treeWidth()-2, h-2)
	m.viewer.render(m)
	m.memory.render(m)
}

func (m *model) helpBindings() ([]key.Binding, [][]key.Binding) {
	k := m.keys
	switch m.screen {
	case screenEditor:
		short := []key.Binding{k.Save, k.NextField, k.EditorExt, k.InsertImage, k.Cancel}
		return short, [][]key.Binding{short}
	case screenMemory:
		short := []key.Binding{k.Up, k.Down, k.AddNote, k.NewGoal, k.Status, k.Search, k.Close, k.Help}
		return short, [][]key.Binding{
			{k.Up, k.Down, k.PageUp, k.PageDown},
			{k.AddNote, k.NewGoal, k.Status},
			{k.Search, k.Close, k.Help, k.Quit},
		}
	}
	short := []key.Binding{k.Search, k.Open, k.Links, k.Images, k.Edit, k.ExtEdit, k.New, k.Memory, k.Help, k.Quit}
	return short, [][]key.Binding{
		{k.Up, k.Down, k.PageUp, k.PageDown, k.Top, k.Bottom},
		{k.Focus, k.Open, k.Back, k.Links, k.Images, k.Search},
		{k.New, k.Edit, k.ExtEdit, k.AddImage, k.Rename, k.Delete},
		{k.Conflicts, k.Memory, k.Help, k.Quit},
	}
}

func (m *model) helpView() string {
	short, full := m.helpBindings()
	if m.help.ShowAll {
		return m.help.FullHelpView(full)
	}
	return m.help.ShortHelpView(short)
}

func (m *model) statusView() string {
	conflicts := 0
	pages := 0
	for _, p := range m.pages {
		if !p.ReadOnly {
			pages++
		}
		if p.Conflict {
			conflicts++
		}
	}
	left := " menwik"
	if m.opts.Name != "" {
		left += " · " + m.opts.Name
	}
	left += fmt.Sprintf(" · %d pages", pages)
	if conflicts > 0 {
		left += " · " + m.st.conflict.Render(fmt.Sprintf("%d in conflict", conflicts))
	}
	if m.conflictsOnly {
		left += " · filter: conflicts"
	}
	right := m.status
	if m.statusErr {
		right = m.st.err.Render(right)
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 1
	line := left + strings.Repeat(" ", max(1, gap)) + right + " "
	return m.st.statusBar.Render(fit(line, m.width, 1))
}

func (m *model) View() tea.View {
	h := m.bodyHeight()
	var body string
	switch m.screen {
	case screenEditor:
		body = m.editor.view(m, m.width, h)
	case screenMemory:
		body = m.memory.view(m, m.treeWidth(), m.width-m.treeWidth(), h)
	default:
		body = lipgloss.JoinHorizontal(lipgloss.Top, m.treeView(m.treeWidth(), h), m.viewer.view(m, m.width-m.treeWidth(), h))
	}
	var images []tea.Image
	if m.overlay != nil {
		body = lipgloss.Place(m.width, h, lipgloss.Center, lipgloss.Center, m.overlay.view(m))
		if io, ok := m.overlay.(imagesOverlay); ok {
			// The modal fills the body, which starts at the top of the
			// view, so its coordinates are the view's.
			images = io.images(m)
		}
	}
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, body, m.statusView(), m.helpView()))
	v.Images = images
	v.AltScreen = true
	v.WindowTitle = "menwik"
	return v
}

func (m *model) treeView(w, h int) string {
	inner := h - 2
	if m.cursor < m.treeOffset {
		m.treeOffset = m.cursor
	}
	if m.cursor >= m.treeOffset+inner {
		m.treeOffset = m.cursor - inner + 1
	}
	var lines []string
	if len(m.items) == 0 {
		if m.conflictsOnly {
			lines = append(lines, m.st.dim.Render("no pages in conflict"))
		} else {
			lines = append(lines, m.st.dim.Render("no pages yet: press n"))
		}
	}
	for i := m.treeOffset; i < len(m.items) && i < m.treeOffset+inner; i++ {
		it := m.items[i]
		label := it.Label
		if !it.Page {
			label += "/"
		}
		mark := " "
		if it.Conflict {
			mark = "!"
		}
		line := strings.Repeat("  ", it.Depth) + label
		switch {
		case i == m.cursor:
			line = m.st.selected.Render(mark + line)
		case it.Conflict:
			line = m.st.conflict.Render(mark + line)
		case it.ReadOnly:
			line = m.st.ro.Render(mark + line)
		default:
			line = mark + line
		}
		lines = append(lines, line)
	}
	st := m.st.pane
	if m.focus == focusTree {
		st = m.st.paneFocused
	}
	return box(st, strings.Join(lines, "\n"), w, h)
}
