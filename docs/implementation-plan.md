# Feitin Product Delivery Ledger

Authoritative source of truth for what is **shipped**, **in-progress**, **planned**, **deferred**, and **declined**. Update this file whenever a vertical slice changes status. Do not silently implement deferred or declined items.

Status values: `planned` | `in-progress` | `shipped` | `deferred` | `declined`.

---

## Next Up

Open work in priority order, matching the Feitin Dev list. Details are in the sections below.

| Priority | Item | Status |
|---|---|---|
| P2 | Location-based reminders (iOS and Android) | `planned` |
| P3 | Manual Calendar export button | `planned` |
| P3 | Alexa voice capture | `planned` |
| P3 | Transactional email (optional SMTP) | `planned` |

---

## v0 — Daily-Driver Release (Docker on Home Server/NAS + PWA)

Goal: smallest reliable vertical product that replaces a paid Todoist subscription for two people across browser, desktop, and iOS PWA.

| Slice | Scope | Status |
|---|---|---|
| **Slice 0: Repo & Harness** | Public repo scaffold, `AGENTS.md`, Go/review/testing/security standards, `Makefile`, boundary checker, Docker template, CI workflows | `shipped` |
| **Slice 1: Backend Foundation & Auth** | Go monolith skeleton (`cmd/feitin`, layered `internal/`), SQLite WAL + forward-only migrations, healthcheck, Argon2id auth, DB-backed `HttpOnly` sessions, `Origin` CSRF guard, login rate limit, first-user admin + single-use invite flow | `shipped` |
| **Slice 2: Core Task Domain & CRUD** | Personal vs. shared Projects, Inbox (per user), Sections, Tasks (title, due date/time, fixed recurrence `todo ...` & completion-relative recurrence `todo! ...`), completion/reopen, reschedule, full SQLite integration tests | `shipped` |
| **Slice 3: Offline-First Sync Engine** | Monotonic `sync_seq`, idempotent `POST /api/v1/sync/push` (`mutation_id`), visibility-scoped `GET /api/v1/sync/pull`, tombstones (`deleted_at`), SSE real-time nudge (`GET /api/v1/sync/events`) | `shipped` |
| **Slice 4: PWA Shell & Core Views** | TypeScript PWA (`web/`), served by the Go monolith for single-container deploy, IndexedDB local store + offline mutation outbox + SSE sync, Auth/Invite screens, **Inbox**, **Today** (with Overdue + one-click reschedule), **Upcoming**, and **Project** (with Sections) views, Wunderlist × Shades of Purple dark/light themes (`docs/ui-design.md`) | `shipped` |
| **Slice 5: Quick Add (Natural Language)** | Fast Quick Add input with bilingual PT-BR + EN natural-language parser (relative/named dates, 24h & am/pm times, periods, fixed & completion-relative recurrence, multi-weekday, weekdays/weekends, `every other`, `starting`, `#Project/Section` autocomplete + dismissible live chips) + basic UI parity (recurrence editor in drawer, project edit/delete, collapsible sections, inline section add, `Esc` shortcut) | `shipped` |
| **Slice 6: Reminders & Web Push** | Time-based reminders per task, VAPID Web Push delivery from Go monolith scheduler (`feitin gen-vapid` + 30s ticker + automatic 404/410 pruning), subscription management, iOS Home Screen PWA install & notification permission flow | `shipped` |
| Notification activation recovery | `v0.12.1`: Web Push retry guidance, Android permission and channel recovery, separate APK installation instructions | `shipped` |
| **Slice 7: Todoist Importer & Self-Host Guide** | RFC-4180 Todoist full-backup `.zip` & multi-file `.csv` importer (per-project selection + personal/shared toggle + Inbox routing), `POST /api/v1/account/clear-data` ("Limpar minha conta" in Settings), and generic Docker self-hosting & SQLite backup guide (`docs/self-hosting.md`) | `shipped` |

---

## Next Patch (`v0.2.0`) — Shipped

