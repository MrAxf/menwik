package store

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound is returned when a page or asset does not exist.
	ErrNotFound = errors.New("not found")
	// ErrExists is returned when creating a page whose slug is taken.
	ErrExists = errors.New("already exists")
	// ErrVersionConflict is returned when a write's expected version is not
	// the current version. The error is always a *ConflictError.
	ErrVersionConflict = errors.New("version conflict")
	// ErrInvalidSlug is returned for slugs that cannot be normalized.
	ErrInvalidSlug = errors.New("invalid slug")
	// ErrInvalidName is returned for asset names that are empty or contain a path.
	ErrInvalidName = errors.New("invalid asset name")
	// ErrAssetNameTaken is returned when an asset name is already used by
	// different content.
	ErrAssetNameTaken = errors.New("asset name already used by different content")
)

// ConflictError reports a failed optimistic write and carries the current
// state of the page so the caller can merge and retry.
type ConflictError struct {
	Expected int64
	Current  *Page
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("page %q: %v: expected version %d, current version is %d",
		e.Current.Slug, ErrVersionConflict, e.Expected, e.Current.Version)
}

// Unwrap makes errors.Is(err, ErrVersionConflict) work.
func (e *ConflictError) Unwrap() error { return ErrVersionConflict }
