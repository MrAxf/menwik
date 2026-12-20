package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// GoalStatus is the state of a goal.
type GoalStatus string

// Goal statuses.
const (
	GoalOpen      GoalStatus = "open"
	GoalDone      GoalStatus = "done"
	GoalAbandoned GoalStatus = "abandoned"
)

// GoalStatuses lists every goal status in display order.
var GoalStatuses = []GoalStatus{GoalOpen, GoalDone, GoalAbandoned}

// ParseGoalStatus validates a goal status.
func ParseGoalStatus(s string) (GoalStatus, error) {
	st := GoalStatus(strings.ToLower(strings.TrimSpace(s)))
	for _, v := range GoalStatuses {
		if st == v {
			return st, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want open, done or abandoned)", ErrInvalidGoalStatus, s)
}

// MemoryType is the kind of a memory note.
type MemoryType string

// Memory note types.
const (
	MemoryDecision MemoryType = "decision"
	MemoryFact     MemoryType = "fact"
	MemoryProgress MemoryType = "progress"
	MemoryQuestion MemoryType = "question"
)

// MemoryTypes lists every note type in display order.
var MemoryTypes = []MemoryType{MemoryDecision, MemoryFact, MemoryProgress, MemoryQuestion}

// ParseMemoryType validates a note type.
func ParseMemoryType(s string) (MemoryType, error) {
	t := MemoryType(strings.ToLower(strings.TrimSpace(s)))
	for _, v := range MemoryTypes {
		if t == v {
			return t, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want fact, decision, progress or question)", ErrInvalidMemoryType, s)
}

// Goal groups memory notes about one objective.
type Goal struct {
	ID          int64
	Slug        string
	Title       string
	Description string
	Status      GoalStatus
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// GoalInput is what creating a goal sets.
type GoalInput struct {
	Slug        string
	Title       string // defaults to the slug
	Description string
	Author      string // recorded in created_by
}

// Memory is a note in the shared memory.
type Memory struct {
	ID           int64
	Goal         string // goal slug; empty for notes without a goal
	GoalTitle    string
	Type         MemoryType
	Content      string
	Tags         []string
	Agent        string
	CreatedAt    time.Time
	SupersededBy int64 // 0 while the note is current
}

// MemoryInput is what adding a note sets.
type MemoryInput struct {
	Goal       string // optional goal slug
	Type       MemoryType
	Content    string
	Tags       []string
	Agent      string
	Supersedes []int64 // notes that the new one makes obsolete
}

// MemoryFilter narrows SearchMemories.
type MemoryFilter struct {
	Goal              string
	Type              MemoryType
	Tag               string
	IncludeSuperseded bool
	Limit             int // default 20
}

// MemoryResult is a note found by SearchMemories.
type MemoryResult struct {
	Memory
	Snippet string  // matched terms are wrapped in [ ]; empty without a query
	Rank    float64 // bm25; lower is better; 0 without a query
}

// normalizeGoalSlug normalizes a goal slug, which is a single segment.
func normalizeGoalSlug(s string) (string, error) {
	n, err := NormalizeSlug(s)
	if err != nil {
		return "", err
	}
	if strings.Contains(n, "/") {
		return "", fmt.Errorf("%w: %q (goal slugs cannot contain /)", ErrInvalidSlug, s)
	}
	return n, nil
}

// memoryTags normalizes note tags; spaces inside a tag become dashes because
// tags are stored space-separated.
func memoryTags(tags []string) []string {
	var in []string
	for _, t := range tags {
		in = append(in, strings.Join(strings.Fields(t), "-"))
	}
	return normalizeTags(in)
}

// CreateGoal creates an open goal. It fails with ErrExists if the slug is
// taken.
func (s *Store) CreateGoal(ctx context.Context, in GoalInput) (*Goal, error) {
	slug, err := normalizeGoalSlug(in.Slug)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = slug
	}
	ts := now()
	var goal *Goal
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO goals (slug, title, description, status, created_by, created_at, updated_at)
			 VALUES (?, ?, ?, 'open', ?, ?, ?) ON CONFLICT(slug) DO NOTHING`,
			slug, title, strings.TrimSpace(in.Description), in.Author, ts, ts)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("goal %q: %w", slug, ErrExists)
		}
		goal, err = getGoal(ctx, tx, slug)
		return err
	})
	return goal, err
}

// GetGoal returns the goal with the given slug, or ErrNotFound.
func (s *Store) GetGoal(ctx context.Context, slug string) (*Goal, error) {
	n, err := normalizeGoalSlug(slug)
	if err != nil {
		return nil, err
	}
	return getGoal(ctx, s.db, n)
}

const goalColumns = `id, slug, title, description, status, created_by, created_at, updated_at`

func scanGoal(sc interface{ Scan(...any) error }) (*Goal, error) {
	var (
		g                Goal
		status           string
		created, updated string
	)
	if err := sc.Scan(&g.ID, &g.Slug, &g.Title, &g.Description, &status, &g.CreatedBy, &created, &updated); err != nil {
		return nil, err
	}
	g.Status = GoalStatus(status)
	g.CreatedAt, g.UpdatedAt = parseTime(created), parseTime(updated)
	return &g, nil
}

func getGoal(ctx context.Context, q queryer, slug string) (*Goal, error) {
	g, err := scanGoal(q.QueryRowContext(ctx, `SELECT `+goalColumns+` FROM goals WHERE slug = ?`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("goal %q: %w", slug, ErrNotFound)
	}
	return g, err
}

// ListGoals returns the goals with the given status (all of them when status
// is empty), sorted by slug.
func (s *Store) ListGoals(ctx context.Context, status GoalStatus) ([]Goal, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+goalColumns+` FROM goals WHERE ?1 = '' OR status = ?1 ORDER BY slug`, string(status))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Goal
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// SetGoalStatus changes the status of a goal and returns it.
func (s *Store) SetGoalStatus(ctx context.Context, slug string, status GoalStatus) (*Goal, error) {
	n, err := normalizeGoalSlug(slug)
	if err != nil {
		return nil, err
	}
	if _, err := ParseGoalStatus(string(status)); err != nil {
		return nil, err
	}
	var goal *Goal
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE goals SET status = ?, updated_at = ? WHERE slug = ?`, string(status), now(), n)
		if err != nil {
			return err
		}
		if c, _ := res.RowsAffected(); c == 0 {
			return fmt.Errorf("goal %q: %w", n, ErrNotFound)
		}
		goal, err = getGoal(ctx, tx, n)
		return err
	})
	return goal, err
}

