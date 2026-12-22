package agents

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/MrAxf/menwik/internal/textdiff"
)

const diffContext = 3

// Diff returns the change as a unified diff, naming the file name.
func (c Change) Diff(name string) string {
	name = filepath.ToSlash(name)
	oldName, newName := "a/"+name, "b/"+name
	if strings.HasPrefix(name, "~/") || filepath.IsAbs(name) {
		oldName, newName = name, name
	}
	if c.Action == Created {
		oldName = "/dev/null"
	}
	if c.Action == Removed {
		newName = "/dev/null"
	}
	ops := textdiff.Lines(textdiff.Split(string(c.Old)), textdiff.Split(string(c.New)))

	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", oldName, newName)
	for k := 0; k < len(ops); {
		if ops[k].Kind == ' ' {
			k++
			continue
		}
		// A hunk spans the changes that are at most 2*diffContext lines apart.
		start := max(k-diffContext, 0)
		end := k
		for end < len(ops) {
			if ops[end].Kind != ' ' {
				end++
				continue
			}
			run := end
			for run < len(ops) && ops[run].Kind == ' ' {
				run++
			}
			if run == len(ops) || run-end > 2*diffContext {
				end = min(end+diffContext, len(ops))
				break
			}
			end = run
		}
		oldStart, newStart := 1, 1
		for _, op := range ops[:start] {
			if op.Kind != '+' {
				oldStart++
			}
			if op.Kind != '-' {
				newStart++
			}
		}
		oldLen, newLen := 0, 0
		for _, op := range ops[start:end] {
			if op.Kind != '+' {
				oldLen++
			}
			if op.Kind != '-' {
				newLen++
			}
		}
		if oldLen == 0 {
			oldStart--
		}
		if newLen == 0 {
			newStart--
		}
		fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n", oldStart, oldLen, newStart, newLen)
		for _, op := range ops[start:end] {
			sb.WriteByte(op.Kind)
			sb.WriteString(op.Text)
			sb.WriteByte('\n')
		}
		k = end
	}
	return sb.String()
}
