# Feitin Feature Matrix (Webapp vs. iOS Native App)

Canonical parity ledger between the **Webapp (PWA)** (`web/`) and the **iOS Native App** (`ios/`, shipped on `main` and TestFlight).

**Rule:** Whenever a user-facing feature is added, changed, or removed in either `web/` or `ios/`, update this table in the same change.

**Legend:** `✅` Shipped · `🚧` In progress · `⚠️` Partial · `❌` Not yet implemented · `—` Platform-specific / N/A

| Category | Feature | Webapp (PWA) | iOS Native App | Notes |
|---|---|---|---|---|
| **Auth & Security** | Email + password login & invite-only signup | ✅ | ✅ | iOS uses `Origin` + PAT minting on login |
| | 1Password / iOS AutoFill recognition | ✅ | ✅ | iOS `.textContentType(.username/.password/.URL)` + backend `/.well-known/apple-app-site-association` |
| | Portable Passkeys (WebAuthn — 1Password, iCloud, Bitwarden, YubiKey) | ✅ | ✅ | iOS uses `ASAuthorizationController` (`PasskeyAuthManager.swift`) |
| | Request invite from login screen | ❌ | ✅ | Added on `feat/ios-native-app` for App Store review readiness |
| | Personal Access Tokens (PAT `ftn_...` for CLI / MCP) | ✅ | ✅ | Generate (copy once), list, and revoke in Settings → Segurança |
| **Core Views** | Today (overdue + due today + completed today) | ✅ | ✅ | |
| | Reschedule all overdue tasks to Today | ✅ | ✅ | 1-tap button on Today view |
| | Inbox (`Caixa de Entrada`) | ✅ | ✅ | |
| | Upcoming (`Em breve`, grouped by date) | ✅ | ✅ | |
| | Lists (`Listas`: Personal & Shared) | ✅ | ✅ | Create, edit (rename/color/visibility), and delete lists |
| | Collapsible Sections inside Lists (`+ Nova seção`) | ✅ | ✅ | |
| **Tasks & Quick Add** | Natural-language Quick Add (PT-BR + EN + shorthands `hj`, `amn`, `fds`, `+Nd`, `td`, `du`) | ✅ | ✅ | Live parsed chips in both clients |
| | `#Project` / `#Project/Section` autocomplete (with emoji support) | ✅ | ✅ | |
| | Priorities (`P1`–`P4`) with color-coded checkboxes & badges | ✅ | ✅ | |
| | Labels (`@tags`) with clickable filter chips | ✅ | ✅ | |
| | Task descriptions (`description`) | ✅ | ✅ | |
| | Hard deadlines (`deadline_date`, separate from `due_date`) | ✅ | ✅ | `🎯` badge on cards |
| | Relative date labels on task cards (`±6` days: `Hoje`, `Amanhã`, `Ontem`, `Em N dias` / `Há N dias`) | ✅ | ✅ | Falls back to `DD-MM-YYYY` beyond 6 days |
| | Fixed & completion-relative recurrence (`todo dia`, `todo! 2 sem`, `every last day`, etc.) | ✅ | ✅ | |
| | Drag-and-drop task reordering (`sort_order` synced) | ✅ | ✅ | Web: pointer + touch handle/long-press; iOS: native `.onMove` |
| | Undo toast (`Desfazer`) on complete / delete | ✅ | ✅ | |
| **Search & Shortcuts** | Offline instant search (accent-insensitive, `p1`–`p4`, `@tag`, descriptions) | ✅ | ✅ | |
| | Desktop keyboard shortcuts (`⌘K`, `/`, `q`, `j`/`k`, `Enter`, `x`, `g t`/`i`/`u`, `?`) | ✅ | — | Desktop-focused |
| **Sync & Offline** | Offline-first local store + idempotent outbox + delta pull | ✅ | ✅ | Web: IndexedDB; iOS: `OfflineStore` JSON |
| | User-scoped cache wipe & server cursor regression recovery | ✅ | ✅ | Prevents stale cross-server/account tasks |
| | Real-time SSE sync (`/api/v1/sync/events`) | ✅ | ✅ | iOS: `SSEClient` with exponential backoff |
| | Instant offline startup (Stale-While-Revalidate) + 1-tap update banner | ✅ | — | Native binary updates via App Store / TestFlight |
| **Notifications** | Automatic reminders for timed tasks (`is_auto` replace/clear on reschedule) | ✅ | ✅ | Web: VAPID Web Push; iOS: local `UNUserNotificationCenter` (works offline & in Low Power Mode) |
| | Foreground in-app notification delivery | ✅ | ✅ | Web: SW `postMessage` toast; iOS: `willPresent` native banner |
| | Manual extra reminders per task | ✅ | ✅ | |
| | Opt-in Daily Digest (`"X tarefas para hoje"`) with time picker | ✅ | ✅ | |
| | First-session notification opt-in prompt | ✅ | ✅ | |
| **Data & Backup** | Portable account JSON export & restore | ✅ | ✅ | |
| | Todoist backup importer (`.csv` / `.zip`) | ✅ | ⚠️ | Web: `.zip` + `.csv`; iOS: multi-file `.csv` |
| | Force resync (clear local cache) & Clear Account Data | ✅ | ✅ | |
| **Sharing & MCP** | Granular per-list sharing (`project_members`, email invites, in-app accept/decline) | ✅ | ✅ | Shipped in `v0.10.0` (`0014_project_shares.sql`) |
| | Remote Streamable HTTP MCP (`POST /api/v1/mcp`) + local `feitin-cli` / stdio MCP | ✅ | — | Server-side endpoint with dynamic `protocolVersion` negotiation (`2025-06-18`) |
| **Admin** | Admin invites (Collaborator & Independent User + iOS `ShareLink`) | ✅ | ✅ | |
| | Admin Users panel (list, delete, 24h single-use password reset links) | ✅ | ✅ | |
| | Automatic daily SQLite backups (`VACUUM INTO`) + manual snapshot / `.db` download | ✅ | ✅ | |
| | Admin server version check (`GET /api/v1/admin/version`) | ✅ | ✅ | |
| **Theming & UX** | Lavanda Dark & Ametista Light themes (WCAG AA contrast) + completion sound | ✅ | ✅ | |
| | Tabbed Settings modal (**Geral**, **Segurança**, **Dados**, **Admin**) | ✅ | ✅ | |
