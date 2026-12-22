package textdiff

import (
	"slices"
	"strings"
)

// Labels name the two sides in the conflict markers.
type Labels struct{ Ours, Theirs string }

// Merge3 merges the changes that ours and theirs made to base. Where both
// changed the same lines differently, the result holds both versions between
// conflict markers and conflict is true.
func Merge3(base, ours, theirs string, l Labels) (merged string, conflict bool) {
	b, o, t := splitKeep(base), splitKeep(ours), splitKeep(theirs)
	mo, mt := matches(b, o), matches(b, t)
	m := merger{labels: l}
	i, x, y := 0, 0, 0
	for {
		for i < len(b) && mo[i] == x && mt[i] == y {
			m.write(b[i : i+1])
			i, x, y = i+1, x+1, y+1
		}
		// The chunk ends at the next base line both sides kept.
		j := i
		for j < len(b) && (mo[j] < 0 || mt[j] < 0) {
			j++
		}
		nx, ny := len(o), len(t)
		if j < len(b) {
			nx, ny = mo[j], mt[j]
		}
		cb, co, ct := b[i:j], o[x:nx], t[y:ny]
		switch {
		case slices.Equal(co, cb):
			m.write(ct)
		case slices.Equal(ct, cb), slices.Equal(co, ct):
			m.write(co)
		default:
			m.conflict(co, ct)
		}
		i, x, y = j, nx, ny
		if j == len(b) {
			return m.sb.String(), m.conflicted
		}
	}
}

// Merge2 merges two texts without a common base: every difference is a
// conflict.
func Merge2(ours, theirs string, l Labels) (merged string, conflict bool) {
	m := merger{labels: l}
	var o, t []string
	flush := func() {
		if len(o)+len(t) > 0 {
			m.conflict(o, t)
			o, t = nil, nil
		}
	}
	for _, op := range Lines(splitKeep(ours), splitKeep(theirs)) {
		switch op.Kind {
		case '-':
			o = append(o, op.Text)
		case '+':
			t = append(t, op.Text)
		default:
			flush()
			m.write([]string{op.Text})
		}
	}
	flush()
	return m.sb.String(), m.conflicted
}

type merger struct {
	sb         strings.Builder
	labels     Labels
	conflicted bool
}

func (m *merger) write(lines []string) {
	for _, l := range lines {
		m.sb.WriteString(l)
	}
}

// conflict writes both versions between markers, leaving out of them the
// lines they start and end with in common.
func (m *merger) conflict(ours, theirs []string) {
	pre := 0
	for pre < len(ours) && pre < len(theirs) && ours[pre] == theirs[pre] {
		pre++
	}
	m.write(ours[:pre])
	ours, theirs = ours[pre:], theirs[pre:]
	suf := 0
	for suf < len(ours) && suf < len(theirs) && ours[len(ours)-1-suf] == theirs[len(theirs)-1-suf] {
		suf++
	}
	tail := ours[len(ours)-suf:]
	m.conflicted = true
	m.sb.WriteString("<<<<<<< " + m.labels.Ours + "\n")
	m.writeSide(ours[:len(ours)-suf])
	m.sb.WriteString("=======\n")
	m.writeSide(theirs[:len(theirs)-suf])
	m.sb.WriteString(">>>>>>> " + m.labels.Theirs + "\n")
	m.write(tail)
}

// writeSide writes lines making sure that the marker after them starts its
// own line.
func (m *merger) writeSide(lines []string) {
	m.write(lines)
	if n := len(lines); n > 0 && !strings.HasSuffix(lines[n-1], "\n") {
		m.sb.WriteByte('\n')
	}
}

// splitKeep splits s into lines that keep their line break.
func splitKeep(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// matches returns, for every line of a, the line of b it is paired with, or
// -1 if it was changed or removed.
func matches(a, b []string) []int {
	out := make([]int, 0, len(a))
	j := 0
	for _, op := range Lines(a, b) {
		switch op.Kind {
		case '-':
			out = append(out, -1)
		case '+':
			j++
		default:
			out = append(out, j)
			j++
		}
	}
	return out
}
