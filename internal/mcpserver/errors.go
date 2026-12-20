package mcpserver

import (
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/MrAxf/menwik/internal/store"
)

// toolError turns a store error into an error with a hint on what the agent
// should do next. The SDK reports it as a tool result with isError set.
func toolError(err error) error {
	switch {
	case errors.Is(err, store.ErrReadOnly):
		return fmt.Errorf("%w. Pages under memory/ cannot be written: add notes with memory_add instead", err)
	case errors.Is(err, store.ErrNotFound):
		return fmt.Errorf("%w. Use wiki_search, wiki_list or goal_list to find existing slugs", err)
	case errors.Is(err, store.ErrInvalidSlug):
		return fmt.Errorf("%w. Slugs are lowercase \"/\"-separated segments of a-z, 0-9, '.', '_' and '-'", err)
	}
	return err
}

// writeError is toolError for wiki_write, which also explains version
// conflicts and taken slugs.
func writeError(err error) (*mcp.CallToolResult, error) {
	var ce *store.ConflictError
	if errors.As(err, &ce) {
		return conflictResult(ce), nil
	}
	if errors.Is(err, store.ErrExists) {
		return nil, fmt.Errorf("%w. The page already exists: read it with wiki_read and pass its version as expected_version to update it", err)
	}
	return nil, toolError(err)
}

// conflictResult reports a failed optimistic write with the current page, so
// the agent can merge its change and retry without another read.
func conflictResult(ce *store.ConflictError) *mcp.CallToolResult {
	cur := ce.Current
	var b strings.Builder
	fmt.Fprintf(&b, "Version conflict on page %q: you sent expected_version %d but the current version is %d",
		cur.Slug, ce.Expected, cur.Version)
	if cur.UpdatedBy != "" {
		fmt.Fprintf(&b, ", written by %s", cur.UpdatedBy)
	}
	if t := formatTime(cur.UpdatedAt); t != "" {
		fmt.Fprintf(&b, " at %s", t)
	}
	fmt.Fprintf(&b, ".\nNothing was saved. Merge your change into the current content below and call wiki_write again with expected_version %d.\n", cur.Version)
	fmt.Fprintf(&b, "\nCurrent title: %s\n", cur.Title)
	if len(cur.Tags) > 0 {
		fmt.Fprintf(&b, "Current tags: %s\n", strings.Join(cur.Tags, ", "))
	}
	fmt.Fprintf(&b, "Current content:\n\n%s", cur.Content)
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: b.String()}},
	}
}
