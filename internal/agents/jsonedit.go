package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// JSON files are edited by splicing bytes: only the member menwik adds or
// removes changes, so the rest of the file keeps its layout, and removing
// what was added gives back the original bytes.

// jsonMember is a member of a JSON object, located in the document.
type jsonMember struct {
	key      string
	keyStart int // offset of the opening quote of the key
	valStart int
	valEnd   int
}

// jsonObject is a JSON object located in the document.
type jsonObject struct {
	start, end int // offsets of '{' and just after '}'
	members    []jsonMember
}

func (o jsonObject) find(key string) (int, bool) {
	for i, m := range o.members {
		if m.key == key {
			return i, true
		}
	}
	return 0, false
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }

// scanObject locates the object that starts at doc[from:] (after optional
// whitespace) and ends at or before limit.
func scanObject(doc []byte, from, limit int) (jsonObject, error) {
	dec := json.NewDecoder(bytes.NewReader(doc[from:limit]))
	tok, err := dec.Token()
	if err != nil {
		return jsonObject{}, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return jsonObject{}, errors.New("not a JSON object")
	}
	obj := jsonObject{start: from + int(dec.InputOffset()) - 1}
	for dec.More() {
		prev := from + int(dec.InputOffset())
		tok, err := dec.Token()
		if err != nil {
			return jsonObject{}, err
		}
		key, _ := tok.(string)
		m := jsonMember{key: key, keyStart: prev + bytes.IndexByte(doc[prev:], '"')}
		pos := from + int(dec.InputOffset())
		for pos < limit && (isSpace(doc[pos]) || doc[pos] == ':') {
			pos++
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return jsonObject{}, err
		}
		m.valStart, m.valEnd = pos, pos+len(raw)
		obj.members = append(obj.members, m)
	}
	if _, err := dec.Token(); err != nil {
		return jsonObject{}, err
	}
	obj.end = from + int(dec.InputOffset())
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return jsonObject{}, errors.New("unexpected data after the JSON object")
	}
	return obj, nil
}

// lineIndent returns the whitespace that starts the line of doc holding pos,
// or ok=false if something else precedes pos on that line.
func lineIndent(doc []byte, pos int) (string, bool) {
	start := bytes.LastIndexByte(doc[:pos], '\n') + 1
	ind := string(doc[start:pos])
	return ind, strings.TrimLeft(ind, " \t") == ""
}

// indentOf returns the indentation unit of doc: the indentation of its first
// indented line, or two spaces if it has none.
func indentOf(doc []byte) string {
	for _, line := range strings.Split(string(doc), "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed != "" && trimmed != "\r" && len(trimmed) < len(line) {
			return line[:len(line)-len(trimmed)]
		}
	}
	return "  "
}

// marshal is json.Marshal without HTML escaping and without the final newline.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// sameJSON reports whether a and b hold the same JSON value.
func sameJSON(a, b []byte) bool {
	var va, vb any
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

// jsonEditor builds the spliced document.
type jsonEditor struct {
	doc  []byte
	unit string // indentation unit
	eol  string
}

// value formats the compact JSON v for a member indented with indent.
func (e jsonEditor) value(v []byte, indent string) (string, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, v, indent, e.unit); err != nil {
		return "", err
	}
	return withEOL(buf.String(), e.eol), nil
}

// memberIndent is the indentation for a new member of obj.
func (e jsonEditor) memberIndent(obj jsonObject) string {
	if n := len(obj.members); n > 0 {
		if ind, ok := lineIndent(e.doc, obj.members[n-1].keyStart); ok {
			return ind
		}
	}
	ind, _ := lineIndent(e.doc, obj.start)
	return ind + e.unit
}

