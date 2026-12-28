# Feitin Agent Notes

Feitin is an open-source, self-hosted, offline-first task manager: a single **Go + SQLite** monolith (`backend/`, including `cmd/feitin-cli` and remote HTTP MCP at `POST /api/v1/mcp`), a **TypeScript PWA** (`web/`), a **native SwiftUI iOS app** (`ios/`), a **native Kotlin + Jetpack Compose Android app** (`android/`), a **local macOS Raycast extension** (`raycast/`), and optional **Hetzner Terraform** infra (`infra/hetzner/`), packaged as one Docker container.

This repository is built with AI coding agents under human architectural direction. Follow these repository-owned documents instead of rediscovering rules:

- [Product delivery ledger](docs/implementation-plan.md) — authoritative `shipped`, `in-progress`, `planned`, `deferred`, and `declined` status for every slice and feature.
- [Feature matrix (Webapp, iOS, Android & Raycast)](docs/feature-matrix.md) — canonical parity table across clients; keep updated whenever any user-facing feature is added or changed.
- [Architecture](docs/architecture.md) — system boundaries, sync protocol, auth model, Web Push reminders, and privacy rules.
- [Go standards](docs/go-standards.md) — strict monolith layering (`diplomat -> adapters -> controllers -> logic / db`), naming, SQLite, and testing rules.
- [Code review](docs/code-review.md) — five-sweep semantic review procedure, severity tags, and handoff checklist.
- [Testing](docs/testing.md) — verification tiers (`make check-fast`, `make check-affected`, `make check`), test matrix, and completion evidence format.
- [Security & privacy](docs/security.md) — public-repo hygiene, secret scanning, auth threat model, and deployment boundary.
- [Change workflow skill](.agents/skills/feitin-change/SKILL.md) — standard end-to-end workflow for implementing changes.
- [Review skill](.agents/skills/feitin-review/SKILL.md) — structured five-sweep diff review against repository standards.

## Non-Negotiable Boundaries

1. **Single monolith, zero vendor lock-in.** Keep Feitin deployable as one Docker container + one SQLite file. Do not introduce microservices, external message brokers, or mandatory third-party cloud SaaS dependencies.
2. **Strict Go layering.** Respect `diplomat -> adapters -> controllers -> logic / db` in `backend/internal/`. Business rules live in pure `logic/` functions; wire and DB row structs stop at `diplomat/` and `adapters/`.
3. **Public open-source hygiene.** Never commit `.env`, SQLite files, personal task data, VAPID keys, private domains, LAN IPs, NAS hostnames, personal machine paths, or unrelated third-party/employer references.
4. **Offline-first & idempotent sync.** Every client mutation carries an idempotency key (`mutation_id`) and must survive retries and offline replay without duplicating or corrupting state.
5. **Vertical slices & release docs.** Ship small, end-to-end slices aligned with `docs/implementation-plan.md`. Update the ledger and `docs/feature-matrix.md` whenever a user-facing feature is added or changed in `web/`, `ios/`, `android/`, or `raycast/`; never silently implement `deferred` or `declined` items. On every version bump or release, update `CHANGELOG.md` and keep `README.md` in sync (latest version/image tag, shipped vs. planned roadmap, and self-hosting links).
6. **Verify before handoff.** Run the tier matching your change (`make check-fast` while iterating, `make check-affected` or `make check` before handoff) and report exact commands and results.
7. **External actions require explicit approval.** Passing local checks never grants authority to commit, tag, push, publish images, or touch a real deployment/database without explicit user approval. Note: pushing a `v*.*.*` tag automatically publishes multi-arch GHCR images and deploys to the configured VPS via `.github/workflows/docker.yml` (`DEPLOY_HOST` / `DEPLOY_SSH_KEY` GitHub Secrets); iOS TestFlight uploads run locally via `make testflight` (`scripts/testflight.sh` + gitignored `ios/Local.xcconfig`).
8. **Collaborative UI design gate.** Before implementing any user-facing UI (starting at Slice 4), define the visual direction, layout, palette, typography, and component ergonomics together with the user — never decide the app's appearance unilaterally.
9. **iOS Safari anti-zoom invariant.** Every `<input>`, `<select>`, and `<textarea>` must compute to `>= 16px` on mobile (`@media (max-width: 900px)`). Preserve the universal `input, select, textarea { font-size: max(16px, 1rem) !important; }` guard in `web/src/styles.css` (enforced by `scripts/check-harness.sh`) so newly added modals or forms never reintroduce stuck iOS auto-zoom.
