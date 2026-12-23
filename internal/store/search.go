package store

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"
)

// ResultKind says what a search result is.
type ResultKind string

// Result kinds.
const (
	KindPage   ResultKind = "page"
	KindMemory ResultKind = "memory"
)

// SearchResult is a page or a memory note that matches a search.
type SearchResult struct {
	Kind ResultKind
	// Slug is the page to open: the page itself, or for a note the page of
	// its goal (memory/<goal>, or memory for a note without a goal).
	Slug       string
	Title      string
	Snippet    string  // matched terms are wrapped in [ ]
	Rank       float64 // bm25; lower is better
	MemoryID   int64   // notes only
	MemoryType MemoryType
}

// SearchFilter narrows a search. With a prefix or tags only pages are
// searched, not memory notes.
type SearchFilter struct {
	Prefix string   // only pages whose slug starts with this
	Tags   []string // only pages that have all these tags
	Limit  int      // 20 when it is not positive
}

func (f SearchFilter) pagesOnly() bool {
	return strings.TrimSpace(f.Prefix) != "" || len(normalizeTags(f.Tags)) > 0
}

// Search runs a full-text search over the wiki pages and the current (not
// superseded) memory notes. Every word of query must match; a word ending in
// * matches as a prefix. Results of both kinds are merged by relevance. An
// empty query with a prefix or tags lists the pages that pass the filter.
func (s *Store) Search(ctx context.Context, query string, f SearchFilter) ([]SearchResult, error) {
	if f.Limit <= 0 {
		f.Limit = 20
	}
	out, err := s.SearchPages(ctx, query, f)
	if err != nil || f.pagesOnly() || ftsQuery(query) == "" {
		return out, err
	}
	mems, err := s.SearchMemories(ctx, query, MemoryFilter{Limit: f.Limit})
	if err != nil {
		return nil, err
	}
	for _, m := range mems {
		r := SearchResult{
			Kind:       KindMemory,
			Slug:       MemorySlug,
			Title:      "Memory",
			Snippet:    m.Snippet,
			Rank:       m.Rank,
			MemoryID:   m.ID,
			MemoryType: m.Type,
		}
		if m.Goal != "" {
			r.Slug, r.Title = GoalPageSlug(m.Goal), m.GoalTitle
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b SearchResult) int { return cmp.Compare(a.Rank, b.Rank) })
	if len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

// SearchPages runs a full-text search over page titles, tags and contents
// only, with title and tag matches weighted higher.
func (s *Store) SearchPages(ctx context.Context, query string, f SearchFilter) ([]SearchResult, error) {
	match := ftsQuery(query)
	if match == "" && !f.pagesOnly() {
		return nil, nil
	}
	if f.Limit <= 0 {
		f.Limit = 20
	}
	var (
		where []string
		args  []any
	)
	sqlText := `SELECT p.slug, p.title, '', 0.0 FROM pages p`
	order := "p.slug"
	if match != "" {
		sqlText = `SELECT p.slug, p.title, snippet(pages_fts, -1, '[', ']', '…', 12), bm25(pages_fts, 10.0, 1.0, 5.0) AS rank
			FROM pages_fts JOIN pages p ON p.id = pages_fts.rowid`
		order = "rank"
		where, args = append(where, "pages_fts MATCH ?"), append(args, match)
	}
	if prefix := strings.ToLower(strings.TrimSpace(f.Prefix)); prefix != "" {
		where, args = append(where, "substr(p.slug, 1, length(?)) = ?"), append(args, prefix, prefix)
	}
	for _, t := range normalizeTags(f.Tags) {
		where, args = append(where, "EXISTS (SELECT 1 FROM page_tags WHERE page_id = p.id AND tag = ?)"), append(args, t)
	}
	sqlText += " WHERE " + strings.Join(where, " AND ") + " ORDER BY " + order + " LIMIT ?"
	rows, err := s.db.QueryContext(ctx, sqlText, append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchResult
	for rows.Next() {
		r := SearchResult{Kind: KindPage}
		if err := rows.Scan(&r.Slug, &r.Title, &r.Snippet, &r.Rank); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ftsQuery turns free text into an FTS5 query: each word becomes a quoted
// string, so characters like - : ( or " are never parsed as FTS5 syntax.
func ftsQuery(q string) string {
	var terms []string
	for _, w := range strings.Fields(q) {
		prefix := strings.HasSuffix(w, "*")
		w = strings.ReplaceAll(strings.TrimRight(w, "*"), `"`, "")
		if w == "" {
			continue
		}
		term := `"` + w + `"`
		if prefix {
			term += "*"
		}
		terms = append(terms, term)
	}
	return strings.Join(terms, " ")
}

// ReindexStats counts what Reindex rebuilt.
type ReindexStats struct {
	Pages    int
	Memories int
}

// Reindex rebuilds the full-text indexes of pages and notes and the links of
// every page.
func (s *Store) Reindex(ctx context.Context) (ReindexStats, error) {
	var stats ReindexStats
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO pages_fts(pages_fts) VALUES ('rebuild')`,
			`INSERT INTO memories_fts(memories_fts) VALUES ('rebuild')`,
		} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM memories`).Scan(&stats.Memories); err != nil {
			return err
		}
		type page struct {
			id      int64
			content string
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, content FROM pages`)
		if err != nil {
			return err
		}
		var pages []page
		for rows.Next() {
			var p page
			if err := rows.Scan(&p.id, &p.content); err != nil {
				_ = rows.Close()
				return err
			}
			pages = append(pages, p)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, p := range pages {
			if err := writeLinks(ctx, tx, p.id, p.content); err != nil {
				return err
			}
		}
		stats.Pages = len(pages)
		return nil
	})
	return stats, err
}
