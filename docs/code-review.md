# Feitin Code Review Guide

Review changes for correctness, data safety, offline sync integrity, and strict architectural boundaries — not just whether the build is green. Passing tests are evidence, not a substitute for reading the behavior.

## Severity Tags

Every finding carries one tag:

- `[blocking]` — correctness bug, security/privacy leak, data loss/sync corruption risk, or hard standard violation. Must be fixed before merge.
- `[should-fix]` — structural drift, missing boundary test, weakened validation, or maintainability issue worth fixing now.
- `[nit]` — minor naming or style polish.
- `[question]` — genuine ambiguity needing human product/design input.

## Five-Sweep Review Procedure

Map the changed files to the applicable standards (`docs/go-standards.md` for `backend/**`, `docs/architecture.md` & `docs/security.md` for all changes), then run five focused sweeps in order:

1. **Sweep A — Reuse & Premise:** Is the change solving the right problem? Does it follow `docs/implementation-plan.md` without sneaking in deferred/declined scope or duplicating an existing helper?
2. **Sweep B — Dead Code & Evolution:** Are renamed/replaced paths cleanly cut over? Are committed migrations untouched (append-only)? Any leftover shims, debug logs, or unused exports?
3. **Sweep C — Shape, Naming & Placement:** Does every Go file honor `diplomat -> adapters -> controllers -> logic / db`? Do wire/DB types stay at the edges? Are frontend domain modules separated from UI components?
4. **Sweep D — Safety & Correctness:**
   - Authn/authz checked **before** reads/writes? Can User A ever read or mutate User B's `personal` projects via CRUD, sync pull, or SSE?
   - Are sync mutations idempotent on replay? Are tombstones (`deleted_at`) preserved so deleted tasks stay deleted?
   - Are cookie flags (`HttpOnly`, `Secure`, `SameSite=Lax`), `Origin` checks, and login rate limits intact?
   - Are recurrence edge cases (month-end, DST, fixed vs. completion-relative) handled cleanly?
   - Zero secrets, NAS hostnames, IPs, personal data, or private references in the diff?
5. **Sweep E — Claims, Tests & Docs:** Do tests cover accepted + rejected inputs and fresh-read persistence? Do doc updates match reality (especially `docs/implementation-plan.md` and `CHANGELOG.md`)?

## Grounding Discipline

Before asserting a repository-state claim ("nothing calls this", "we already have X", "this route is protected"), **verify it by reading or searching the actual files**. Never infer from memory or filenames.

## Finding Format

```text
[severity] `rule-name` — path/to/file.go:42
_One-line statement of the rule or invariant._
Concrete explanation of what goes wrong here and the specific change to fix it.
```

## Handoff Checklist

Before reporting a task complete, confirm:

- [ ] What user-visible or data-visible behavior changed?
- [ ] Which architecture layer owns it, and does the boundary check pass?
- [ ] What verification commands ran **after the last edit**, and did every one pass?
- [ ] What could still regress or requires manual verification (e.g., iOS Home Screen PWA push)?
- [ ] Was `docs/implementation-plan.md` updated if slice status changed?
- [ ] Did any external action (commit, push, deploy) happen only with explicit user approval?
