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