// AddMemory adds a note, optionally to a goal, and marks the notes in
// in.Supersedes as superseded by it.
func (s *Store) AddMemory(ctx context.Context, in MemoryInput) (*Memory, error) {
	typ, err := ParseMemoryType(string(in.Type))
	if err != nil {
		return nil, err
	}
	content := strings.TrimSpace(in.Content)
	if content == "" {
		return nil, ErrEmptyContent
	}
	goalSlug := ""
	if strings.TrimSpace(in.Goal) != "" {
		if goalSlug, err = normalizeGoalSlug(in.Goal); err != nil {
			return nil, err
		}
	}
	ts := now()
	var mem *Memory
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		var goalID sql.NullInt64
		if goalSlug != "" {
			g, err := getGoal(ctx, tx, goalSlug)
			if err != nil {
				return err
			}
			goalID = sql.NullInt64{Int64: g.ID, Valid: true}
			if _, err := tx.ExecContext(ctx, `UPDATE goals SET updated_at = ? WHERE id = ?`, ts, g.ID); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO memories (goal_id, type, content, tags, agent, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			goalID, string(typ), content, strings.Join(memoryTags(in.Tags), " "), in.Agent, ts)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, old := range in.Supersedes {
			var by sql.NullInt64
			err := tx.QueryRowContext(ctx, `SELECT superseded_by FROM memories WHERE id = ?`, old).Scan(&by)
			if errors.Is(err, sql.ErrNoRows) || old == id {
				return fmt.Errorf("note #%d: %w", old, ErrNotFound)
			}
			if err != nil {
				return err
			}
			if by.Valid {
				return fmt.Errorf("note #%d: %w by #%d", old, ErrSuperseded, by.Int64)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE memories SET superseded_by = ? WHERE id = ?`, id, old); err != nil {
				return err
			}
		}
		mem, err = getMemory(ctx, tx, id)
		return err
	})
	return mem, err
}

// memorySelect reads a note joined with its goal; it is followed by the FROM
// clause, which must name the notes "m" and left-join the goals as "g".
const memorySelect = `SELECT m.id, coalesce(g.slug, ''), coalesce(g.title, ''), m.type, m.content, m.tags,
	m.agent, m.created_at, coalesce(m.superseded_by, 0)`

func scanMemory(sc interface{ Scan(...any) error }, extra ...any) (*Memory, error) {
	var (
		m             Memory
		typ, tags, ts string
	)
	dest := append([]any{&m.ID, &m.Goal, &m.GoalTitle, &typ, &m.Content, &tags, &m.Agent, &ts, &m.SupersededBy}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return nil, err
	}
	m.Type = MemoryType(typ)
	m.Tags = strings.Fields(tags)
	m.CreatedAt = parseTime(ts)
	return &m, nil
}

// GetMemory returns the note with the given id, or ErrNotFound.
func (s *Store) GetMemory(ctx context.Context, id int64) (*Memory, error) {
	return getMemory(ctx, s.db, id)
}

func getMemory(ctx context.Context, q queryer, id int64) (*Memory, error) {
	m, err := scanMemory(q.QueryRowContext(ctx,
		memorySelect+` FROM memories m LEFT JOIN goals g ON g.id = m.goal_id WHERE m.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("note #%d: %w", id, ErrNotFound)
	}
	return m, err
}

// SearchMemories runs a full-text search over the notes, sorted by relevance.
// With an empty query it lists the notes that pass the filter, newest first.
// Superseded notes are left out unless f.IncludeSuperseded is set.
func (s *Store) SearchMemories(ctx context.Context, query string, f MemoryFilter) ([]MemoryResult, error) {
	if f.Limit <= 0 {
		f.Limit = 20
	}
	var (
		where []string
		args  []any
	)
	if f.Goal != "" {
		g, err := normalizeGoalSlug(f.Goal)
		if err != nil {
			return nil, err
		}
		where, args = append(where, "g.slug = ?"), append(args, g)
	}
	if f.Type != "" {
		t, err := ParseMemoryType(string(f.Type))
		if err != nil {
			return nil, err
		}
		where, args = append(where, "m.type = ?"), append(args, string(t))
	}
	if tags := memoryTags([]string{f.Tag}); len(tags) == 1 {
		where, args = append(where, "instr(' ' || m.tags || ' ', ' ' || ? || ' ') > 0"), append(args, tags[0])
	}
	if !f.IncludeSuperseded {
		where = append(where, "m.superseded_by IS NULL")
	}

	var sqlText string
	if strings.TrimSpace(query) == "" {
		sqlText = memorySelect + `, '', 0.0 FROM memories m LEFT JOIN goals g ON g.id = m.goal_id`
		if len(where) > 0 {
			sqlText += " WHERE " + strings.Join(where, " AND ")
		}
		sqlText += " ORDER BY m.created_at DESC, m.id DESC LIMIT ?"
	} else {
		match := ftsQuery(query)
		if match == "" {
			return nil, nil
		}
		sqlText = memorySelect + `, snippet(memories_fts, 0, '[', ']', '…', 12), bm25(memories_fts) AS rank
			FROM memories_fts JOIN memories m ON m.id = memories_fts.rowid LEFT JOIN goals g ON g.id = m.goal_id
			WHERE memories_fts MATCH ?`
		args = append([]any{match}, args...)
		for _, w := range where {
			sqlText += " AND " + w
		}
		sqlText += " ORDER BY rank LIMIT ?"
	}
	args = append(args, f.Limit)

	rows, err := s.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemoryResult
	for rows.Next() {
		var r MemoryResult
		m, err := scanMemory(rows, &r.Snippet, &r.Rank)
		if err != nil {
			return nil, err
		}
		r.Memory = *m
		out = append(out, r)
	}
	return out, rows.Err()
}

// goalMemories returns every note of a goal (the notes without a goal when
// goalID is 0), oldest first.
func goalMemories(ctx context.Context, q queryer, goalID int64) ([]Memory, error) {
	rows, err := q.QueryContext(ctx,
		memorySelect+` FROM memories m LEFT JOIN goals g ON g.id = m.goal_id
		 WHERE coalesce(m.goal_id, 0) = ? ORDER BY m.created_at, m.id`, goalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		m, err := scanMemory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}
