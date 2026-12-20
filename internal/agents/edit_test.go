package agents

import (
	"strings"
	"testing"
)

func TestBlockRoundTrip(t *testing.T) {
	for _, doc := range []string{"", "a\n", "a\n\n", "# T\r\n\r\nx\r\n"} {
		in := upsertBlock([]byte(doc), "body")
		if again := upsertBlock(in, "body"); string(again) != string(in) {
			t.Errorf("%q: second upsert changed the doc", doc)
		}
		out, found := removeBlock(in)
		if !found || string(out) != doc {
			t.Errorf("%q: remove(upsert) = %q", doc, out)
		}
	}
	// A doc without a final line break gets one.
	out, _ := removeBlock(upsertBlock([]byte("a"), "body"))
	if string(out) != "a\n" {
		t.Errorf("remove(upsert(%q)) = %q", "a", out)
	}
}

func TestDiffHunks(t *testing.T) {
	var a, b []string
	for i := range 20 {
		a = append(a, string(rune('a'+i)))
	}
	b = append(b, a...)
	b[1] = "X"
	b = append(b[:15], append([]string{"new"}, b[15:]...)...)
	c := Change{Old: []byte(strings.Join(a, "\n") + "\n"), New: []byte(strings.Join(b, "\n") + "\n"), Action: Updated}
	want := "--- a/f\n+++ b/f\n" +
		"@@ -1,5 +1,5 @@\n a\n-b\n+X\n c\n d\n e\n" +
		"@@ -13,6 +13,7 @@\n m\n n\n o\n+new\n p\n q\n r\n"
	if got := c.Diff("f"); got != want {
		t.Errorf("diff:\n%s\nwant:\n%s", got, want)
	}
}

func TestTOMLSection(t *testing.T) {
	lines := strings.Split("a = 1\n[mcp_servers.menwik]\nx = 1\n[ mcp_servers.menwik.env ]\nA = \"1\"\n\n[mcp_servers.menwiki]\n", "\n")
	start, end, ok := tomlSection(lines, "mcp_servers.menwik")
	if !ok || start != 1 || end != 5 {
		t.Errorf("tomlSection = %d, %d, %v; want 1, 5, true", start, end, ok)
	}
}
