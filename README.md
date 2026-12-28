# Feitin

*Colloquial Brazilian Portuguese for "all done!" — a self-hosted, offline-first task manager built for two (or a small household).*

Feitin is an open-source, lightweight alternative to subscription to-do apps. It runs as a single Docker container backed by a single SQLite file and ships as an installable Progressive Web App (PWA) for browser, desktop, and iOS — with real-time sync and Web Push reminders.

## Screenshots

### Desktop — Lavanda (Dark) · Today view & Natural-Language Quick Add
![Feitin Desktop Dark — Lavanda](docs/screenshots/desktop-dark.png)

### Desktop — Ametista (Light) · Shared lists & collapsible sections
![Feitin Desktop Light — Ametista](docs/screenshots/desktop-light.png)

### Mobile — Native iOS App (SwiftUI) & PWA
<p align="center">
  <img src="docs/screenshots/ios-native.png" alt="Feitin Native iOS App" width="280" />
  &nbsp;&nbsp;&nbsp;
  <img src="docs/screenshots/mobile-pwa.png" alt="Feitin Mobile PWA" width="280" />
</p>

## AI-Generated Project Disclosure

This project is **built with AI coding agents** under human architectural direction, review, and testing. To keep AI-assisted development reliable and maintainable over time, the repository includes an explicit engineering harness (`AGENTS.md`, layered Go standards, semantic code review sweeps, automated boundary checks, and a product delivery ledger under `docs/`).

## Why Feitin?

- **Zero vendor lock-in:** one Go binary + one SQLite database file inside a single Docker container. Move hosts in minutes by copying your database file.
- **Built for personal & shared life:** private projects per person plus shared household projects (groceries, home, trips) synced in real time.
- **Offline-first PWA:** works without a connection (grocery store aisles, flights) and syncs deltas when back online.
- **Free reminders via Web Push (VAPID):** notifications go straight from your Feitin container to Apple/Google/Mozilla push endpoints — no Firebase or third-party push accounts required.
- **Simple, private auth:** Argon2id password hashing, database-backed `HttpOnly` sessions, and invite-only registration after the first admin account is created.

## Architecture at a Glance