// insert returns doc with the member key: v added at the end of obj.
func (e jsonEditor) insert(obj jsonObject, key string, v []byte) ([]byte, error) {
	ind := e.memberIndent(obj)
	k, err := marshal(key)
	if err != nil {
		return nil, err
	}
	val, err := e.value(v, ind)
	if err != nil {
		return nil, err
	}
	member := ind + string(k) + ": " + val
	var out string
	if n := len(obj.members); n > 0 {
		at := obj.members[n-1].valEnd
		out = string(e.doc[:at]) + "," + e.eol + member + string(e.doc[at:])
	} else {
		closing, _ := lineIndent(e.doc, obj.start)
		out = string(e.doc[:obj.start]) + "{" + e.eol + member + e.eol + closing + "}" + string(e.doc[obj.end:])
	}
	return []byte(out), nil
}

// replace returns doc with the value of member i of obj set to v.
func (e jsonEditor) replace(obj jsonObject, i int, v []byte) ([]byte, error) {
	m := obj.members[i]
	ind, ok := lineIndent(e.doc, m.keyStart)
	if !ok {
		ind = e.memberIndent(obj)
	}
	val, err := e.value(v, ind)
	if err != nil {
		return nil, err
	}
	return []byte(string(e.doc[:m.valStart]) + val + string(e.doc[m.valEnd:])), nil
}

// remove returns doc without member i of obj, undoing what insert did.
func (e jsonEditor) remove(obj jsonObject, i int) []byte {
	m := obj.members[i]
	switch {
	case i > 0:
		return append(append([]byte{}, e.doc[:obj.members[i-1].valEnd]...), e.doc[m.valEnd:]...)
	case len(obj.members) > 1:
		return append(append([]byte{}, e.doc[:m.keyStart]...), e.doc[obj.members[1].keyStart:]...)
	default:
		return append(append(append([]byte{}, e.doc[:obj.start]...), "{}"...), e.doc[obj.end:]...)
	}
}

// editJSON sets (or, with remove, deletes) container.name in the JSON file at
// path. The file is only rewritten when its content changes. When the entry
// is removed, an emptied container is dropped, and an emptied file is deleted.
func editJSON(f *Files, path, container, name string, entry any, remove bool) error {
	doc, exists, err := f.Read(path)
	if err != nil {
		return err
	}
	if remove && !exists {
		return nil
	}
	fail := func(err error) error {
		return fmt.Errorf("%s: cannot edit it (%v); fix the file or edit it by hand", path, err)
	}
	if len(bytes.TrimSpace(doc)) == 0 {
		if remove {
			return nil
		}
		doc = []byte("{}\n")
	}
	e := jsonEditor{doc: doc, unit: indentOf(doc), eol: eolOf(doc)}
	root, err := scanObject(doc, 0, len(doc))
	if err != nil {
		return fail(err)
	}
	ci, hasCont := root.find(container)
	var cont jsonObject
	if hasCont {
		m := root.members[ci]
		if cont, err = scanObject(doc, m.valStart, m.valEnd); err != nil {
			return fail(fmt.Errorf("%q is not an object", container))
		}
	}
	ni, has := cont.find(name)

	if remove {
		if !has {
			return nil
		}
		var out []byte
		if len(cont.members) == 1 {
			out = e.remove(root, ci)
		} else {
			out = e.remove(cont, ni)
		}
		if out, err := scanObject(out, 0, len(out)); err == nil && len(out.members) == 0 {
			return f.Delete(path)
		}
		return f.Write(path, out)
	}

	want, err := marshal(entry)
	if err != nil {
		return err
	}
	var out []byte
	switch {
	case has && sameJSON(doc[cont.members[ni].valStart:cont.members[ni].valEnd], want):
		return nil
	case has:
		out, err = e.replace(cont, ni, want)
	case hasCont:
		out, err = e.insert(cont, name, want)
	default:
		k, kerr := marshal(name)
		if kerr != nil {
			return kerr
		}
		out, err = e.insert(root, container, []byte("{"+string(k)+":"+string(want)+"}"))
	}
	if err != nil {
		return err
	}
	return f.Write(path, out)
}
