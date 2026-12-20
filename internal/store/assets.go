package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Asset is a binary file, usually an image, stored in the database.
type Asset struct {
	ID        int64
	Name      string
	MIME      string
	SHA256    string
	Size      int64
	CreatedAt time.Time
	Data      []byte // nil in ListAssets
}

// PutAsset stores data under name. If the same content is already stored,
// the existing asset is returned, possibly under another name: callers must
// use the returned name. If name is used by different content it fails with
// ErrAssetNameTaken. An empty mimeType is guessed from the name or the data.
func (s *Store) PutAsset(ctx context.Context, name, mimeType string, data []byte) (*Asset, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	if mimeType == "" {
		mimeType = mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	}
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	if data == nil {
		data = []byte{} // a nil slice would be stored as NULL
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	var asset *Asset
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		existing, err := getAsset(ctx, tx, "sha256", hash, false)
		if err == nil {
			asset = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, err := getAsset(ctx, tx, "name", name, false); err == nil {
			return fmt.Errorf("asset %q: %w", name, ErrAssetNameTaken)
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO assets (name, mime, sha256, data, created_at) VALUES (?, ?, ?, ?, ?)`,
			name, mimeType, hash, data, now()); err != nil {
			return err
		}
		asset, err = getAsset(ctx, tx, "name", name, false)
		return err
	})
	return asset, err
}

// PutAssetFile stores the file at path, named after its base name.
func (s *Store) PutAssetFile(ctx context.Context, path string) (*Asset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return s.PutAsset(ctx, filepath.Base(path), "", data)
}

// GetAsset returns the asset with the given name, including its data.
func (s *Store) GetAsset(ctx context.Context, name string) (*Asset, error) {
	return getAsset(ctx, s.db, "name", name, true)
}

// ListAssets returns every asset without its data, sorted by name.
func (s *Store) ListAssets(ctx context.Context) ([]Asset, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, mime, sha256, length(data), created_at FROM assets ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Asset
	for rows.Next() {
		var (
			a       Asset
			created string
		)
		if err := rows.Scan(&a.ID, &a.Name, &a.MIME, &a.SHA256, &a.Size, &created); err != nil {
			return nil, err
		}
		a.CreatedAt = parseTime(created)
		out = append(out, a)
	}
	return out, rows.Err()
}

// getAsset looks an asset up by column, which is "name" or "sha256".
func getAsset(ctx context.Context, q queryer, column, value string, withData bool) (*Asset, error) {
	dataExpr := "NULL"
	if withData {
		dataExpr = "data"
	}
	var (
		a       Asset
		created string
	)
	err := q.QueryRowContext(ctx,
		`SELECT id, name, mime, sha256, length(data), created_at, `+dataExpr+
			` FROM assets WHERE `+column+` = ?`, value).
		Scan(&a.ID, &a.Name, &a.MIME, &a.SHA256, &a.Size, &created, &a.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("asset %q: %w", value, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	a.CreatedAt = parseTime(created)
	return &a, nil
}
