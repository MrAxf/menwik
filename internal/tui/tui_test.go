package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/MrAxf/menwik/internal/store"
)

type harness struct {
	t    *testing.T
	m    *model
	s    *store.Store
	path string
}

// newHarness opens a store with the given pages and a model on it.
func newHarness(t *testing.T, pages ...store.PageInput) *harness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "menwik.db")
	s, err := store.Open(path, store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for _, p := range pages {
		if _, err := s.CreatePage(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	m, err := newModel(context.Background(), s, Options{Author: "tester", Editor: "unused"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	h := &harness{t: t, m: m, s: s, path: path}
	h.send(tea.WindowSizeMsg{Width: 120, Height: 40})
	return h
}

// other opens a second store on the same database, like another process.
func (h *harness) other() *store.Store {
	h.t.Helper()
	s, err := store.Open(h.path, store.Options{})
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = s.Close() })
	return s
}

func (h *harness) send(msg tea.Msg) tea.Cmd {
	_, cmd := h.m.Update(msg)
	return cmd
}

func keyMsg(s string) tea.KeyPressMsg {
	special := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, "space": tea.KeySpace,
	}
	if rest, ok := strings.CutPrefix(s, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(rest[0]), Mod: tea.ModCtrl}
	}
	if s == "shift+tab" {
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	if r, ok := special[s]; ok {
		return tea.KeyPressMsg{Code: r}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

// press sends key presses, each named as in key.Matches ("enter", "ctrl+s", "n").
func (h *harness) press(keys ...string) {
	for _, k := range keys {
		h.send(keyMsg(k))
	}
}

// typeText types s one character at a time.
func (h *harness) typeText(s string) {
	for _, r := range s {
		if r == '\n' {
			h.send(keyMsg("enter"))
			continue
		}
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (h *harness) screen() string { return ansi.Strip(h.m.View().Content) }

func (h *harness) page(slug string) *store.Page {
	h.t.Helper()
	p, err := h.s.GetPage(context.Background(), slug)
	if err != nil {
		h.t.Fatalf("get %s: %v", slug, err)
	}
	return p
}

func (h *harness) selectSlug(slug string) {
	h.t.Helper()
	if !h.m.selectSlug(slug) {
		h.t.Fatalf("%s not in tree", slug)
	}
	h.m.showSelected()
}

func (h *harness) wantStatus(sub string) {
	h.t.Helper()
	if !strings.Contains(h.m.status, sub) {
		h.t.Errorf("status = %q, want it to contain %q", h.m.status, sub)
	}
}

func treeSlugs(m *model) []string {
	var out []string
	for _, it := range m.items {
		out = append(out, it.Slug)
	}
	return out
}

func TestCreatePageFollowLinkAndBack(t *testing.T) {
	h := newHarness(t)
	if !strings.Contains(h.screen(), "0 pages") {
		t.Errorf("empty wiki screen:\n%s", h.screen())
	}

	h.press("n")
	if _, ok := h.m.overlay.(*prompt); !ok {
		t.Fatalf("overlay = %T, want prompt", h.m.overlay)
	}
	h.typeText("Arch/Storage")
	h.press("enter")
	if h.m.screen != screenEditor {
		t.Fatalf("screen = %v, want editor", h.m.screen)
	}
	h.typeText("Storage layer")
	h.press("tab", "tab")
	h.typeText("Uses SQLite. Start at [[home|the home page]].")
	h.press("ctrl+s")

	if h.m.screen != screenWiki || h.m.overlay != nil {
		t.Fatalf("after save: screen %v, overlay %T, status %q", h.m.screen, h.m.overlay, h.m.status)
	}
	p := h.page("arch/storage")
	if p.Title != "Storage layer" || p.Version != 1 || p.UpdatedBy != "tester" || !strings.Contains(p.Content, "[[home|") {
		t.Errorf("saved page = %+v", p)
	}
	if got := treeSlugs(h.m); !slices.Equal(got, []string{"arch", "arch/storage", "memory"}) {
		t.Errorf("tree = %q", got)
	}
	scr := h.screen()
	for _, want := range []string{"Storage layer", "arch/storage · v1", "↗ the home page", "saved arch/storage v1"} {
		if !strings.Contains(scr, want) {
			t.Errorf("screen lacks %q:\n%s", want, scr)
		}
	}

	// Follow the link to a missing page: the TUI offers to create it.
	h.press("l")
	lp, ok := h.m.overlay.(*linksPicker)
	if !ok || len(lp.entries) != 1 || lp.entries[0].exists {
		t.Fatalf("links overlay = %#v", h.m.overlay)
	}
	h.press("enter")
	if _, ok := h.m.overlay.(*choiceDialog); !ok {
		t.Fatalf("overlay = %T, want create confirmation", h.m.overlay)
	}
	h.press("y")
	if h.m.screen != screenEditor || h.m.editor.slug != "home" {
		t.Fatalf("editor not open on home")
	}
	h.typeText("Home")
	h.press("ctrl+s")
	if h.m.viewer.slug() != "home" {
		t.Fatalf("viewer on %q, want home", h.m.viewer.slug())
	}
	if len(h.m.viewer.backlinks) != 1 || h.m.viewer.backlinks[0].Slug != "arch/storage" {
		t.Errorf("backlinks = %+v", h.m.viewer.backlinks)
	}
	if !strings.Contains(h.screen(), "Backlinks") {
		t.Errorf("backlinks not shown:\n%s", h.screen())
	}

	// From home, follow the backlink, then go back.
	h.press("l", "enter")
	if h.m.viewer.slug() != "arch/storage" {
		t.Fatalf("after following backlink viewer on %q", h.m.viewer.slug())
	}
	h.press("backspace")
	if h.m.viewer.slug() != "home" {
		t.Errorf("after back viewer on %q, want home", h.m.viewer.slug())
	}
}

func TestEditConflict(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "a", Content: "one"})
	h.selectSlug("a")
	h.press("i")
	if h.m.screen != screenEditor || h.m.editor.version != 1 {
		t.Fatal("editor not open on v1")
	}
	if _, err := h.other().UpdatePage(context.Background(), store.PageInput{Slug: "a", Content: "theirs", Author: "agent"}, 1); err != nil {
		t.Fatal(err)
	}
	h.send(reloadTickMsg{})
	h.wantStatus("now v2 by agent")

	h.typeText(" mine")
	h.press("ctrl+s")
	d, ok := h.m.overlay.(*choiceDialog)
	if !ok || !strings.Contains(d.text, "v2, saved by agent") {
		t.Fatalf("overlay = %#v, want conflict dialog", h.m.overlay)
	}
	if p := h.page("a"); p.Content != "theirs" {
		t.Errorf("conflicting save went through: %q", p.Content)
	}
	h.press("o")
	p := h.page("a")
	if p.Version != 3 || p.Content != "one mine" {
		t.Errorf("after overwrite: v%d %q", p.Version, p.Content)
	}

	// Discarding reloads the other side's version.
	h.press("i")
	if _, err := h.other().UpdatePage(context.Background(), store.PageInput{Slug: "a", Content: "again", Author: "agent"}, 3); err != nil {
		t.Fatal(err)
	}
	h.typeText("!")
	h.press("ctrl+s", "r")
	if h.m.screen != screenWiki || h.m.viewer.page.Version != 4 || h.page("a").Content != "again" {
		t.Errorf("after discard: screen %v, viewer v%d", h.m.screen, h.m.viewer.page.Version)
	}
}

func TestEditorCancel(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "a", Content: "one"})
	h.selectSlug("a")
	h.press("i", "esc")
	if h.m.screen != screenWiki {
		t.Fatal("unchanged editor did not close on esc")
	}
	h.press("i")
	h.typeText("x")
	h.press("esc")
	if _, ok := h.m.overlay.(*choiceDialog); !ok {
		t.Fatal("dirty editor closed without asking")
	}
	h.press("y")
	if h.m.screen != screenWiki || h.page("a").Version != 1 {
		t.Error("discard did not close the editor or saved anyway")
	}
}

func TestRenameAndDelete(t *testing.T) {
	h := newHarness(t,
		store.PageInput{Slug: "home", Content: "welcome"},
		store.PageInput{Slug: "arch/storage", Content: "see [[home]]"},
	)
	h.selectSlug("home")
	h.press("r")
	p, ok := h.m.overlay.(*prompt)
	if !ok || p.input.Value() != "home" {
		t.Fatalf("rename prompt = %#v", h.m.overlay)
	}
	p.input.SetValue("docs/index")
	h.press("enter")
	if h.m.viewer.slug() != "docs/index" {
		t.Errorf("viewer on %q after rename", h.m.viewer.slug())
	}
	h.wantStatus("links updated in 1 page")
	if c := h.page("arch/storage").Content; c != "see [[docs/index]]" {
		t.Errorf("linking page = %q", c)
	}

	h.press("d")
	if _, ok := h.m.overlay.(*choiceDialog); !ok {
		t.Fatal("delete did not ask")
	}
	h.press("n")
	if _, err := h.s.GetPage(context.Background(), "docs/index"); err != nil {
		t.Fatal("deleted after answering no")
	}
	h.press("d", "y")
	if _, err := h.s.GetPage(context.Background(), "docs/index"); err == nil {
		t.Fatal("page not deleted")
	}
	if slices.Contains(treeSlugs(h.m), "docs/index") {
		t.Error("deleted page still in tree")
	}
}

func TestReadOnlyPages(t *testing.T) {
	h := newHarness(t)
	h.selectSlug("memory")
	for _, k := range []string{"i", "e", "r", "d"} {
		h.m.status = ""
		h.press(k)
		if h.m.screen != screenWiki || h.m.overlay != nil || !h.m.statusErr {
			t.Errorf("%s on a read-only page: screen %v overlay %T status %q", k, h.m.screen, h.m.overlay, h.m.status)
		}
	}
}

func TestSearch(t *testing.T) {
	h := newHarness(t,
		store.PageInput{Slug: "home", Content: "welcome"},
		store.PageInput{Slug: "arch/storage", Content: "SQLite with FTS5"},
	)
	h.press("/")
	s, ok := h.m.overlay.(*search)
	if !ok {
		t.Fatalf("overlay = %T", h.m.overlay)
	}
	h.typeText("sqli*")
	if s.results != nil {
		t.Error("searched before the delay")
	}
	h.send(searchTickMsg{seq: s.seq - 1})
	if s.results != nil {
		t.Error("a stale tick ran the search")
	}
	h.send(searchTickMsg{seq: s.seq})
	if len(s.results) != 1 || s.results[0].Slug != "arch/storage" {
		t.Fatalf("results for %q = %+v (%v)", s.query, s.results, s.err)
	}
	if !strings.Contains(h.screen(), "SQLite with FTS5") {
		t.Errorf("snippet not shown:\n%s", h.screen())
	}
	h.press("enter")
	if h.m.overlay != nil || h.m.viewer.slug() != "arch/storage" {
		t.Errorf("enter did not open the result")
	}
}

func TestMemoryScreen(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.press("m")
	if h.m.screen != screenMemory {
		t.Fatal("memory screen not open")
	}
	h.press("n")
	h.typeText("release")
	h.press("enter")
	h.typeText("Release 1.0")
	h.press("enter", "enter")
	g, err := h.s.GetGoal(ctx, "release")
	if err != nil || g.Title != "Release 1.0" || g.CreatedBy != "tester" {
		t.Fatalf("goal = %+v, %v", g, err)
	}
	if sel := h.m.memory.goal(); sel == nil || sel.Slug != "release" {
		t.Fatalf("selected goal = %+v", sel)
	}

	h.press("a")
	f, ok := h.m.overlay.(*noteForm)
	if !ok {
		t.Fatalf("overlay = %T", h.m.overlay)
	}
	h.typeText("Ship on Friday")
	h.press("shift+tab", "right")
	if store.MemoryTypes[f.typ] != store.MemoryFact {
		t.Errorf("type = %s", store.MemoryTypes[f.typ])
	}
	h.press("ctrl+s")
	notes, err := h.s.SearchMemories(ctx, "", store.MemoryFilter{Goal: "release"})
	if err != nil || len(notes) != 1 || notes[0].Content != "Ship on Friday" || notes[0].Type != store.MemoryFact || notes[0].Agent != "tester" {
		t.Fatalf("notes = %+v, %v", notes, err)
	}
	if !strings.Contains(h.screen(), "Ship on Friday") {
		t.Errorf("note not shown:\n%s", h.screen())
	}

	h.press("s")
	if g, _ := h.s.GetGoal(ctx, "release"); g.Status != store.GoalDone {
		t.Errorf("status = %s, want done", g.Status)
	}

	h.press("esc")
	if h.m.screen != screenWiki || !slices.Contains(treeSlugs(h.m), "memory/release") {
		t.Errorf("back in wiki: screen %v tree %q", h.m.screen, treeSlugs(h.m))
	}
}

func TestReloadAndConflictFilter(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "a", Content: "one"})
	h.selectSlug("a")
	other := h.other()
	ctx := context.Background()
	if _, err := other.CreatePage(ctx, store.PageInput{Slug: "b", Content: "new"}); err != nil {
		t.Fatal(err)
	}
	if _, err := other.UpdatePage(ctx, store.PageInput{Slug: "a", Content: "two"}, 1); err != nil {
		t.Fatal(err)
	}
	if err := other.SetConflict(ctx, "b", true); err != nil {
		t.Fatal(err)
	}
	if cmd := h.send(reloadTickMsg{}); cmd == nil {
		t.Error("reload tick not rescheduled")
	}
	if !slices.Contains(treeSlugs(h.m), "b") || h.m.viewer.page.Content != "two" {
		t.Errorf("not reloaded: tree %q, viewer %q", treeSlugs(h.m), h.m.viewer.page.Content)
	}
	if !strings.Contains(h.screen(), "1 in conflict") {
		t.Errorf("conflict count not shown:\n%s", h.screen())
	}

	h.press("c")
	if got := treeSlugs(h.m); !slices.Equal(got, []string{"b"}) {
		t.Errorf("conflict filter tree = %q", got)
	}
	if !strings.Contains(h.screen(), "CONFLICT") {
		t.Errorf("conflict banner not shown:\n%s", h.screen())
	}
	h.press("c")
	if len(treeSlugs(h.m)) != 3 {
		t.Errorf("filter not cleared: %q", treeSlugs(h.m))
	}

	h.selectSlug("a")
	if err := other.DeletePage(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	h.send(reloadTickMsg{})
	h.wantStatus("a was deleted")
}