| Item | Status | Notes |
|---|---|---|
| iOS PWA whole-app viewport scroll after closing TaskDrawer | `shipped` | Locked `html, body { overflow: hidden; overscroll-behavior: none; }` and reset `window.scrollTo(0, 0)` on drawer/modal close and `visualViewport` resize |

---

## v1 — Power-User & Deployment Expansion

Explicitly deferred until v0 is in daily use.

| Feature | Status | Notes |
|---|---|---|
| Priorities (`P1`–`P4`) | `shipped` | Shipped in `v0.2.0` (`0006_priorities_labels.sql`, Quick Add `p1`–`p4`, TaskDrawer picker, colored checkboxes/badges, Todoist `PRIORITY` import) |
| Task descriptions | `shipped` | Shipped in `v0.6.0` (`0011_description_deadline.sql`, TaskDrawer textarea, Search, Todoist `DESCRIPTION` import, CLI/MCP) |
| Subtasks | `deferred` | Deferred for a future release |
| Labels (`@tags`) | `shipped` | Shipped in `v0.2.0` (`0006_priorities_labels.sql`, Quick Add `@tag`, TaskDrawer editor, clickable tag chips, Todoist inline `@tag` import) |
| Task assignees on shared projects | `deferred` | Moved from v0 |
| Task comments | `shipped` | Shipped in `v0.17.0` on Web, iOS, Android, MCP and CLI (`0015_task_codes_comments.sql`). Plain text on any list, offline-first; authors edit and delete their own. No automatic entries and no notifications to other members |
| Saved filters (custom query language) & sidebar favorites | `deferred` | — |
| Global instant search (`⌘K` / Search bar) & completed task history | `shipped` | Shipped in `v0.2.0` (`web/src/domain/search.ts`, `⌘K` / 🔍 modal, accent-insensitive search across open/completed tasks, lists, sections, `p1`–`p4`, and `@tags`) |
| Full keyboard shortcuts (`q`/`n`, `j/k`, `e`, etc.) | `shipped` | Shipped in `v0.6.0`, enhanced in `v0.12.3` (`q`/`n` floating **Nova tarefa** Quick Add modal + `+ Nova tarefa` header trigger, `Esc` blur on inline Quick Add, `/`, `⌘K`, `j`/`k`, `Enter`/`e`, `x`, `g t`/`g i`/`g u`, `?`) |
| Task context menu (right-click) on Web | `shipped` | Shipped in `v0.14.0` (`TaskContextMenu.tsx`: complete, open, reschedule, clear date, move to list, priority, delete; mouse and keyboard, touch keeps long-press drag) |
| Deadlines (separate from scheduled due dates) | `shipped` | Shipped in `v0.6.0` (`0011_description_deadline.sql`, `deadline_date`, TaskDrawer, `🎯` card badge, Todoist `DEADLINE` import, CLI/MCP) |
| Task duration | `deferred` | — |
| Passkeys (WebAuthn — Face ID / Touch ID) | `shipped` | Shipped in `v0.8.0` (`0012_passkeys.sql`, portable non-lockin WebAuthn supporting 1Password/Bitwarden/iCloud/hardware keys, passwordless login + Settings management) |
| Cloud VPS deployment guide (e.g., Hetzner) + automated off-site backup to NAS | `shipped` | Published in `docs/hetzner-deploy.md` (Hetzner + Caddy + SQLite online backups + off-site sync) |
| Personal Access Tokens (PAT) for non-browser clients | `shipped` | Shipped in `v0.4.0` (`0009_api_tokens.sql`, `ftn_...` Bearer tokens, Settings UI) |
| Feitin CLI (`feitin-cli` / subcommands) | `shipped` | Shipped in `v0.4.0` (`backend/cmd/feitin-cli`: `me`, `projects`, `tasks`, `search`, `add`, `done`, `reopen`, `delete`, `--json`). `add-project` shipped in `v0.15.0` |
| Feitin MCP server | `shipped` | Shipped in `v0.4.0`, expanded to **19 tools** in `v0.12.2` and **23** in `v0.17.0` (comments) across both `feitin-cli mcp` (stdio) and `POST /api/v1/mcp` (Streamable HTTP) with full project/section/task/reminder CRUD, recurrence/section schema fields, and reflection regression guards (`docs/cli-mcp.md`) |
| Todoist API Token one-click importer | `deferred` | Optional direct API import (full-backup `.zip` upload already shipped in Slice 7) |
| Isolated guest invites (multi-household / non-shared accounts) | `shipped` | Shipped in `v0.3.0` (`0007_account_scope.sql`, `household` collaborator vs `isolated` independent user invites across REST, sync pull/push, reminders, SSE, and Settings UI) |
| Data backup & restore (in-app export/import & snapshot restore) | `shipped` | Shipped in `v0.7.0` (automatic daily `VACUUM INTO` SQLite backups with 14-day retention, admin snapshot create/download, and per-user JSON export/restore in Settings) |

