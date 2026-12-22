package markdown

import (
	"slices"
	"strings"
	"testing"
)

func TestDocRoundTrip(t *testing.T) {
	long := strings.Repeat("a long title: with # signs ", 12)
	for _, d := range []Doc{
		{Title: "Plain", Body: "text\n"},
		{Title: "Tags", Tags: []string{"a", "true", "x: y", "2024"}, Body: "no final newline"},
		{Title: "2024", Body: ""},
		{Title: "null", Body: "\n\n leading blanks\n\n"},
		{Title: strings.TrimSpace(long), Body: "---\ntitle: not mine\n---\n"},
		{Title: `quotes " ' and \ é 日本`, Body: "a\n---\nb\n"},
		{Title: "- dash", Body: "---"},
	} {
		s, err := RenderDoc(d)
		if err != nil {
			t.Fatal(err)
		}
		for _, in := range []string{s, "\ufeff" + strings.ReplaceAll(s, "\n", "\r\n")} {
			got, err := ParseDoc([]byte(in))
			if err != nil {
				t.Fatalf("%v in\n%s", err, in)
			}
			if got.Title != d.Title || got.Body != d.Body || !slices.Equal(got.Tags, d.Tags) {
				t.Errorf("got %+v, want %+v from\n%s", got, d, in)
			}
		}
	}
}

func TestParseDocForeign(t *testing.T) {
	for _, tc := range []struct {
		in, title, tags, body string
	}{
		{"# Hi\n", "", "", "# Hi\n"},
		{"---\ntitle: A\ntags: x, y\n---\nbody\n", "A", "x| y", "body\n"},
		{"---\ntitle: A\ntags:\n  - x\n  - y\n---\n\nbody\n", "A", "x|y", "body\n"},
		{"---\ntitle: A\n---", "A", "", ""},
		{"---\ntitle:\ntags:\n---\nb", "", "", "b"},
		{"---\nJust prose\n---\nmore\n", "", "", "---\nJust prose\n---\nmore\n"},
		{"---\n\nA rule: never closed\n", "", "", "---\n\nA rule: never closed\n"},
		{"---\n---\nx", "", "", "---\n---\nx"},
	} {
		d, err := ParseDoc([]byte(tc.in))
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if d.Title != tc.title || strings.Join(d.Tags, "|") != tc.tags || d.Body != tc.body {
			t.Errorf("%q: got %+v", tc.in, d)
		}
	}
	for _, in := range []string{"---\ntitle: [unclosed\n---\n", "---\ntitle: {a: b}\n---\n", "---\ntags: {a: b}\n---\n", "\xff\xfe"} {
		if _, err := ParseDoc([]byte(in)); err == nil {
			t.Errorf("%q: want an error", in)
		}
	}
}

func TestRenderDocKeepsOtherKeys(t *testing.T) {
	d, err := ParseDoc([]byte("---\ndate: 2024-01-02 # when\ntitle: Old\ntags: [a]\ndraft: true\n---\n\nbody\n"))
	if err != nil {
		t.Fatal(err)
	}
	d.Title, d.Tags = "New", nil
	got, err := RenderDoc(d)
	if err != nil {
		t.Fatal(err)
	}
	if want := "---\ndate: 2024-01-02 # when\ntitle: New\ndraft: true\n---\n\nbody\n"; got != want {
		t.Errorf("got\n%s", got)
	}
	if len(d.Meta.Content) != 8 {
		t.Error("RenderDoc changed its input")
	}
}

func TestFirstHeading(t *testing.T) {
	for in, want := range map[string]string{
		"intro\n# Title #\n":       "Title",
		"```\n# code\n```\n# Real": "Real",
		"# C#\n":                   "C#",
		"## Two\n#tag\n":           "",
	} {
		if got := FirstHeading(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestImageWithDest(t *testing.T) {
	got := ReplaceImages(`![a](<my pic.png> "T") ![b](x.png)`, func(im Image) string { return im.WithDest("../n.png") })
	if want := `![a](../n.png "T") ![b](../n.png)`; got != want {
		t.Errorf("got %s", got)
	}
}
