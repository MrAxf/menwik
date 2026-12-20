package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

const dialogWidth = 60

// prompt asks for one line of text.
type prompt struct {
	title    string
	input    textinput.Model
	onSubmit func(m *model, value string) tea.Cmd
}

func newPrompt(title, value string, onSubmit func(*model, string) tea.Cmd) *prompt {
	in := textinput.New()
	in.Prompt = "> "
	in.SetWidth(dialogWidth - 6)
	in.SetValue(value)
	in.CursorEnd()
	return &prompt{title: title, input: in, onSubmit: onSubmit}
}

func (p *prompt) update(m *model, msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			m.overlay = nil
			return nil
		case "enter":
			m.overlay = nil
			return p.onSubmit(m, strings.TrimSpace(p.input.Value()))
		}
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return cmd
}

func (p *prompt) view(m *model) string {
	body := m.st.title.Render(p.title) + "\n\n" + p.input.View() + "\n\n" + m.st.dim.Render("enter confirm · esc cancel")
	return m.st.dialog.Width(dialogWidth).Render(body)
}

// choice is an option of a choiceDialog.
type choice struct {
	key, label string
	run        func(m *model) tea.Cmd
}

// choiceDialog shows a message and runs the choice whose key is pressed; esc
// closes it without doing anything.
type choiceDialog struct {
	text    string
	choices []choice
}

// newConfirm asks a yes/no question; enter or y runs onYes.
func newConfirm(text string, onYes func(*model) tea.Cmd) *choiceDialog {
	return &choiceDialog{text: text, choices: []choice{
		{key: "y", label: "yes", run: onYes},
		{key: "n", label: "no", run: func(*model) tea.Cmd { return nil }},
	}}
}

func (d *choiceDialog) update(m *model, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	pressed := k.String()
	if pressed == "esc" {
		m.overlay = nil
		return nil
	}
	if pressed == "enter" {
		pressed = d.choices[0].key
	}
	for _, c := range d.choices {
		if c.key == pressed {
			m.overlay = nil
			return c.run(m)
		}
	}
	return nil
}

func (d *choiceDialog) view(m *model) string {
	var opts []string
	for _, c := range d.choices {
		opts = append(opts, m.st.accent.Render(c.key)+" "+c.label)
	}
	opts = append(opts, m.st.accent.Render("esc")+" cancel")
	body := d.text + "\n\n" + strings.Join(opts, " · ")
	return m.st.dialog.Width(dialogWidth).Render(body)
}
