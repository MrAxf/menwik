package tui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/MrAxf/menwik/internal/store"
)

// pngBytes returns a w×h PNG filled with c.
func pngBytes(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (h *harness) putAsset(name string, data []byte) *store.Asset {
	h.t.Helper()
	a, err := h.s.PutAsset(context.Background(), name, "", data)
	if err != nil {
		h.t.Fatal(err)
	}
	return a
}

func TestImageModal(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "home", Content: "Logo: ![the logo](assets/logo.png)\n\nChart: ![](assets/chart.png)\n\n![x](https://example.com/x.png) ![gone](assets/gone.png)"})
	logo := h.putAsset("logo.png", pngBytes(t, 40, 20, color.RGBA{R: 255, A: 255}))
	chart := h.putAsset("chart.png", pngBytes(t, 10, 10, color.RGBA{B: 255, A: 255}))
	h.selectSlug("home")

	scr := h.screen()
	for _, want := range []string{"▣ img: logo.png", "▣ img: chart.png", "▣ img: https://example.com/x.png"} {
		if !strings.Contains(scr, want) {
			t.Errorf("viewer lacks %q:\n%s", want, scr)
		}
	}
	if len(h.m.View().Images) != 0 {
		t.Fatal("images drawn without the modal")
	}

	h.press("o")
	ip, ok := h.m.overlay.(*imagePicker)
	if !ok || len(ip.images) != 4 {
		t.Fatalf("overlay = %#v, want a picker with 4 images", h.m.overlay)
	}
	h.press("enter")
	if _, ok := h.m.overlay.(*imageModal); !ok {
		t.Fatalf("overlay = %T, want image modal", h.m.overlay)
	}
	v := h.m.View()
	if len(v.Images) != 1 || v.Images[0].Key != logo.SHA256 {
		t.Fatalf("images = %+v, want the logo", v.Images)
	}
	im := v.Images[0]
	body := image.Rect(0, 0, h.m.width, h.m.bodyHeight())
	if r := image.Rect(im.X, im.Y, im.X+im.Width, im.Y+im.Height); !r.In(body) || r.Dx() < 100 || r.Dy() < 20 {
		t.Errorf("image box %v outside the body %v or too small", r, body)
	}
	scr = plain(v.Content)
	for _, want := range []string{"logo.png  (1/4)", "40×20 px", "image/png", "“the logo”", "esc close"} {
		if !strings.Contains(scr, want) {
			t.Errorf("modal lacks %q:\n%s", want, scr)
		}
	}

	h.press("right")
	if v := h.m.View(); len(v.Images) != 1 || v.Images[0].Key != chart.SHA256 {
		t.Fatalf("after right: images = %+v, want the chart", v.Images)
	}
	h.press("right")
	if v := h.m.View(); len(v.Images) != 0 || !strings.Contains(plain(v.Content), "not stored in menwik") {
		t.Errorf("external image: images %+v\n%s", v.Images, plain(v.Content))
	}
	h.press("right")
	if v := h.m.View(); len(v.Images) != 0 || !strings.Contains(plain(v.Content), "not found") {
		t.Errorf("missing asset: images %+v\n%s", v.Images, plain(v.Content))
	}
	h.press("right") // wraps around
	if v := h.m.View(); len(v.Images) != 1 || v.Images[0].Key != logo.SHA256 {
		t.Errorf("after wrapping: images = %+v", v.Images)
	}

	h.press("esc")
	if h.m.overlay != nil || len(h.m.View().Images) != 0 {
		t.Fatalf("after esc: overlay %T, images %d", h.m.overlay, len(h.m.View().Images))
	}

	h.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel, CellWidth: 9, CellHeight: 18})
	h.press("o", "enter")
	if !strings.Contains(h.screen(), "drawn with sixel") {
		t.Errorf("protocol not shown:\n%s", h.screen())
	}
}

func TestImageModalSingleAndNone(t *testing.T) {
	h := newHarness(t,
		store.PageInput{Slug: "one", Content: "![](assets/bad.png)"},
		store.PageInput{Slug: "none", Content: "no pictures"})
	h.putAsset("bad.png", []byte("not a picture"))

	h.selectSlug("none")
	h.press("o")
	if h.m.overlay != nil {
		t.Fatalf("overlay = %T on a page without images", h.m.overlay)
	}
	h.wantStatus("has no images")

	h.selectSlug("one")
	h.press("o")
	if _, ok := h.m.overlay.(*imageModal); !ok {
		t.Fatalf("overlay = %T, want the modal straight away", h.m.overlay)
	}
	if v := h.m.View(); len(v.Images) != 0 || !strings.Contains(plain(v.Content), "cannot decode bad.png") {
		t.Errorf("undecodable asset: images %+v\n%s", v.Images, plain(v.Content))
	}
}

