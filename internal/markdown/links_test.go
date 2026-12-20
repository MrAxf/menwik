package markdown

import (
	"slices"
	"testing"
)

func TestExtractLinks(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{"none", "plain text", nil},
		{"simple", "see [[arch/storage]] and [[Home]]", []string{"arch/storage", "home"}},
		{"alias", "[[arch/storage|the storage]]", []string{"arch/storage"}},
		{"anchor", "[[arch/storage#schema]]", []string{"arch/storage"}},
		{"duplicates", "[[a]] [[A]] [[a|x]] [[ a ]]", []string{"a"}},
		{"empty", "[[]] [[ |x]]", nil},
		{"fenced", "[[a]]\n```go\n[[b]]\n```\n[[c]]", []string{"a", "c"}},
		{"tilde fence", "~~~\n[[b]]\n~~~\n[[c]]", []string{"c"}},
		{"inline code", "`[[b]]` and ``x [[c]] x`` but [[d]]", []string{"d"}},
		{"unclosed inline", "a ` [[b]]", []string{"b"}},
		{"memory", "[[memory/release]]", []string{"memory/release"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExtractLinks(tt.content); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRewriteLinks(t *testing.T) {
	tests := []struct {
		name, content, want string
	}{
		{"simple", "see [[home]].", "see [[index]]."},
		{"case and spaces", "[[ Home ]] and [[HOME]]", "[[index]] and [[index]]"},
		{"alias", "[[home|start here]]", "[[index|start here]]"},
		{"anchor", "[[home#intro]] [[home#intro|x]]", "[[index#intro]] [[index#intro|x]]"},
		{"other links", "[[homes]] [[arch/home]] [[home]]", "[[homes]] [[arch/home]] [[index]]"},
		{"fenced", "[[home]]\n```\n[[home]]\n```\n[[home]]", "[[index]]\n```\n[[home]]\n```\n[[index]]"},
		{"inline code", "`[[home]]` [[home]] ``a [[home]]``", "`[[home]]` [[index]] ``a [[home]]``"},
		{"crlf", "[[home]]\r\nnext", "[[index]]\r\nnext"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RewriteLinks(tt.content, "home", "index"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReplaceLinks(t *testing.T) {
	var got []Link
	ReplaceLinks("[[a]] [[B#x]] [[c|see c]] [[d#y|why]] [[ |e]] `[[f]]`", func(l Link) string {
		got = append(got, l)
		return l.Raw
	})
	want := []Link{
		{Raw: "[[a]]", Target: "a", Text: "a"},
		{Raw: "[[B#x]]", Target: "b", Rest: "#x", Text: "B#x"},
		{Raw: "[[c|see c]]", Target: "c", Rest: "|see c", Text: "see c"},
		{Raw: "[[d#y|why]]", Target: "d", Rest: "#y|why", Text: "why"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
