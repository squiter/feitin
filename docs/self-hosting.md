# Self-Hosting Feitin (Docker & Portainer)

Feitin runs as a **single Docker container** (`ghcr.io/squiter/feitin:latest`, `linux/amd64` and `linux/arm64`) backed by a **single SQLite database file** (`/data/feitin.db`).

- Looking for a full public VPS setup with automatic HTTPS? See the **[Hetzner Cloud + Caddy Guide](hetzner-deploy.md)**.
- Running on a home server or NAS with Docker or Portainer? Follow the steps below.

---

## 1. Generate Required Secrets

Generate these locally before starting the container (never commit them to Git):

```sh
# 1. Auth secret (32+ bytes hex)
openssl rand -hex 32

# 2. Optional Web Push (VAPID) keypair for desktop & iOS PWA reminders
docker run --rm --entrypoint /usr/local/bin/feitin ghcr.io/squiter/feitin:latest gen-vapid
```

> **Important:** `FEITIN_PUBLIC_URL` must match the exact HTTPS origin you open in the browser (e.g., `https://feitin.example.com`). Feitin uses it for `Origin` CSRF validation and to enable `Secure` session cookies.

---

## 2. Option A — Docker Compose (CLI)

Copy `.env.example` to `.env` (`chmod 600 .env`) and fill in `FEITIN_PUBLIC_URL`, `FEITIN_AUTH_SECRET`, and (optionally) `FEITIN_VAPID_*`.

Then start Feitin:

```sh
docker compose up -d
```

Verify health:

```sh
curl -sS http://127.0.0.1:8080/healthz
# {"status":"ok"}
```

---

## 3. Option B — Portainer Stack (Home Server / NAS)

Using a Docker **named volume** (`feitin_data:/data`) is recommended in Portainer because Docker automatically preserves the container image's non-root `UID 10001` ownership on `/data` — no manual `chown` required.

1. Open **Portainer → Environments → your Docker host → Stacks → Add stack**.
2. Name the stack `feitin`.
3. Paste this Compose file into the **Web editor**:

```yaml
services:
  feitin:
    image: ${FEITIN_IMAGE:-ghcr.io/squiter/feitin:latest}
    container_name: feitin
    restart: unless-stopped
    ports:
      - "${FEITIN_PORT:-8080}:8080"
    environment:
      TZ: ${TZ:-UTC}
      FEITIN_ADDR: ":8080"
      FEITIN_PUBLIC_URL: ${FEITIN_PUBLIC_URL:?set FEITIN_PUBLIC_URL}
      FEITIN_DB_PATH: /data/feitin.db
      FEITIN_WEB_DIR: /srv/web
      FEITIN_AUTH_SECRET: ${FEITIN_AUTH_SECRET:?set FEITIN_AUTH_SECRET}
      FEITIN_REGISTRATION_MODE: ${FEITIN_REGISTRATION_MODE:-invite}
      FEITIN_VAPID_SUBJECT: ${FEITIN_VAPID_SUBJECT:-}
      FEITIN_VAPID_PUBLIC_KEY: ${FEITIN_VAPID_PUBLIC_KEY:-}
      FEITIN_VAPID_PRIVATE_KEY: ${FEITIN_VAPID_PRIVATE_KEY:-}
    volumes:
      - feitin_data:/data
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/healthz"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 10s

volumes:
  feitin_data:
```

4. Under **Environment variables**, add:
   - `TZ` (e.g., `America/Sao_Paulo` or `UTC`)
   - `FEITIN_PORT` (any free host port, e.g., `8080` or `8480`)
   - `FEITIN_PUBLIC_URL` (e.g., `https://feitin.example.com`)
   - `FEITIN_REGISTRATION_MODE` = `invite`
   - `FEITIN_AUTH_SECRET` = `<output from openssl rand -hex 32>`
   - `FEITIN_VAPID_SUBJECT` = `mailto:you@example.com`
   - `FEITIN_VAPID_PUBLIC_KEY` / `FEITIN_VAPID_PRIVATE_KEY` = `<output from feitin gen-vapid>`
5. Click **Deploy the stack**.

### Upgrading Feitin in Portainer

SQLite migrations are forward-only and run automatically on startup. To upgrade to a newer release:

1. Open **Stacks → `feitin` → Editor**.
2. Toggle **Re-pull image and redeploy** ON.
3. Click **Update the stack**.

Your `feitin_data` volume and environment variables remain untouched.

---

## 4. HTTPS & Reverse Proxy (SSE Note)

HTTPS is required for `Secure` cookies and **iOS Home Screen PWA Web Push**.

If you use **Nginx** or **Nginx Proxy Manager** in front of Feitin:
- Enable **Force SSL**, **HTTP/2**, and **Websockets Support**.
- Disable proxy buffering on the Server-Sent Events endpoint (`/api/v1/sync/events`) in the **Advanced / Custom Nginx Configuration** tab so real-time sync nudges arrive immediately:

```nginx
location /api/v1/sync/events {
    proxy_pass http://<feitin-host>:<feitin-port>;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_buffering off;
    proxy_cache off;
    proxy_read_timeout 3600s;
}
```

---

## 5. First-Time Onboarding & iOS PWA Setup

1. Open `https://feitin.example.com` and create the **first (admin)** account.
2. Open **Configurações → Gerar link de convite** to invite household members with a one-time link.
3. On **iPhone (iOS 16.4+)**: open the URL in Safari → tap **Share → Add to Home Screen** → launch from the Home Screen icon → open **Configurações → Notificações Web Push → Ativar → Testar**.
4. To migrate from Todoist, open **Configurações → Importar do Todoist** and upload your Todoist Backup `.zip` (or individual `.csv` project files).

---

## 6. Safe Backups & Host Migration

Because Feitin uses SQLite in WAL mode, create hot backups using SQLite's online backup command (never raw `cp` while the container is writing):

```sh
# Bind-mounted directory:
sqlite3 /path/to/data/feitin.db ".backup '/path/to/backups/feitin-$(date +%F).db'"

# Or copying from a named Docker volume after stopping briefly:
docker compose stop feitin
docker run --rm -v feitin_feitin_data:/data:ro -v "$(pwd)/backups:/backups" alpine \
  cp /data/feitin.db "/backups/feitin-$(date +%F).db"
docker compose start feitin
```

To move Feitin to another server, copy the single `feitin.db` file and your environment variables to the new host and start the container.
