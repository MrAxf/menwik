package textdiff

import "testing"

var labels = Labels{Ours: "ours", Theirs: "theirs"}

func TestMerge3(t *testing.T) {
	for _, tc := range []struct {
		name, base, ours, theirs, want string
		conflict                       bool
	}{
		{"unchanged", "a\nb\n", "a\nb\n", "a\nb\n", "a\nb\n", false},
		{"only ours", "a\nb\n", "a\nX\n", "a\nb\n", "a\nX\n", false},
		{"only theirs", "a\nb\n", "a\nb\n", "Y\nb\n", "Y\nb\n", false},
		{"both, apart", "a\nb\nc\n", "X\nb\nc\n", "a\nb\nY\n", "X\nb\nY\n", false},
		{"same change", "a\nb\n", "a\nX\n", "a\nX\n", "a\nX\n", false},
		{"insert at both ends", "b\n", "a\nb\n", "b\nc\n", "a\nb\nc\n", false},
		{"delete and edit apart", "a\nb\nc\nd\n", "b\nc\nd\n", "a\nb\nc\nX\n", "b\nc\nX\n", false},
		{"conflict", "a\nb\nc\n", "a\nX\nc\n", "a\nY\nc\n",
			"a\n<<<<<<< ours\nX\n=======\nY\n>>>>>>> theirs\nc\n", true},
		{"delete against edit", "a\nb\nc\n", "a\nc\n", "a\nY\nc\n",
			"a\n<<<<<<< ours\n=======\nY\n>>>>>>> theirs\nc\n", true},
		{"common lines stay out", "", "1\nX\n9\n", "1\nY\n9\n",
			"1\n<<<<<<< ours\nX\n=======\nY\n>>>>>>> theirs\n9\n", true},
		{"no final newline", "a\nb\nc", "X\nb\nc", "a\nb\nc", "X\nb\nc", false},
		{"no final newline in conflict", "a", "X", "Y", "<<<<<<< ours\nX\n=======\nY\n>>>>>>> theirs\n", true},
		{"final newline added", "a\nb\nc", "X\nb\nc", "a\nb\nc\n", "X\nb\nc\n", false},
		{"emptied", "a\n", "", "a\n", "", false},
		{"all empty", "", "", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, conflict := Merge3(tc.base, tc.ours, tc.theirs, labels)
			if got != tc.want || conflict != tc.conflict {
				t.Errorf("got %q, %v; want %q, %v", got, conflict, tc.want, tc.conflict)
			}
		})
	}
}

func TestMerge2(t *testing.T) {
	got, conflict := Merge2("a\nX\nc\n", "a\nc\nd\n", labels)
	want := "a\n<<<<<<< ours\nX\n=======\n>>>>>>> theirs\nc\n<<<<<<< ours\n=======\nd\n>>>>>>> theirs\n"
	if got != want || !conflict {
		t.Errorf("got %q, %v", got, conflict)
	}
	if got, conflict := Merge2("a\n", "a\n", labels); got != "a\n" || conflict {
		t.Errorf("equal texts: %q, %v", got, conflict)
	}
}
