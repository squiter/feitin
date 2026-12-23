# Feitin

*Colloquial Brazilian Portuguese for "all done!" — a self-hosted, offline-first task manager built for two (or a small household).*

Feitin is an open-source, lightweight alternative to subscription to-do apps. It runs as a single Docker container backed by a single SQLite file and ships as an installable Progressive Web App (PWA) for browser, desktop, and iOS — with real-time sync and Web Push reminders.

## Screenshots

### Desktop — Lavanda (Dark) · Today view & Natural-Language Quick Add
![Feitin Desktop Dark — Lavanda](docs/screenshots/desktop-dark.png)

### Desktop — Ametista (Light) · Shared lists & collapsible sections
![Feitin Desktop Light — Ametista](docs/screenshots/desktop-light.png)

### Mobile / iOS PWA
<p align="center">
  <img src="docs/screenshots/mobile-pwa.png" alt="Feitin Mobile PWA" width="320" />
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
- **Deployment:** single `docker-compose.yml` container (runs anywhere Docker runs — home server/NAS, VPS, or small cloud VM).

See [docs/architecture.md](docs/architecture.md) and [docs/implementation-plan.md](docs/implementation-plan.md) for the full design and roadmap.

## Roadmap

### v0 — Daily-driver release
- Accounts & invite-only onboarding (personal vs. shared projects)
- Inbox, Projects, and Sections
- Quick Add with natural-language dates & recurrence (PT-BR first)
- Fixed and completion-relative recurrence (`todo dia 10`, `todo! 2 semanas`)
- Views: **Today** (with Overdue + reschedule), **Upcoming**, and **By Project**
- Offline-first storage + real-time sync (delta sync + SSE)
- Time-based reminders via Web Push (desktop & iOS PWA)
- Todoist importer (CSV / API export migration)

### v1 — Power-user & polish
- Priorities (P1–P4), Markdown descriptions, and subtasks
- Labels (`@tags`)
- Task assignees and comments on shared projects
- Saved filters & favorites
- Global search (`Cmd+K`) and completed task history
- Full keyboard shortcuts
- Deadlines (separate from scheduled dates) & task duration
- Passkeys (WebAuthn / Face ID / Touch ID)

See [docs/implementation-plan.md](docs/implementation-plan.md) for the authoritative status ledger and explicitly excluded features.

## Self-Hosting (Docker)

v0 is ready to self-host!
- **Docker Compose & Portainer (Home Server / NAS):** [docs/self-hosting.md](docs/self-hosting.md)
- **Hetzner Cloud VPS + Caddy (Public HTTPS + Automated Backups):** [docs/hetzner-deploy.md](docs/hetzner-deploy.md)

Quick start:

```sh
cp .env.example .env
# Fill in FEITIN_PUBLIC_URL, FEITIN_AUTH_SECRET, and optional VAPID keys
docker compose up -d --build
```

## Contributing & Engineering Harness

Read [AGENTS.md](AGENTS.md) before making changes. Run `make check` to execute the full local verification suite.

## License

[MIT](LICENSE)
