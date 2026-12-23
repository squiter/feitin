# Feitin Security & Privacy Boundaries

Feitin is a **public open-source repository** intended to run as a **private self-hosted instance** (e.g., on a home NAS or personal VPS). Maintaining a strict wall between the public codebase and any real deployment is non-negotiable.

## 1. Public Repository Hygiene

Never commit any of the following into Git (including docs, test fixtures, screenshots, or commit messages):

- Real `.env` files, auth secrets, session cookies, or VAPID private keys.
- SQLite database files (`*.db`, `*.db-wal`, `*.db-shm`) or exported personal Todoist CSV/JSON backups.
- Deployment-specific host info: NAS model/hostname, LAN/Tailscale/public IPs, personal domains, SSH configs, or local filesystem paths.
- Personal identifying information (real household emails, personal tasks) or unrelated third-party/employer names and internal conventions.

Use synthetic placeholders everywhere (`user-a@example.com`, `https://feitin.example.com`, `/data/feitin.db`).

## 2. Automated Security Controls

- **Secret scanning:** Gitleaks runs on every PR, push to `main`, and weekly schedule in `.github/workflows/security.yml`. Never copy a suspected secret value into logs, issues, or chat.
- **Repository hygiene check:** `scripts/check-harness.sh` verifies `.gitignore` coverage, absence of forbidden local files in tracked Git paths, and Go layer import rules.
- **Dependency advisories:** CI runs `govulncheck` on `backend/` and `npm audit --omit=dev --audit-level=high` on `web/` once those packages exist.
- **Static analysis:** `go vet` and `golangci-lint` (backend), TypeScript strict mode and ESLint (web).

## 3. Application Threat Model

| Surface | Required Control |
|---|---|
| **Password storage** | Argon2id with random per-user salt; never log passwords or hashes. |
| **Session cookies** | 256-bit CSPRNG opaque token; store only SHA-256 hash in SQLite; set `HttpOnly`, `Secure` (when HTTPS), `SameSite=Lax`. |
| **CSRF** | Require matching `Origin` header against `FEITIN_PUBLIC_URL` on all state-changing requests (`POST`/`PUT`/`PATCH`/`DELETE`). |
| **Signup abuse** | Default `FEITIN_REGISTRATION_MODE=invite`. First user becomes admin; all subsequent accounts require a single-use, expiring invite token. |
| **Brute force** | Rate-limit `/api/v1/auth/login` and `/api/v1/auth/register` per IP and account key. |
| **Cross-user data leakage** | Enforce `owner_user_id` checks on `personal` projects across CRUD, `sync/pull`, SSE event fan-out, and reminder dispatch. |
| **SQL injection** | Parameterized queries only (`?` placeholders); never concatenate user input into SQL. |
| **XSS** | Never render unsanitized HTML; keep strict Content Security Policy headers on served assets. |
| **Web Push** | Store VAPID private key only in runtime env; validate push subscription URLs (`https://` only); never include sensitive data beyond the task title in push payloads. |

## 4. Self-Hosting Deployment Boundary

- `docker-compose.yml` stays generic and reads all runtime settings from `.env`.
- Host-specific overrides belong in gitignored `docker-compose.override.yml` or outside the repo on the host machine.
- HTTPS termination happens at the reverse proxy or tunnel in front of Feitin (required for `Secure` cookies and iOS PWA Web Push).
