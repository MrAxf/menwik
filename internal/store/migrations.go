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
	// 2: goals, memory notes and the notes full-text index.
	`
CREATE TABLE goals (
	id          INTEGER PRIMARY KEY,
	slug        TEXT    NOT NULL UNIQUE,
	title       TEXT    NOT NULL,
	description TEXT    NOT NULL DEFAULT '',
	status      TEXT    NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'abandoned')),
	created_by  TEXT    NOT NULL DEFAULT '',
	created_at  TEXT    NOT NULL,
	updated_at  TEXT    NOT NULL
);

CREATE TABLE memories (
	id            INTEGER PRIMARY KEY,
	goal_id       INTEGER REFERENCES goals(id) ON DELETE SET NULL,
	type          TEXT    NOT NULL CHECK (type IN ('fact', 'decision', 'progress', 'question')),
	content       TEXT    NOT NULL,
	tags          TEXT    NOT NULL DEFAULT '',
	agent         TEXT    NOT NULL DEFAULT '',
	created_at    TEXT    NOT NULL,
	superseded_by INTEGER REFERENCES memories(id) ON DELETE SET NULL
);
CREATE INDEX memories_goal ON memories(goal_id);

CREATE VIRTUAL TABLE memories_fts USING fts5(
	content, tags,
	content='memories', content_rowid='id',
	tokenize='unicode61 remove_diacritics 2'
);

CREATE TRIGGER memories_fts_ai AFTER INSERT ON memories BEGIN
	INSERT INTO memories_fts(rowid, content, tags) VALUES (new.id, new.content, new.tags);
END;
CREATE TRIGGER memories_fts_ad AFTER DELETE ON memories BEGIN
	INSERT INTO memories_fts(memories_fts, rowid, content, tags) VALUES ('delete', old.id, old.content, old.tags);
END;
CREATE TRIGGER memories_fts_au AFTER UPDATE OF content, tags ON memories BEGIN
	INSERT INTO memories_fts(memories_fts, rowid, content, tags) VALUES ('delete', old.id, old.content, old.tags);
	INSERT INTO memories_fts(rowid, content, tags) VALUES (new.id, new.content, new.tags);
END;
`,
	// 3: the state both sides had after the last sync, the base of the next
	// three-way merge.
	`
CREATE TABLE sync_state (
	target       TEXT NOT NULL,
	key          TEXT NOT NULL,
	base_hash    TEXT NOT NULL,
	base_content TEXT NOT NULL,
	PRIMARY KEY (target, key)
) WITHOUT ROWID;
`,
	// 4: page tags in the full-text index. pages.tags mirrors page_tags as
	// space-separated text, because an external content index can only read
	// columns of its content table.
	`
ALTER TABLE pages ADD COLUMN tags TEXT NOT NULL DEFAULT '';
DROP TRIGGER pages_fts_ai;
DROP TRIGGER pages_fts_ad;
DROP TRIGGER pages_fts_au;
DROP TABLE pages_fts;
UPDATE pages SET tags = coalesce((SELECT group_concat(tag, ' ') FROM page_tags WHERE page_id = pages.id), '');

CREATE VIRTUAL TABLE pages_fts USING fts5(
	title, content, tags,
	content='pages', content_rowid='id',
	tokenize='unicode61 remove_diacritics 2'
);
INSERT INTO pages_fts(pages_fts) VALUES ('rebuild');

CREATE TRIGGER pages_fts_ai AFTER INSERT ON pages BEGIN
	INSERT INTO pages_fts(rowid, title, content, tags) VALUES (new.id, new.title, new.content, new.tags);
END;
CREATE TRIGGER pages_fts_ad AFTER DELETE ON pages BEGIN
	INSERT INTO pages_fts(pages_fts, rowid, title, content, tags) VALUES ('delete', old.id, old.title, old.content, old.tags);
END;
CREATE TRIGGER pages_fts_au AFTER UPDATE OF title, content, tags ON pages BEGIN
	INSERT INTO pages_fts(pages_fts, rowid, title, content, tags) VALUES ('delete', old.id, old.title, old.content, old.tags);
	INSERT INTO pages_fts(rowid, title, content, tags) VALUES (new.id, new.title, new.content, new.tags);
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
