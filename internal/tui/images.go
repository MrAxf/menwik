package tui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // decode GIF assets
	_ "image/jpeg" // decode JPEG assets
	_ "image/png"  // decode PNG assets
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	_ "golang.org/x/image/webp" // decode WebP assets

	"github.com/MrAxf/menwik/internal/markdown"
	"github.com/MrAxf/menwik/internal/store"
)

// ParseImageProtocol parses the value of --image-protocol: auto, kitty,
// iterm2, sixel or halfblocks.
func ParseImageProtocol(s string) (tea.ImageProtocol, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return tea.ImageProtocolAuto, nil
	case "kitty":
		return tea.ImageProtocolKitty, nil
	case "iterm2", "iterm":
		return tea.ImageProtocolITerm2, nil
	case "sixel":
		return tea.ImageProtocolSixel, nil
	case "halfblocks", "halfblock", "half-blocks", "blocks":
		return tea.ImageProtocolHalfBlocks, nil
	}
	return tea.ImageProtocolAuto, fmt.Errorf("unknown image protocol %q: use auto, kitty, iterm2, sixel or halfblocks", s)
}

// DetectImageProtocol picks the protocol for terminals Bubble Tea doesn't
// recognize, from the environment; it returns ImageProtocolAuto to leave the
// choice to Bubble Tea.
//
// Axfterm answers the kitty graphics query and supports its Unicode
// placeholders, but doesn't report its name, so Bubble Tea would pick Sixel,
// which it draws wrongly (checked with Axfterm 0.15). Inside tmux or screen
// TERM_PROGRAM names the multiplexer, so this doesn't apply there.
func DetectImageProtocol(getenv func(string) string) tea.ImageProtocol {
	if strings.EqualFold(getenv("TERM_PROGRAM"), "axfterm") && getenv("TMUX") == "" && getenv("STY") == "" {
		return tea.ImageProtocolKitty
	}
	return tea.ImageProtocolAuto
}

// imagesOverlay is an overlay that shows pictures; View puts them in the
// tea.View.
type imagesOverlay interface {
	images(m *model) []tea.Image
}

// showImages turns image references into [img: name] markers, so Glamour
// doesn't print their URLs; the o key lists them to open.
func showImages(src string) string {
	return markdown.ReplaceImages(src, func(im markdown.Image) string {
		return "`▣ img: " + strings.ReplaceAll(imageLabel(im), "`", "'") + "`"
	})
}

// imageLabel is the asset name of an image, or its destination when it is
// not an asset.
func imageLabel(im markdown.Image) string {
	if name, ok := markdown.AssetName(im.Dest); ok {
		return name
	}
	return im.Dest
}

// openImages shows the images of the current page: the modal when there is
// one, a picker when there are several.
func (m *model) openImages() {
	p, ok := m.currentPage(false)
	if !ok {
		return
	}
	ims := markdown.ExtractImages(p.Content)
	switch len(ims) {
	case 0:
		m.setStatus("%s has no images", p.Slug)
	case 1:
		m.overlay = newImageModal(m, ims, 0)
	default:
		m.overlay = &imagePicker{images: ims}
	}
}

// imagePicker lists the images of the current page.
type imagePicker struct {
	images []markdown.Image
	cursor int
}

func (ip *imagePicker) update(m *model, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch k.String() {
	case "esc", "o", "q":
		m.overlay = nil
	case "up", "k":
		ip.cursor = max(0, ip.cursor-1)
	case "down", "j":
		ip.cursor = min(len(ip.images)-1, ip.cursor+1)
	case "enter":
		m.overlay = newImageModal(m, ip.images, ip.cursor)
	}
	return nil
}

