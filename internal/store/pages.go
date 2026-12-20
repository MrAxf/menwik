package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/MrAxf/menwik/internal/markdown"
)

// Page is a wiki page.
type Page struct {
	ID        int64
	Slug      string
	Title     string
	Content   string
	Tags      []string
	Version   int64
	Conflict  bool
	CreatedAt time.Time
	UpdatedAt time.Time
	UpdatedBy string
	ReadOnly  bool // virtual pages under memory/, rendered from the goals and notes
}

// PageSummary is a page without its content.
type PageSummary struct {
	Slug      string
	Title     string
	Version   int64
	Conflict  bool
	UpdatedAt time.Time
	ReadOnly  bool
}

// PageRef names a page.
type PageRef struct {
	Slug  string
	Title string
}

// Revision is an old version of a page.
type Revision struct {
	Version   int64
	Content   string
	UpdatedAt time.Time
	UpdatedBy string
}

// PageInput is what a write sets on a page.
type PageInput struct {
	Slug    string
	Title   string // defaults to the last segment of the slug
	Content string
	Tags    []string
	Author  string // agent or user recorded in updated_by
}

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(/[a-z0-9][a-z0-9._-]*)*$`)

// NormalizeSlug lowercases s, trims it and turns spaces into dashes. Slugs
// are "/"-separated segments of [a-z0-9._-] that start with a letter or digit.
func NormalizeSlug(s string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(s))
	n = strings.Join(strings.Fields(n), "-")
	if !slugRe.MatchString(n) {
		return "", fmt.Errorf("%w: %q", ErrInvalidSlug, s)
	}
	return n, nil
}

func normalizeTags(tags []string) []string {
	var out []string
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// SavePage creates the page when expectedVersion is 0 and updates it
// otherwise.
func (s *Store) SavePage(ctx context.Context, in PageInput, expectedVersion int64) (*Page, error) {
	if expectedVersion == 0 {
		return s.CreatePage(ctx, in)
	}
	return s.UpdatePage(ctx, in, expectedVersion)
}

// CreatePage creates a page at version 1. It fails with ErrExists if the slug
// is taken.
func (s *Store) CreatePage(ctx context.Context, in PageInput) (*Page, error) {
	slug, err := NormalizeSlug(in.Slug)
	if err != nil {
		return nil, err
	}
	if IsMemorySlug(slug) {
		return nil, readOnlyError(slug)
	}
	title := pageTitle(slug, in.Title)
	ts := now()
	var page *Page
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO pages (slug, title, content, version, created_at, updated_at, updated_by)
			 VALUES (?, ?, ?, 1, ?, ?, ?) ON CONFLICT(slug) DO NOTHING`,
			slug, title, in.Content, ts, ts, in.Author)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("page %q: %w", slug, ErrExists)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := writeTagsAndLinks(ctx, tx, id, in.Tags, in.Content); err != nil {
			return err
		}
		page, err = getPage(ctx, tx, slug)
		return err
	})
	return page, err
}

