# Feitin Testing & Verification Guide

Tests must catch plausible consumer-visible bugs, remain deterministic and isolated, and run quickly without external network calls.

## Verification Tiers

| Tier | Command | When to run | What it covers |
|---|---|---|---|
| **Fast** | `make check-fast` | While iterating | Go unit tests (`internal/logic/...`), `go vet`, frontend typecheck + unit tests, harness/hygiene checks |
| **Affected** | `make check-affected` | Before handoff on scoped changes | Harness checks + checks for every subsystem (`backend/`, `web/`, `docs/`) touched by the current diff |
| **Full** | `make check` | Before release, cross-cutting changes, or CI | Full Go test suite (unit + SQLite integration + `-race`), `golangci-lint` (if installed), web lint/typecheck/unit/build, architecture boundary check, privacy/hygiene check |

## Change-to-Verification Matrix

| Area Changed | Minimum Required Verification |
|---|---|
| `docs/`, `AGENTS.md`, `.agents/`, `Makefile`, `scripts/` | `make check-harness` |
| `backend/internal/logic/**` | `go test -race ./internal/logic/...` + `make check-harness` |
| `backend/internal/db/**`, `backend/migrations/**` | `go test -race ./test/... ./internal/db/...` + `make check-harness` |
| `backend/internal/diplomat/**`, `backend/internal/controllers/**` | `go test -race ./...` (covers black-box HTTP + SQLite integration) + `make check-harness` |
| `web/src/**` | `npm test` + `npm run typecheck` + `npm run build` + `make check-harness` |
| `ios/**` | `cd ios/FeitinCore && swift test` + `make check-ios` + `make check-harness` (TestFlight upload: `make testflight`) |
| `android/**` | `make check-android` + `make check-harness`; for UI changes, install on an emulator or device and check the affected flow against a disposable instance. |
| `raycast/**` | `make check-raycast` (`tsc --noEmit` + Vitest + `ray build`) + `make check-harness` |
| `backend/cmd/feitin-cli/**` | `go test -race ./cmd/feitin-cli/...` + `make install-cli` |
| `infra/hetzner/**` | `terraform fmt -check && terraform validate` + `make check-harness` |
| Sync protocol or auth changes | Full `make check` + manual offline/reconnect smoke test |
| Web Push / PWA manifest / Service Worker | Full `make check` + manual iOS Home Screen / Desktop browser push verification |

## Testing Principles

### Backend (Go)
- **Pure logic unit tests (`internal/logic/*_test.go`):** fast, table-driven, `t.Parallel()`, zero mocks. Test every recurrence edge case (Jan 31 + 1 month, leap years, fixed vs. `todo!` completion-relative, timezone boundaries) and every permission predicate.
- **Black-box integration tests (`backend/test/*_test.go`):** spin up the real HTTP router + controllers + SQLite database inside `t.TempDir()`. Verify:
  - auth flows (first-user admin, invite token single-use & expiry, cookie flags, `Origin` check, rate limit);
  - authorization isolation (User B receives `404`/`403` and empty sync deltas for User A's personal projects);
  - sync idempotency (pushing the same `mutation_id` twice produces one row; tombstones propagate on pull);
  - persistence by re-reading from a fresh request rather than trusting the POST response body.
- **Outbound Web Push tests:** point the push adapter at a local `httptest.Server` asserting VAPID headers, payload encryption/shape, and cleanup of `410 Gone` subscriptions.

### Frontend (TypeScript PWA)
- **Pure domain tests:** natural-language date/project parser (`Quick Add`), local sync queue merge/replay, view filtering (`Today` + `Overdue`, `Upcoming`, `Project`).
- **UI & offline journeys:** Playwright tests against a synthetic test server covering add/complete/reschedule, offline mutation queue + reconnect sync, and cross-session real-time updates via SSE.

## Completion Evidence Template

Include this concise block when handing off a completed task:

```text
Verification run (after last edit):
- <command> -> <pass/fail + summary>

Manual checks remaining (if any):
- <e.g., iOS Home Screen Web Push delivery>
```
