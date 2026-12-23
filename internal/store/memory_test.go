package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func mustGoal(t *testing.T, s *Store, in GoalInput) *Goal {
	t.Helper()
	g, err := s.CreateGoal(context.Background(), in)
	if err != nil {
		t.Fatalf("create goal %q: %v", in.Slug, err)
	}
	return g
}

func mustAdd(t *testing.T, s *Store, in MemoryInput) *Memory {
	t.Helper()
	m, err := s.AddMemory(context.Background(), in)
	if err != nil {
		t.Fatalf("add memory %q: %v", in.Content, err)
	}
	return m
}

func TestGoals(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()

	g := mustGoal(t, s, GoalInput{Slug: " Auth Flow ", Description: "Login with tokens.", Author: "claude"})
	if g.Slug != "auth-flow" || g.Title != "auth-flow" || g.Status != GoalOpen || g.CreatedBy != "claude" {
		t.Errorf("goal = %+v", g)
	}
	mustGoal(t, s, GoalInput{Slug: "search", Title: "Search"})

	if _, err := s.CreateGoal(ctx, GoalInput{Slug: "auth-flow"}); !errors.Is(err, ErrExists) {
		t.Errorf("duplicate goal: %v", err)
	}
	if _, err := s.CreateGoal(ctx, GoalInput{Slug: "a/b"}); !errors.Is(err, ErrInvalidSlug) {
		t.Errorf("nested goal slug: %v", err)
	}
	if _, err := s.GetGoal(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing goal: %v", err)
	}

	done, err := s.SetGoalStatus(ctx, "search", GoalDone)
	if err != nil || done.Status != GoalDone {
		t.Fatalf("set status = %+v, %v", done, err)
	}
	if _, err := s.SetGoalStatus(ctx, "search", "closed"); !errors.Is(err, ErrInvalidGoalStatus) {
		t.Errorf("invalid status: %v", err)
	}
	if _, err := s.SetGoalStatus(ctx, "missing", GoalDone); !errors.Is(err, ErrNotFound) {
		t.Errorf("status of missing goal: %v", err)
	}

	slugs := func(status GoalStatus) []string {
		goals, err := s.ListGoals(ctx, status)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, g := range goals {
			out = append(out, g.Slug)
		}
		return out
	}
	if got := slugs(""); !slices.Equal(got, []string{"auth-flow", "search"}) {
		t.Errorf("all goals = %q", got)
	}
	if got := slugs(GoalOpen); !slices.Equal(got, []string{"auth-flow"}) {
		t.Errorf("open goals = %q", got)
	}
}

