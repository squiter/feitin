# Changelog

All notable changes to Feitin will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [0.19.0] - 2026-12-30

### Added

- **MCP:** admins can use `list_user_activity` to see when each user last opened an app, used a token or made an edit, and how many days they were active in the last 30. `GET /api/v1/admin/users` returns the same data.

### Fixed

- **Server:** deleting a user no longer deletes tasks they created in other people's lists. Their own lists are deleted, and each collaborator gets a personal list with the tasks they created there. Comments the user left on remaining tasks stay, signed "Usuário excluído".
- **Server:** lists of a deleted user no longer stay on collaborators' devices.
- **Web and iOS:** when an open list is removed by someone else, the app leaves it instead of showing an empty list that loses new tasks.
- **iOS and Android:** edits to an open task are no longer lost when a sync moves it to another list.
- **iOS:** the text on the gold "Reagendar para hoje" and "Copiar token" buttons is now black and easy to read.

## [0.18.0] - 2026-12-29

### Added

- **Web:** the installed app's icon shows how many open tasks are overdue or due today. It needs notification permission and updates while the app is open.

### Changed

- **Web:** Enter sends a comment, or saves the one you are editing. Shift+Enter breaks the line.
- **Web:** the buttons at the top are small icons on every window size, in the same style as the section buttons and the bottom bar. Hover to see the name and shortcut.

### Fixed

- **Web:** Hoje moves to the new day at midnight when the app stays open.
- **Web:** the Em breve icon in the bottom bar is a clear calendar instead of a blurry grid.
- **Web:** the Comentar button no longer touches the footer of the task details.
- **Web:** the buttons at the top of a list no longer cover its name when space is short. Long names stop at two lines.
- **Web:** less empty space between the add-task field and the first section of a list.
- Restoring a JSON backup keeps the task codes, also on another server. Before, restored tasks got new codes. A task gets a new code only if a different one already uses it.
- **iOS:** the task code no longer takes a whole block at the top of the details.
- **Web & iOS:** the task code no longer makes task cards taller.

## [0.17.0] - 2026-12-29

### Added

- **Comments:** write comments on any task, on Web, iOS and Android, even offline. You can edit and delete your own. Handy as a log of what was done.
- **Task codes:** every task has a short code such as `FED-01`, shown discreetly on the card and in the details, where a tap copies it. Existing tasks are numbered by creation date. A task keeps its code when it moves to another list.
- **MCP & CLI:** use the code wherever a task ID is accepted. New tools `list_task_comments`, `create_task_comment`, `update_comment` and `delete_comment`; new commands `feitin-cli comments` and `feitin-cli comment`.
- **Search:** find a task by its code.
- **Web:** show or hide the password while typing it.

### Changed

- Passwords need at least 8 characters instead of 10.
- JSON backups include comments.

### Fixed

- Undoing a deletion brings back the same task, with its reminders, instead of a copy.
- **Web:** reopening the app no longer discards the offline copy and changes that were not synced yet.
- Syncing no longer fails when many long descriptions are sent at once.

## [0.16.0] - 2026-12-29

### Added

- **iOS:** the app icon shows how many tasks are overdue or due today. The number also updates at midnight, for up to three days without opening the app.
- **Android:** the daily digest notification carries the same number, on launchers that show counts on the app icon.

## [0.15.0] - 2026-12-29

### Added

- **CLI:** create a list with `feitin-cli add-project <name>`, with optional `--color`, `--visibility` and `--json`.
- **MCP (`POST /api/v1/mcp` & `feitin-cli mcp`):** support for MCP `2026-07-28`. Earlier revisions still work.

### Fixed

- **MCP:** clients on `2026-07-28` refresh their tool list after two hours instead of keeping an old one for up to 30 days.
- **MCP (`feitin-cli mcp`):** `search_tasks` returns an empty list instead of `null` when nothing matches.

## [0.14.0] - 2026-12-28

### Added

- **Web:** right-click a task to complete it, open it, reschedule it, clear its date, move it to another list, change its priority or delete it. The menu also works with the arrow keys, `Enter` and `Esc`.

### Fixed

- **Web:** undoing a deletion now also restores the description, the deadline and the completed state.

