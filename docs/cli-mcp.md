# Feitin CLI & MCP Server

`feitin-cli` is a single zero-dependency Go binary that provides both:
1. A **terminal CLI** for listing, searching, adding, completing, and deleting Feitin tasks.
2. A **stdio MCP Server** (`feitin-cli mcp`) so AI coding agents (OMP, Claude Code, Codex, Cursor) can read and manage your Feitin tasks safely.

---

## 1. Generate a Personal Access Token (PAT)

1. Open your Feitin web app → **Configurações → Tokens de API (CLI / MCP)**.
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
feitin-cli tasks --view today
feitin-cli tasks --project "Mercado"
feitin-cli add "Pagar conta de luz" --due 2027-01-10 --priority 1 --label financas
feitin-cli search "luz"
feitin-cli done <task-id>
feitin-cli reopen <task-id>
feitin-cli delete <task-id>
```

Add `--json` to `me`, `projects`, `tasks`, `search`, or `add` for machine-readable output.

---

## 5. Remote HTTP MCP Server (No Local Binary Required)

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

`feitin-cli mcp` speaks newline-delimited JSON-RPC 2.0 over stdio and exposes 8 tools:
- `list_projects`
- `list_tasks` (`view`, `project_id`, `include_completed`)
- `search_tasks` (`query`, `include_completed`)
- `create_task` (`title`, `project_id`, `due_date`, `due_time`, `priority`, `labels`)
- `update_task` (`task_id`, `title`, `project_id`, `due_date`, `due_time`, `clear_due`, `priority`, `labels`)
- `complete_task` (`task_id`)
- `reopen_task` (`task_id`)
- `delete_task` (`task_id`)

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
