package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/MrAxf/menwik/internal/store"
)

type tools struct {
	store *store.Store
	agent string
}

// goalNotesLimit bounds the notes goal_get returns.
const goalNotesLimit = 500

// Default sizes of the lists the tools return. A wiki can have thousands of
// pages, and everything a tool returns goes into the agent's context.
const (
	searchLimit    = 20
	listLimit      = 100
	backlinksLimit = 20
)

func (t *tools) register(srv *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "wiki_search",
		Description: "Full-text search over the wiki pages (title, tags and content) and the current memory notes, best matches first. Every word must match; a word ending in * matches as a prefix. Matched terms in snippets are wrapped in [ ]. Narrow large wikis with prefix and tags, which search only pages; with them query may be empty to list the pages that match.",
		Annotations: readOnly,
	}, t.wikiSearch)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "wiki_read",
		Description: "Read a wiki page: its content, tags, version (pass it as expected_version to wiki_write) and the pages that link to it (the first backlinks_limit). Pages under memory/ are generated from the goals and notes.",
		Annotations: readOnly,
	}, t.wikiRead)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "wiki_list",
		Description: "List the wiki pages whose slug starts with prefix (all pages when it is empty), sorted by slug, including the read-only memory pages. Returns at most limit pages; total says how many there are.",
		Annotations: readOnly,
	}, t.wikiList)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "wiki_write",
		Description: "Create a page (expected_version 0) or replace its title, content and tags (expected_version = the version wiki_read returned). On a version conflict nothing is saved and the current content is returned to merge and retry.",
	}, t.wikiWrite)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "memory_add",
		Description: "Add a note to the shared memory: a decision, fact, progress update or open question, optionally inside a goal. supersedes marks older notes as no longer true.",
	}, t.memoryAdd)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "memory_search",
		Description: "Search the memory notes by text, best matches first, or list the newest notes that pass the filters when query is empty. Superseded notes are left out unless include_superseded.",
		Annotations: readOnly,
	}, t.memorySearch)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "goal_create",
		Description: "Create an open goal that groups memory notes about one objective. Its notes are shown on the read-only page memory/<slug>.",
	}, t.goalCreate)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "goal_list",
		Description: "List the goals, optionally only those with a status (open, done or abandoned).",
		Annotations: readOnly,
	}, t.goalList)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "goal_get",
		Description: "Get a goal with its notes, oldest first.",
		Annotations: readOnly,
	}, t.goalGet)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "goal_set_status",
		Description: "Change the status of a goal to open, done or abandoned.",
	}, t.goalSetStatus)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "asset_get",
		Description: "Get an asset (usually an image referenced as ![](assets/<name>) in a page) by name.",
		Annotations: readOnly,
	}, t.assetGet)
}

// formatTime formats t as RFC 3339 in UTC, or "" for the zero time.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// --- wiki_search ---

type searchIn struct {
	Query  string   `json:"query,omitempty" jsonschema:"words to search for; a word ending in * matches as a prefix. Required unless prefix or tags are given"`
	Prefix string   `json:"prefix,omitempty" jsonschema:"only pages whose slug starts with this"`
	Tags   []string `json:"tags,omitempty" jsonschema:"only pages that have all these tags"`
	Limit  int      `json:"limit,omitempty" jsonschema:"maximum number of results (default 20)"`
}

type searchResult struct {
	Kind       string `json:"kind" jsonschema:"page or memory"`
	Slug       string `json:"slug" jsonschema:"page to open with wiki_read; for a note, the page of its goal"`
	Title      string `json:"title"`
	Snippet    string `json:"snippet"`
	MemoryID   int64  `json:"memory_id,omitempty" jsonschema:"id of the note (memory results only)"`
	MemoryType string `json:"memory_type,omitempty" jsonschema:"type of the note (memory results only)"`
}

type searchOut struct {
	Results []searchResult `json:"results"`
	More    bool           `json:"more,omitempty" jsonschema:"there are more results than limit: raise it or narrow the search"`
}

func (t *tools) wikiSearch(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, searchOut, error) {
	if in.Limit <= 0 {
		in.Limit = searchLimit
	}
	// One more than asked, to know whether something was left out.
	res, err := t.store.Search(ctx, in.Query, store.SearchFilter{Prefix: in.Prefix, Tags: in.Tags, Limit: in.Limit + 1})
	if err != nil {
		return nil, searchOut{}, toolError(err)
	}
	out := searchOut{Results: []searchResult{}}
	if len(res) > in.Limit {
		res, out.More = res[:in.Limit], true
	}
	for _, r := range res {
		out.Results = append(out.Results, searchResult{
			Kind: string(r.Kind), Slug: r.Slug, Title: r.Title, Snippet: r.Snippet,
			MemoryID: r.MemoryID, MemoryType: string(r.MemoryType),
		})
	}
	return nil, out, nil
}

