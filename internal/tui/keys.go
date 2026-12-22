package tui

import "charm.land/bubbles/v2/key"

func bind(help string, keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(keys[0], help))
}

// keyMap holds every binding of the TUI; the help line shows the ones that
// apply to the current screen.
type keyMap struct {
	Up, Down, PageUp, PageDown, Top, Bottom key.Binding

	Focus, Open, Back, Search, Links, New, Edit, ExtEdit, Rename, Delete, Conflicts, Memory, Images, AddImage, Help, Quit key.Binding

	NewGoal, AddNote, Status, Close key.Binding

	Save, NextField, PrevField, Cancel, EditorExt, InsertImage, PrevType, NextType key.Binding
}

func newKeyMap() keyMap {
	k := keyMap{
		Up:       bind("up", "up", "k"),
		Down:     bind("down", "down", "j"),
		PageUp:   bind("page up", "pgup", "ctrl+u"),
		PageDown: bind("page down", "pgdown", "ctrl+d"),
		Top:      bind("top", "home", "g"),
		Bottom:   bind("bottom", "end", "G"),

		Focus:     bind("switch pane", "tab"),
		Open:      bind("open", "enter"),
		Back:      bind("back", "backspace"),
		Search:    bind("search", "/"),
		Links:     bind("links", "l"),
		New:       bind("new page", "n"),
		Edit:      bind("edit", "i"),
		ExtEdit:   bind("$EDITOR", "e"),
		Rename:    bind("rename", "r"),
		Delete:    bind("delete", "d"),
		Conflicts: bind("conflicts", "c"),
		Memory:    bind("memory", "m"),
		Images:    bind("images", "o"),
		AddImage:  bind("add image", "a"),
		Help:      bind("help", "?"),
		Quit:      bind("quit", "q", "ctrl+c"),

		NewGoal: bind("new goal", "n"),
		AddNote: bind("add note", "a"),
		Status:  bind("cycle status", "s"),
		Close:   bind("back", "esc"),

		Save:        bind("save", "ctrl+s"),
		NextField:   bind("next field", "tab"),
		PrevField:   bind("prev field", "shift+tab"),
		Cancel:      bind("cancel", "esc"),
		EditorExt:   bind("$EDITOR", "ctrl+e"),
		InsertImage: bind("insert image", "ctrl+o"),
		PrevType:    bind("type", "left"),
		NextType:    bind("type", "right"),
	}
	k.Memory.SetHelp("m", "memory")
	return k
}
