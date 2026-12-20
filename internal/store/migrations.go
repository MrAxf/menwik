package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sqlite3 "modernc.org/sqlite/lib"
)

// migrations are applied in order; the database's user_version is the number
// of migrations already applied. Never edit an applied migration: add a new one.
var migrations = []string{
	// 1: pages, revisions, tags, links, assets and the pages full-text index.
	`
CREATE TABLE pages (
	id         INTEGER PRIMARY KEY,
	slug       TEXT    NOT NULL UNIQUE,
	title      TEXT    NOT NULL,
	content    TEXT    NOT NULL,
	version    INTEGER NOT NULL DEFAULT 1,
	conflict   INTEGER NOT NULL DEFAULT 0,
	created_at TEXT    NOT NULL,
	updated_at TEXT    NOT NULL,
	updated_by TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE page_revisions (
	page_id    INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
	version    INTEGER NOT NULL,
	content    TEXT    NOT NULL,
	updated_at TEXT    NOT NULL,
	updated_by TEXT    NOT NULL DEFAULT '',
	PRIMARY KEY (page_id, version)
);

CREATE TABLE page_tags (
	page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
	tag     TEXT    NOT NULL,
	PRIMARY KEY (page_id, tag)
);
CREATE INDEX page_tags_tag ON page_tags(tag);

CREATE TABLE links (
	from_page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
	to_slug      TEXT    NOT NULL,
	PRIMARY KEY (from_page_id, to_slug)
);
CREATE INDEX links_to_slug ON links(to_slug);

CREATE TABLE assets (
	id         INTEGER PRIMARY KEY,
	name       TEXT    NOT NULL UNIQUE,
	mime       TEXT    NOT NULL,
	sha256     TEXT    NOT NULL UNIQUE,
	data       BLOB    NOT NULL,
	created_at TEXT    NOT NULL
);

CREATE VIRTUAL TABLE pages_fts USING fts5(
	title, content,
	content='pages', content_rowid='id',
	tokenize='unicode61 remove_diacritics 2'
);

CREATE TRIGGER pages_fts_ai AFTER INSERT ON pages BEGIN
	INSERT INTO pages_fts(rowid, title, content) VALUES (new.id, new.title, new.content);
END;
CREATE TRIGGER pages_fts_ad AFTER DELETE ON pages BEGIN
	INSERT INTO pages_fts(pages_fts, rowid, title, content) VALUES ('delete', old.id, old.title, old.content);
END;
CREATE TRIGGER pages_fts_au AFTER UPDATE OF title, content ON pages BEGIN
	INSERT INTO pages_fts(pages_fts, rowid, title, content) VALUES ('delete', old.id, old.title, old.content);
	INSERT INTO pages_fts(rowid, title, content) VALUES (new.id, new.title, new.content);
END;
`,
}

// SchemaVersion is the user_version of a fully migrated database.
var SchemaVersion = len(migrations)

func (s *Store) migrate(ctx context.Context) error {
	// Switching a brand-new database to WAL needs an exclusive lock and does
	// not wait on busy_timeout, so processes opening a new file at the same
	// time may get SQLITE_BUSY: retry for a while.
	deadline := time.Now().Add(5 * time.Second)
	for {
		done, err := s.migrateOne(ctx)
		if err != nil && isBusy(err) && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if err != nil || done {
			return err
		}
	}
}

func isBusy(err error) bool {
	var se interface{ Code() int }
	if errors.As(err, &se) {
		return se.Code()&0xff == sqlite3.SQLITE_BUSY || se.Code()&0xff == sqlite3.SQLITE_LOCKED
	}
	return false
}

// migrateOne applies the next pending migration in its own transaction. The
// version is read inside the transaction, so two processes opening a new
// database at once do not apply the same migration twice.
func (s *Store) migrateOne(ctx context.Context) (done bool, err error) {
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		var v int
		if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
			return err
		}
		if v > len(migrations) {
			return fmt.Errorf("database schema version %d is newer than this menwik (%d)", v, len(migrations))
		}
		if v == len(migrations) {
			done = true
			return nil
		}
		if _, err := tx.ExecContext(ctx, migrations[v]); err != nil {
			return fmt.Errorf("migration %d: %w", v+1, err)
		}
		_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", v+1))
		return err
	})
	return done, err
}