// --- wiki_read ---

type readIn struct {
	Slug           string `json:"slug" jsonschema:"page slug, e.g. arch/storage or memory/<goal>"`
	BacklinksLimit int    `json:"backlinks_limit,omitempty" jsonschema:"maximum number of backlinks (default 20)"`
}

type pageRef struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type pageOut struct {
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Tags      []string  `json:"tags,omitempty"`
	Version   int64     `json:"version" jsonschema:"pass it as expected_version to wiki_write; 0 for read-only pages"`
	ReadOnly  bool      `json:"read_only,omitempty" jsonschema:"generated memory page that cannot be written"`
	Conflict  bool      `json:"conflict,omitempty" jsonschema:"the page has unresolved merge conflict markers"`
	UpdatedAt string    `json:"updated_at,omitempty"`
	UpdatedBy string    `json:"updated_by,omitempty"`
	Backlinks []pageRef `json:"backlinks,omitempty" jsonschema:"pages that link to this one with [[slug]]"`
	// BacklinksTotal is set only when some backlinks were left out.
	BacklinksTotal int `json:"backlinks_total,omitempty" jsonschema:"how many pages link to this one, when backlinks does not hold them all"`
}

func (t *tools) wikiRead(ctx context.Context, _ *mcp.CallToolRequest, in readIn) (*mcp.CallToolResult, pageOut, error) {
	p, err := t.store.GetPage(ctx, in.Slug)
	if err != nil {
		return nil, pageOut{}, toolError(err)
	}
	links, err := t.store.Backlinks(ctx, p.Slug)
	if err != nil {
		return nil, pageOut{}, toolError(err)
	}
	out := pageOut{
		Slug: p.Slug, Title: p.Title, Content: p.Content, Tags: p.Tags, Version: p.Version,
		ReadOnly: p.ReadOnly, Conflict: p.Conflict, UpdatedAt: formatTime(p.UpdatedAt), UpdatedBy: p.UpdatedBy,
	}
	if in.BacklinksLimit <= 0 {
		in.BacklinksLimit = backlinksLimit
	}
	if len(links) > in.BacklinksLimit {
		out.BacklinksTotal = len(links)
		links = links[:in.BacklinksLimit]
	}
	for _, l := range links {
		out.Backlinks = append(out.Backlinks, pageRef{Slug: l.Slug, Title: l.Title})
	}
	return nil, out, nil
}

// --- wiki_list ---

type listIn struct {
	Prefix string `json:"prefix,omitempty" jsonschema:"only pages whose slug starts with this"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum number of pages (default 100)"`
	Offset int    `json:"offset,omitempty" jsonschema:"how many pages to skip, to read the next part"`
}

type pageSummary struct {
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	Version   int64  `json:"version"`
	ReadOnly  bool   `json:"read_only,omitempty"`
	Conflict  bool   `json:"conflict,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type listOut struct {
	Pages []pageSummary `json:"pages"`
	Total int           `json:"total" jsonschema:"how many pages match the prefix; more than returned when limit cut the list"`
}

func (t *tools) wikiList(ctx context.Context, _ *mcp.CallToolRequest, in listIn) (*mcp.CallToolResult, listOut, error) {
	pages, err := t.store.ListPages(ctx, in.Prefix)
	if err != nil {
		return nil, listOut{}, toolError(err)
	}
	if in.Limit <= 0 {
		in.Limit = listLimit
	}
	out := listOut{Pages: []pageSummary{}, Total: len(pages)}
	pages = pages[min(max(in.Offset, 0), len(pages)):]
	pages = pages[:min(in.Limit, len(pages))]
	for _, p := range pages {
		out.Pages = append(out.Pages, pageSummary{
			Slug: p.Slug, Title: p.Title, Version: p.Version, ReadOnly: p.ReadOnly,
			Conflict: p.Conflict, UpdatedAt: formatTime(p.UpdatedAt),
		})
	}
	return nil, out, nil
}

// --- wiki_write ---

type writeIn struct {
	Slug            string   `json:"slug" jsonschema:"page slug: lowercase /-separated segments, e.g. arch/storage"`
	Title           string   `json:"title,omitempty" jsonschema:"page title (default: the last segment of the slug)"`
	Content         string   `json:"content" jsonschema:"full Markdown content of the page; link other pages with [[slug]]"`
	Tags            []string `json:"tags,omitempty" jsonschema:"tags of the page; replaces the current ones"`
	ExpectedVersion int64    `json:"expected_version" jsonschema:"0 to create the page; otherwise the version wiki_read returned"`
}

type writeOut struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Version int64  `json:"version" jsonschema:"new version of the page"`
	Created bool   `json:"created,omitempty"`
}

func (t *tools) wikiWrite(ctx context.Context, req *mcp.CallToolRequest, in writeIn) (*mcp.CallToolResult, writeOut, error) {
	p, err := t.store.SavePage(ctx, store.PageInput{
		Slug: in.Slug, Title: in.Title, Content: in.Content, Tags: in.Tags, Author: t.agentFor(req),
	}, in.ExpectedVersion)
	if err != nil {
		res, err := writeError(err)
		return res, writeOut{}, err
	}
	return nil, writeOut{Slug: p.Slug, Title: p.Title, Version: p.Version, Created: in.ExpectedVersion == 0}, nil
}

// --- memory_add ---

type memoryAddIn struct {
	Type       string   `json:"type" jsonschema:"decision, fact, progress or question"`
	Content    string   `json:"content" jsonschema:"the note, in Markdown"`
	Goal       string   `json:"goal,omitempty" jsonschema:"slug of the goal the note belongs to"`
	Tags       []string `json:"tags,omitempty"`
	Supersedes []int64  `json:"supersedes,omitempty" jsonschema:"ids of notes this one makes obsolete"`
}

type note struct {
	ID           int64    `json:"id"`
	Type         string   `json:"type"`
	Content      string   `json:"content"`
	Goal         string   `json:"goal,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Agent        string   `json:"agent,omitempty"`
	CreatedAt    string   `json:"created_at"`
	SupersededBy int64    `json:"superseded_by,omitempty"`
	Snippet      string   `json:"snippet,omitempty"`
}

