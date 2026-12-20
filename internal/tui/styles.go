package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type styles struct {
	pane, paneFocused  lipgloss.Style
	title, dim, accent lipgloss.Style
	selected           lipgloss.Style
	conflict, ro       lipgloss.Style
	statusBar, err     lipgloss.Style
	dialog             lipgloss.Style
	match              lipgloss.Style
}

func newStyles(dark bool) styles {
	pick := func(light, darkC string) color.Color {
		if dark {
			return lipgloss.Color(darkC)
		}
		return lipgloss.Color(light)
	}
	accent := pick("#5A3FC0", "#A68BFF")
	border := pick("#BBBBBB", "#555555")
	return styles{
		pane:        lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border),
		paneFocused: lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent),
		title:       lipgloss.NewStyle().Bold(true).Foreground(accent),
		dim:         lipgloss.NewStyle().Foreground(pick("#888888", "#808080")),
		accent:      lipgloss.NewStyle().Foreground(accent),
		selected:    lipgloss.NewStyle().Bold(true).Foreground(pick("#FFFFFF", "#000000")).Background(accent),
		conflict:    lipgloss.NewStyle().Bold(true).Foreground(pick("#C0392B", "#FF6B6B")),
		ro:          lipgloss.NewStyle().Foreground(pick("#888888", "#808080")).Italic(true),
		statusBar:   lipgloss.NewStyle().Foreground(pick("#333333", "#DDDDDD")).Background(pick("#E4E4E4", "#303030")),
		err:         lipgloss.NewStyle().Bold(true).Foreground(pick("#C0392B", "#FF6B6B")),
		dialog:      lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(0, 1),
		match:       lipgloss.NewStyle().Bold(true).Foreground(accent),
	}
}

// fit pads or truncates s to exactly w columns and h lines.
func fit(s string, w, h int) string {
	if w < 0 {
		w = 0
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	for i, l := range lines {
		l = ansi.Truncate(l, w, "…")
		if pad := w - lipgloss.Width(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}

// box draws content of exactly w×h outer cells inside a border.
func box(st lipgloss.Style, content string, w, h int) string {
	return st.Render(fit(content, w-2, h-2))
}
