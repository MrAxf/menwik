package markdown

import (
	"net/url"
	"regexp"
	"strings"
)

// imageRef matches ![alt](dest) and ![alt](dest "title"); dest may be
// wrapped in <>.
var imageRef = regexp.MustCompile(`!\[([^\]\n]*)\]\(\s*(<[^>\n]*>|[^\s()\n]+)(?:\s+(?:"[^"\n]*"|'[^'\n]*'))?\s*\)`)

// Image is a ![alt](dest) image reference.
type Image struct {
	Raw  string // the whole reference
	Alt  string
	Dest string // the destination, without <> or title
}

// AssetPrefix is the folder images stored as assets are referenced from.
const AssetPrefix = "assets/"

// AssetRef returns the reference to the asset name: ![name](assets/name).
func AssetRef(name string) string {
	alt := strings.NewReplacer("[", "", "]", "").Replace(name)
	return "![" + alt + "](" + EscapeDest(AssetPrefix+name) + ")"
}

// EscapeDest escapes a slash-separated relative path for use as a link or
// image destination.
func EscapeDest(p string) string {
	dest := (&url.URL{Path: p}).EscapedPath()
	return strings.NewReplacer("(", "%28", ")", "%29").Replace(dest)
}

// WithDest returns the reference pointing to dest, which must be already
// escaped. The alt text and the title are kept.
func (im Image) WithDest(dest string) string {
	loc := imageRef.FindStringSubmatchIndex(im.Raw)
	if loc == nil {
		return im.Raw
	}
	return im.Raw[:loc[4]] + dest + im.Raw[loc[5]:]
}

// ExtractImages returns the image references of content outside code blocks
// and inline code, in order of appearance and without repeated destinations.
func ExtractImages(content string) []Image {
	var out []Image
	seen := map[string]bool{}
	ReplaceImages(content, func(im Image) string {
		if !seen[im.Dest] {
			seen[im.Dest] = true
			out = append(out, im)
		}
		return im.Raw
	})
	return out
}

// ReplaceImages replaces every image reference of content outside code
// blocks and inline code with what fn returns for it.
func ReplaceImages(content string, fn func(Image) string) string {
	return replaceOutsideCode(content, func(s string) string {
		return imageRef.ReplaceAllStringFunc(s, func(m string) string {
			sub := imageRef.FindStringSubmatch(m)
			dest := strings.TrimSuffix(strings.TrimPrefix(sub[2], "<"), ">")
			return fn(Image{Raw: m, Alt: sub[1], Dest: strings.TrimSpace(dest)})
		})
	})
}

// AssetName returns the asset an image destination refers to: the name
// after assets/ (or ./assets/, /assets/), URL-decoded. Other destinations,
// such as URLs or other folders, are not assets.
func AssetName(dest string) (string, bool) {
	d := strings.TrimPrefix(strings.TrimPrefix(dest, "./"), "/")
	rest, ok := strings.CutPrefix(d, AssetPrefix)
	if !ok || rest == "" {
		return "", false
	}
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	if u, err := url.PathUnescape(rest); err == nil {
		rest = u
	}
	if rest == "" || rest == "." || rest == ".." || strings.ContainsAny(rest, `/\`) {
		return "", false
	}
	return rest, true
}
