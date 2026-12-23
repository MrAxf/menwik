package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/MrAxf/menwik/internal/store"
)

// connect starts a server over s and returns a client session named client.
func connect(t *testing.T, s *store.Store, opts Options, client string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := New(s, opts).Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: client, Version: "v0.0.1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "menwik.db"), store.Options{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// call runs a tool and decodes its structured output into out (if not nil).
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any, out any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if out != nil {
		if res.IsError {
			t.Fatalf("%s: tool error: %s", name, text(res))
		}
		b, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s: decode %s: %v", name, b, err)
		}
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func wantError(t *testing.T, res *mcp.CallToolResult, contains ...string) {
	t.Helper()
	if !res.IsError {
		t.Fatalf("want a tool error, got %s", text(res))
	}
	msg := text(res)
	for _, c := range contains {
		if !strings.Contains(msg, c) {
			t.Errorf("error %q does not contain %q", msg, c)
		}
	}
}

func TestListTools(t *testing.T) {
	cs := connect(t, openStore(t), Options{}, "test-agent")
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if tool.InputSchema == nil || tool.Description == "" {
			t.Errorf("tool %s: missing input schema or description", tool.Name)
		}
	}
	slices.Sort(names)
	want := []string{"asset_get", "goal_create", "goal_get", "goal_list", "goal_set_status",
		"memory_add", "memory_search", "wiki_list", "wiki_read", "wiki_search", "wiki_write"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}
	if init := cs.InitializeResult(); init == nil || !strings.Contains(init.Instructions, "wiki_search") {
		t.Errorf("server instructions missing")
	}
}

func TestWikiTools(t *testing.T) {
	cs := connect(t, openStore(t), Options{}, "test-agent")

	var w writeOut
	call(t, cs, "wiki_write", map[string]any{
		"slug": "arch/storage", "title": "Storage", "content": "SQLite with WAL and FTS5.",
		"tags": []string{"db"}, "expected_version": 0,
	}, &w)
	if w.Version != 1 || !w.Created || w.Slug != "arch/storage" {
		t.Fatalf("create = %+v", w)
	}
	call(t, cs, "wiki_write", map[string]any{
		"slug": "home", "content": "See [[arch/storage]].", "expected_version": 0,
	}, &w)

	var p pageOut
	call(t, cs, "wiki_read", map[string]any{"slug": "arch/storage"}, &p)
	if p.UpdatedBy != "test-agent" || p.Version != 1 || p.Title != "Storage" || !slices.Equal(p.Tags, []string{"db"}) {
		t.Errorf("read = %+v", p)
	}
	if len(p.Backlinks) != 1 || p.Backlinks[0].Slug != "home" {
		t.Errorf("backlinks = %+v", p.Backlinks)
	}

	var s searchOut
	call(t, cs, "wiki_search", map[string]any{"query": "fts5"}, &s)
	if len(s.Results) != 1 || s.Results[0].Slug != "arch/storage" || s.Results[0].Kind != "page" {
		t.Errorf("search = %+v", s)
	}
	call(t, cs, "wiki_search", map[string]any{"query": "nothing-matches"}, &s)
	if len(s.Results) != 0 {
		t.Errorf("empty search = %+v", s)
	}

	var l listOut
	call(t, cs, "wiki_list", map[string]any{"prefix": "arch"}, &l)
	if len(l.Pages) != 1 || l.Pages[0].Slug != "arch/storage" {
		t.Errorf("list = %+v", l)
	}

	// Update with the right version, then a stale write gets the current content.
	w = writeOut{}
	call(t, cs, "wiki_write", map[string]any{
		"slug": "arch/storage", "title": "Storage", "content": "SQLite, WAL, FTS5 and bm25.", "expected_version": 1,
	}, &w)
	if w.Version != 2 || w.Created {
		t.Fatalf("update = %+v", w)
	}
	res := call(t, cs, "wiki_write", map[string]any{
		"slug": "arch/storage", "content": "stale edit", "expected_version": 1,
	}, nil)
	wantError(t, res, "Version conflict", "current version is 2", "test-agent", "expected_version 2", "SQLite, WAL, FTS5 and bm25.")

	wantError(t, call(t, cs, "wiki_write", map[string]any{"slug": "home", "content": "x", "expected_version": 0}, nil),
		"already exists", "wiki_read")
	wantError(t, call(t, cs, "wiki_write", map[string]any{"slug": "memory/x", "content": "x", "expected_version": 0}, nil),
		"read-only", "memory_add")
	wantError(t, call(t, cs, "wiki_read", map[string]any{"slug": "missing"}, nil), "not found")
	wantError(t, call(t, cs, "wiki_read", map[string]any{}, nil)) // slug is required
}

