// Package markdown parses the parts of Markdown that menwik cares about.
package markdown

import (
	"regexp"
	"strings"
)

var wikiLink = regexp.MustCompile(`\[\[([^\[\]\n]+)\]\]`)

// ExtractLinks returns the targets of the [[slug]] and [[slug|text]] links in
// content, lowercased, without #anchors and without duplicates, in order of
// appearance. Links inside fenced code blocks and inline code are ignored.
func ExtractLinks(content string) []string {
	var links []string
	seen := map[string]bool{}
	for _, line := range stripCode(content) {
		for _, m := range wikiLink.FindAllStringSubmatch(line, -1) {
			target, _, _ := strings.Cut(m[1], "|")
			target, _, _ = strings.Cut(target, "#")
			target = strings.ToLower(strings.TrimSpace(target))
			if target == "" || seen[target] {
				continue
			}
			seen[target] = true
			links = append(links, target)
		}
	}
	return links
}

// stripCode returns the lines of content that are outside fenced code
// blocks, with inline code spans removed.
func stripCode(content string) []string {
	var out []string
	fence := ""
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		out = append(out, stripInlineCode(line))
	}
	return out
}

func stripInlineCode(line string) string {
	var b strings.Builder
	for {
		start := strings.IndexByte(line, '`')
		if start < 0 {
			b.WriteString(line)
			return b.String()
		}
		// Count the backticks that open the span; it closes with the same run.
		n := 1
		for start+n < len(line) && line[start+n] == '`' {
			n++
		}
		closing := strings.Index(line[start+n:], strings.Repeat("`", n))
		if closing < 0 {
			b.WriteString(line)
			return b.String()
		}
		b.WriteString(line[:start])
		line = line[start+n+closing+n:]
	}
}

// RewriteLinks returns content with every [[from]] link, including the
// [[from|text]] and [[from#anchor]] forms, pointing to the slug to instead.
// The target is compared case-insensitively. Links inside fenced code blocks
// and inline code are left untouched.
func RewriteLinks(content, from, to string) string {
	from = strings.ToLower(strings.TrimSpace(from))
	return ReplaceLinks(content, func(l Link) string {
		if l.Target != from {
			return l.Raw
		}
		return "[[" + to + l.Rest + "]]"
	})
}

// Link is a [[target#anchor|text]] link found by ReplaceLinks.
type Link struct {
	Raw    string // the whole link, brackets included
	Target string // the slug, lowercased and trimmed
	Rest   string // what follows the slug inside the brackets: "#anchor", "|text" or ""
	Text   string // the text after "|", or the target as written (with its anchor)
}

// ReplaceLinks replaces every [[...]] link of content outside code blocks
// and inline code with what fn returns for it.
func ReplaceLinks(content string, fn func(Link) string) string {
	return replaceOutsideCode(content, func(s string) string { return replaceInText(s, fn) })
}

// replaceOutsideCode returns content with fn applied to every piece of text
// outside fenced code blocks and inline code spans.
func replaceOutsideCode(content string, fn func(string) string) string {
	lines := strings.Split(content, "\n")
	fence := ""
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		lines[i] = replaceInLine(line, fn)
	}
	return strings.Join(lines, "\n")
}

// replaceInLine applies fn to the text of one line outside its inline code
// spans.
func replaceInLine(line string, fn func(string) string) string {
	var b strings.Builder
	for {
		start := strings.IndexByte(line, '`')
		if start < 0 {
			b.WriteString(fn(line))
			return b.String()
		}
		n := 1
		for start+n < len(line) && line[start+n] == '`' {
			n++
		}
		closing := strings.Index(line[start+n:], strings.Repeat("`", n))
		if closing < 0 {
			b.WriteString(fn(line))
			return b.String()
		}
		end := start + n + closing + n
		b.WriteString(fn(line[:start]))
		b.WriteString(line[start:end])
		line = line[end:]
	}
}

func replaceInText(s string, fn func(Link) string) string {
	return wikiLink.ReplaceAllStringFunc(s, func(m string) string {
		inner := m[2 : len(m)-2]
		cut := len(inner)
		if i := strings.IndexAny(inner, "|#"); i >= 0 {
			cut = i
		}
		l := Link{Raw: m, Target: strings.ToLower(strings.TrimSpace(inner[:cut])), Rest: inner[cut:]}
		dest, text, _ := strings.Cut(inner, "|")
		l.Text = strings.TrimSpace(text)
		if l.Text == "" {
			l.Text = strings.TrimSpace(dest)
		}
		if l.Target == "" {
			return m
		}
		return fn(l)
	})
}

// inlineLink matches [text](dest), and images so that they can be skipped.
var inlineLink = regexp.MustCompile(`!?\[([^\[\]\n]*)\]\(([^\s()<>]+)\)`)

// ReplaceInlineLinks replaces every [text](dest) link of content outside
// code blocks and inline code with what fn returns for it. Links with a
// title or with brackets in their text are left as they are.
func ReplaceInlineLinks(content string, fn func(raw, text, dest string) string) string {
	return replaceOutsideCode(content, func(s string) string {
		return inlineLink.ReplaceAllStringFunc(s, func(m string) string {
			if m[0] == '!' {
				return m
			}
			sub := inlineLink.FindStringSubmatch(m)
			return fn(m, sub[1], sub[2])
		})
	})
}
