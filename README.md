# Taskboard

A local, self-hosted project management tool with a Kanban UI, full CLI, and a built-in [MCP](https://modelcontextprotocol.io/) server that lets AI assistants manage your projects, tickets, and teams directly.

Single binary. SQLite-backed. No Docker, no external database, no runtime dependencies.

## Screenshots

![Kanban Board](screenshots/board.png)

![Ticket Detail](screenshots/ticket-detail.png)

## Features

- **Kanban Board** — drag-and-drop ticket management across Needs decision, Backlog, Todo, In Progress, Ready for Review, Done, and Cancelled columns
- **Projects** — organize work with customizable projects (icons, colors, prefixes)
- **Teams** — assign tickets to teams
- **Tickets** — priority levels, due dates, tags (labels) for grouping into sections such as waves or plan stages, subtasks, dependencies (blocked by), links (relates to, duplicates)
- **Archive** — hide finished tickets from the board, lists and MCP answers; tags whose tickets are all archived disappear from the filters until you open the archive
- **Comments** — a discussion thread on every ticket: you write under your own name (set in Settings), agents write as «Агент»; images can be pasted into comments
- **Manual order** — drag cards up and down inside a column; the order is kept, and new tickets appear at the top of their column. Sorting by creation date or number is available too
- **Autosave** — ticket edits are saved by themselves; subtask titles and the description are edited in place
- **CLI** — manage everything from the terminal
- **MCP Server** — 48 tools for AI-native project management via Model Context Protocol
- **Self-Hosted** — your data stays on your machine in a SQLite database
- **Single Binary** — download one file for macOS, Linux or Windows, or build from source
- **Cross-platform** — macOS, Linux, and Windows

## Install

### Download a release

Ready-made builds for Windows, macOS and Linux (amd64 and arm64) are on the [Releases page](https://github.com/Pirog17000/taskboard/releases). Unpack the archive and run `taskboard start` (`taskboard.exe start` on Windows). Checksums are in `SHA256SUMS.txt`.

### From source

```bash
git clone https://github.com/Pirog17000/taskboard.git
cd taskboard
make build
```

Requires Go 1.24+ and Node.js 22+.

### Windows from source

Build in PowerShell (or use `make build` from Git Bash/MSYS2 if you have `make`):

```powershell
git clone https://github.com/Pirog17000/taskboard.git
cd taskboard

# frontend
cd web
npm install
npm run build
cd ..

# embed the frontend into the binary
New-Item -ItemType Directory -Force cmd\taskboard\web\dist | Out-Null
Copy-Item -Recurse -Force web\dist\* cmd\taskboard\web\dist
# backend
go build -o taskboard.exe .\cmd\taskboard
.\taskboard.exe start
```

On Windows the web UI, CLI, MCP server, and `start`/`stop` all work.

## Usage

### Web UI

```bash
taskboard start
# => http://localhost:3010

taskboard start --port 8080
```

The ticket panel saves your changes by itself, about a second after you stop typing. Click the text of a subtask to rename it (Enter or leaving the field saves, Escape cancels). Click the description to edit it; it returns to the preview when the field loses focus.

Inside a column, drag a card above or below another one to set its place: starting a drag switches the board to the manual order, which is the default. Other sorts (priority, due date, updated, created, number, title, questions) are in the view menu. New tickets are placed at the top of the column they were created in.

Your name for comments is set in **Settings** (default «Пользователь»); it is stored on the server, so it is the same in every browser.

### CLI

```bash
taskboard project create "Auth System" --prefix AUTH --icon "🔐"
taskboard project list

taskboard ticket create --project <ID> --title "Implement login" --priority high
taskboard ticket list --project <ID> --status todo
taskboard ticket move <ID> --status done

taskboard team create "Backend"
taskboard team list
```

### MCP Server (for AI assistants)

```bash
taskboard mcp
```

#### Claude Code

```bash
claude mcp add taskboard -- /path/to/taskboard mcp
```

#### Claude Desktop

Add to `~/.claude/claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "taskboard": {
      "command": "/path/to/taskboard",
      "args": ["mcp"]
    }
  }
}
```

#### Data Hierarchy

```
Project → Ticket → Subtask
(initiative)  (task)    (step)
```

- **Projects** are the top-level grouping (like epics/initiatives). Create one per body of work.
- **Tickets** are concrete, actionable tasks within a project. Don't create "epic" tickets — use projects.
- **Subtasks** are checklist steps within a ticket, for breaking work into verifiable pieces.

#### Questions

A ticket has a **Вопросы** (Questions) section under the description: a list of questions, each with a text and an answer field. Agents add questions with `add_question` / `batch_add_questions`; the user answers in the web UI (the answer saves when the field loses focus), and questions can also be added or deleted by hand. Unanswered questions are highlighted in the ticket view and counted on the board card. Agents read the answers with `get_ticket` (`questions`: `id`, `text`, `answer`, `createdAt`, `answeredAt`); `compact` outputs and `list_tickets` report `questionsTotal` / `questionsOpen` (omitted when zero) instead. `answer_question` lets an agent record an answer on the user's behalf; an empty answer marks the question unanswered again. Stored in the `questions` table (migration `005_ticket_questions.sql`, additive).

#### Comments

Every ticket has a **Comments** section in the web UI, below the questions: a thread with author and time. Comments are Markdown; images can be pasted in or dropped in, and are inserted on a new line. Ctrl+Enter sends a comment. Comments written in the web UI are signed with the name from Settings. Agents post with `add_comment` (`ticketId` or `key`, `body`, optional `author`); without `author` the comment is signed «Агент». `get_ticket` returns the comments in `comments` (`id`, `author`, `body`, `createdAt`, oldest first); `compact` output leaves them out. Stored in the `ticket_comments` table (migration `008_ticket_comments.sql`).

#### Subtasks

Subtasks are checklist steps of a ticket. In the web UI a subtask can be renamed by clicking its text. Agents use `list_subtasks` (`id`, `title`, `completed`), `update_subtask` (rename by subtask `id`), `set_subtask_completed` or `toggle_subtask` to check items off, and `delete_subtask` to remove them.

#### Statuses and Links

Ticket statuses, in column order: `triage` (shown as "Needs decision": needs a discussion or decision before it can be planned), `backlog`, `todo`, `in_progress`, `ready_for_review`, `done`, `cancelled`. A ticket in `done` or `cancelled` is closed: a closed blocker no longer blocks the tickets it blocks.

Links connect two tickets with a type. `relates_to` is symmetric and stored once per pair. `duplicates` is directed: marking ticket A as a duplicate of B is `add_link(A, B, duplicates)`; A then shows "duplicate of B" (badge on the card and in the ticket panel) and B shows "duplicated by A". Each link exists once per (from, to, type); deleting a ticket removes its links. The existing `blockedBy` dependencies are separate and unchanged.

#### Available MCP Tools (48)

| Tool                    | Description                                      |
| ----------------------- | ------------------------------------------------ |
| **Projects**            |                                                  |
| `list_projects`         | List all projects with optional status filter    |
| `get_project`           | Get project details by ID                        |
| `create_project`        | Create a new project (use for epics/initiatives) |
| `update_project`        | Update project properties                        |
| `delete_project`        | Delete a project and all its tickets             |
| **Teams**               |                                                  |
| `list_teams`            | List all teams                                   |
| `get_team`              | Get team details by ID                           |
| `create_team`           | Create a new team                                |
| `update_team`           | Update team properties                           |
| `delete_team`           | Delete a team                                    |
| **Tickets**             |                                                  |
| `list_tickets`          | List tickets with filters: project (ID or prefix), team, status, priority, tag, `search` (substring over key/title/description), `field` (`name=value` or `name`), `unblocked` (all blockers closed: done or cancelled), `compact` |
| `get_ticket`            | Get ticket details by ID or key (`UE-71`); `compact` omits description and returns subtask counts |
| `get_tickets`           | Get several tickets by `keys` in the given order (optional `compact`) |
| `create_ticket`         | Create a ticket (task) within a project          |
| `update_ticket`         | Update ticket properties                         |
| `move_ticket`           | Move ticket to different status column           |
| `delete_ticket`         | Delete a ticket                                  |
| `append_to_ticket`      | Atomically append text to the description (single SQL statement) |
| `attach_image`          | Copy a local image file into the ticket and link it in the description |
| `set_ticket_fields`     | Set custom key/value fields (e.g. `class`, `stage`); an empty value deletes the field |
| `add_dependency`        | Block a ticket by another one (self-dependencies and cycles are rejected) |
| `remove_dependency`     | Remove a dependency                              |
| `add_link`              | Link a ticket to another one: `type` `relates_to` (symmetric) or `duplicates` (the ticket is a duplicate of `target`); self-links are rejected |
| `remove_link`           | Remove a link of the given `type` (for `duplicates`, the ticket is the duplicate) |
| `archive_tickets`       | Archive tickets: hidden from lists, the board and tag views unless `archived=include` or `archived=only`; `get_ticket` still returns them |
| `unarchive_tickets`     | Restore archived tickets by `keys` and/or `label` |
| `ticket_sections`       | One section (`task`, `questions` or `fields`) of many tickets at once, paged and cut to `maxChars` |
| **Labels (tags)**       |                                                  |
| `list_labels`           | List all tags                                    |
| `create_label`          | Create a tag (returns the existing one if the name exists) |
| `add_label`             | Attach a tag to a ticket by name or ID (created if missing) |
| `remove_label`          | Detach a tag from a ticket                       |
| `tag_overview`          | Counts by status and one line per ticket for ONE tag (done and cancelled left out unless `includeClosed=true`) |
| `tags_overview`         | The same for all tags with a prefix (e.g. `W01:`) in one call |
| **Board**               |                                                  |
| `get_board`             | Get full Kanban board grouped by status (optionally filtered by project, tag, `search`, `field`, `unblocked`; `compact` saves tokens) |
| **Subtasks**            |                                                  |
| `create_subtask`        | Add a subtask to a ticket                        |
| `batch_create_subtasks` | Add multiple subtasks to a ticket at once        |
| `toggle_subtask`        | Toggle subtask completion                        |
| `delete_subtask`        | Remove a subtask from a ticket                   |
| `list_subtasks`         | List the subtasks of a ticket in order: `id`, `title`, `completed` |
| `update_subtask`       | Rename a subtask by its `id`                     |
| `set_subtask_completed` | Mark a subtask done or not done (safe to repeat) |
| **Questions**           |                                                  |
| `add_question`          | Add a question for the user to a ticket          |
| `batch_add_questions`   | Add several questions to a ticket at once        |
| `answer_question`       | Set or replace the answer of a question          |
| `delete_question`       | Remove a question from a ticket                  |
| **Comments**            |                                                  |
| `add_comment`          | Add a comment to a ticket; `author` defaults to «Агент» |
| **Live cards**          |                                                  |
| `upsert_live_card`      | Create or update a progress card on the board (title, progress bar, status line, up to 4 lines) |
| `remove_live_card`      | Delete a live progress card by `liveId`          |

Every tool that takes a ticket `id` (or `ticketId`) also accepts a `key` such as `UE-71` (project prefix + number, case-insensitive). Tickets show `blockedBy` (IDs), `blockedByKeys`, `openBlockers` (blockers not closed: neither `done` nor `cancelled`), `links` (compact: key and type; `direction` `out`/`in` for duplicates), `openBlockerKeys` and custom `fields`. `compact: true` drops the description and returns subtasks only as `subtasksDone` / `subtasksTotal` (omitted when zero).

Write tools (`create_ticket`, `update_ticket`, `move_ticket`, `append_to_ticket`, `set_ticket_fields`, `add_dependency`, `remove_dependency`, `add_link`, `remove_link`, `add_label`, `remove_label`) return a short acknowledgement instead of the whole ticket: `key`, `title`, `status`, tag names, `fields`, `blockedByKeys`, `openBlockerKeys` and subtask counts; use `get_ticket` for the description. `batch_create_subtasks` returns only `id` and `title` of each new subtask. All MCP results are compact JSON (no indentation).

Before applying a pending database migration, taskboard writes a backup next to the database: `backups/pre-<migration>-<timestamp>.db`. If the backup fails, no migration runs.

The web UI remembers the last opened project and tag filter, shows `class` / `stage` fields, a «заблокирован» badge and a «duplicate of KEY» badge on cards, and has board search plus quick filters by those fields. The left sidebar collapses to an icon rail (the button next to the logo); the state is remembered.

#### Example Prompts

Once the MCP is connected, you can talk to your AI assistant in high-level terms and let it figure out the breakdown:

```
I'm building a SaaS billing system. Set up the project and break the work
into tickets covering Stripe integration, usage metering, invoice generation,
and a customer billing portal. Prioritize accordingly.
```

```
I need to ship a password reset flow. Think through what's involved — API
endpoints, email templates, token handling, UI screens, tests — and create
tickets with subtasks for each piece.
```

```
Look at my board and figure out what's blocking progress. If anything in
"in progress" has been sitting there without subtasks, break it down into
concrete next steps.
```

Here's what that looks like — a project and tickets created entirely by an AI assistant via MCP:

![Project created by AI](screenshots/project.png)

![Tickets list](screenshots/tickets.png)

The agent shares the same SQLite database via MCP, so tickets it creates show up on your board immediately.

## Data Storage

All data is stored in a SQLite database at:

- **macOS**: `~/Library/Application Support/taskboard/taskboard.db`
- **Linux**: `~/.config/taskboard/taskboard.db`
- **Windows**: `%AppData%\taskboard\taskboard.db`

Migrations run automatically on first start. The name shown on your comments is kept in the `settings` table (migration `009_settings.sql`), so it survives restarts and is shared by all browsers.

Images are the exception: they are not in the database. Images uploaded before the move to the executable's folder stay in the old `media` folder next to the database (`%AppData%\taskboard\media` for the default database); they are still served, because the server looks there when a file is not found in the new folder.

### Images

Ticket descriptions and comments can contain images. Files are stored in a `media` folder next to `taskboard.exe` (the folder of the running executable), whatever database is used. The database keeps only the relative link `![image](/media/<file>)` inside the description. Allowed: png, jpeg, gif, webp, up to 20 MB (checked by content). Deleting a ticket removes its images; archiving keeps them.

Three ways to insert an image in the web UI (description editor): paste from the clipboard (Ctrl+V), drop an image file onto the text, or press **Insert image** and pick a file. After saving, the picture is shown in the ticket; a click opens it full size in a new tab.

For AI agents: `get_ticket` / `get_tickets` return an `images` field (`url` and absolute file `path` of every `/media/...` link in the description), and the `attach_image` tool copies a local image file into the ticket (`id` or `key`, absolute `path`, optional `alt`).

### Custom Database Path

Use `--db` to point any command at a different database file:

```bash
taskboard --db /path/to/other.db start
taskboard --db /path/to/other.db mcp
taskboard --db /path/to/other.db ticket list
```

### Clearing Data

To wipe all projects, tickets, teams, and labels while keeping the schema intact:

```bash
taskboard clear        # prompts for confirmation
taskboard clear -f     # skip confirmation
```

This also respects `--db`, so you can clear a specific database file:

```bash
taskboard --db /tmp/test.db clear -f
```

## Tech Stack

| Layer        | Technology                                          |
| ------------ | --------------------------------------------------- |
| Language     | Go                                                  |
| Database     | SQLite (via modernc.org/sqlite, pure Go)            |
| CLI          | cobra                                               |
| HTTP         | chi                                                 |
| Frontend     | React, TypeScript, Tailwind CSS v4, dnd-kit         |
| MCP          | JSON-RPC over stdio                                 |
| Distribution | Single binary with embedded frontend via `embed.FS` |

## Development

```bash
# Run backend (serves API on :3010)
go run ./cmd/taskboard start

# Run frontend dev server (proxies API to :3010)
cd web && npm run dev

# Build everything
make build

# Clean
make clean
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## License

[MIT](LICENSE)