func TestMemoryTools(t *testing.T) {
	cs := connect(t, openStore(t), Options{}, "test-agent")

	var g goal
	call(t, cs, "goal_create", map[string]any{"slug": "auth", "title": "Authentication"}, &g)
	if g.Status != "open" || g.CreatedBy != "test-agent" || g.Page != "memory/auth" {
		t.Fatalf("goal = %+v", g)
	}

	var n memoryAddOut
	call(t, cs, "memory_add", map[string]any{
		"type": "decision", "content": "Use JWT tokens", "goal": "auth", "tags": []string{"security"},
	}, &n)
	if n.ID == 0 || n.Agent != "test-agent" || n.Page != "memory/auth" {
		t.Fatalf("note = %+v", n)
	}
	var n2 memoryAddOut
	call(t, cs, "memory_add", map[string]any{
		"type": "decision", "content": "Use opaque session tokens", "goal": "auth", "supersedes": []int64{n.ID},
	}, &n2)
	wantError(t, call(t, cs, "memory_add", map[string]any{"type": "rumor", "content": "x"}, nil), "invalid memory type")

	var ns notesOut
	call(t, cs, "memory_search", map[string]any{"query": "tokens"}, &ns)
	if len(ns.Notes) != 1 || ns.Notes[0].ID != n2.ID || ns.Notes[0].Snippet == "" {
		t.Errorf("search = %+v", ns)
	}

	var gg goalGetOut
	call(t, cs, "goal_get", map[string]any{"slug": "auth", "include_superseded": true}, &gg)
	if gg.Title != "Authentication" || len(gg.Notes) != 2 || gg.Notes[0].ID != n.ID || gg.Notes[0].SupersededBy != n2.ID {
		t.Errorf("goal_get = %+v", gg)
	}
	gg = goalGetOut{}
	call(t, cs, "goal_get", map[string]any{"slug": "auth"}, &gg)
	if len(gg.Notes) != 1 {
		t.Errorf("goal_get without superseded = %+v", gg.Notes)
	}

	call(t, cs, "goal_set_status", map[string]any{"slug": "auth", "status": "done"}, &g)
	if g.Status != "done" {
		t.Errorf("status = %s", g.Status)
	}
	var gl goalListOut
	call(t, cs, "goal_list", map[string]any{"status": "open"}, &gl)
	if len(gl.Goals) != 0 {
		t.Errorf("open goals = %+v", gl)
	}
	call(t, cs, "goal_list", map[string]any{}, &gl)
	if len(gl.Goals) != 1 {
		t.Errorf("goals = %+v", gl)
	}

	var p pageOut
	call(t, cs, "wiki_read", map[string]any{"slug": "memory/auth"}, &p)
	if !p.ReadOnly || !strings.Contains(p.Content, "Use opaque session tokens") {
		t.Errorf("memory page = %+v", p)
	}
}

