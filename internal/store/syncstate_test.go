package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestSyncBases(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	for _, c := range []string{"one", "two"} {
		if err := s.SetSyncBase(ctx, "dir:docs", "p", c); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetSyncBase(ctx, "github", "p", "other"); err != nil {
		t.Fatal(err)
	}
	got, err := s.SyncBases(ctx, "dir:docs")
	if err != nil || len(got) != 1 || got["p"].Content != "two" || len(got["p"].Hash) != 64 {
		t.Errorf("bases = %+v, %v", got, err)
	}
	if err := s.DeleteSyncBase(ctx, "dir:docs", "p"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SyncBases(ctx, "dir:docs"); len(got) != 0 {
		t.Errorf("after delete: %+v", got)
	}
	if got, _ := s.SyncBases(ctx, "github"); len(got) != 1 {
		t.Errorf("other target: %+v", got)
	}
}

func TestSaveWithConflictAndDeleteVersion(t *testing.T) {
	s, _ := openTest(t, Options{})
	ctx := context.Background()
	p := mustCreate(t, s, PageInput{Slug: "p", Content: "x", Conflict: true})
	if !p.Conflict {
		t.Error("created without the mark")
	}
	p, err := s.UpdatePage(ctx, PageInput{Slug: "p", Content: "y", Conflict: true}, p.Version)
	if err != nil || !p.Conflict {
		t.Errorf("update = %+v, %v", p, err)
	}
	if p, err = s.UpdatePage(ctx, PageInput{Slug: "p", Content: "z"}, p.Version); err != nil || p.Conflict {
		t.Errorf("an ordinary save keeps the mark: %+v, %v", p, err)
	}
	var ce *ConflictError
	if err := s.DeletePageVersion(ctx, "p", 1); !errors.As(err, &ce) || ce.Current.Version != 3 {
		t.Errorf("stale delete: %v", err)
	}
	if err := s.DeletePageVersion(ctx, "p", 3); err != nil {
		t.Error(err)
	}
	if err := s.DeletePageVersion(ctx, "p", 3); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
	if err := s.DeletePageVersion(ctx, "memory", 0); !errors.Is(err, ErrReadOnly) {
		t.Errorf("memory: %v", err)
	}
}

// TestMigrateFromV2 opens a database made before sync_state existed.
func TestMigrateFromV2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "menwik.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{migrations[0], migrations[1], "PRAGMA user_version = 2",
		`INSERT INTO pages (slug, title, content, created_at, updated_at) VALUES ('p', 'P', 'text', '', '')`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if p, err := s.GetPage(ctx, "p"); err != nil || p.Content != "text" {
		t.Errorf("page = %+v, %v", p, err)
	}
	if err := s.SetSyncBase(ctx, "t", "p", "x"); err != nil {
		t.Error(err)
	}
}