func toNote(m store.Memory) note {
	return note{
		ID: m.ID, Type: string(m.Type), Content: m.Content, Goal: m.Goal, Tags: m.Tags,
		Agent: m.Agent, CreatedAt: formatTime(m.CreatedAt), SupersededBy: m.SupersededBy,
	}
}

type memoryAddOut struct {
	note
	Page string `json:"page" jsonschema:"read-only page where the note is shown"`
}

func (t *tools) memoryAdd(ctx context.Context, req *mcp.CallToolRequest, in memoryAddIn) (*mcp.CallToolResult, memoryAddOut, error) {
	m, err := t.store.AddMemory(ctx, store.MemoryInput{
		Goal: in.Goal, Type: store.MemoryType(in.Type), Content: in.Content, Tags: in.Tags,
		Agent: t.agentFor(req), Supersedes: in.Supersedes,
	})
	if err != nil {
		return nil, memoryAddOut{}, toolError(err)
	}
	page := store.MemorySlug
	if m.Goal != "" {
		page = store.GoalPageSlug(m.Goal)
	}
	return nil, memoryAddOut{note: toNote(*m), Page: page}, nil
}

// --- memory_search ---

type memorySearchIn struct {
	Query             string `json:"query,omitempty" jsonschema:"words to search for; empty lists the newest notes"`
	Goal              string `json:"goal,omitempty" jsonschema:"only notes of this goal"`
	Type              string `json:"type,omitempty" jsonschema:"only notes of this type: decision, fact, progress or question"`
	Tag               string `json:"tag,omitempty" jsonschema:"only notes with this tag"`
	IncludeSuperseded bool   `json:"include_superseded,omitempty"`
	Limit             int    `json:"limit,omitempty" jsonschema:"maximum number of notes (default 20)"`
}

type notesOut struct {
	Notes []note `json:"notes"`
}

func (t *tools) memorySearch(ctx context.Context, _ *mcp.CallToolRequest, in memorySearchIn) (*mcp.CallToolResult, notesOut, error) {
	res, err := t.store.SearchMemories(ctx, in.Query, store.MemoryFilter{
		Goal: in.Goal, Type: store.MemoryType(in.Type), Tag: in.Tag,
		IncludeSuperseded: in.IncludeSuperseded, Limit: in.Limit,
	})
	if err != nil {
		return nil, notesOut{}, toolError(err)
	}
	out := notesOut{Notes: []note{}}
	for _, r := range res {
		n := toNote(r.Memory)
		n.Snippet = r.Snippet
		out.Notes = append(out.Notes, n)
	}
	return nil, out, nil
}

// --- goals ---

