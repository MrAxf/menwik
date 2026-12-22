package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/MrAxf/menwik/internal/store"
)

// editor edits the title, tags and content of a page. version is the
// version the edit started from (0 for a new page) and is sent as the
// expected version when saving.
type editor struct {
	slug    string
	version int64

	title textinput.Model
	tags  textinput.Model
	body  textarea.Model
	field int // 0 title, 1 tags, 2 body

	original string
}

const editorFields = 3

func newEditor(slug string, p *store.Page, dark bool) *editor {
	e := &editor{slug: slug, title: textinput.New(), tags: textinput.New(), body: textarea.New()}
	e.title.Prompt = "Title: "
	e.tags.Prompt = "Tags:  "
	e.tags.Placeholder = "space or comma separated"
	e.body.ShowLineNumbers = false
	e.body.CharLimit = 0
	e.body.MaxHeight = 0
	e.body.SetStyles(textarea.DefaultStyles(dark))
	if p != nil {
		e.version = p.Version
		e.title.SetValue(p.Title)
		e.tags.SetValue(strings.Join(p.Tags, " "))
		e.body.SetValue(p.Content)
	} else {
		e.title.Placeholder = slug[strings.LastIndex(slug, "/")+1:]
	}
	e.original = e.snapshot()
	return e
}

func (e *editor) snapshot() string {
	return e.title.Value() + "\x00" + e.tags.Value() + "\x00" + e.body.Value()
}

func (e *editor) dirty() bool { return e.snapshot() != e.original }

func (e *editor) input(author string) store.PageInput {
	return store.PageInput{
		Slug:    e.slug,
		Title:   e.title.Value(),
		Content: e.body.Value(),
		Tags:    strings.Fields(strings.ReplaceAll(e.tags.Value(), ",", " ")),
		Author:  author,
	}
}

func (e *editor) focus(field int) tea.Cmd {
	e.field = (field + editorFields) % editorFields
	e.title.Blur()
	e.tags.Blur()
	e.body.Blur()
	switch e.field {
	case 0:
		return e.title.Focus()
	case 1:
		return e.tags.Focus()
	}
	return e.body.Focus()
}

func (e *editor) setSize(w, h int) {
	e.title.SetWidth(max(10, w-len(e.title.Prompt)-1))
	e.tags.SetWidth(max(10, w-len(e.tags.Prompt)-1))
	e.body.SetWidth(max(10, w))
	e.body.SetHeight(max(3, h-4))
}

// update passes a message to the focused field.
func (e *editor) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch e.field {
	case 0:
		e.title, cmd = e.title.Update(msg)
	case 1:
		e.tags, cmd = e.tags.Update(msg)
	default:
		e.body, cmd = e.body.Update(msg)
	}
	return cmd
}

func (e *editor) view(m *model, w, h int) string {
	head := "New page " + e.slug
	if e.version > 0 {
		head = fmt.Sprintf("Editing %s (from v%d)", e.slug, e.version)
	}
	if e.dirty() {
		head += " *"
	}
	content := m.st.title.Render(head) + "\n" + e.title.View() + "\n" + e.tags.View() + "\n\n" + e.body.View()
	return box(m.st.paneFocused, content, w, h)
}

// startEditor opens the editor on slug; p is nil for a new page.
func (m *model) startEditor(slug string, p *store.Page) tea.Cmd {
	m.editor = newEditor(slug, p, m.dark)
	m.screen = screenEditor
	m.layout()
	if p == nil {
		return m.editor.focus(0)
	}
	return m.editor.focus(2)
}

func (m *model) editCurrent() tea.Cmd {
	p, ok := m.currentPage(true)
	if !ok {
		return nil
	}
	return m.startEditor(p.Slug, p)
}

func (m *model) closeEditor() {
	m.editor = nil
	m.screen = screenWiki
	m.layout()
}

func (m *model) editorKey(k tea.KeyPressMsg) tea.Cmd {
	e := m.editor
	switch {
	case key.Matches(k, m.keys.Save):
		return m.saveEditor()
	case key.Matches(k, m.keys.Cancel):
		if !e.dirty() {
			m.closeEditor()
			return nil
		}
		m.overlay = newConfirm("Discard your changes?", func(m *model) tea.Cmd {
			m.closeEditor()
			m.setStatus("changes discarded")
			return nil
		})
		return nil
	case key.Matches(k, m.keys.EditorExt):
		return m.runExternal(&externalEdit{slug: e.slug, content: e.body.Value(), inEditor: true})
	case key.Matches(k, m.keys.InsertImage):
		return m.promptInsertImage()
	case key.Matches(k, m.keys.NextField):
		return e.focus(e.field + 1)
	case key.Matches(k, m.keys.PrevField):
		return e.focus(e.field - 1)
	}
	return e.update(k)
}

