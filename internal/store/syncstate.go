package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

// SyncBase is what a synced item looked like, on both sides, after its last
// sync.
type SyncBase struct {
	Key     string
	Hash    string // sha256 of Content
	Content string
}

// SyncBases returns the state of the last sync with target, by key.
func (s *Store) SyncBases(ctx context.Context, target string) (map[string]SyncBase, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT key, base_hash, base_content FROM sync_state WHERE target = ?`, target)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SyncBase{}
	for rows.Next() {
		var b SyncBase
		if err := rows.Scan(&b.Key, &b.Hash, &b.Content); err != nil {
			return nil, err
		}
		out[b.Key] = b
	}
	return out, rows.Err()
}

// SetSyncBase records content as the synced state of key.
func (s *Store) SetSyncBase(ctx context.Context, target, key, content string) error {
	sum := sha256.Sum256([]byte(content))
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sync_state (target, key, base_hash, base_content) VALUES (?, ?, ?, ?)
		 ON CONFLICT(target, key) DO UPDATE SET base_hash = excluded.base_hash, base_content = excluded.base_content`,
		target, key, hex.EncodeToString(sum[:]), content)
	return err
}

// DeleteSyncBase forgets the synced state of key.
func (s *Store) DeleteSyncBase(ctx context.Context, target, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sync_state WHERE target = ? AND key = ?`, target, key)
	return err
}
