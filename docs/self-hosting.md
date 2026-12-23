# Self-Hosting Feitin with Docker

Feitin runs as a **single Docker container** backed by a **single SQLite database file** (`/data/feitin.db`). It works on any host with Docker: a home server/NAS, Raspberry Pi, or small cloud VPS.

---

## 1. Prepare Environment Variables

Create a working directory on your host (outside any Git checkout, or keep `.env` gitignored):

```sh
cp .env.example .env
```

Generate the required secrets:

```sh
# 1. Auth secret (32+ bytes hex)
openssl rand -hex 32

# 2. Optional Web Push (VAPID) keypair for desktop & iOS PWA reminders
docker compose run --rm --entrypoint /usr/local/bin/feitin feitin gen-vapid
```

Edit `.env` with your values:

```dotenv
FEITIN_ADDR=:8080
FEITIN_PORT=8080
FEITIN_PUBLIC_URL=https://feitin.example.com
FEITIN_DATA_DIR=./data
FEITIN_AUTH_SECRET=<your-generated-64-hex-chars>
FEITIN_REGISTRATION_MODE=invite
FEITIN_VAPID_SUBJECT=mailto:you@example.com
FEITIN_VAPID_PUBLIC_KEY=<generated-public-key>
FEITIN_VAPID_PRIVATE_KEY=<generated-private-key>
```

> **Important:** `FEITIN_PUBLIC_URL` must match the exact HTTPS origin you open in the browser (e.g., `https://feitin.example.com`). Feitin uses it for `Origin` CSRF validation and to enable `Secure` session cookies.

---

## 2. Build & Start the Container

```sh
docker compose up -d --build
```

Verify health:

```sh
curl -sS http://127.0.0.1:8080/healthz
# {"status":"ok"}
```

---

## 3. Put HTTPS in Front of Feitin

HTTPS is required for `Secure` cookies and **iOS Home Screen PWA Web Push**. Common zero-cost options:

- **Home server / NAS without opening router ports:** expose `http://127.0.0.1:8080` through a reverse tunnel (e.g., Cloudflare Tunnel) pointing to your domain.
- **VPS (Hetzner / similar):** place Caddy or Nginx with Let's Encrypt in front of `127.0.0.1:8080`.
  - Make sure your reverse proxy does **not** buffer Server-Sent Events on `/api/v1/sync/events` (for Nginx: `proxy_buffering off; proxy_read_timeout 1h;`).

---

## 4. First-Time Onboarding & iOS PWA Setup

1. Open `https://feitin.example.com` and create the **first (admin)** account.
2. Click **Convidar** in the sidebar to generate a single-use invite link for each household member.
3. On **iPhone (iOS 16.4+)**: open the URL in Safari → tap **Share → Add to Home Screen** → open Feitin from the Home Screen icon → tap **🔔 Push → Ativar notificações → Enviar teste**.
4. To migrate existing lists from Todoist, click **Importar** in the sidebar and upload one or more exported Todoist `.csv` project files.

---

## 5. Backups & Host Migration

Because Feitin uses SQLite in WAL mode, create safe hot backups using SQLite's online backup command (never raw `cp` while writes are active):

```sh
sqlite3 /path/to/data/feitin.db ".backup '/path/to/backups/feitin-$(date +%F).db'"
```

To migrate Feitin to a new server (e.g., from a home server to a cloud VPS):

1. Stop the old container (`docker compose down`).
2. Copy the single `feitin.db` file and `.env` to the new host.
3. Start the container (`docker compose up -d`).