// saveEditor saves the editor with its expected version. On a version
// conflict it asks whether to overwrite, reload or keep editing.
func (m *model) saveEditor() tea.Cmd {
	e := m.editor
	page, err := m.s.SavePage(m.ctx, e.input(m.opts.Author), e.version)
	var conflict *store.ConflictError
	switch {
	case errors.As(err, &conflict):
		cur := conflict.Current
		by := cur.UpdatedBy
		if by == "" {
			by = "someone"
		}
		m.overlay = &choiceDialog{
			text: fmt.Sprintf("%s changed while you were editing: it is now v%d, saved by %s.\nYour text is still in the editor.", cur.Slug, cur.Version, by),
			choices: []choice{
				{key: "o", label: "overwrite with mine", run: func(m *model) tea.Cmd {
					m.editor.version = cur.Version
					return m.saveEditor()
				}},
				{key: "r", label: "discard mine and reload", run: func(m *model) tea.Cmd {
					m.closeEditor()
					m.reloadAll()
					m.openPage(cur.Slug, false)
					m.setStatus("reloaded %s v%d", cur.Slug, cur.Version)
					return nil
				}},
			},
		}
		return nil
	case err != nil:
		m.setError(err)
		return nil
	}
	m.closeEditor()
	if err := m.loadPages(); err != nil {
		m.setError(err)
		return nil
	}
	m.openPage(page.Slug, false)
	m.setStatus("saved %s v%d", page.Slug, page.Version)
	return nil
}

// externalEdit is an edit in $EDITOR in progress.
type externalEdit struct {
	slug     string
	page     *store.Page // the page being edited; nil for an editor buffer
	content  string
	path     string
	inEditor bool // started from the internal editor with ctrl+e
}

type externalDoneMsg struct{ err error }

func (m *model) editCurrentExternal() tea.Cmd {
	p, ok := m.currentPage(true)
	if !ok {
		return nil
	}
	return m.runExternal(&externalEdit{slug: p.Slug, page: p, content: p.Content})
}

// runExternal writes the content to a temporary file and opens it in the
// external editor, suspending the TUI until it exits.
func (m *model) runExternal(x *externalEdit) tea.Cmd {
	f, err := os.CreateTemp("", "menwik-"+strings.ReplaceAll(x.slug, "/", "-")+"-*.md")
	if err != nil {
		m.setError(err)
		return nil
	}
	x.path = f.Name()
	_, werr := f.WriteString(x.content)
	if err := errors.Join(werr, f.Close()); err != nil {
		_ = os.Remove(x.path)
		m.setError(err)
		return nil
	}
	name, args := editorCommand(m.opts.Editor)
	m.external = x
	cmd := exec.Command(name, append(args, x.path)...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return externalDoneMsg{err: err} })
}

// externalDone reads back the file of an external edit. A page edited from
// the viewer is saved at once through the editor, so a version conflict
// keeps the text on screen.
func (m *model) externalDone(msg externalDoneMsg) tea.Cmd {
	x := m.external
	m.external = nil
	if x == nil {
		return nil
	}
	data, err := os.ReadFile(x.path)
	_ = os.Remove(x.path)
	if err := errors.Join(msg.err, err); err != nil {
		m.setError(fmt.Errorf("external editor: %w", err))
		return nil
	}
	content := string(data)
	if x.inEditor {
		if m.editor != nil && m.editor.slug == x.slug {
			m.editor.body.SetValue(content)
		}
		return nil
	}
	if content == x.content {
		m.setStatus("no changes to %s", x.slug)
		return nil
	}
	cmd := m.startEditor(x.slug, x.page)
	m.editor.body.SetValue(content)
	return tea.Batch(cmd, m.saveEditor())
}

// editorCommand returns the external editor and its arguments: the option,
// then $VISUAL, then $EDITOR, then a platform default. A value that names an
// existing file is used whole, so paths with spaces work.
func editorCommand(option string) (string, []string) {
	ed := strings.TrimSpace(option)
	for _, env := range []string{"VISUAL", "EDITOR"} {
		if ed == "" {
			ed = strings.TrimSpace(os.Getenv(env))
		}
	}
	if ed == "" {
		if runtime.GOOS == "windows" {
			return "notepad", nil
		}
		return "vi", nil
	}
	if _, err := os.Stat(ed); err == nil {
		return ed, nil
	}
	f := strings.Fields(ed)
	return f[0], f[1:]
}
