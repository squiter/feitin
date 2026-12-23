---
name: feitin-review
description: Run a grounded five-sweep engineering review against a Feitin diff using docs/code-review.md, docs/go-standards.md, docs/architecture.md, and docs/security.md.
---

# Feitin Review Workflow

Perform a structured, evidence-backed code review of a Feitin diff or pull request.

## Procedure

1. Read `docs/code-review.md` and `docs/security.md`.
2. Inspect the diff file list and map triggered standards:
   - Any `backend/**/*.go` or `backend/migrations/**` -> read `docs/go-standards.md` in full.
   - Any auth, sync, push, or deployment change -> re-read the matching section of `docs/architecture.md`.
   - Any new feature or scope change -> check `docs/implementation-plan.md`.
3. Run the five sweeps strictly in order:
   - **Sweep A — Reuse & Premise**
   - **Sweep B — Dead Code & Evolution**
   - **Sweep C — Shape, Naming & Placement** (verify Go layering and boundary imports)
   - **Sweep D — Safety & Correctness** (authz before persist, personal-project isolation, sync idempotency, tombstones, CSRF `Origin`, rate limits, zero secret/NAS leaks)
   - **Sweep E — Claims, Tests & Docs** (real SQLite fresh-read tests, ledger accuracy)
4. Ground every repository-state claim by reading or searching the actual files before reporting a finding.
5. Output findings using the format in `docs/code-review.md`:
   - `[blocking]` / `[should-fix]` / `[nit]` / `[question]`
   - Rule name in backticks + `path:line`
   - One-line italic rule statement
   - Concrete reasoning and exact fix.
6. End with a short summary of passed checks and any remaining manual checks (e.g., iOS PWA Web Push).