---

## Native QA Fixes (2026-12-28)

Findings from simulator QA on iOS and Android, approved on 2026-12-28 except QA-15. QA-17 to QA-19 were found while covering QA-16. Evidence: `confirmed` (observed or proven, cause located in code), `reported` (feedback or impression, not measured), `investigate` (cause or existence unproven), `decision` (known difference, needs a product call).

| ID | Item | Evidence | Status | Notes |
|---|---|---|---|---|
| QA-01 | iOS real-time sync never connects | `confirmed` | `shipped` | `v0.13.0`. Uses `/api/v1/sync/events`, reconnects on foreground and never overlaps syncs |
| QA-02 | iOS Admin shows no users, snapshots or version | `confirmed` | `shipped` | `v0.13.0`. Matches the server contract, with separate loading, error and empty states |
| QA-03 | iOS manual reminders do not alert | `confirmed` | `shipped` | `v0.13.0`. Extra reminders are stored and scheduled on the device; alerts confirmed on a physical iPhone |
| QA-04 | iOS Quick Add in Today creates an undated Inbox task | `confirmed` | `shipped` | `v0.13.0`. Defaults to today; a date in the text wins |
| QA-05 | Remove the deprecated collaborator invite from iOS and Android Admin | `confirmed` | `shipped` | `v0.13.0`. One independent-account invite, as on Web |
| QA-06 | Localized email validation on iOS and Android auth forms | `confirmed` | `shipped` | `v0.13.0`. Checked before sending, beside the field; server errors are mapped to Portuguese |
| QA-07 | iOS login mixes English and Portuguese | `confirmed` | `shipped` | `v0.13.0` |
| QA-08 | iOS list empty state uses the Today message | `confirmed` | `shipped` | `v0.13.0`. Copy per view; `+ Nova seção` stays available in an empty list |
| QA-09 | Android `+ Nova seção` row looks unpolished | `reported` | `shipped` | `v0.13.0`. A quiet action that becomes a name field when tapped |
| QA-10 | iOS invite request contrast | `reported` | `shipped` | `v0.13.0`. Only placeholders failed WCAG AA: 2.41:1, now 5.53:1 (computed from theme colors) |
| QA-11 | iOS user profile missing after relaunch | `confirmed` | `shipped` | `v0.13.0`. The profile is restored offline. The same startup path also discarded queued offline changes; they now survive relaunch |
| QA-12 | iOS input accepted only one key | `investigate` | `declined` | Not an app defect: it happened only in the simulator and does not occur on a physical iPhone |
| QA-13 | iOS move task between lists/sections and add inside a section | `decision` | `shipped` | `v0.13.0`. List and section pickers plus `+ Tarefa`; editing keeps the full recurrence rule |
| QA-14 | iOS invite signup and password reset from login | `decision` | `shipped` | `v0.13.0`. Accepts a link or a code |
| QA-15 | iOS Todoist `.zip` import | `decision` | `declined` | Decided on 2026-12-29: `.zip` import on the webapp is enough. iOS keeps CSV import |
| QA-16 | Complete native QA coverage | `investigate` | `shipped` | Passed on both: valid invites, password reset, API tokens, daily recurrence, Todoist CSV import. JSON restore passed on both after QA-17. Passkeys confirmed on a physical iPhone. Not tested on Android: no physical device available |
| QA-17 | iOS JSON restore fails | `confirmed` | `shipped` | `v0.13.0`. Uses `POST /api/v1/account/import`, sends pending changes first and reloads the local cache |
| QA-18 | iOS clear account data fails | `confirmed` | `shipped` | `v0.13.0`. Uses `POST /api/v1/account/clear-data`, requires typing `LIMPAR` and keeps the session |
| QA-19 | Restoring a JSON backup duplicates existing data | `decision` | `shipped` | `v0.13.0`. Existing items are skipped and never changed. Matches by ID, then by content, so repeated restores create nothing |