func TestAddMemory(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	mustGoal(t, s, GoalInput{Slug: "auth"})

	m := mustAdd(t, s, MemoryInput{Goal: "Auth", Type: "Decision", Content: "  Use JWT.  ",
		Tags: []string{"Security", "token store", "security"}, Agent: "codex"})
	if m.Goal != "auth" || m.Type != MemoryDecision || m.Content != "Use JWT." || m.Agent != "codex" ||
		!slices.Equal(m.Tags, []string{"security", "token-store"}) || m.SupersededBy != 0 {
		t.Errorf("memory = %+v", m)
	}
	loose := mustAdd(t, s, MemoryInput{Type: MemoryFact, Content: "No goal here."})
	if loose.Goal != "" {
		t.Errorf("loose note goal = %q", loose.Goal)
	}

	tests := []struct {
		name string
		in   MemoryInput
		want error
	}{
		{"bad type", MemoryInput{Type: "todo", Content: "x"}, ErrInvalidMemoryType},
		{"empty", MemoryInput{Type: MemoryFact, Content: " \n "}, ErrEmptyContent},
		{"missing goal", MemoryInput{Goal: "nope", Type: MemoryFact, Content: "x"}, ErrNotFound},
		{"missing superseded", MemoryInput{Type: MemoryFact, Content: "x", Supersedes: []int64{999}}, ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.AddMemory(ctx, tt.in); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}

	// A new note supersedes the old one; superseding it again fails and
	// leaves nothing behind.
	newer := mustAdd(t, s, MemoryInput{Goal: "auth", Type: MemoryDecision, Content: "Use opaque tokens.", Supersedes: []int64{m.ID}})
	old, err := s.GetMemory(ctx, m.ID)
	if err != nil || old.SupersededBy != newer.ID {
		t.Fatalf("old note = %+v, %v", old, err)
	}
	if _, err := s.AddMemory(ctx, MemoryInput{Type: MemoryFact, Content: "again", Supersedes: []int64{m.ID}}); !errors.Is(err, ErrSuperseded) {
		t.Errorf("supersede twice: %v", err)
	}
	if res, _ := s.SearchMemories(ctx, "again", MemoryFilter{IncludeSuperseded: true}); len(res) != 0 {
		t.Errorf("failed add left a note: %+v", res)
	}
}

func TestSearchMemories(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	mustGoal(t, s, GoalInput{Slug: "auth", Title: "Authentication"})
	mustGoal(t, s, GoalInput{Slug: "ui"})
	jwt := mustAdd(t, s, MemoryInput{Goal: "auth", Type: MemoryDecision, Content: "Usamos JWT para la sesión.", Tags: []string{"security"}})
	mustAdd(t, s, MemoryInput{Goal: "auth", Type: MemoryQuestion, Content: "How long do tokens live?"})
	mustAdd(t, s, MemoryInput{Goal: "ui", Type: MemoryProgress, Content: "Session screen done."})
	mustAdd(t, s, MemoryInput{Goal: "auth", Type: MemoryDecision, Content: "Rotate refresh tokens.", Supersedes: []int64{jwt.ID}})

	contents := func(query string, f MemoryFilter) []string {
		t.Helper()
		res, err := s.SearchMemories(ctx, query, f)
		if err != nil {
			t.Fatalf("search %q %+v: %v", query, f, err)
		}
		var out []string
		for _, r := range res {
			out = append(out, r.Content)
		}
		slices.Sort(out)
		return out
	}
	tests := []struct {
		name  string
		query string
		f     MemoryFilter
		want  []string
	}{
		{"superseded hidden", "jwt", MemoryFilter{}, nil},
		{"superseded included", "jwt", MemoryFilter{IncludeSuperseded: true}, []string{"Usamos JWT para la sesión."}},
		{"diacritics", "sesion", MemoryFilter{IncludeSuperseded: true}, []string{"Usamos JWT para la sesión."}},
		{"prefix", "token*", MemoryFilter{}, []string{"How long do tokens live?", "Rotate refresh tokens."}},
		{"by goal", "", MemoryFilter{Goal: "auth"}, []string{"How long do tokens live?", "Rotate refresh tokens."}},
		{"by type", "", MemoryFilter{Type: MemoryProgress}, []string{"Session screen done."}},
		{"by tag", "", MemoryFilter{Tag: "Security", IncludeSuperseded: true}, []string{"Usamos JWT para la sesión."}},
		{"tag in fts", "security", MemoryFilter{IncludeSuperseded: true}, []string{"Usamos JWT para la sesión."}},
		{"query and goal", "tokens", MemoryFilter{Goal: "ui"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := contents(tt.query, tt.f); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	res, _ := s.SearchMemories(ctx, "refresh", MemoryFilter{})
	if len(res) != 1 || res[0].Goal != "auth" || res[0].GoalTitle != "Authentication" || !strings.Contains(res[0].Snippet, "[refresh]") {
		t.Errorf("result = %+v", res)
	}
	if _, err := s.SearchMemories(ctx, "", MemoryFilter{Type: "todo"}); !errors.Is(err, ErrInvalidMemoryType) {
		t.Errorf("bad type filter: %v", err)
	}
	if res, _ := s.SearchMemories(ctx, "", MemoryFilter{Limit: 1}); len(res) != 1 || res[0].Content != "Rotate refresh tokens." {
		t.Errorf("newest first = %+v", res)
	}
}

func TestUnifiedSearch(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	mustCreate(t, s, PageInput{Slug: "arch/auth", Title: "Auth", Content: "Tokens are signed."})
	mustGoal(t, s, GoalInput{Slug: "login", Title: "Login"})
	n := mustAdd(t, s, MemoryInput{Goal: "login", Type: MemoryDecision, Content: "Tokens expire after an hour."})
	mustAdd(t, s, MemoryInput{Type: MemoryFact, Content: "Loose tokens note."})

	res, err := s.Search(ctx, "tokens", SearchFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]SearchResult{}
	for _, r := range res {
		got[string(r.Kind)+":"+r.Slug] = r
	}
	if len(res) != 3 {
		t.Fatalf("results = %+v", res)
	}
	if _, ok := got["page:arch/auth"]; !ok {
		t.Errorf("missing page: %+v", res)
	}
	if r, ok := got["memory:memory/login"]; !ok || r.MemoryID != n.ID || r.MemoryType != MemoryDecision || r.Title != "Login" {
		t.Errorf("goal note: %+v", res)
	}
	if r, ok := got["memory:memory"]; !ok || r.Title != "Memory" {
		t.Errorf("loose note: %+v", res)
	}
	if res, _ := s.Search(ctx, "tokens", SearchFilter{Limit: 2}); len(res) != 2 {
		t.Errorf("limit: %+v", res)
	}
	for i := 1; i < len(res); i++ {
		if res[i].Rank < res[i-1].Rank {
			t.Errorf("not sorted by rank: %+v", res)
		}
	}
}

func TestMemoryPages(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	mustGoal(t, s, GoalInput{Slug: "auth", Title: "Authentication", Description: "Who can log in.", Author: "claude"})
	mustGoal(t, s, GoalInput{Slug: "old"})
	if _, err := s.SetGoalStatus(ctx, "old", GoalAbandoned); err != nil {
		t.Fatal(err)
	}
	first := mustAdd(t, s, MemoryInput{Goal: "auth", Type: MemoryDecision, Content: "Use JWT.", Agent: "codex"})
	mustAdd(t, s, MemoryInput{Goal: "auth", Type: MemoryDecision, Content: "Use opaque tokens.\nStored in redis.",
		Tags: []string{"security"}, Supersedes: []int64{first.ID}})
	mustAdd(t, s, MemoryInput{Goal: "auth", Type: MemoryQuestion, Content: "Token lifetime?"})
	mustAdd(t, s, MemoryInput{Type: MemoryFact, Content: "A loose fact."})

	p, err := s.GetPage(ctx, "Memory/Auth")
	if err != nil {
		t.Fatal(err)
	}
	if p.Slug != "memory/auth" || p.Title != "Authentication" || !p.ReadOnly {
		t.Errorf("page = %+v", p)
	}
	for _, want := range []string{
		"# Authentication", "**Status:** open", "created by claude", "Who can log in.",
		"## Decisions", "- Use opaque tokens.\n  Stored in redis.", "`security`",
		"## Questions", "Token lifetime?",
		"## Superseded", "- Use JWT.", "superseded by #2",
	} {
		if !strings.Contains(p.Content, want) {
			t.Errorf("goal page lacks %q:\n%s", want, p.Content)
		}
	}
	if strings.Index(p.Content, "Use JWT.") < strings.Index(p.Content, "## Superseded") {
		t.Errorf("superseded note outside its section:\n%s", p.Content)
	}

	idx, err := s.GetPage(ctx, "memory")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Open goals", "[[memory/auth]] Authentication (2 notes)",
		"## Abandoned goals", "[[memory/old]] old (0 notes)", "## Notes without a goal", "A loose fact."} {
		if !strings.Contains(idx.Content, want) {
			t.Errorf("index lacks %q:\n%s", want, idx.Content)
		}
	}

	for _, slug := range []string{"memory/missing", "memory/auth/x"} {
		if _, err := s.GetPage(ctx, slug); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetPage(%q): %v", slug, err)
		}
	}

	// The memory section is read-only.
	if _, err := s.CreatePage(ctx, PageInput{Slug: "memory/new", Content: "x"}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("create: %v", err)
	}
	if _, err := s.UpdatePage(ctx, PageInput{Slug: "memory/auth", Content: "x"}, 1); !errors.Is(err, ErrReadOnly) {
		t.Errorf("update: %v", err)
	}
	if err := s.DeletePage(ctx, "memory"); !errors.Is(err, ErrReadOnly) {
		t.Errorf("delete: %v", err)
	}
	if _, err := s.CreatePage(ctx, PageInput{Slug: "memoryless", Content: "x"}); err != nil {
		t.Errorf("a slug that only starts with memory is writable: %v", err)
	}

	// Pages link to goals with [[memory/<goal>]].
	mustCreate(t, s, PageInput{Slug: "home", Content: "See [[memory/auth]]."})
	refs, err := s.Backlinks(ctx, "memory/auth")
	if err != nil || len(refs) != 1 || refs[0].Slug != "home" {
		t.Errorf("backlinks = %+v, %v", refs, err)
	}

	list, err := s.ListPages(ctx, "memory")
	if err != nil {
		t.Fatal(err)
	}
	var slugs []string
	for _, p := range list {
		slugs = append(slugs, p.Slug)
	}
	if !slices.Equal(slugs, []string{"memory", "memory/auth", "memory/old", "memoryless"}) {
		t.Errorf("list memory = %q", slugs)
	}
	if list, _ := s.ListPages(ctx, "memory/a"); len(list) != 1 || !list[0].ReadOnly || list[0].Title != "Authentication" {
		t.Errorf("list memory/a = %+v", list)
	}
}
