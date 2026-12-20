package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// MemorySlug is the read-only index page of the shared memory. Every goal is
// shown as the read-only page MemorySlug + "/" + goal slug.
const MemorySlug = "memory"

// IsMemorySlug reports whether a normalized slug belongs to the virtual
// memory section, which cannot be written.
func IsMemorySlug(slug string) bool {
	return slug == MemorySlug || strings.HasPrefix(slug, MemorySlug+"/")
}

// GoalPageSlug returns the slug of the virtual page of a goal.
func GoalPageSlug(goal string) string { return MemorySlug + "/" + goal }

func readOnlyError(slug string) error {
	return fmt.Errorf("page %q: %w (the memory section is generated from goals and notes)", slug, ErrReadOnly)
}

// memoryPage renders a virtual page from the goals and notes.
func (s *Store) memoryPage(ctx context.Context, slug string) (*Page, error) {
	if slug == MemorySlug {
		return s.memoryIndexPage(ctx)
	}
	goalSlug := strings.TrimPrefix(slug, MemorySlug+"/")
	if strings.Contains(goalSlug, "/") {
		return nil, fmt.Errorf("page %q: %w", slug, ErrNotFound)
	}
	g, err := getGoal(ctx, s.db, goalSlug)
	if err != nil {
		return nil, fmt.Errorf("page %q: %w", slug, ErrNotFound)
	}
	notes, err := goalMemories(ctx, s.db, g.ID)
	if err != nil {
		return nil, err
	}
	return &Page{
		Slug:      slug,
		Title:     g.Title,
		Content:   renderGoal(g, notes),
		ReadOnly:  true,
		CreatedAt: g.CreatedAt,
		UpdatedAt: g.UpdatedAt,
	}, nil
}

func (s *Store) memoryIndexPage(ctx context.Context) (*Page, error) {
	goals, err := s.ListGoals(ctx, "")
	if err != nil {
		return nil, err
	}
	counts := map[int64]int{}
	rows, err := s.db.QueryContext(ctx,
		`SELECT goal_id, count(*) FROM memories WHERE goal_id IS NOT NULL AND superseded_by IS NULL GROUP BY goal_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			_ = rows.Close()
			return nil, err
		}
		counts[id] = n
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	loose, err := goalMemories(ctx, s.db, 0)
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	b.WriteString("# Memory\n\nShared memory of the project's agents: one page per goal.\n")
	if len(goals) == 0 {
		b.WriteString("\n_No goals yet._\n")
	}
	var updated time.Time
	for _, st := range GoalStatuses {
		first := true
		for _, g := range goals {
			if g.Status != st {
				continue
			}
			if first {
				fmt.Fprintf(&b, "\n## %s goals\n\n", capitalize(string(st)))
				first = false
			}
			fmt.Fprintf(&b, "- [[%s]] %s (%s)\n", GoalPageSlug(g.Slug), g.Title, plural(counts[g.ID], "note"))
			if g.UpdatedAt.After(updated) {
				updated = g.UpdatedAt
			}
		}
	}
	if len(loose) > 0 {
		b.WriteString("\n## Notes without a goal\n")
		writeNotes(&b, loose)
	}
	return &Page{Slug: MemorySlug, Title: "Memory", Content: b.String(), ReadOnly: true, UpdatedAt: updated}, nil
}

var sectionTitles = map[MemoryType]string{
	MemoryDecision: "Decisions",
	MemoryFact:     "Facts",
	MemoryProgress: "Progress",
	MemoryQuestion: "Questions",
}

// renderGoal renders the Markdown of a goal page: the current notes grouped by
// type, then the superseded ones.
func renderGoal(g *Goal, notes []Memory) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", g.Title)
	fmt.Fprintf(&b, "**Status:** %s · goal `%s`", g.Status, g.Slug)
	if g.CreatedBy != "" {
		fmt.Fprintf(&b, " · created by %s", g.CreatedBy)
	}
	fmt.Fprintf(&b, " on %s\n", g.CreatedAt.Format(time.DateOnly))
	if g.Description != "" {
		fmt.Fprintf(&b, "\n%s\n", g.Description)
	}
	byType := map[MemoryType][]Memory{}
	var superseded []Memory
	for _, m := range notes {
		if m.SupersededBy != 0 {
			superseded = append(superseded, m)
			continue
		}
		byType[m.Type] = append(byType[m.Type], m)
	}
	if len(notes) == 0 {
		b.WriteString("\n_No notes yet._\n")
	}
	for _, t := range MemoryTypes {
		if len(byType[t]) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s\n", sectionTitles[t])
		writeNotes(&b, byType[t])
	}
	if len(superseded) > 0 {
		b.WriteString("\n## Superseded\n")
		writeNotes(&b, superseded)
	}
	return b.String()
}

// writeNotes writes notes as a Markdown list; continuation lines of a
// multi-line note are indented to stay inside its item.
func writeNotes(b *strings.Builder, notes []Memory) {
	b.WriteString("\n")
	for _, m := range notes {
		content := strings.ReplaceAll(m.Content, "\n", "\n  ")
		fmt.Fprintf(b, "- %s\n  _#%d · %s", content, m.ID, m.Type)
		if m.Agent != "" {
			fmt.Fprintf(b, " · %s", m.Agent)
		}
		fmt.Fprintf(b, " · %s", m.CreatedAt.Format(time.DateOnly))
		if m.SupersededBy != 0 {
			fmt.Fprintf(b, " · superseded by #%d", m.SupersededBy)
		}
		b.WriteString("_")
		for _, t := range m.Tags {
			fmt.Fprintf(b, " `%s`", t)
		}
		b.WriteString("\n")
	}
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// memorySummaries returns the virtual pages whose slug starts with prefix.
func (s *Store) memorySummaries(ctx context.Context, prefix string) ([]PageSummary, error) {
	goals, err := s.ListGoals(ctx, "")
	if err != nil {
		return nil, err
	}
	var out []PageSummary
	if strings.HasPrefix(MemorySlug, prefix) {
		out = append(out, PageSummary{Slug: MemorySlug, Title: "Memory", ReadOnly: true})
	}
	for _, g := range goals {
		slug := GoalPageSlug(g.Slug)
		if strings.HasPrefix(slug, prefix) {
			out = append(out, PageSummary{Slug: slug, Title: g.Title, ReadOnly: true, UpdatedAt: g.UpdatedAt})
		}
	}
	return out, nil
}