---

## Future Ideas (Unscheduled)

| Feature | Status | Notes |
|---|---|---|
| Bulk editing (multi-select tasks to set due dates, move lists/sections, complete, or delete) | `deferred` | Batch actions across multiple selected tasks |
| Recurrence end dates (`até 31/12` / `until dec 31`) | `deferred` | Requires adding `recurrence_until` column and stopping rule in backend recurrence engine |
| Monthly ordinal recurrence (`toda primeira segunda do mês` / `última sexta` / `every last friday`) | `deferred` | Requires extending backend `RecurrenceRule` with ordinal weekday-of-month semantics |
| Short task codes (e.g. `FED-01`, as in Jira or Linear) | `shipped` | Shipped in `v0.17.0`. Every list has a prefix from its name; existing tasks were numbered by creation date. A task keeps its code when it moves. Small muted text on cards and details; accepted by MCP, CLI and search. See [architecture](architecture.md#task-codes) |
| File attachments (images/PDFs in comments stored on Docker volume) | `deferred` | Revisit after comments land in v1 |
| Native iOS companion app (SwiftUI) | `shipped` | Shipped in `v0.9.0`–`v0.9.1` (`FeitinCore` + `FeitinApp`, TestFlight, native bearer sessions, 1Password AutoFill, cross-device Passkeys, local notifications) |
| Native Android companion app (Kotlin + Jetpack Compose) | `shipped` | `v0.12.0`: source build and private signed APK delivery on release tags. Testers sign in at `/android` and tap **Baixar APK** to download the current version on demand. See [Android setup](../README.md#native-android-app) and [parity](feature-matrix.md). |
| Relative dates on task cards (`Hoje`, `Amanhã`, `Ontem`, `Em N dias` / `Há N dias`) | `shipped` | Shipped in `v0.11.1` on Webapp & iOS (`±6` days relative labels for due dates and deadlines, falling back to `DD-MM-YYYY`) |
| Remote Streamable HTTP MCP (`POST /api/v1/mcp`) | `shipped` | Shipped in `v0.11.0`–`v0.12.2` (zero-binary remote MCP with dynamic `protocolVersion` negotiation `2025-06-18` / `2025-03-26` / `2024-11-05` and full 19-tool parity with `feitin-cli mcp`). Web, iOS and Android provide a copyable setup prompt under Security → API tokens. |
| MCP `2026-07-28` with a short-lived tool list | `shipped` | Shipped in `v0.15.0` on `POST /api/v1/mcp` and `feitin-cli mcp`. Clients may cache the tool list for two hours, so new tools can take that long to appear after an upgrade. Earlier revisions still work. Both servers share one tool list |
| Local Raycast extension (macOS) | `shipped` | Local extension under `raycast/` (`Quick Add Task` inline no-view, `Create Task` form with live NL preview, `Today's Tasks` view) using PAT (`ftn_...`) auth |
| App icon badge with overdue + today tasks (iOS, Android and installed web app) | `shipped` | iOS and Android shipped in `v0.16.0`, the installed web app in `v0.18.0`. iOS: exact count, refreshed on every change and at the next three midnights without opening the app. Android: count on the daily digest notification only, since Android has no public API for a badge without a notification. Web: exact count while the app is open, also after midnight; it does not change while the app is closed. Not on the Hoje tab |
| New password: show/hide button and 8-character minimum | `shipped` | Shipped in `v0.17.0`. The minimum went from 10 to 8 characters. The button is new on Web; iOS and Android already had it |
| Deleting a user keeps other people's tasks | `in-progress` | Implemented, not released. Tasks the user created in other people's lists stay, under the list owner. The user's own lists are erased; each collaborator gets a personal list with the tasks they created there. The user's comments on remaining tasks stay, signed "Usuário excluído" |
| User activity for admins (`list_user_activity`) | `in-progress` | Implemented, not released. Last access, last token use, last edit and active days in the last 30, on `GET /api/v1/admin/users` and MCP. No screens in the apps |
| Manual Calendar export button ("Adicionar ao calendário") | `planned` | Webapp: client-side `.ics` (RFC 5545) download + Google Calendar deep link. iOS: native `EKEventEditViewController` (`EventKitUI`) pre-filled sheet with write-only permission (`NSCalendarsWriteOnlyAccessUsageDescription`) |
| Alexa voice capture (Custom Alexa Skill → Feitin backend) | `planned` | Free Development-mode Custom Alexa Skill pointing directly to `POST /api/v1/integrations/alexa` (HTTPS via Caddy, zero AWS Lambda), verifying Skill `applicationId`/signature and reusing the PT-BR Quick Add parser |
| Location-based reminders (geofencing on native iOS / Android) | `planned` | Trigger local notifications on arriving at / leaving a saved place (e.g. Home, Market, Work) using native `CLCircularRegion` / `UNLocationNotificationTrigger` (iOS) and `GeofencingClient` (Android), keeping live GPS coordinates on-device without tracking user location on the server |
| Transactional email (optional SMTP) | `planned` | Optional `EmailSender` via standard `net/smtp` (STARTTLS/TLS, compatible with Resend, Brevo, Amazon SES, Postmark, SMTP2GO, Fastmail, etc. — zero vendor lock-in). Admin configures `enabled`, `host`, `port`, `user`, `password` (encrypted at rest in SQLite using `FEITIN_AUTH_SECRET` via AES-GCM), and `from` directly in **Settings → Admin** (with **Send test email** button; `FEITIN_SMTP_*` env vars remain supported as fallback). Enables self-service Forgot Password (`POST /api/v1/auth/forgot-password`), email delivery of account & list-share invites, and optional email daily digest; falls back to manual links when disabled |
| Granular per-project sharing (`project_members` + email invites) | `shipped` | Replace all-or-nothing household sharing with per-list `project_members`: share any non-Inbox list by email (in-app accept/decline for existing users; auto account-invite link bound to the project for new emails, default `users.invite_quota = 3` configurable via SQL, unlimited for `admin`); collaborators are task/section editors and can leave |
| Desktop wrapper (Tauri) with global Quick Add shortcut | `deferred` | Evaluate only if installed PWA feels insufficient on desktop |
| 3-mode onboarding & monetization (Self-Hosted free / Offline one-time / Feitin Cloud subscription) | `planned` | Detailed in [docs/monetization-plan.md](monetization-plan.md) |

---

## Declined (Out of Scope)

Do not build these unless the user explicitly reverses the decision here.

| Feature | Status | Reason |
|---|---|---|
| Kanban board layout | `declined` | Not needed for household workflow |
| Project templates | `declined` | Not needed |
| Karma, streaks, and gamification | `declined` | Noise; no value for daily use |
| Calendar timeblocking & two-way Google/Apple Calendar sync | `declined` | High maintenance cost, low value here |
| Email-to-task ingestion | `declined` | Not needed |