type goal struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status" jsonschema:"open, done or abandoned"`
	CreatedBy   string `json:"created_by,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	Page        string `json:"page" jsonschema:"read-only page that shows the goal and its notes"`
}

func toGoal(g store.Goal) goal {
	return goal{
		Slug: g.Slug, Title: g.Title, Description: g.Description, Status: string(g.Status),
		CreatedBy: g.CreatedBy, CreatedAt: formatTime(g.CreatedAt), UpdatedAt: formatTime(g.UpdatedAt),
		Page: store.GoalPageSlug(g.Slug),
	}
}

type goalCreateIn struct {
	Slug        string `json:"slug" jsonschema:"short single-segment id, e.g. auth-refactor"`
	Title       string `json:"title,omitempty" jsonschema:"human title (default: the slug)"`
	Description string `json:"description,omitempty" jsonschema:"what the goal is about and when it is done"`
}

func (t *tools) goalCreate(ctx context.Context, req *mcp.CallToolRequest, in goalCreateIn) (*mcp.CallToolResult, goal, error) {
	g, err := t.store.CreateGoal(ctx, store.GoalInput{
		Slug: in.Slug, Title: in.Title, Description: in.Description, Author: t.agentFor(req),
	})
	if err != nil {
		return nil, goal{}, toolError(err)
	}
	return nil, toGoal(*g), nil
}

type goalListIn struct {
	Status string `json:"status,omitempty" jsonschema:"only goals with this status: open, done or abandoned"`
}

type goalListOut struct {
	Goals []goal `json:"goals"`
}

func (t *tools) goalList(ctx context.Context, _ *mcp.CallToolRequest, in goalListIn) (*mcp.CallToolResult, goalListOut, error) {
	var status store.GoalStatus
	if strings.TrimSpace(in.Status) != "" {
		st, err := store.ParseGoalStatus(in.Status)
		if err != nil {
			return nil, goalListOut{}, err
		}
		status = st
	}
	goals, err := t.store.ListGoals(ctx, status)
	if err != nil {
		return nil, goalListOut{}, toolError(err)
	}
	out := goalListOut{Goals: []goal{}}
	for _, g := range goals {
		out.Goals = append(out.Goals, toGoal(g))
	}
	return nil, out, nil
}

type goalGetIn struct {
	Slug              string `json:"slug" jsonschema:"goal slug"`
	IncludeSuperseded bool   `json:"include_superseded,omitempty" jsonschema:"also return notes that were superseded"`
}

type goalGetOut struct {
	goal
	Notes []note `json:"notes" jsonschema:"notes of the goal, oldest first"`
}

func (t *tools) goalGet(ctx context.Context, _ *mcp.CallToolRequest, in goalGetIn) (*mcp.CallToolResult, goalGetOut, error) {
	g, err := t.store.GetGoal(ctx, in.Slug)
	if err != nil {
		return nil, goalGetOut{}, toolError(err)
	}
	res, err := t.store.SearchMemories(ctx, "", store.MemoryFilter{
		Goal: g.Slug, IncludeSuperseded: in.IncludeSuperseded, Limit: goalNotesLimit,
	})
	if err != nil {
		return nil, goalGetOut{}, toolError(err)
	}
	out := goalGetOut{goal: toGoal(*g), Notes: make([]note, 0, len(res))}
	for i := len(res) - 1; i >= 0; i-- { // SearchMemories lists newest first
		out.Notes = append(out.Notes, toNote(res[i].Memory))
	}
	return nil, out, nil
}

type goalSetStatusIn struct {
	Slug   string `json:"slug" jsonschema:"goal slug"`
	Status string `json:"status" jsonschema:"open, done or abandoned"`
}

func (t *tools) goalSetStatus(ctx context.Context, _ *mcp.CallToolRequest, in goalSetStatusIn) (*mcp.CallToolResult, goal, error) {
	st, err := store.ParseGoalStatus(in.Status)
	if err != nil {
		return nil, goal{}, err
	}
	g, err := t.store.SetGoalStatus(ctx, in.Slug, st)
	if err != nil {
		return nil, goal{}, toolError(err)
	}
	return nil, toGoal(*g), nil
}

// --- asset_get ---

type assetGetIn struct {
	Name string `json:"name" jsonschema:"asset name, e.g. diagram.png for ![](assets/diagram.png)"`
}

func (t *tools) assetGet(ctx context.Context, _ *mcp.CallToolRequest, in assetGetIn) (*mcp.CallToolResult, any, error) {
	name := strings.TrimPrefix(strings.TrimSpace(in.Name), "assets/")
	a, err := t.store.GetAsset(ctx, name)
	if err != nil {
		return nil, nil, toolError(err)
	}
	info := &mcp.TextContent{Text: fmt.Sprintf("Asset %s (%s, %d bytes)", a.Name, a.MIME, a.Size)}
	var body mcp.Content
	if strings.HasPrefix(a.MIME, "image/") {
		body = &mcp.ImageContent{Data: a.Data, MIMEType: a.MIME}
	} else {
		body = &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{
			URI: "menwik://assets/" + a.Name, MIMEType: a.MIME, Blob: a.Data,
		}}
	}
	return &mcp.CallToolResult{Content: []mcp.Content{info, body}}, nil, nil
}
