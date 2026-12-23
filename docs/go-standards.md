# Feitin Go Standards

Canonical rules for all Go code under `backend/`. Each rule has a stable kebab-case identifier and belongs to one of five review sweep tiers (`A` through `E`) used by `docs/code-review.md`.

---

## Layering — `backend/internal/**/*.go`

### C — Shape, naming & placement

A directory is an architectural contract. Code whose behavior contradicts its directory is a finding.

| Rule | Directory | Contract |
|---|---|---|
| `placement-diplomat` | `internal/diplomat/` | Edge I/O only (`http_in/`, `push_out/`): parse wire payloads, validate wire shape, delegate to controllers, map errors. No business branching. |
| `placement-adapters` | `internal/adapters/` | Pure conversions only: `Wire <-> Model <-> DB Row`. Never branches on business rules. |
| `placement-controllers` | `internal/controllers/` | Stateless package-level orchestration: authz checks, calling `logic/`, `db/`, and `diplomat/*_out`, assigning use-case meaning to domain errors. |
| `placement-logic` | `internal/logic/` | Pure functions with zero side effects: validation, recurrence math, natural-language parsing, sync conflict rules, status derivation. |
| `placement-db` | `internal/db/{entity}/` | Only layer that imports `database/sql` or runs SQLite queries and transactions. |
| `placement-models` | `internal/models/` | Plain domain structs and typed enums. No `json:` wire tags, no `db:` column tags, no I/O methods. |
| `placement-errors` | `internal/errors/` | Typed domain error sentinels and constructors, grouped by failure category. |
| `placement-components` | `internal/components/` | Stateful lifecycle-managed resources (DB pool, SSE broker, reminder scheduler, rate limiter) wired once in `cmd/feitin`. |

- `layer-flow-direction` — **Calls flow strictly downward: `diplomat/http_in` -> `adapters` -> `controllers` -> (`logic`, `db`, `diplomat/*_out`).** `logic` imports only `models`, `errors`, and standard library packages. Persistence never appears in a diplomat handler; HTTP types never appear in a controller.
- `diplomat-thin-shim` — **Inbound HTTP handlers only parse, call one controller, and write the adapted response.** Business decisions (such as whether a task is visible or how recurrence advances on completion) belong in `controllers/` and `logic/`.
- `wire-types-stop-at-diplomat` — **JSON request/response structs live in `diplomat/http_in` (or `adapters`) and never leak into `controllers/` or `logic/`.** Outbound Web Push structs stay inside `diplomat/push_out`.
- `db-rows-stop-at-adapters` — **SQLite row structs become domain models before anything outside `db/` and `adapters/` reads their fields.**
- `controllers-package-functions` — **Controllers are stateless package-level functions receiving explicit dependencies** (`ctx`, domain inputs, injected interfaces/stores).
- `logic-means-pure` — **Logic is pure.** No I/O, no `context.Context`, no `time.Now()`, no `rand` or UUID generation inline — pass `now` and new IDs in as parameters so every rule is deterministically unit-testable without mocks.
- `business-rules-in-logic` — **Every business rule lives in `logic/`, however small.** Repeated checks, recurrence rules, permission predicates, and input normalization move to pure functions in `logic/`.
- `logic-files-by-domain` — **Name `logic/` files for the domain concept they own** (`recurrence.go`, `task_rules.go`, `permissions.go`), not for the HTTP route that calls them.
- `adapter-naming` — **Name adapters `{Source}To{Target}`** (e.g., `TaskRowToModel`, `TaskModelToWire`). A function combining multiple domain inputs or making business decisions is `logic`, not an adapter.
- `adapters-return-values` — **Adapters return value types `T` (or `(T, error)` when fallible), never pointers for non-optional values.**

### D — Safety & correctness

- `domain-errors-only` — **Controllers branch only on typed domain errors from `internal/errors/`.** The `db/` layer translates SQLite errors (`sql.ErrNoRows`, unique constraint violations) into domain sentinels; callers inspect with `errors.Is`, never substring matching.

---

## Wiring, Style & Safety — `backend/**/*.go`

### A — Reuse & premise

- `prefer-stdlib` — **Use the Go standard library first** (`net/http` routing in Go 1.22+, `log/slog`, `errors`, `crypto/subtle`, `crypto/rand`). Add third-party Go modules only when they solve a hard, well-bounded problem (SQLite driver, Argon2id, Web Push VAPID).

### B — Dead code, leftovers & evolution

- `clean-cutover` — **When replacing or renaming a symbol, migrate all callers and delete the obsolete code, aliases, and comments in the same change.**

### C — Shape, naming & placement

