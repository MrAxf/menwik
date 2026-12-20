package agents

import (
	"bytes"
	"strings"
)

// The markers that enclose the menwik section of an instructions file.
const (
	markerStart = "<!-- menwik:start -->"
	markerEnd   = "<!-- menwik:end -->"
)

// eolOf returns the line ending used by doc: CRLF if it has any, else LF.
func eolOf(doc []byte) string {
	if bytes.Contains(doc, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// withEOL rewrites the LF line endings of s to eol.
func withEOL(s, eol string) string {
	if eol == "\n" {
		return s
	}
	return strings.ReplaceAll(s, "\n", eol)
}

// findBlock returns the byte range of the menwik block in doc, from its start
// marker to the end of its end marker, or ok=false if doc has none.
func findBlock(doc string) (start, end int, ok bool) {
	start = strings.Index(doc, markerStart)
	if start < 0 {
		return 0, 0, false
	}
	rel := strings.Index(doc[start:], markerEnd)
	if rel < 0 {
		return 0, 0, false
	}
	return start, start + rel + len(markerEnd), true
}

// upsertBlock puts body between the menwik markers of doc, replacing the
// block if there is one or appending it after a blank line if there is not.
func upsertBlock(doc []byte, body string) []byte {
	eol := eolOf(doc)
	block := withEOL(markerStart+"\n"+strings.TrimRight(body, "\n")+"\n"+markerEnd, eol)
	s := string(doc)
	if start, end, ok := findBlock(s); ok {
		return []byte(s[:start] + block + s[end:])
	}
	if strings.TrimSpace(s) == "" {
		return []byte(block + eol)
	}
	if !strings.HasSuffix(s, "\n") {
		s += eol
	}
	return []byte(s + eol + block + eol)
}

// removeBlock takes the menwik block out of doc together with the line break
// after it and the blank line that upsertBlock put before it, so that
// removeBlock(upsertBlock(doc)) == doc for a doc that ends in a line break.
// found reports whether doc had a block.
func removeBlock(doc []byte) (out []byte, found bool) {
	s := string(doc)
	start, end, ok := findBlock(s)
	if !ok {
		return doc, false
	}
	eol := eolOf(doc)
	before, after := s[:start], s[end:]
	after = strings.TrimPrefix(after, eol)
	if strings.HasSuffix(before, eol+eol) {
		before = strings.TrimSuffix(before, eol)
	} else if before == "" {
		after = strings.TrimPrefix(after, eol)
	}
	return []byte(before + after), true
}

// editInstructions adds or removes the menwik block of the Markdown file at
// path. A file left with nothing but whitespace is deleted.
func editInstructions(f *Files, path string, remove bool) error {
	doc, exists, err := f.Read(path)
	if err != nil {
		return err
	}
	if remove {
		if !exists {
			return nil
		}
		out, found := removeBlock(doc)
		if !found {
			return nil
		}
		if len(bytes.TrimSpace(out)) == 0 {
			return f.Delete(path)
		}
		return f.Write(path, out)
	}
	return f.Write(path, upsertBlock(doc, instructions))
}
