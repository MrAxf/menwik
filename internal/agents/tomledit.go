package agents

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// tomlHeader returns the name of the table declared on line ("a.b" for
// "[a.b]" or "[[a.b]]"), or ok=false if the line declares none.
func tomlHeader(line string) (name string, ok bool) {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "[") {
		return "", false
	}
	end := strings.Index(s, "]")
	if end < 0 {
		return "", false
	}
	name = strings.Trim(s[:end], "[")
	return strings.ReplaceAll(strings.ReplaceAll(name, " ", ""), "\t", ""), true
}

// tomlSection finds the lines of table and its subtables: from its header to
// the next header of another table, without the blank lines at the end.
// It returns the line range [start, end), or ok=false.
func tomlSection(lines []string, table string) (start, end int, ok bool) {
	inside := func(name string) bool { return name == table || strings.HasPrefix(name, table+".") }
	start = -1
	for i, line := range lines {
		name, isHeader := tomlHeader(line)
		if !isHeader {
			continue
		}
		if start < 0 {
			if name == table {
				start = i
			}
			continue
		}
		if !inside(name) {
			end = i
			break
		}
	}
	if start < 0 {
		return 0, 0, false
	}
	if end == 0 {
		end = len(lines)
	}
	for end > start+1 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return start, end, true
}

// tomlString quotes s as a TOML basic string.
func tomlString(s string) string { return strconv.Quote(s) }

// editTOMLServer adds (or, with remove, deletes) the [mcp_servers.<name>]
// table of the TOML file at path. Only the lines of that table change, so the
// rest of the file keeps its comments and layout.
func editTOMLServer(f *Files, path, name, command string, args []string, remove bool) error {
	doc, exists, err := f.Read(path)
	if err != nil {
		return err
	}
	if remove && !exists {
		return nil
	}
	var parsed map[string]any
	if _, err := toml.Decode(string(doc), &parsed); err != nil {
		return fmt.Errorf("%s: cannot edit it (%v); fix the file or edit it by hand", path, err)
	}
	table := "mcp_servers." + name
	eol := eolOf(doc)
	lines := strings.Split(string(doc), eol)
	start, end, found := tomlSection(lines, table)

	if remove {
		if !found {
			return nil
		}
		before, after := lines[:start], lines[end:]
		// Drop the blank line that separated the table from what precedes it.
		if len(before) > 0 && strings.TrimSpace(before[len(before)-1]) == "" {
			before = before[:len(before)-1]
		} else if len(before) == 0 && len(after) > 0 && strings.TrimSpace(after[0]) == "" {
			after = after[1:]
		}
		out := strings.Join(append(append([]string{}, before...), after...), eol)
		if strings.TrimSpace(out) == "" {
			return f.Delete(path)
		}
		return f.Write(path, []byte(out))
	}

	quoted := make([]string, len(args))
	want := make([]any, len(args))
	for i, a := range args {
		quoted[i] = tomlString(a)
		want[i] = a
	}
	if servers, ok := parsed["mcp_servers"].(map[string]any); ok {
		if cur, ok := servers[name].(map[string]any); ok &&
			reflect.DeepEqual(cur, map[string]any{"command": command, "args": want}) {
			return nil
		}
	}
	block := []string{
		"[" + table + "]",
		"command = " + tomlString(command),
		"args = [" + strings.Join(quoted, ", ") + "]",
	}
	blockText := strings.Join(block, eol)
	var result string
	switch s := string(doc); {
	case found:
		out := append(append(append([]string{}, lines[:start]...), block...), lines[end:]...)
		result = strings.Join(out, eol)
	case strings.TrimSpace(s) == "":
		result = blockText + eol
	default:
		if !strings.HasSuffix(s, eol) {
			s += eol
		}
		result = s + eol + blockText + eol
	}
	var check map[string]any
	if _, err := toml.Decode(result, &check); err != nil {
		return fmt.Errorf("%s: adding [%s] would break the file (%v); edit it by hand", path, table, err)
	}
	return f.Write(path, []byte(result))
}
