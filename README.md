# menwik

A project wiki and shared memory for coding agents, in a single Go binary.

Coding agents lose the context of a project between sessions, and when several of them work on the same goal they have nowhere to leave what they find out or decide. menwik keeps both things next to the code, in `.menwik/`:

- a **wiki** in Markdown, with links between pages, tags, images and full-text search;
- a **shared memory**: short notes (`fact`, `decision`, `progress`, `question`) grouped by goal, which you can also search and read from the wiki.

Agents reach it through an **MCP server** and people through a **terminal UI**. Everything is stored in one SQLite database: there is no service to run and no account to create.

## Install

With Go 1.27 or later:

```sh
go install github.com/MrAxf/menwik/cmd/menwik@latest
```

Or download the archive for Windows, Linux or macOS from the [releases](https://github.com/MrAxf/menwik/releases) and put `menwik` in a directory of your `PATH`. The agents start it by name, so it has to be there.

## Quick start

In the root of your project:

```sh
menwik init     # create .menwik/
menwik setup    # connect the coding agents found on this machine
menwik          # open the terminal UI
```

Restart your agent after `setup`, so that it loads the MCP server.

## Coding agents

`menwik setup` registers the MCP server and adds a short section to the instructions file of each agent, telling it when to use menwik.

| Agent | Name for `--agents` | Instructions file (project) |
|---|---|---|
| Claude Code | `claude` | `CLAUDE.md` |
| Codex CLI | `codex` | `AGENTS.md` |
| Gemini CLI | `gemini` | `GEMINI.md` |
| Copilot CLI | `copilot` | `.github/copilot-instructions.md` |
| VS Code | `vscode` | `.github/copilot-instructions.md` |

```sh
menwik setup --dry-run                 # show the changes without writing them
menwik setup --agents claude,codex     # only these agents
menwik setup --scope user              # for all your projects
menwik setup --remove                  # undo it
```

For any other MCP client, register the command `menwik mcp` (stdio transport).

The server offers these tools. Agents cannot delete pages.

| | Tools |
|---|---|
| Wiki | `wiki_search`, `wiki_read`, `wiki_list`, `wiki_write`, `asset_get` |
| Notes | `memory_add`, `memory_search` |
| Goals | `goal_create`, `goal_list`, `goal_get`, `goal_set_status` |

## Example: two agents on one goal

Claude Code and Codex are refactoring the authentication of the same project. You ask each of them for a part of the work; what follows are the MCP calls they make.

**1. Claude Code opens the goal and records a decision.**

```text
goal_create  {"slug": "auth-refactor", "title": "Refactor the auth module"}
memory_add   {"goal": "auth-refactor", "type": "decision", "content": "Use JWT for sessions"}
             → note #1
```

**2. Codex looks at what is known before it starts**, finds a problem and replaces the decision. The old note stays in the history but no longer shows up in searches.

```text
goal_get     {"slug": "auth-refactor"}
             → #1 decision, by claude-code: Use JWT for sessions
memory_add   {"goal": "auth-refactor", "type": "decision", "supersedes": [1],
              "content": "Use opaque tokens: JWT sessions cannot be revoked"}
             → note #2
```

**3. Both document the result.** `expected_version` is the version the agent read, or 0 for a new page. Codex creates the page; Claude Code, which had not seen it, tries to create it too:

```text
wiki_write   {"slug": "arch/auth", "content": "…", "expected_version": 0}     Codex
             → version 1
wiki_write   {"slug": "arch/auth", "content": "…", "expected_version": 0}     Claude Code
             → error: the page already exists
wiki_read    {"slug": "arch/auth"}
             → version 1, with what Codex wrote
wiki_write   {"slug": "arch/auth", "content": "…both…", "expected_version": 1}
             → version 2
```

Nothing is locked and nothing is overwritten by accident: whoever writes on top of an old version gets an error with the current content, merges and tries again.

**4. You follow it** in the terminal UI, which refreshes by itself, or in the page `memory/auth-refactor`. When the work is done, the goal is closed with `goal_set_status`.

The memory part can be tried without any agent:

```sh
menwik goal create auth-refactor --title "Refactor the auth module"
menwik mem add --agent claude-code -g auth-refactor -t decision "Use JWT for sessions"
menwik mem search --goal auth-refactor
menwik mem add --agent codex -g auth-refactor -t decision --supersedes 1 "Use opaque tokens: JWT sessions cannot be revoked"
menwik goal show auth-refactor
menwik goal status auth-refactor done
```

`--supersedes` takes the number that `mem add` printed; it is 1 in a new project.

## Terminal UI

`menwik` shows the tree of pages on the left and the current page on the right. Press `?` for all the keys.

| Key | Action |
|---|---|
| `tab`, `enter`, `backspace` | switch pane, open, go back |
| `/` | search pages and notes |
| `l` | links and backlinks of the page |
| `n`, `r`, `d` | new page, rename (links to it are updated), delete |
| `i`, `e` | edit here, or in `$VISUAL` / `$EDITOR` |
| `o`, `a` | show the images of the page, add an image |
| `m` | goals and notes |
| `c` | only pages in conflict |
| `q` | quit |

Pages link to each other with `[[slug]]`, for example `[[arch/auth]]`.

Images are drawn with the kitty, iTerm2 or sixel protocol when the terminal supports one, and with half-blocks otherwise. If the detection gets it wrong, force one with `--image-protocol`.

## Import, export and sync

```sh
menwik import ./docs         # create pages from a folder of Markdown files
menwik export ./wiki         # write the wiki to a folder
menwik sync ./wiki           # both ways, deletions included
menwik sync github           # the same with the GitHub wiki of the repository
```

When a page changed on both sides, `sync` merges it. If the changes clash, the page keeps both between conflict markers: edit it and sync again. Syncing only happens when you run the command.

`sync github` uses `git` and its credentials. GitHub creates the wiki repository with its first page, so add one on the web before the first sync.

> [!WARNING]
> `menwik sync github` also publishes the shared memory. Anyone who can see the wiki can read your agents' notes.

## Configuration

`menwik init` creates `.menwik/config.toml`:

```toml
[wiki]
  max_revisions = 20   # old revisions kept per page

[github]
  wiki_url = ""        # taken from the git origin when it is on GitHub
```

| Variable | Use |
|---|---|
| `MENWIK_AGENT` | author recorded on what is written |
| `MENWIK_IMAGE_PROTOCOL` | default of `--image-protocol` |
| `VISUAL`, `EDITOR` | external editor of the terminal UI |

The database, `.menwik/menwik.db`, holds the whole wiki and memory. `init` only tells git to ignore `.menwik/cache/`, so decide whether to commit the rest: it is a binary file that git cannot merge, and it carries your agents' notes. To review the wiki as text, commit an exported folder instead.

`menwik --help` and `menwik <command> --help` describe every command.

## Development

```sh
go build -o bin/ ./cmd/menwik
go test ./...
```

`Taskfile.yml` has the same as tasks (`task build`, `task test`, `task lint`), and `task snapshot` builds the release archives in `dist/` with [GoReleaser](https://goreleaser.com). Pushing a `v*` tag publishes a release. The roadmap is in [docs/ROADMAP.md](docs/ROADMAP.md) (in Spanish).

## License

[MIT](LICENSE)
