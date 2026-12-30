# Feitin Feature Matrix (Webapp, iOS and Android)

Canonical parity ledger for the PWA (`web/`), SwiftUI (`ios/`) and Jetpack Compose (`android/`). Android is available from source and via the private `/android` page after a configured release. Sign in and choose **Baixar APK** to download or re-download the current app. Android status describes the implementation, not store availability or device certification.

**Rule:** Update this matrix whenever a client feature is added, changed or removed.

## Android parity

| Area | Android implementation | Platform differences |
|---|---|---|
| Account | Email and password, first admin, invite signup and requests, password reset, Autofill, passkeys, PATs and a copyable MCP setup prompt | Credential Manager requires [signing certificate association](../README.md#native-android-app) and a compatible provider. |
| Navigation | Hoje, Em breve, Listas (including Inbox), Ajustes | Native Back, task detail sheets, pull to refresh. No desktop keyboard shortcuts. |
| Tasks | Overdue rescheduling, completion history, undo, priorities, labels, description, deadline, relative dates, fixed and completion-relative recurrence, manual ordering, comments, short codes | Long-press drag handle. |
| Quick Add and search | PT-BR/EN parser, shorthands, live chips and list/section suggestions, accent-insensitive offline search, including task codes | Native keyboard input. |
| Lists | Personal and shared list editing, collapsible sections, sharing by email, member management, accept/decline invites | Online access required to change members. |
| Sync | Offline startup, persistent outbox, idempotent replay, delta pull, revocations, cursor rollback and foreground SSE | App updates via APK, not the service worker. |
| Notifications | Local timed reminders, extra reminders, daily digest, system permission and reminder channel recovery, tap to open, overdue + today count on the app icon while the daily digest is showing | The icon count depends on the launcher; some show only a dot. App permissions are separate from the browser. Exact timing depends on Android permissions. Extra reminders from another device are fetched when the task opens. |
| Data | JSON export/restore, Todoist CSV and ZIP import, manual resync, clear account data | Android document picker. |
| Admin | Account invite link, user management and password reset links, snapshots, SQLite download and version check | Automatic backups and MCP run on the server. |
| Appearance | Lavanda, Ametista, system theme, completion sound, four settings tabs for admins | Android system type and controls. |

## Webapp and iOS

**Legend:** `✅` Shipped · `🚧` In progress · `⚠️` Partial · `❌` Not yet implemented · `—` Platform-specific / N/A

| Category | Feature | Webapp (PWA) | iOS Native App | Notes |
|---|---|---|---|---|
| **Auth & Security** | Email + password login & invite-only signup | ✅ | ✅ | Passwords need 8 characters or more and can be shown while typing. Native clients use `Origin` and bearer sessions, not PATs. iOS: **Tenho convite** accepts a link or a code; the first admin account is created on Web or Android |
| | Password reset with an admin link | ✅ | ✅ | iOS: **Redefinir senha** on the login screen, link or code |
| | 1Password / iOS AutoFill recognition | ✅ | ✅ | iOS `.textContentType(.username/.password/.URL)` + backend `/.well-known/apple-app-site-association` |
| | Portable Passkeys (WebAuthn — 1Password, iCloud, Bitwarden, YubiKey) | ✅ | ✅ | iOS uses `ASAuthorizationController` (`PasskeyAuthManager.swift`) |
| | Request invite from login screen | ❌ | ✅ | Added on `feat/ios-native-app` for App Store review readiness |
| | Personal Access Tokens (PAT `ftn_...` for CLI / MCP) | ✅ | ✅ | Generate (copy once), list, and revoke in Settings → Segurança |
| | Copy remote MCP setup prompt | ✅ | ✅ | Segurança → Tokens de API → Copiar prompt MCP. Includes the instance URL, never the token. |
| **Core Views** | Today (overdue + due today + completed today) | ✅ | ✅ | |
| | Reschedule all overdue tasks to Today | ✅ | ✅ | 1-tap button on Today view |
| | Inbox (`Caixa de Entrada`) | ✅ | ✅ | |
| | Upcoming (`Em breve`, grouped by date) | ✅ | ✅ | |
| | Lists (`Listas`: Personal & Shared) | ✅ | ✅ | Create, edit (rename/color/visibility), and delete lists |
| | Collapsible Sections inside Lists (`+ Nova seção`) | ✅ | ✅ | |
| | Move tasks between lists and sections; add a task inside a section | ✅ | ✅ | |
| **Tasks & Quick Add** | Natural-language Quick Add (PT-BR + EN + shorthands `hj`, `amn`, `fds`, `+Nd`, `td`, `du`) | ✅ | ✅ | Live parsed chips in both clients |
| | `#Project` / `#Project/Section` autocomplete (with emoji support) | ✅ | ✅ | |
| | Priorities (`P1`–`P4`) with color-coded checkboxes & badges | ✅ | ✅ | |
| | Labels (`@tags`) with clickable filter chips | ✅ | ✅ | |
| | Task descriptions (`description`) | ✅ | ✅ | |
| | Hard deadlines (`deadline_date`, separate from `due_date`) | ✅ | ✅ | `🎯` badge on cards |
| | Relative date labels on task cards (`±6` days: `Hoje`, `Amanhã`, `Ontem`, `Em N dias` / `Há N dias`) | ✅ | ✅ | Falls back to `DD-MM-YYYY` beyond 6 days |
| | Fixed & completion-relative recurrence (`todo dia`, `todo! 2 sem`, `every last day`, etc.) | ✅ | ✅ | |
| | Drag-and-drop task reordering (`sort_order` synced) | ✅ | ✅ | Web: pointer + touch handle/long-press; iOS: native `.onMove` |
| | Undo toast (`Desfazer`) on complete / delete | ✅ | ✅ | Undoing a deletion keeps the task's code, comments and reminders |
| | Task comments (add offline, edit and delete your own) | ✅ | ✅ | Plain text, on personal and shared lists. No notification to other members. Web: Enter sends, Shift+Enter breaks the line |
| | Short task codes (`FED-01`) on cards and details; tap in the details to copy | ✅ | ✅ | Assigned by the server, so a task created offline gets its code on the next sync |
| **Search & Shortcuts** | Offline instant search (accent-insensitive, `p1`–`p4`, `@tag`, descriptions, task codes) | ✅ | ✅ | |
| | Desktop keyboard shortcuts (`⌘K`, `/`, `q`/`n` floating Quick Add modal, `j`/`k`, `Enter`, `x`, `g t`/`i`/`u`, `?`) | ✅ | — | Desktop-focused |
| | Right-click task menu (complete, reschedule, move to list, priority, delete) | ✅ | — | Desktop-focused |
| **Sync & Offline** | Offline-first local store + idempotent outbox + delta pull | ✅ | ✅ | Web: IndexedDB; iOS: `OfflineStore` JSON |
| | User-scoped cache wipe & server cursor regression recovery | ✅ | ✅ | Prevents stale cross-server/account tasks |
| | Real-time SSE sync (`/api/v1/sync/events`) | ✅ | ✅ | iOS: `SSEClient` with exponential backoff |
| | Instant offline startup (Stale-While-Revalidate) + 1-tap update banner | ✅ | — | Native binary updates via App Store / TestFlight |
| **Notifications** | Automatic reminders for timed tasks (`is_auto` replace/clear on reschedule) | ✅ | ✅ | Web: VAPID Web Push; iOS: local `UNUserNotificationCenter` (works offline & in Low Power Mode) |
| | Foreground in-app notification delivery | ✅ | ✅ | Web: SW `postMessage` toast; iOS: `willPresent` native banner |
| | Manual extra reminders per task | ✅ | ✅ | iOS alerts locally. Reminders added on another device are fetched when the task opens |
| | Opt-in Daily Digest (`"X tarefas para hoje"`) with time picker | ✅ | ✅ | |
| | App icon badge (overdue + due today) | ✅ | ✅ | Web: installed app only, needs notification permission, updates while the app is open. iOS: needs notification permission, works with local notifications turned off in Feitin. Updates at midnight for up to three days without opening the app |
| | First-session notification opt-in prompt | ✅ | ✅ | Web shows recovery instructions on denial or timeout. The `/android` installation page does not request Web Push. |
| **Data & Backup** | Portable account JSON export & restore | ✅ | ✅ | Restore skips lists, sections, tasks and comments that already exist and never changes them. Restored tasks keep their codes |
| | Todoist backup importer (`.csv` / `.zip`) | ✅ | ⚠️ | Web: `.zip` + `.csv`; iOS: multi-file `.csv` only, by decision |
| | Force resync (clear local cache) & Clear Account Data | ✅ | ✅ | |
| **Sharing & MCP** | Granular per-list sharing (`project_members`, email invites, in-app accept/decline) | ✅ | ✅ | Shipped in `v0.10.0` (`0014_project_shares.sql`) |
| | Remote Streamable HTTP MCP (`POST /api/v1/mcp`) + local `feitin-cli` / stdio MCP | ✅ | — | Full 24-tool API parity (projects, sections, tasks + recurrence, comments, reminders, user activity for admins) with one shared tool list, MCP `2026-07-28` and earlier revisions. The CLI also creates lists with `add-project` |
| | Local macOS Raycast extension (`raycast/`) | — | — | macOS companion (`Quick Add Task` inline, `Create Task` form, `Today's Tasks` list via PAT `ftn_...`) |
| **Admin** | Admin invite link for a new independent account (+ iOS `ShareLink`) | ✅ | ✅ | Sharing is per list |
| | Admin Users panel (list, delete, 24h single-use password reset links) | ✅ | ✅ | Deleting a user keeps other people's tasks. User activity is available over the API and MCP only |
| | Automatic daily SQLite backups (`VACUUM INTO`) + manual snapshot / `.db` download | ✅ | ✅ | |
| | Admin server version check (`GET /api/v1/admin/version`) | ✅ | ✅ | |
| **Theming & UX** | Lavanda Dark & Ametista Light themes (WCAG AA contrast) + completion sound | ✅ | ✅ | |
| | Tabbed Settings modal (**Geral**, **Segurança**, **Dados**, **Admin**) | ✅ | ✅ | |