## [0.13.0] - 2026-12-28

### Added

- **iOS:** move a task to another list or section from its details, and add a task directly inside a section.
- **iOS:** create an account with an invite and reset a password from the login screen, using the link or the code.

### Changed

- **iOS and Android:** Admin offers a single invite link for a new account. Share individual lists to collaborate.
- **Android:** **Nova seção** is now a discreet action that opens the name field when tapped.
- **Web, iOS and Android:** restoring a JSON backup skips lists, sections and tasks that already exist instead of duplicating them, and reports how many were skipped. An item edited after the backup keeps its current version.

### Fixed

- **iOS:** changes made on other devices now appear without a manual sync.
- **iOS:** changes made offline are no longer lost when the app is closed before syncing.
- **iOS:** extra task reminders now alert on the device, including with the app in the background.
- **iOS:** Admin shows users, the latest snapshot and the server version, or an error with a retry.
- **iOS:** tasks added in Today are scheduled for today unless you type another date.
- **iOS:** editing a task keeps its weekdays, day of month and completion-relative recurrence.
- **iOS:** the login is fully in Portuguese, empty lists show the right message, and form placeholders are easier to read.
- **iOS:** restoring a JSON backup and clearing account data now work. Clearing asks you to type `LIMPAR` and keeps you signed in.
- **iOS:** **Ressincronizar cache local** now rebuilds the local copy from the server.
- **iOS and Android:** login, signup and invite errors are specific and in Portuguese, with invalid emails flagged beside the field.
- **Android:** invite links from shared lists are accepted when pasted into **Tenho convite**.

## [0.12.3] - 2026-12-28

### Added

- **Web:** floating **Nova tarefa** modal triggered by keyboard shortcuts `q` or `n` (case-insensitive) and a `+ Nova tarefa` header button, with live natural-language parsing, description, list/section, due date/time, priority, deadline, recurrence, and `@tags`.

### Fixed

- **Web:** pressing `Esc` inside the inline Quick Add input now blurs focus so single-key shortcuts work immediately afterward.

## [0.12.2] - 2026-12-28

### Added

- **Web, iOS and Android:** copy a remote MCP setup prompt from Security → API tokens. The prompt includes the server URL, never the token.
- **MCP (`POST /api/v1/mcp` & `feitin-cli mcp`):** expanded toolset to 19 tools with full project (`create_project`, `update_project`, `delete_project`), section (`list_sections`, `create_section`, `update_section`, `delete_section`), single-task (`get_task`), and reminder (`list_task_reminders`, `create_task_reminder`, `delete_reminder`) management.

### Fixed

- **MCP (`POST /api/v1/mcp` & `feitin-cli mcp`):** exposed `recurrence`, `clear_recurrence`, `section_id`, `clear_section`, and `sort_order` in `tools/list` schemas with reflection regression guards against wire-struct drift; fixed `feitin-cli` stdio MCP wire types, `search_tasks` description matching, and empty ID validation.

## [0.12.1] - 2026-12-27

### Fixed

- **Android:** the local reminders switch now reflects Android permission and the reminders channel. Return from system settings to resume reminders without restarting the app.
- **Web:** stalled notification requests now explain how to retry. The private `/android` page shows installation instructions and a reusable **Baixar APK** button instead of downloading automatically or opening the task list.

## [0.12.0] - 2026-12-27

### Added

