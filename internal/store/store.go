// Package store keeps menwik's data in SQLite: pages with their revisions,
// tags and links, the full-text index and assets.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// DefaultMaxRevisions is used when Options.MaxRevisions is not positive.
const DefaultMaxRevisions = 20

// Options configures a Store.
type Options struct {
	// MaxRevisions is how many old revisions are kept per page.
	MaxRevisions int
}

// Store is a handle to a menwik database. It is safe for concurrent use, and
// several processes may open the same file.
type Store struct {
	db           *sql.DB
	maxRevisions int
}

// dsnParams are appended to the database path. Every transaction starts with
// BEGIN IMMEDIATE so concurrent writers wait on busy_timeout instead of
// failing when upgrading a read lock.
const dsnParams = "?_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on&_synchronous=NORMAL&_txlock=immediate"

// Open opens (creating it if needed) the database at path and applies the
// pending migrations.
func Open(path string, opts Options) (*Store, error) {
	db, err := sql.Open("sqlite", path+dsnParams)
	if err != nil {
		return nil, err
	}
	if opts.MaxRevisions <= 0 {
		opts.MaxRevisions = DefaultMaxRevisions
	}
	s := &Store{db: db, maxRevisions: opts.MaxRevisions}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// withTx runs fn inside an immediate transaction and commits it if fn
// returns nil.
func (s *Store) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func now() string { return formatTime(time.Now()) }

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}