- **Backend:** single Go monolith (`backend/`) organized in strict layers (`diplomat -> adapters -> controllers -> logic / db`), serving both the REST/SSE sync API and the built PWA static assets.
- **Storage:** SQLite (WAL mode) with forward-only SQL migrations.
- **Frontend:** TypeScript Progressive Web App (`web/`) with local IndexedDB cache, optimistic updates, delta sync, and Service Worker Web Push.
- **Native clients:** SwiftUI on iOS (`ios/`) and Kotlin + Jetpack Compose on [Android](#native-android-app) (`android/`), using the same server, with local reminders and offline editing.
- **Deployment:** single `docker-compose.yml` container (runs anywhere Docker runs — home server/NAS, VPS, or small cloud VM).

See [docs/architecture.md](docs/architecture.md) and [docs/implementation-plan.md](docs/implementation-plan.md) for the full design and roadmap.

## Roadmap

### v0.1.0 — Daily-driver release (shipped)
- Accounts & invite-only onboarding (personal vs. shared projects)
- Inbox, Projects, and collapsible Sections with drag-and-drop (desktop + iOS/Android touch)
- Bilingual **PT-BR + EN** Quick Add with live `#Project` autocomplete and dismissible chips
- Fixed and completion-relative recurrence (`todo dia 10`, `todo! 2 semanas`, `every weekday`)
- Views: **Today** (with Overdue + reschedule), **Upcoming**, and **By Project**
- Offline-first storage + real-time sync (IndexedDB outbox, delta sync, SSE, cross-tab sync)
- Time-based reminders via self-hosted Web Push (VAPID) for desktop & iOS Home Screen PWA
- Todoist full-backup `.zip` & `.csv` importer (Inbox routing + per-project visibility) and user-scoped account reset

### v1 — Power-user & polish (planned)
- Priorities (P1–P4), Markdown descriptions, and subtasks
- Labels (`@tags`)
- Task assignees and comments on shared projects
- Saved filters & favorites
- Instant offline-first search (`Cmd+K`) and completed task history
- Personal Access Tokens (PAT), Feitin CLI, and MCP server
- Full keyboard shortcuts
- Deadlines (separate from scheduled dates) & task duration
- Passkeys (WebAuthn / Face ID / Touch ID)

See [docs/implementation-plan.md](docs/implementation-plan.md) for the authoritative status ledger and [CHANGELOG.md](CHANGELOG.md) for release notes.

## Self-Hosting (Docker)

**Latest release: [`v0.12.3`](https://github.com/squiter/feitin/releases/tag/v0.12.3)** — pre-built multi-arch images (`linux/amd64`, `linux/arm64`) are published to GHCR at `ghcr.io/squiter/feitin:latest` and `ghcr.io/squiter/feitin:0.12.3`.

- **Docker Compose & Portainer (Home Server / NAS):** [docs/self-hosting.md](docs/self-hosting.md)
- **Hetzner Cloud VPS + Caddy (Public HTTPS + Automated Backups):** [docs/hetzner-deploy.md](docs/hetzner-deploy.md)
- **Terminal CLI & MCP Server (OMP / Claude Code / Codex):** [docs/cli-mcp.md](docs/cli-mcp.md)

Quick start (from source):

```sh
cp .env.example .env
# Fill in FEITIN_PUBLIC_URL, FEITIN_AUTH_SECRET, and optional VAPID keys
docker compose up -d --build
```

## Native Android app

**Testers:** open `/android` on your Feitin instance in an Android browser. Sign in with your Feitin account, then tap **Baixar APK** to download `Feitin.apk`. The page stays open so you can download it again. The same link always serves the current release; no GitHub account is required. Allow installation from your browser when Android asks. To update, download and install again without uninstalling. Debug builds use a different key: sync pending changes before uninstalling a debug build.

After installation, open **Feitin** from Android, not the download page. Browser notification permission does not enable app reminders. If Android stops prompting, use **Ajustes → Geral → Notificações → Ativar** in the app to review system permissions and the reminders channel.

The instance-specific APK is never published on GitHub. See [private Android releases](docs/hetzner-deploy.md#private-android-releases) for server and signing setup.

Android 8.0+ (API 26). Build from source with JDK 17 and the Android SDK (platform 35, build-tools 35.0.0 and platform-tools). Set `JAVA_HOME` and `ANDROID_HOME`, or open `android/` in Android Studio. The Gradle wrapper supplies Gradle.

Set `FEITIN_SERVER_URL=https://feitin.example.com` in **untracked** `android/local.properties`, replacing the example with the HTTPS origin of your instance. The login screen does not ask for a server. The URL is part of the APK, so never distribute a private build publicly.

```sh
make check-android
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

For local development only, start `make dev` and run `adb reverse tcp:8080 tcp:8080`, then build with `FEITIN_SERVER_URL=http://localhost:8080 make check-android`. Cleartext is restricted to localhost. For another server, rebuild the APK. No store release is required for a local install.

**Passkeys (Android 9+) and Autofill:** On the server, set `FEITIN_ANDROID_SHA256_CERT_FINGERPRINT` to the colon-separated SHA-256 fingerprint of the trusted **app signing certificate** for `app.feitin` (Play App Signing certificate for Play builds, not the upload key). Restart with the updated server and check `https://feitin.example.com/.well-known/assetlinks.json`. Do not trust a debug certificate in production. Leaving the setting empty disables Android association without changing browser passkeys or password login.

**Reminders:** Allow notifications and, for precise timing, alarms and reminders in Android settings. Without exact-alarm access, Android may delay delivery. Changes from another device need a sync before they can update local alarms. Open a task to load its manual reminders from the server.

## Terminal CLI & MCP Server

For a remote agent, open **Settings → Segurança → Tokens de API (CLI / MCP)** on the WebApp, iOS or Android. Save a personal token as `FEITIN_TOKEN` in the agent's secret store, then select **Copiar prompt MCP**. Paste only the prompt into the agent. No CLI installation is required.

Feitin ships a zero-dependency Go binary (`feitin-cli`) for terminal usage and AI coding agents (OMP, Claude Code, Codex, Cursor) via stdio MCP:

1. Generate a Personal Access Token (`ftn_...`) in **Settings → Tokens de API (CLI / MCP)**.
2. Install the CLI:
   ```sh
   make install-cli
   # or: go install github.com/squiter/feitin/backend/cmd/feitin-cli@latest
   ```
3. Use from your terminal:
   ```sh
   export FEITIN_URL="https://feitin.example.com"
   export FEITIN_TOKEN="ftn_..."

   feitin-cli tasks --view today
   feitin-cli add "Pay electricity bill" --due 2027-01-10 --priority 1 --label bills
   ```
4. Or connect it as a **stdio MCP server** (`feitin-cli mcp` — 8 tools: `list_projects`, `list_tasks`, `search_tasks`, `create_task`, `update_task`, `complete_task`, `reopen_task`, `delete_task`). See [docs/cli-mcp.md](docs/cli-mcp.md) for OMP, Claude Code, Cursor, and Codex setup snippets.

## Contributing & Engineering Harness

Read [AGENTS.md](AGENTS.md) before making changes. Run `make check` to execute the full local verification suite.

## License

[MIT](LICENSE)
