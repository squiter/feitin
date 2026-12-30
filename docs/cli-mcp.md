# Feitin CLI & MCP Server

`feitin-cli` is a single zero-dependency Go binary that provides both:
1. A **terminal CLI** for listing, searching, adding, completing, and deleting Feitin tasks.
2. A **stdio MCP Server** (`feitin-cli mcp`) so AI coding agents (OMP, Claude Code, Codex, Cursor) can read and manage your Feitin tasks safely.

---

## 1. Generate a Personal Access Token (PAT)

1. In the WebApp, iOS or Android, open **Configurações / Ajustes → Segurança → Tokens de API (CLI / MCP)**.
2. Give the token a label (e.g., `MacBook CLI` or `OMP MCP`) and click **Gerar**.
3. Copy the `ftn_...` token immediately (it is stored hashed with SHA-256 and never shown again). You can revoke it at any time from the same screen.

---

## 2. Install `feitin-cli`

From the repository root:

```sh
make install-cli
```

Or directly via `go install`:

```sh
go install github.com/squiter/feitin/backend/cmd/feitin-cli@latest
```

---

## 3. Configure Environment Variables

```sh
export FEITIN_URL="https://feitin.example.com"
export FEITIN_TOKEN="ftn_..."
```

*(Tip: with 1Password CLI you can keep the token out of shell files: `export FEITIN_TOKEN="$(op read 'op://Personal/Feitin PAT/credential')"`.)*

---

## 4. CLI Usage

```sh
feitin-cli me
feitin-cli projects
feitin-cli add-project "Mercado" --color "#4caf50" --visibility shared
feitin-cli tasks --view today
feitin-cli tasks --project "Mercado"
feitin-cli add "Pagar conta de luz" --due 2027-01-10 --priority 1 --label financas
feitin-cli search "luz"
feitin-cli done FED-01
feitin-cli reopen FED-01
feitin-cli delete FED-01
feitin-cli comment FED-01 "Shipped in v1.2"
feitin-cli comments FED-01
```

Every task has a short code, such as `FED-01`. Commands and MCP tools accept it wherever they take a task ID, in upper or lower case. If you can see lists from different owners that use the same prefix, a code may match two tasks. The request then fails and asks for the task ID.

Lists are personal unless you pass `--visibility shared`.

Add `--json` to `me`, `projects`, `add-project`, `tasks`, `search`, `add`, or `comments` for machine-readable output.

---

## 5. Remote HTTP MCP Server (No Local Binary Required)

Save your token as `FEITIN_TOKEN` in your agent's secret store. In the same token settings, choose **Copiar prompt MCP** and paste the instructions into the agent. The prompt includes your instance URL but never the token. It asks the agent to verify the connection with `tools/list` without modifying tasks. Do not paste the token into chat.

Every Feitin server exposes a **Streamable HTTP MCP** endpoint directly at `POST /api/v1/mcp`, authenticated with your `Authorization: Bearer ftn_...` token:

- **OMP:**
  ```sh
  o2ctl mcp mount feitin \
    --url https://feitin.example.com/api/v1/mcp \
    --token ftn_...
  ```
- **Remote agents / MCP clients supporting HTTP transport:**
  - URL: `https://feitin.example.com/api/v1/mcp`
  - Header: `Authorization: Bearer ftn_...`

---

## 6. Local Stdio MCP Server (`feitin-cli mcp`)

Both `POST /api/v1/mcp` and `feitin-cli mcp` (newline-delimited JSON-RPC 2.0 over stdio) expose 24 tools:
- Projects: `list_projects`, `create_project` (`name`, `visibility`, `color`, `sort_order`), `update_project` (`project_id`, `name`, `visibility`, `color`, `sort_order`), `delete_project` (`project_id`)
- Sections: `list_sections` (`project_id`), `create_section` (`project_id`, `name`, `sort_order`), `update_section` (`section_id`, `name`, `sort_order`), `delete_section` (`section_id`)
- Tasks: `list_tasks` (`view`, `project_id`, `include_completed`), `get_task` (`task_id`), `search_tasks` (`query`, `include_completed`), `create_task` (`title`, `description`, `project_id`, `section_id`, `due_date`, `due_time`, `deadline_date`, `recurrence`, `priority`, `labels`, `sort_order`), `update_task` (`task_id`, `title`, `description`, `project_id`, `section_id`, `clear_section`, `due_date`, `due_time`, `clear_due`, `deadline_date`, `clear_deadline`, `recurrence`, `clear_recurrence`, `priority`, `labels`, `sort_order`), `complete_task` (`task_id`), `reopen_task` (`task_id`), `delete_task` (`task_id`)
- Comments: `list_task_comments` (`task_id`), `create_task_comment` (`task_id`, `body`), `update_comment` (`comment_id`, `body`), `delete_comment` (`comment_id`). Comments belong to the token's user, who can only change their own
- Reminders: `list_task_reminders` (`task_id`), `create_task_reminder` (`task_id`, `remind_at`), `delete_reminder` (`reminder_id`)
- Admin: `list_user_activity`, only for an admin's token. For each user: `last_seen_at` (opened an app), `last_token_use_at` (CLI or MCP), `last_edit_at` and `active_days_30d` (edits synced from an app). Logging out clears `last_seen_at`, so `null` means no data

### Protocol versions and tool updates

Both servers support MCP `2026-07-28` and the earlier `2025-06-18`, `2025-03-26` and `2024-11-05` revisions. With `2026-07-28`, clients may reuse the tool list for two hours (`ttlMs`), so new tools can take that long to appear after an upgrade.

A client may still show its saved list once while it refreshes in the background. Clients on earlier revisions choose their own cache time. If a tool from the list above is missing, call any tool, such as `list_projects`, or reconnect the server.

### Mounting in OMP (ephemeral session)

```sh
o2ctl mcp mount feitin \
  --env FEITIN_URL=https://feitin.example.com \
  --env FEITIN_TOKEN=ftn_... \
  -- feitin-cli mcp
```

### Claude Code / Cursor / Codex (`mcpServers` JSON)

```json
{
  "mcpServers": {
    "feitin": {
      "command": "feitin-cli",
      "args": ["mcp"],
      "env": {
        "FEITIN_URL": "https://feitin.example.com",
        "FEITIN_TOKEN": "ftn_..."
      }
    }
  }
}
```