func (ip *imagePicker) view(m *model) string {
	lines := []string{m.st.title.Render("Images")}
	for i, im := range ip.images {
		label := imageLabel(im)
		if _, ok := markdown.AssetName(im.Dest); !ok {
			label += m.st.dim.Render("  (not an asset)")
		}
		if i == ip.cursor {
			lines = append(lines, m.st.selected.Render("> "+imageLabel(im))+strings.TrimPrefix(label, imageLabel(im)))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	lines = append(lines, "", m.st.dim.Render("↑/↓ select · enter view · esc close"))
	return m.st.dialog.Width(dialogWidth).Render(strings.Join(lines, "\n"))
}

// loadedImage is an image of the page, read from its asset and decoded.
type loadedImage struct {
	asset *store.Asset
	img   image.Image
	err   error
}

// imageModal shows one image of the page, scaled to fill the screen.
type imageModal struct {
	refs  []markdown.Image
	index int
	cache map[string]*loadedImage
}

func newImageModal(m *model, ims []markdown.Image, index int) *imageModal {
	im := &imageModal{refs: ims, index: index, cache: map[string]*loadedImage{}}
	im.current(m)
	return im
}

// current returns the shown image, loading it on first use.
func (im *imageModal) current(m *model) *loadedImage {
	ref := im.refs[im.index]
	if li, ok := im.cache[ref.Dest]; ok {
		return li
	}
	li := &loadedImage{}
	im.cache[ref.Dest] = li
	name, ok := markdown.AssetName(ref.Dest)
	if !ok {
		li.err = fmt.Errorf("%s is not stored in menwik: only images under assets/ can be shown", ref.Dest)
		return li
	}
	a, err := m.s.GetAsset(m.ctx, name)
	if err != nil {
		li.err = err
		return li
	}
	li.asset = a
	img, _, err := image.Decode(bytes.NewReader(a.Data))
	if err != nil {
		li.err = fmt.Errorf("cannot decode %s (%s): %w", a.Name, a.MIME, err)
		return li
	}
	li.img = img
	return li
}

func (im *imageModal) update(m *model, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch k.String() {
	case "esc", "q", "enter", "o":
		m.overlay = nil
	case "left", "h", "p":
		im.index = (im.index + len(im.refs) - 1) % len(im.refs)
	case "right", "l", "n", "space":
		im.index = (im.index + 1) % len(im.refs)
	}
	return nil
}

// The modal fills the body: a border, one column of padding on each side,
// three header lines above the picture and two lines below it.
const (
	modalHeader = 3
	modalFooter = 2
)

// imageArea returns the cells of the body the picture is drawn in.
func (im *imageModal) imageArea(m *model) image.Rectangle {
	w, h := m.width, m.bodyHeight()
	return image.Rect(2, 1+modalHeader, max(3, w-2), max(2+modalHeader, h-1-modalFooter))
}

func (im *imageModal) view(m *model) string {
	w, h := m.width, m.bodyHeight()
	li := im.current(m)
	ref := im.refs[im.index]
	title := imageLabel(ref)
	if len(im.refs) > 1 {
		title += fmt.Sprintf("  (%d/%d)", im.index+1, len(im.refs))
	}
	var meta []string
	if li.asset != nil {
		if li.img != nil {
			b := li.img.Bounds()
			meta = append(meta, fmt.Sprintf("%d×%d px", b.Dx(), b.Dy()))
		}
		meta = append(meta, li.asset.MIME, formatSize(li.asset.Size))
	}
	if ref.Alt != "" && ref.Alt != title {
		meta = append(meta, "“"+ref.Alt+"”")
	}
	meta = append(meta, "drawn with "+m.imageProtocolName())
	lines := []string{m.st.title.Render(title), m.st.dim.Render(strings.Join(meta, " · ")), ""}
	area := im.imageArea(m)
	body := make([]string, area.Dy())
	if li.err != nil && len(body) > 0 {
		body[0] = m.st.err.Render(li.err.Error())
	}
	lines = append(lines, body...)
	help := "esc close"
	if len(im.refs) > 1 {
		help = "←/→ previous/next · " + help
	}
	lines = append(lines, "", m.st.dim.Render(help))
	return m.st.dialog.Render(fit(strings.Join(lines, "\n"), w-4, h-2))
}

func (im *imageModal) images(m *model) []tea.Image {
	li := im.current(m)
	if li.img == nil {
		return nil
	}
	area := im.imageArea(m)
	if area.Dx() <= 0 || area.Dy() <= 0 {
		return nil
	}
	return []tea.Image{{
		Image:  li.img,
		Key:    li.asset.SHA256,
		X:      area.Min.X,
		Y:      area.Min.Y,
		Width:  area.Dx(),
		Height: area.Dy(),
		Fit:    tea.FitContain,
	}}
}

// imageProtocolName names how images are drawn, once the terminal told.
func (m *model) imageProtocolName() string {
	if m.opts.ImageProtocol != tea.ImageProtocolAuto {
		return protocolName(m.opts.ImageProtocol)
	}
	if m.imageSupport == nil {
		return "(detecting)"
	}
	return protocolName(m.imageSupport.Protocol)
}

func protocolName(p tea.ImageProtocol) string {
	switch p {
	case tea.ImageProtocolKitty:
		return "kitty"
	case tea.ImageProtocolITerm2:
		return "iTerm2"
	case tea.ImageProtocolSixel:
		return "sixel"
	case tea.ImageProtocolHalfBlocks:
		return "half blocks"
	}
	return "auto"
}

// storeImage stores the image file at path as an asset and returns its name.
// The name is the file's, made unique with -2, -3… when another picture
// already has it; an identical picture already stored is reused under its
// own name.
func (m *model) storeImage(path string) (string, error) {
	path = cleanPath(path)
	if path == "" {
		return "", errors.New("no file given")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return "", fmt.Errorf("%s is not an image menwik can show (PNG, JPEG, GIF or WebP)", filepath.Base(path))
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		a, err := m.s.PutAsset(m.ctx, name, "", data)
		if errors.Is(err, store.ErrAssetNameTaken) && i < 1000 {
			continue
		}
		if err != nil {
			return "", err
		}
		return a.Name, nil
	}
}

// cleanPath undoes what terminals add to a dropped or pasted path: quotes
// and surrounding spaces. A leading ~ is the home directory.
func cleanPath(p string) string {
	p = strings.TrimSpace(p)
	if len(p) >= 2 && (p[0] == '"' || p[0] == '\'') && p[len(p)-1] == p[0] {
		p = p[1 : len(p)-1]
	}
	if rest, ok := strings.CutPrefix(p, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			p = home + rest
		}
	}
	return p
}

// promptAddImage asks for an image file, stores it and appends a reference
// to it at the end of the current page, saving a new version.
func (m *model) promptAddImage() tea.Cmd {
	p, ok := m.currentPage(true)
	if !ok {
		return nil
	}
	slug := p.Slug
	d := newPrompt("Add an image to "+slug+": file path", "", func(m *model, v string) tea.Cmd {
		name, err := m.storeImage(v)
		if err != nil {
			m.setError(err)
			return nil
		}
		page, err := m.appendImage(slug, name)
		if err != nil {
			m.setError(fmt.Errorf("image stored as asset %s, but the page was not saved: %w", name, err))
			return nil
		}
		m.reloadAll()
		m.openPage(page.Slug, false)
		m.viewer.vp.GotoBottom()
		m.setStatus("added image %s to %s v%d", name, page.Slug, page.Version)
		return nil
	})
	m.overlay = d
	return d.input.Focus()
}

// appendImage adds a reference to the asset name at the end of the page.
// If the page changed meanwhile, the reference is added to the new version.
func (m *model) appendImage(slug, name string) (*store.Page, error) {
	p, err := m.s.GetPage(m.ctx, slug)
	if err != nil {
		return nil, err
	}
	for attempt := 0; ; attempt++ {
		content := strings.TrimRight(p.Content, "\n")
		if content != "" {
			content += "\n\n"
		}
		content += markdown.AssetRef(name) + "\n"
		page, err := m.s.SavePage(m.ctx, store.PageInput{
			Slug: p.Slug, Title: p.Title, Tags: p.Tags, Content: content, Author: m.opts.Author,
		}, p.Version)
		var conflict *store.ConflictError
		if errors.As(err, &conflict) && attempt < 3 {
			p = conflict.Current
			continue
		}
		return page, err
	}
}

// promptInsertImage asks for an image file, stores it and inserts a
// reference to it at the cursor of the editor.
func (m *model) promptInsertImage() tea.Cmd {
	d := newPrompt("Insert an image: file path", "", func(m *model, v string) tea.Cmd {
		name, err := m.storeImage(v)
		if err != nil {
			m.setError(err)
			return nil
		}
		if m.editor == nil {
			return nil
		}
		m.editor.body.InsertString(markdown.AssetRef(name))
		m.setStatus("inserted image %s", name)
		return m.editor.focus(2)
	})
	m.overlay = d
	return d.input.Focus()
}

// formatSize formats a size in bytes for people.
func formatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
