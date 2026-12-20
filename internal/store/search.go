package store

import (
	"context"
	"database/sql"
	"strings"
)

// SearchResult is a page that matches a search.
type SearchResult struct {
	Slug    string
	Title   string
	Snippet string  // matched terms are wrapped in [ ]
	Rank    float64 // bm25; lower is better
}

// Search runs a full-text search over page titles and contents. Every word of
// query must match; a word ending in * matches as a prefix. Results are
// sorted by relevance, with title matches weighted higher.
func (s *Store) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	match := ftsQuery(query)
	if match == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.slug, p.title, snippet(pages_fts, -1, '[', ']', '…', 12), bm25(pages_fts, 10.0, 1.0) AS rank
		 FROM pages_fts JOIN pages p ON p.id = pages_fts.rowid
		 WHERE pages_fts MATCH ? ORDER BY rank LIMIT ?`, match, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchResult
	for rows.Next() {
		var r SearchResult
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

// Reindex rebuilds the full-text index and the links of every page. It
// returns the number of pages.
func (s *Store) Reindex(ctx context.Context) (int, error) {
	var count int
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO pages_fts(pages_fts) VALUES ('rebuild')`); err != nil {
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
		count = len(pages)
		return nil
	})
	return count, err
}