func TestAddImageFromViewer(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "home", Title: "Home", Tags: []string{"start"}, Content: "Hello\n"})
	h.putAsset("pic.png", pngBytes(t, 4, 4, color.Black)) // the name is taken by another picture
	dir := t.TempDir()
	path := filepath.Join(dir, "pic.png")
	if err := os.WriteFile(path, pngBytes(t, 8, 8, color.White), 0o644); err != nil {
		t.Fatal(err)
	}
	h.selectSlug("home")

	h.press("a")
	if _, ok := h.m.overlay.(*prompt); !ok {
		t.Fatalf("overlay = %T, want prompt", h.m.overlay)
	}
	h.typeText(`"` + path + `"`)
	h.press("enter")
	p := h.page("home")
	if p.Version != 2 || p.Content != "Hello\n\n![pic-2.png](assets/pic-2.png)\n" || p.Title != "Home" || len(p.Tags) != 1 {
		t.Fatalf("page = %+v", p)
	}
	h.wantStatus("added image pic-2.png to home v2")

	// The same picture again reuses its asset.
	h.press("a")
	h.typeText(path)
	h.press("enter")
	if p := h.page("home"); !strings.HasSuffix(p.Content, "![pic-2.png](assets/pic-2.png)\n\n![pic-2.png](assets/pic-2.png)\n") {
		t.Errorf("content = %q", p.Content)
	}
	assets, err := h.s.ListAssets(context.Background())
	if err != nil || len(assets) != 2 {
		t.Errorf("assets = %+v, %v", assets, err)
	}

	// Files that are not pictures are refused.
	txt := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txt, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.press("a")
	h.typeText(txt)
	h.press("enter")
	if !h.m.statusErr || !strings.Contains(h.m.status, "not an image") {
		t.Errorf("status = %q", h.m.status)
	}
}

func TestAddImageAfterConcurrentWrite(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "home", Content: "v1"})
	path := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(path, pngBytes(t, 2, 2, color.White), 0o644); err != nil {
		t.Fatal(err)
	}
	h.selectSlug("home")
	if _, err := h.other().SavePage(context.Background(), store.PageInput{Slug: "home", Content: "v2 from an agent"}, 1); err != nil {
		t.Fatal(err)
	}
	h.press("a")
	h.typeText(path)
	h.press("enter")
	if p := h.page("home"); p.Version != 3 || p.Content != "v2 from an agent\n\n![a.png](assets/a.png)\n" {
		t.Errorf("page = %+v", p)
	}
}

func TestInsertImageInEditor(t *testing.T) {
	h := newHarness(t, store.PageInput{Slug: "home", Content: "before after"})
	path := filepath.Join(t.TempDir(), "my shot.png")
	if err := os.WriteFile(path, pngBytes(t, 2, 2, color.White), 0o644); err != nil {
		t.Fatal(err)
	}
	h.selectSlug("home")
	h.press("i")
	h.m.editor.body.SetCursorColumn(len("before "))
	h.press("ctrl+o")
	if _, ok := h.m.overlay.(*prompt); !ok {
		t.Fatalf("overlay = %T, want prompt", h.m.overlay)
	}
	h.typeText(path)
	h.press("enter")
	if h.m.screen != screenEditor || h.m.overlay != nil {
		t.Fatalf("screen %v overlay %T", h.m.screen, h.m.overlay)
	}
	h.press("ctrl+s")
	if p := h.page("home"); p.Content != "before ![my shot.png](assets/my%20shot.png)after" {
		t.Errorf("content = %q", p.Content)
	}
}

func TestParseImageProtocol(t *testing.T) {
	for in, want := range map[string]tea.ImageProtocol{
		"": tea.ImageProtocolAuto, "auto": tea.ImageProtocolAuto, "Kitty": tea.ImageProtocolKitty,
		"iterm2": tea.ImageProtocolITerm2, "sixel": tea.ImageProtocolSixel, "halfblocks": tea.ImageProtocolHalfBlocks,
	} {
		if got, err := ParseImageProtocol(in); err != nil || got != want {
			t.Errorf("ParseImageProtocol(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := ParseImageProtocol("png"); err == nil {
		t.Error("png accepted")
	}
}

func TestCleanPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	for in, want := range map[string]string{
		`  "C:\a b\c.png" `: `C:\a b\c.png`,
		`'/x/y.png'`:        `/x/y.png`,
		`~/pic.png`:         home + `/pic.png`,
		`~user/pic.png`:     `~user/pic.png`,
	} {
		if got := cleanPath(in); got != want {
			t.Errorf("cleanPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func plain(s string) string { return ansi.Strip(s) }

func TestDetectImageProtocol(t *testing.T) {
	env := func(kv ...string) func(string) string {
		m := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return func(k string) string { return m[k] }
	}
	tests := []struct {
		name string
		env  func(string) string
		want tea.ImageProtocol
	}{
		{"axfterm", env("TERM_PROGRAM", "axfterm"), tea.ImageProtocolKitty},
		{"axfterm in tmux", env("TERM_PROGRAM", "axfterm", "TMUX", "/tmp/x,1,0"), tea.ImageProtocolAuto},
		{"wezterm", env("TERM_PROGRAM", "WezTerm"), tea.ImageProtocolAuto},
		{"unknown", env(), tea.ImageProtocolAuto},
	}
	for _, tt := range tests {
		if got := DetectImageProtocol(tt.env); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
