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
