package markdown

import (
	"reflect"
	"testing"
)

func TestExtractImages(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string // destinations
	}{
		{"none", "text [link](x.png)", nil},
		{"simple", "a ![logo](assets/logo.png) b", []string{"assets/logo.png"}},
		{"title", `![x](assets/a.png "A title") ![y](<assets/b c.png>)`, []string{"assets/a.png", "assets/b c.png"}},
		{"duplicates", "![a](assets/a.png)\n![again](assets/a.png)", []string{"assets/a.png"}},
		{"external", "![remote](https://example.com/x.png)", []string{"https://example.com/x.png"}},
		{"inline code", "`![no](assets/no.png)` ![yes](assets/yes.png)", []string{"assets/yes.png"}},
		{"fence", "```\n![no](assets/no.png)\n```\n![yes](assets/yes.png)", []string{"assets/yes.png"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, im := range ExtractImages(tt.content) {
				got = append(got, im.Dest)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReplaceImages(t *testing.T) {
	got := ReplaceImages("see ![a](assets/a.png) and `![b](b.png)`", func(im Image) string { return "[" + im.Alt + "]" })
	if want := "see [a] and `![b](b.png)`"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAssetName(t *testing.T) {
	tests := []struct {
		dest string
		want string
		ok   bool
	}{
		{"assets/logo.png", "logo.png", true},
		{"./assets/logo.png", "logo.png", true},
		{"/assets/logo.png", "logo.png", true},
		{"assets/my%20pic.png", "my pic.png", true},
		{"assets/x.png?raw=1", "x.png", true},
		{"assets/", "", false},
		{"assets/a/b.png", "", false},
		{"assets/..", "", false},
		{"images/x.png", "", false},
		{"https://example.com/assets/x.png", "", false},
	}
	for _, tt := range tests {
		got, ok := AssetName(tt.dest)
		if got != tt.want || ok != tt.ok {
			t.Errorf("AssetName(%q) = %q, %v; want %q, %v", tt.dest, got, ok, tt.want, tt.ok)
		}
	}
}

func TestAssetRefRoundTrip(t *testing.T) {
	for _, name := range []string{"logo.png", "my pic.png", "a:b.png", "100%.png", "shot (1).png", "x[2].png"} {
		ims := ExtractImages(AssetRef(name))
		if len(ims) != 1 {
			t.Fatalf("%q: AssetRef %q not parsed", name, AssetRef(name))
		}
		got, ok := AssetName(ims[0].Dest)
		if !ok || got != name {
			t.Errorf("%q: round trip gave %q, %v (ref %q)", name, got, ok, AssetRef(name))
		}
	}
}
