package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"

	"github.com/MrAxf/menwik/internal/markdown"
	"github.com/MrAxf/menwik/internal/store"
)

// viewer shows a page rendered with Glamour, or a folder listing.
type viewer struct {
	page      *store.Page
	backlinks []store.PageRef
	folder    string // set when a folder without its own page is selected
	children  []string
	empty     bool

	vp     viewport.Model
	width  int
	height int
	md     markdownRenderer
}

func newViewer() viewer {
	return viewer{vp: viewport.New()}
}

func (v *viewer) slug() string {
	if v.page != nil {
		return v.page.Slug
	}
	return ""
}

func (v *viewer) clear() {
	v.page, v.backlinks, v.folder, v.children, v.empty = nil, nil, "", nil, false
}

// load reads slug and its backlinks from the store.
func (v *viewer) load(m *model, slug string) error {
	p, err := m.s.GetPage(m.ctx, slug)
	if err != nil {
		return err
	}
	back, err := m.s.Backlinks(m.ctx, slug)
	if err != nil {
		return err
	}
	same := v.page != nil && v.page.Slug == p.Slug
	v.clear()
	v.page, v.backlinks = p, back
	if !same {
		v.vp.GotoTop()
	}
	return nil
}

func (v *viewer) showFolder(slug string, pages []store.PageSummary) {
	v.clear()
	v.folder = slug
	for _, p := range pages {
		if strings.HasPrefix(p.Slug, slug+"/") {
			v.children = append(v.children, p.Slug)
		}
	}
	v.vp.GotoTop()
}

// setSize sets the inner size of the viewer pane.
func (v *viewer) setSize(w, h int) {
	v.width, v.height = w, h
	v.vp.SetWidth(max(1, w))
	v.vp.SetHeight(max(1, h-headerLines))
}

const headerLines = 3 // title, metadata and a blank line

// render renders the current content into the viewport.
func (v *viewer) render(m *model) {
	var src string
	switch {
	case v.page != nil:
		src = v.page.Content
		if len(v.backlinks) > 0 {
			var refs []string
			for _, r := range v.backlinks {
				refs = append(refs, "[["+r.Slug+"]]")
			}
			src += "\n\n---\n\n**Backlinks:** " + strings.Join(refs, " · ") + "\n"
		}
	case v.folder != "":
		var b strings.Builder
		fmt.Fprintf(&b, "Folder `%s` has no page of its own. Press **n** to create one here.\n\n", v.folder)
		for _, c := range v.children {
			fmt.Fprintf(&b, "- [[%s]]\n", c)
		}
		src = b.String()
	case v.empty:
		src = "This wiki is empty. Press **n** to create the first page, or **m** to open the shared memory."
	}
	yoff := v.vp.YOffset()
	v.vp.SetContent(v.md.render(src, v.width, m.dark))
	v.vp.SetYOffset(yoff)
}

func (v *viewer) header(m *model) (string, string) {
	switch {
	case v.page != nil:
		p := v.page
		title := m.st.title.Render(p.Title)
		if p.Conflict {
			title += "  " + m.st.conflict.Render("CONFLICT: resolve the markers and save")
		}
		meta := []string{p.Slug}
		if p.ReadOnly {
			meta = append(meta, "read-only")
		} else {
			meta = append(meta, fmt.Sprintf("v%d", p.Version))
		}
		if !p.UpdatedAt.IsZero() {
			when := p.UpdatedAt.Local().Format(time.DateTime)
			if p.UpdatedBy != "" {
				when += " by " + p.UpdatedBy
			}
			meta = append(meta, when)
		}
		if len(p.Tags) > 0 {
			meta = append(meta, "#"+strings.Join(p.Tags, " #"))
		}
		return title, m.st.dim.Render(strings.Join(meta, " · "))
	case v.folder != "":
		return m.st.title.Render(v.folder + "/"), m.st.dim.Render(fmt.Sprintf("%d page(s)", len(v.children)))
	}
	return m.st.title.Render("menwik"), ""
}

func (v *viewer) view(m *model, w, h int) string {
	title, meta := v.header(m)
	content := title + "\n" + meta + "\n\n" + v.vp.View()
	st := m.st.pane
	if m.focus == focusViewer {
		st = m.st.paneFocused
	}
	return box(st, content, w, h)
}

func (v *viewer) scroll(k tea.KeyPressMsg, keys keyMap) {
	switch {
	case key.Matches(k, keys.Up):
		v.vp.ScrollUp(1)
	case key.Matches(k, keys.Down):
		v.vp.ScrollDown(1)
	case key.Matches(k, keys.PageUp):
		v.vp.PageUp()
	case key.Matches(k, keys.PageDown):
		v.vp.PageDown()
	case key.Matches(k, keys.Top):
		v.vp.GotoTop()
	case key.Matches(k, keys.Bottom):
		v.vp.GotoBottom()
	}
}

// markdownRenderer renders Markdown with Glamour, rebuilding the renderer
// when the width or the background changes.
type markdownRenderer struct {
	r     *glamour.TermRenderer
	width int
	dark  bool
}

func (mr *markdownRenderer) render(src string, width int, dark bool) string {
	src = showImages(showLinks(src))
	if mr.r == nil || mr.width != width || mr.dark != dark {
		style := "light"
		if dark {
			style = "dark"
		}
		r, err := glamour.NewTermRenderer(glamour.WithStylePath(style), glamour.WithWordWrap(max(10, width-4)))
		if err != nil {
			return src
		}
		mr.r, mr.width, mr.dark = r, width, dark
	}
	out, err := mr.r.Render(src)
	if err != nil {
		return src
	}
	return strings.Trim(out, "\n")
}

// showLinks turns [[links]] into inline code marked with an arrow, so they
// stand out from the text; the l key lists them to follow.
func showLinks(src string) string {
	return markdown.ReplaceLinks(src, func(l markdown.Link) string {
		return "`↗ " + strings.ReplaceAll(l.Text, "`", "'") + "`"
	})
}