func TestAgentFromEnvWins(t *testing.T) {
	s := openStore(t)
	cs := connect(t, s, Options{Agent: "codex"}, "test-agent")
	var w writeOut
	call(t, cs, "wiki_write", map[string]any{"slug": "a", "content": "x", "expected_version": 0}, &w)
	p, err := s.GetPage(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if p.UpdatedBy != "codex" {
		t.Errorf("updated_by = %q, want codex", p.UpdatedBy)
	}
}

func TestAssetGet(t *testing.T) {
	s := openStore(t)
	png := []byte("\x89PNG\r\n\x1a\nfake")
	if _, err := s.PutAsset(context.Background(), "logo.png", "", png); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutAsset(context.Background(), "notes.txt", "", []byte("plain")); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, s, Options{}, "test-agent")

	res := call(t, cs, "asset_get", map[string]any{"name": "assets/logo.png"}, nil)
	if res.IsError {
		t.Fatal(text(res))
	}
	var img *mcp.ImageContent
	for _, c := range res.Content {
		if ic, ok := c.(*mcp.ImageContent); ok {
			img = ic
		}
	}
	if img == nil || img.MIMEType != "image/png" || string(img.Data) != string(png) {
		t.Fatalf("image = %+v", img)
	}

	res = call(t, cs, "asset_get", map[string]any{"name": "notes.txt"}, nil)
	var emb *mcp.EmbeddedResource
	for _, c := range res.Content {
		if e, ok := c.(*mcp.EmbeddedResource); ok {
			emb = e
		}
	}
	if emb == nil || string(emb.Resource.Blob) != "plain" {
		t.Fatalf("embedded = %+v", emb)
	}
	wantError(t, call(t, cs, "asset_get", map[string]any{"name": "nope.png"}, nil), "not found")
}

// Lists are cut by default, and say so: they go into the agent's context.
func TestListsAreBounded(t *testing.T) {
	s := openStore(t)
	for i := range 130 {
		_, err := s.CreatePage(context.Background(), store.PageInput{
			Slug: fmt.Sprintf("obj/%03d", i), Content: "thing [[guide]]", Tags: []string{"part"}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreatePage(context.Background(), store.PageInput{Slug: "guide", Content: "how to"}); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, s, Options{}, "test-agent")

	var p pageOut
	call(t, cs, "wiki_read", map[string]any{"slug": "guide"}, &p)
	if len(p.Backlinks) != 20 || p.BacklinksTotal != 130 {
		t.Errorf("backlinks = %d of %d", len(p.Backlinks), p.BacklinksTotal)
	}
	p = pageOut{}
	call(t, cs, "wiki_read", map[string]any{"slug": "guide", "backlinks_limit": 200}, &p)
	if len(p.Backlinks) != 130 || p.BacklinksTotal != 0 {
		t.Errorf("all backlinks = %d of %d", len(p.Backlinks), p.BacklinksTotal)
	}

	var l listOut
	call(t, cs, "wiki_list", map[string]any{"prefix": "obj/"}, &l)
	if len(l.Pages) != 100 || l.Total != 130 {
		t.Errorf("list = %d of %d", len(l.Pages), l.Total)
	}
	call(t, cs, "wiki_list", map[string]any{"prefix": "obj/", "offset": 125}, &l)
	if len(l.Pages) != 5 || l.Pages[0].Slug != "obj/125" {
		t.Errorf("second part = %+v", l.Pages)
	}
	call(t, cs, "wiki_list", map[string]any{"prefix": "obj/", "offset": 999}, &l)
	if len(l.Pages) != 0 || l.Total != 130 {
		t.Errorf("past the end = %+v", l)
	}

	var r searchOut
	call(t, cs, "wiki_search", map[string]any{"query": "part", "limit": 130}, &r)
	if len(r.Results) != 130 || r.More {
		t.Errorf("exact limit = %d, more %v", len(r.Results), r.More)
	}
	r = searchOut{}
	call(t, cs, "wiki_search", map[string]any{"tags": []string{"part"}, "prefix": "obj/", "limit": 5}, &r)
	if len(r.Results) != 5 || !r.More {
		t.Errorf("tag search = %d, more %v", len(r.Results), r.More)
	}
}