func TestExternalEditor(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "a", Title: "A", Content: "one", Tags: []string{"x"}})
	h.selectSlug("a")
	if cmd := h.m.editCurrentExternal(); cmd == nil {
		t.Fatal("no exec command")
	}
	x := h.m.external
	if data, err := os.ReadFile(x.path); err != nil || string(data) != "one" {
		t.Fatalf("temp file = %q, %v", data, err)
	}
	if err := os.WriteFile(x.path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.send(externalDoneMsg{})
	p := h.page("a")
	if p.Content != "two" || p.Version != 2 || p.Title != "A" || !slices.Equal(p.Tags, []string{"x"}) {
		t.Errorf("after external edit: %+v", p)
	}
	if _, err := os.Stat(x.path); !os.IsNotExist(err) {
		t.Error("temp file not removed")
	}
	if h.m.screen != screenWiki {
		t.Error("editor left open after a clean save")
	}
}

func TestEditorCommand(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "code --wait")
	if name, args := editorCommand(""); name != "code" || !slices.Equal(args, []string{"--wait"}) {
		t.Errorf("got %q %q", name, args)
	}
	exe := filepath.Join(t.TempDir(), "my editor.exe")
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if name, args := editorCommand(exe); name != exe || len(args) != 0 {
		t.Errorf("path with spaces: %q %q", name, args)
	}
	t.Setenv("VISUAL", "nano")
	if name, _ := editorCommand(""); name != "nano" {
		t.Errorf("VISUAL not preferred: %q", name)
	}
}

func TestTinyWindow(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "a/b/c", Content: strings.Repeat("long line ", 50)})
	for _, size := range [][2]int{{1, 1}, {20, 5}, {40, 10}} {
		h.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, keys := range [][]string{{"tab", "down"}, {"/"}, {"esc", "m"}, {"esc", "i"}, {"esc"}} {
			h.press(keys...)
			_ = h.screen()
		}
	}
}