- **Android:** native app available from source with Today, Upcoming, Lists and Settings, offline editing, bilingual Quick Add, local reminders, list sharing, account and backup tools, and Lavanda/Ametista themes.
- **Private Android updates:** share the same `/android` link with testers on every release. Sign in with Feitin to download the signed APK. The server retains only the current installer.
- **Self-hosting:** optional Android signing-certificate association for passkeys and Autofill. See [Android setup](README.md#native-android-app).

## [0.11.2] - 2026-12-27

### Fixed

- **iOS Admin Invites (`ios/FeitinApp`):** fixed invite creation endpoint from `/api/v1/admin/invites` to `POST /api/v1/auth/invites`, added both **Collaborator** (`household`) and **Independent User** (`isolated`) invite buttons in Admin Settings, and added native iOS `ShareLink` alongside clipboard copy.

## [0.11.1] - 2026-12-26

### Improved

- **Dynamic MCP protocol negotiation:** `POST /api/v1/mcp` and `feitin-cli mcp` now negotiate `params.protocolVersion` across `2025-06-18`, `2025-03-26`, and `2024-11-05` (defaulting to `2025-06-18`).
- **Relative day labels (`±6` days) on Webapp & iOS:** due dates and deadlines within 6 days now render as `Em N dias` / `Há N dias` (e.g. `Em 2 dias, 09:00`, `Há 3 dias`) before falling back to `DD-MM-YYYY`.
- Bumped Service Worker shell cache to `feitin-shell-v23`.

## [0.11.0] - 2026-12-26

### Added

- **Remote Streamable HTTP MCP endpoint (`POST /api/v1/mcp`):** connect any remote AI agent directly to `https://<your-feitin-host>/api/v1/mcp` using `Authorization: Bearer ftn_...` with zero local binary required. Exposes all 8 task/project tools (`list_projects`, `list_tasks`, `search_tasks`, `create_task`, `update_task`, `complete_task`, `reopen_task`, `delete_task`) directly against the server controllers.
- Updated `docs/cli-mcp.md` with remote HTTP MCP setup instructions alongside local stdio `feitin-cli mcp`.

## [0.10.1] - 2026-12-26

### Changed

- **Admin invites cleanup (Webapp & iOS):** removed the legacy "Convidar colaborador (household)" button from Settings → Admin, leaving a single **"Gerar link de convite (nova conta)"** action now that sharing is handled per list via `project_members`.
- Bumped Service Worker shell cache to `feitin-shell-v22`.

## [0.10.0] - 2026-12-26

### Added

- **Granular per-project sharing (`0014_project_shares.sql`):** replaced all-or-nothing household sharing with per-list `project_members` and `project_share_invites` across Backend, Webapp, and iOS.
  - Share any non-Inbox list by email: existing users receive an in-app invite (Accept/Decline); unknown emails generate a single-use account registration link automatically bound to that list.
  - Configurable per-user account invite quota (`users.invite_quota`, default `3` via SQL, unlimited for `admin`).
  - Collaborators are task/section editors and can leave a shared list (with automatic delta-sync revocation and SSE fan-out); only the project owner renames/deletes the list and manages members.
- Bumped Service Worker shell cache to `feitin-shell-v21`.

## [0.9.1] - 2026-12-26

### Fixed

- **Native bearer session auth (`X-Feitin-Session-Mode: bearer`):** `/api/v1/auth/login`, `/register`, `/reset-password`, and `/passkeys/login/finish` return a real `session_token` from the `sessions` table for native clients instead of creating Personal Access Tokens; `requireAuth` and `POST /api/v1/auth/logout` authenticate and revoke native session tokens cleanly while keeping `HttpOnly` cookies for the Webapp and `ftn_` PATs for CLI/MCP.
- **iOS TestFlight readiness (`project.yml`, `Info.plist`, `Feitin.entitlements`):** added `CFBundleDisplayName: Feitin`, `UILaunchScreen`, `UISupportedInterfaceOrientations`, `ITSAppUsesNonExemptEncryption: false`, and `com.apple.developer.associated-domains` (`webcredentials:$(FEITIN_ASSOCIATED_DOMAIN)`) for 1Password AutoFill and cross-device Passkeys.

## [0.9.0] - 2026-12-25

### Added

- **Native iOS App (`ios/FeitinApp` + `ios/FeitinCore`):** SwiftUI iOS 17+ app with full webapp parity, offline-first sync + SSE, native `UNUserNotificationCenter` local notifications (foreground banners + daily digest), 1Password AutoFill (`/.well-known/apple-app-site-association` via `FEITIN_APPLE_APP_ID`), AppIcon `1024x1024`, and `scripts/check-ios-harness.sh` + `.github/workflows/ios.yml`.
- **Smart task sorting & reset:** default ordering by scheduled date → priority (`P1`–`P4`) → creation date, switching cleanly to manual drag-and-drop order with a one-click reset sorting link.
- **Invite request flow (`0013_invite_requests.sql`):** public invite request submission from the login screen for future App Store onboarding.
- **Feature parity matrix:** tracked in `docs/feature-matrix.md` and enforced by the harness.
- Bumped Service Worker shell cache to `feitin-shell-v20`.

## [0.8.3] - 2026-12-25

### Added

- **In-app foreground push toast:** when a Web Push reminder arrives while the PWA is open in the foreground (especially on iOS where system banners may be suppressed), `sw.js` relays the event to the open window and displays an immediate `🔔` in-app toast.
- **Automatic iOS push endpoint renewal:** added `pushsubscriptionchange` listener in `sw.js` (`feitin-shell-v19`) to re-subscribe and re-register rotated endpoints automatically.

### Improved

- **Faster & more resilient reminder dispatch:** reduced backend reminder ticker from 30s to 15s and added a 1.5s retry on transient push-service errors (e.g. APNs/Mozilla 502/503 or brief timeout).

## [0.8.2] - 2026-12-25

### Added

- **Compact natural-language Quick Add shorthands (PT-BR + EN):** `hj` (today), `amn`/`tmr`/`tmrw` (tomorrow), `dda`/`dep amn` (+2 days), `fds`/`wknd` (weekend), `prox sem`/`sem q vem`/`nxt wk`, `prox mes`/`mes q vem`/`nxt mo`, `fim do mes`/`eom`, `+Nd`/`+Ns`/`+Nw`/`+Nm`, `td`/`evd` (every day), and `du` (workdays Mon–Fri).
- **First-session Web Push opt-in banner:** prompts users once per session when Web Push is supported and not yet enabled (`Ativar agora` / `Agora não`).

### Changed

- Removed the redundant theme switcher pill from the page header (theme selection stays centralized in Settings → Geral).
- Bumped Service Worker shell cache to `feitin-shell-v18`.

## [0.8.1] - 2026-12-24

### Changed

- Reorganized the Settings modal into 4 clean tabs (**Geral**, **Segurança**, **Dados**, and **Admin** for admins) with a single top-right close button.
- Added a subtle gear button (`⚙`) to the mobile header next to Search (`🔍`) so Settings is 1 tap away from any view (Today, Upcoming, or Lists) while keeping the desktop sidebar account bar intact.
- Bumped Service Worker shell cache to `feitin-shell-v17`.

## [0.8.0] - 2026-12-24

### Added

- **Portable Passkeys (WebAuthn — `0012_passkeys.sql`):** register multiple transferable/synced passkeys (1Password, Bitwarden, iCloud Keychain, Google Password Manager, hardware keys — no `AuthenticatorAttachment` lock-in, `ResidentKey: required` for 1-click passwordless login, `PreferNoAttestation` for privacy) in Settings and sign in via **Entrar com Passkey** on the login screen. Password login remains available as fallback.
- Upgraded Go toolchain to `1.26` (`go-webauthn/webauthn v0.18.2`).
- Bumped Service Worker shell cache to `feitin-shell-v16`.

## [0.7.0] - 2026-12-24

### Added

- **Automatic daily SQLite online backups (`components.SQLiteBackupManager`):** runs `VACUUM INTO` inside the Go monolith once per local day into `<db-dir>/backups/feitin-YYYY-MM-DD-HHMMSS.db` with automatic 14-day retention (zero downtime, zero external `sqlite3` dependency).
- **Admin backup endpoints & UI:** `GET/POST /api/v1/admin/backups` (list & trigger snapshot) and `GET /api/v1/admin/backups/download` (download live `.db` snapshot) in Settings.
- **Portable account JSON export & restore:** `GET /api/v1/account/export` and `POST /api/v1/account/import` preserving projects, sections, tasks, descriptions, priorities, `@labels`, dates, deadlines, and recurrence rules.
- Bumped Service Worker shell cache to `feitin-shell-v15`.

## [0.6.0] - 2026-12-24

### Added

- **Task descriptions & hard deadlines (`0011_description_deadline.sql`):** optional `description` text and `deadline_date` (`YYYY-MM-DD`, separate from scheduled `due_date`) across SQLite, REST, sync push/pull, `feitin-cli` (`--desc`, `--deadline`), MCP (`create_task`/`update_task`), TaskDrawer, task card badges (`🎯 DD-MM-YYYY`, `📝`), offline Instant Search, and Todoist CSV/ZIP importer (`DESCRIPTION` & `DEADLINE`).
- **Desktop keyboard shortcuts:** `q` (Quick Add), `⌘K`/`/` (Search), `j`/`k` (navigate tasks), `Enter`/`e` (open details), `x` (toggle complete), `g t`/`g i`/`g u` (Today/Inbox/Upcoming), `?` (shortcuts help modal), `Esc` (close).
- Bumped Service Worker shell cache to `feitin-shell-v14`.

## [0.5.0] - 2026-12-24

### Added

- **Admin server version check (`GET /api/v1/admin/version`):** injects `FEITIN_VERSION` at Docker build time and checks the latest GitHub release (cached 1h), showing a subtle update badge in Settings for admins.
- **Opt-in Daily Digest Web Push (`0010_auto_reminders_and_digest.sql`):** toggle **Resumo diário** (enabled/disabled) + local time picker (`HH:MM`, default `08:00`) in **Settings → Notificações Web Push** (`GET/PATCH /api/v1/push/preferences`), dispatched once per local day with today's + overdue task count.
- **Smart auto-reminder replacement (`reminders.is_auto`):** rescheduling or clearing a task's due date/time automatically replaces or removes its previous pending automatic reminder while preserving any extra manual reminders.
- **Instant offline/slow-4G startup & 1-tap PWA update banner:** switched `sw.js` (`feitin-shell-v13`) to cache-first for hashed `/assets/*` bundles and stale-while-revalidate for the app shell, plus automatic `registration.update()` on foreground return and a non-intrusive **Nova versão disponível · Atualizar** banner when a new build activates.

## [0.4.1] - 2026-12-24

### Added

- **Automatic Web Push reminders for timed tasks:** creating or updating a task with a future `due_date` + `due_time` (or completing a recurring task with a due time) automatically schedules a Web Push reminder at that exact local time without duplicates.
- **Force resync button in Settings:** **Ressincronizar do servidor (limpar cache local)** wipes the device's IndexedDB cache and pulls a clean snapshot from the server.

### Fixed

- **Stale cross-server / cross-account IndexedDB cache:** tagged `LocalState` with `user_id` and added server cursor regression detection (`delta.cursor < prevCursor`) so switching servers, accounts, or restoring a backup automatically discards stale local tasks and performs a clean full pull.
- Bumped Service Worker shell cache to `feitin-shell-v12`.

## [0.4.0] - 2026-12-23

### Added

- **Personal Access Tokens (`0009_api_tokens.sql`):** revocable `ftn_...` Bearer tokens (SHA-256 hashed at rest, shown once on creation) with `GET/POST/DELETE /api/v1/auth/tokens` and a **Tokens de API (CLI / MCP)** section in Settings.
- **Feitin CLI (`backend/cmd/feitin-cli`):** terminal client supporting `me`, `projects`, `tasks`, `search`, `add`, `done`, `reopen`, `delete` (with `--json` output and `make install-cli`).
- **Feitin MCP Server (`feitin-cli mcp`):** zero-dependency stdio JSON-RPC 2.0 MCP server exposing 8 task/project tools (`list_projects`, `list_tasks`, `search_tasks`, `create_task`, `update_task`, `complete_task`, `reopen_task`, `delete_task`) documented in `docs/cli-mcp.md`.
- Bumped Service Worker shell cache to `feitin-shell-v11`.

## [0.3.0] - 2026-12-23

### Added

- **Scoped invites — Collaborator vs. Independent User (`0007_account_scope.sql`):** admins can now generate either a **Collaborator** invite (`scope: "household"`, shares `shared` lists) or an **Independent User** invite (`scope: "isolated"`, completely isolated account on the same server that cannot see any household lists/tasks, receives no shared SSE events, and cannot create or promote projects to `shared`).
- **Admin Users panel (`0008_password_resets.sql`):** admins can list all accounts (`GET /api/v1/admin/users`), delete non-self accounts (`DELETE /api/v1/admin/users/{id}`), and generate single-use 24h password reset links (`POST /api/v1/admin/users/{id}/reset-password` → `/?reset=<token>` → `POST /api/v1/auth/reset-password`, which revokes old sessions).
- Settings UI updated with two explicit invite buttons, the Admin Users section, and clear scope descriptions in the generated invite modal; isolated accounts get a clean personal-only UI without shared visibility toggles.
- Bumped Service Worker shell cache to `feitin-shell-v10`.

## [0.2.2] - 2026-12-23

### Added

- Todoist CSV/ZIP importer now parses `TYPE=reminder` rows (`relative` offset minutes and `absolute` dates) and schedules them as Feitin Web Push reminders after sync.
- Import preview warning when Todoist CSV exports annual tasks as bare `every year` without an anchor day/month.

### Fixed

- Stripped modern alphanumeric Todoist backup project ID suffixes (e.g. `[6G3cPjRqVrWHMf5G]`) in addition to legacy numeric IDs.
- Fixed Quick Add / Todoist importer parsing for bare monthly days (`every 9`, `every 20`), ordinal day intervals (`every 3rd day`, `every 3th day`), end-of-month recurrence (`every last day`), and ordinal day-month dates (`every 8th Oct`, `8th of October`).
- Bumped Service Worker shell cache to `feitin-shell-v9`.

## [0.2.1] - 2026-12-23

### Added

- Keyboard navigation (`↑` / `↓` and `Enter`) with active row highlight in the `⌘K` Instant Search modal.

### Fixed

- Prevented iOS Safari auto-zoom on the Search modal input by replacing the class-by-class mobile rule with a universal `input, select, textarea { font-size: max(16px, 1rem) !important; }` guard, enforced by `scripts/check-harness.sh` and documented in `AGENTS.md`.
- Bumped Service Worker shell cache to `feitin-shell-v8`.

## [0.2.0] - 2026-12-23

### Added

- **Priorities (`P1`–`P4`) & Labels (`@tags`):** SQLite migration `0006_priorities_labels.sql` (`tasks.priority`, `tasks.labels`), backend validation and sync push/pull support, Quick Add parsing (`p1`–`p4` and `@tag` with dismissible chips), colored priority checkboxes/badges, clickable `@tag` chips, TaskDrawer priority & label editors, and Todoist CSV/ZIP import support for `PRIORITY` and inline `@labels`.
- **Offline-first Instant Search (`⌘K` / 🔍):** accent-insensitive client search across open & completed tasks, lists, and sections with `p1`–`p4` and `@tag` filter tokens (`web/src/domain/search.ts`).

### Fixed

- **iOS PWA viewport scroll after closing TaskDrawer:** locked `html, body` with `overflow: hidden; overscroll-behavior: none` and added automatic `window.scrollTo(0, 0)` reset on drawer/modal close and `visualViewport` keyboard dismiss.
- Bumped Service Worker shell cache to `feitin-shell-v7`.

## [0.1.2] - 2026-12-23

### Changed

- Pinned the Quick Add bar (`.canvas-quick-add`) above the scrollable task list (`.canvas-scroll`) so adding tasks stays immediately accessible on long lists without scrolling back to the top.

### Fixed

- Prevented iOS Safari automatic zoom on input focus (Quick Add, Edit List, TaskDrawer, New Section, Login) by enforcing `font-size: 16px` on form controls at mobile breakpoints and `touch-action: manipulation` on the root.

## [0.1.1] - 2026-12-23

### Fixed

- iOS Home Screen PWA portrait bottom gap (~59px dark band below the bottom bar and TaskDrawer caused by WebKit `black-translucent` + `100dvh`/`100%` viewport height) by sizing the root and fixed full-screen drawer to `100vh` inside `@media (display-mode: standalone), (display-mode: fullscreen)`.
- TaskDrawer and mobile Lists view top scroll bleed behind the status bar/Dynamic Island by splitting headers (`.drawer-header`, `.brand-row`) into solid non-scrolling flex headers above dedicated `.drawer-body` / `.sidebar-scroll` containers.

## [0.1.0] - 2026-12-23

### Added

- Initial repository scaffold, architecture specification, product delivery ledger, and AI-engineering harness.
- Slice 1: Go monolith foundation (`cmd/feitin`), multi-stage `Dockerfile`, SQLite WAL + forward-only migrations, Argon2id authentication, DB-backed `HttpOnly` session cookies, `Origin` CSRF protection, sliding-window login/register rate limiting, and first-user admin + single-use invite onboarding with full unit and SQLite integration tests.
- Slice 2: Core task domain (`0002_tasks_domain.sql`), personal vs. shared projects with auto-provisioned per-user Inbox, sections, tasks with due date/time, fixed and completion-relative recurrence engine (`todo` / `todo!`), `inbox`/`today`/`upcoming` views, reschedule, complete/reopen, soft deletes, and full unit + SQLite integration tests.
- Slice 3: Offline-first sync engine (`0003_sync_engine.sql`), monotonic `sync_seq` cursor, idempotent `POST /api/v1/sync/push` (`mutation_id`), visibility-scoped `GET /api/v1/sync/pull` with tombstones, and real-time visibility-scoped SSE nudges (`GET /api/v1/sync/events`).
- Slice 4: Installable TypeScript PWA (`web/`) styled after classic Wunderlist × Shades of Purple (`Lavanda` dark + `Ametista` light themes), IndexedDB local mirror + offline mutation outbox + live SSE sync, Auth/Invite onboarding, Inbox/Today/Upcoming/Project views with sections and quick reschedule, Web Audio completion chime, and single-container multi-stage Docker build.
- Slice 5: Bilingual PT-BR + EN natural-language Quick Add parser (relative & named dates, 24h & am/pm times, day periods, fixed & completion-relative recurrence, multi-weekdays, weekdays/weekends, `every other` / `dia sim, dia não`, `starting` / `a partir de`, multi-word `#Project` & `#Project/Section`) with interactive `#` autocomplete dropdown and dismissible live preview chips; recurrence editor in TaskDrawer; project edit/delete modal; collapsible sections with inline `+ Tarefa` and section delete; and `Esc` keyboard shortcut.
- Slice 6: Time-based task reminders (`0004_reminders_push.sql`), self-hosted W3C Web Push (VAPID) delivery (`diplomat/push_out`, `feitin gen-vapid`, 30s background scheduler, idempotent `sent_at` claiming, automatic `404`/`410` endpoint pruning), Service Worker `push` + `notificationclick` handlers, TaskDrawer reminder scheduler, and PWA Push setup modal with iOS Home Screen detection.
- Concurrency & integrity hardening (`0005_concurrency_hardening.sql`): user-scoped `(user_id, mutation_id)` idempotency, atomic `PushSync` and partial update serialization (eliminating TOCTOU double-recurrence and lost updates), owner-only visibility changes and project deletion, `shared -> personal` revocation propagation (`revoked_project_ids`) with client cache eviction, orphan-proof `CreateTask`, `UNIQUE -> ErrConflict` mapping, SSE `SetWriteDeadline(zero)` fix, REST->SSE nudges, and `BroadcastChannel` cross-tab sync.
- Slice 7 (v0 complete): Todoist full-backup `.zip` and multi-file `.csv` importer (`web/src/domain/todoistImport.ts` + per-project visibility selector + Inbox routing), user-scoped account reset (`POST /api/v1/account/clear-data` + "Limpar minha conta" in Settings), and complete generic Docker & Portainer self-hosting guide (`docs/self-hosting.md`).
- Hetzner Cloud VPS deployment guide with Caddy automatic HTTPS and SQLite online backups (`docs/hetzner-deploy.md`) and live app screenshots in `README.md`.
- Full-bleed PNG PWA icons (`apple-touch-icon.png` 180x180, `icon-192.png`, `icon-512.png`), Web Push `Urgency: high` + explicit delivery error diagnostics, iOS standalone PWA layout fixes (compact bottom tab bar, full-width Lists view, safe-area sticky TaskDrawer & scrollable modals), and touch drag-and-drop (immediate handle drag + 280ms long-press + edge auto-scroll).