// UpdatePage replaces the title, content and tags of a page if its current
// version is expectedVersion; otherwise it returns a *ConflictError with the
// current page. The previous content is kept as a revision.
func (s *Store) UpdatePage(ctx context.Context, in PageInput, expectedVersion int64) (*Page, error) {
	slug, err := NormalizeSlug(in.Slug)
	if err != nil {
		return nil, err
	}
	if IsMemorySlug(slug) {
		return nil, readOnlyError(slug)
	}
	title := pageTitle(slug, in.Title)
	var page *Page
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		cur, err := getPage(ctx, tx, slug)
		if err != nil {
			return err
		}
		if cur.Version != expectedVersion {
			return &ConflictError{Expected: expectedVersion, Current: cur}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO page_revisions (page_id, version, content, updated_at, updated_by)
			 VALUES (?, ?, ?, ?, ?)`,
			cur.ID, cur.Version, cur.Content, formatTime(cur.UpdatedAt), cur.UpdatedBy); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM page_revisions WHERE page_id = ? AND version NOT IN (
				SELECT version FROM page_revisions WHERE page_id = ? ORDER BY version DESC LIMIT ?)`,
			cur.ID, cur.ID, s.maxRevisions); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE pages SET title = ?, content = ?, version = version + 1, updated_at = ?, updated_by = ?
			 WHERE id = ? AND version = ?`,
			title, in.Content, now(), in.Author, cur.ID, expectedVersion)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return &ConflictError{Expected: expectedVersion, Current: cur}
		}
		if err := writeTagsAndLinks(ctx, tx, cur.ID, in.Tags, in.Content); err != nil {
			return err
		}
		page, err = getPage(ctx, tx, slug)
		return err
	})
	return page, err
}

func pageTitle(slug, title string) string {
	if t := strings.TrimSpace(title); t != "" {
		return t
	}
	return path.Base(slug)
}

func writeTagsAndLinks(ctx context.Context, tx *sql.Tx, id int64, tags []string, content string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM page_tags WHERE page_id = ?`, id); err != nil {
		return err
	}
	for _, t := range normalizeTags(tags) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO page_tags (page_id, tag) VALUES (?, ?)`, id, t); err != nil {
			return err
		}
	}
	return writeLinks(ctx, tx, id, content)
}

func writeLinks(ctx context.Context, tx *sql.Tx, id int64, content string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM links WHERE from_page_id = ?`, id); err != nil {
		return err
	}
	for _, to := range markdown.ExtractLinks(content) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO links (from_page_id, to_slug) VALUES (?, ?)`, id, to); err != nil {
			return err
		}
	}
	return nil
}

// queryer is satisfied by *sql.DB and *sql.Tx.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// GetPage returns the page with the given slug, or ErrNotFound. Slugs under
// memory/ return read-only pages rendered from the goals and notes.
func (s *Store) GetPage(ctx context.Context, slug string) (*Page, error) {
	n, err := NormalizeSlug(slug)
	if err != nil {
		return nil, err
	}
	if IsMemorySlug(n) {
		return s.memoryPage(ctx, n)
	}
	return getPage(ctx, s.db, n)
}

func getPage(ctx context.Context, q queryer, slug string) (*Page, error) {
	var (
		p                Page
		created, updated string
		conflict         int
	)
	err := q.QueryRowContext(ctx,
		`SELECT id, slug, title, content, version, conflict, created_at, updated_at, updated_by
		 FROM pages WHERE slug = ?`, slug).
		Scan(&p.ID, &p.Slug, &p.Title, &p.Content, &p.Version, &conflict, &created, &updated, &p.UpdatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("page %q: %w", slug, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	p.Conflict = conflict != 0
	p.CreatedAt, p.UpdatedAt = parseTime(created), parseTime(updated)
	rows, err := q.QueryContext(ctx, `SELECT tag FROM page_tags WHERE page_id = ? ORDER BY tag`, p.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		p.Tags = append(p.Tags, t)
	}
	return &p, rows.Err()
}

// ListPages returns the pages whose slug starts with prefix, sorted by slug,
// including the virtual memory pages.
func (s *Store) ListPages(ctx context.Context, prefix string) ([]PageSummary, error) {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	rows, err := s.db.QueryContext(ctx,
		`SELECT slug, title, version, conflict, updated_at FROM pages
		 WHERE substr(slug, 1, length(?1)) = ?1 ORDER BY slug`, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PageSummary
	for rows.Next() {
		var (
			p        PageSummary
			conflict int
			updated  string
		)
		if err := rows.Scan(&p.Slug, &p.Title, &p.Version, &conflict, &updated); err != nil {
			return nil, err
		}
		p.Conflict = conflict != 0
		p.UpdatedAt = parseTime(updated)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	virtual, err := s.memorySummaries(ctx, prefix)
	if err != nil {
		return nil, err
	}
	out = append(out, virtual...)
	slices.SortFunc(out, func(a, b PageSummary) int { return strings.Compare(a.Slug, b.Slug) })
	return out, nil
}

// DeletePage deletes a page with its revisions, tags and outgoing links.
func (s *Store) DeletePage(ctx context.Context, slug string) error {
	n, err := NormalizeSlug(slug)
	if err != nil {
		return err
	}
	if IsMemorySlug(n) {
		return readOnlyError(n)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM pages WHERE slug = ?`, n)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return fmt.Errorf("page %q: %w", n, ErrNotFound)
	}
	return nil
}

// Backlinks returns the pages that link to slug, sorted by slug. The target
// page does not need to exist.
func (s *Store) Backlinks(ctx context.Context, slug string) ([]PageRef, error) {
	n, err := NormalizeSlug(slug)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.slug, p.title FROM links l JOIN pages p ON p.id = l.from_page_id
		 WHERE l.to_slug = ? ORDER BY p.slug`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PageRef
	for rows.Next() {
		var r PageRef
		if err := rows.Scan(&r.Slug, &r.Title); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Revisions returns the stored revisions of a page, newest first.
func (s *Store) Revisions(ctx context.Context, slug string) ([]Revision, error) {
	p, err := s.GetPage(ctx, slug)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT version, content, updated_at, updated_by FROM page_revisions
		 WHERE page_id = ? ORDER BY version DESC`, p.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Revision
	for rows.Next() {
		var (
			r       Revision
			updated string
		)
		if err := rows.Scan(&r.Version, &r.Content, &updated, &r.UpdatedBy); err != nil {
			return nil, err
		}
		r.UpdatedAt = parseTime(updated)
		out = append(out, r)
	}
	return out, rows.Err()
}