- `central-error-mapping` — **Map domain errors to HTTP status codes in one central helper** inside `diplomat/http_in`, never scattered `http.Error` status switches across handlers.
- `ctx-first-param` — **Parameter order is `ctx` first, domain inputs next, injected dependencies last.** Propagate `ctx`; never replace it with `context.Background()` mid-request.
- `dependencies-as-parameters` — **Construct dependencies explicitly in `cmd/feitin` and pass them down.** No package-level mutable globals or hidden `init()` side effects.
- `pointer-for-absence` — **Use a nil pointer (`*T`) for genuinely optional values** and prefix nullable helpers/variables clearly (`MaybeGet*`, `maybeDueAt`). Avoid `(T, bool)` when `(nil, nil)` or typed `NotFound` is the contract.
- `no-any-fields` — **No `any`-typed domain fields or untyped string enums.** Closed sets (e.g., `ProjectVisibility`, `RecurrenceMode`) are typed string or integer constants with explicit validation.
- `named-time-layouts` — **Use named time layouts (`time.RFC3339`, `time.DateOnly`)** and store timestamps in UTC. Never hand-roll magic date format strings.
- `no-triad-returns` — **Values that travel together return as a named struct**, never `(A, B, error)`.
- `options-structs` — **Functions with growing optional parameters take an `Options` struct with defaults**, never positional booleans/nils.

### D — Safety & correctness

- `authz-before-persist` — **Verify authentication, resource visibility, and preconditions before mutating state or sending a push notification.** A denied write must never leave partial rows.
- `endpoints-idempotent-by-default` — **Sync and mutation endpoints must be safe to replay.** Deduplicate via `mutation_id` inside the same SQLite transaction as the state change.
- `rate-limit-auth-endpoints` — **Login and invite-redemption endpoints enforce rate limits at the HTTP edge.**
- `minimal-external-surface` — **Expose only required routes and fields.** Return generic error messages for auth failures (never reveal whether an email exists), enforce strict `Origin` checks on state-changing requests, and parse auth headers/cookies fail-closed.
- `constant-time-secret-compare` — **Compare tokens, password hashes, and CSRF/invite secrets in constant time** (`crypto/subtle.ConstantTimeCompare`).
- `no-input-mutation` — **Do not mutate caller-owned slices, maps, or structs in place.** Return fresh copies when transforming data, especially across goroutines.
- `graceful-shutdown` — **Every background goroutine (SSE broker, reminder ticker, HTTP server) honors `ctx.Done()` and shuts down cleanly on `SIGINT`/`SIGTERM`.**

---

## SQLite & Migrations — `backend/internal/db/**`, `backend/migrations/**`

### B — Dead code, leftovers & evolution

- `migrations-append-only` — **Never edit a committed SQL migration.** Add the next sequentially numbered migration file (`0002_*.sql`).

### C — Shape, naming & placement

- `get-maybeget-pattern` — **Point lookups follow one contract:** `Get*` returns `errors.ErrNotFound` when absent; `MaybeGet*` returns `(nil, nil)`.
- `push-work-into-query` — **Filter, sort, and limit inside SQL queries**, not by fetching whole tables and filtering in Go.
- `opaque-cursor-pagination` — **Sync and list pagination use keyset/sequence cursors (`sync_seq`), never `OFFSET`.**

### D — Safety & correctness

- `schema-level-invariants` — **Enforce uniqueness and relational integrity in SQLite schema constraints** (`PRIMARY KEY`, `UNIQUE`, `FOREIGN KEY`, `CHECK`, partial unique indexes with `WHERE deleted_at IS NULL`), not check-then-insert races in Go.
- `transactions-in-db-layer` — **Multi-row writes (such as inserting a task, bumping `sync_seq`, and recording `applied_mutations`) happen inside one `db/` transaction.**
- `created-at-write-once` — **`created_at` is written once on insert; partial updates modify only the columns being updated.**
- `sqlite-wal-and-fk` — **Configure SQLite explicitly at startup:** `PRAGMA journal_mode=WAL`, `PRAGMA foreign_keys=ON`, `PRAGMA busy_timeout=5000`.

---

## Tests — `backend/**/*_test.go`, `backend/test/**`

### E — Claims, tests, comments & docs

- `integration-over-mocks` — **Test HTTP, auth, controllers, and SQLite end-to-end against a real temporary SQLite database (`t.TempDir()`) and `httptest.Server`.** Mock only external network boundaries (Web Push endpoints via a local `httptest.Server`). Assert persistence against a fresh read, not only the write response.
- `no-layer-unit-tests` — **Do not write mock-heavy unit tests for thin diplomat handlers or controllers.** Put business rules in `internal/logic/` and unit-test them directly; cover orchestration, authz, and SQLite persistence via integration tests in `backend/test/`.
- `no-self-seeded-assertions` — **Write expected values explicitly.** Never re-compute expected output using the implementation under test, and never test unreachable fallbacks or tautologies.
- `unit-test-conventions` — **Use `t.Parallel()` where safe, table-driven subtests, and clear failure messages.** Every enum variant, boundary date (month-end, leap year, timezone/DST), and rejected input gets a test case.
