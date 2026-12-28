---
name: feitin-change
description: Implement, fix, refactor, or document Feitin changes respecting Go monolith layering, offline-first sync idempotency, public-repo privacy hygiene, verification tiers, and the product delivery ledger.
---

# Feitin Change Workflow

Follow the repository-owned workflow instead of inventing ad hoc steps.

## Workflow

1. Read `AGENTS.md`, then read only the guides relevant to your task:
   - `docs/implementation-plan.md` to confirm the work belongs to an active slice (never silently implement `deferred` or `declined` items);
   - `docs/architecture.md` for data flow, auth, sync, and high-risk seams;
   - `docs/go-standards.md` before touching any Go code under `backend/`;
   - `docs/testing.md` for the verification tier;
   - `docs/security.md` when touching auth, cookies, sync visibility, Docker, or config.
2. Inspect existing code and worktree state first. Preserve unrelated changes.
3. Implement the smallest coherent vertical slice:
   - In `backend/internal/`, enforce `diplomat -> adapters -> controllers -> logic / db`. Keep business rules pure in `logic/`; keep wire and DB row types at the edges.
   - Make every sync/write mutation idempotent via `mutation_id` and preserve `deleted_at` tombstones.
   - Enforce `personal` vs. `shared` visibility before reads or writes.
4. Write deterministic tests:
   - Pure unit tests (`t.Parallel()`, table-driven) for `internal/logic/` and frontend domain parsers.
   - Real SQLite + `httptest.Server` black-box integration tests in `backend/test/` for auth, visibility isolation, sync idempotency, and CRUD persistence (asserting on a fresh read).
5. Run verification after your last edit:
   - `make check-fast` while iterating;
   - `make check-affected` or `make check` before handoff;
   - `cd ios/FeitinCore && swift test` (or `make check-ios`) when touching `ios/`;
   - `make check-android` when touching `android/`;
   - `make check-raycast` when touching `raycast/`;
   - `terraform fmt -check && terraform validate` when touching `infra/hetzner/`.
6. Run the five-sweep self-review from `docs/code-review.md` (`feitin-review`).
7. Update `docs/implementation-plan.md`, `docs/feature-matrix.md` (whenever any user-facing Webapp, iOS, Android, or Raycast feature is added/changed), `CHANGELOG.md`, and `README.md` (latest release/image tag, shipped vs. planned features, and docs links) whenever a slice advances or a version is bumped.
8. Report exact verification commands and results using the template in `docs/testing.md`.

## Non-Negotiable Rules

- Never commit `.env`, SQLite files, personal tasks, VAPID keys, LAN IPs, NAS hostnames, or private host details.
- Never leak third-party/employer references into this public repository.
- Never commit, tag, push, or deploy without explicit user authorization.
