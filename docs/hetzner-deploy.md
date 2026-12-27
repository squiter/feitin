# Deploying Feitin on Hetzner Cloud (Docker + Caddy)

This guide walks through deploying Feitin on a low-cost **Hetzner Cloud** VPS (such as `CAX11` ARM64 or `CX22` x86_64, ~€4/month) with **automatic HTTPS via Caddy**, strict firewall isolation, Web Push reminders, and automated SQLite backups.

> Prefer infrastructure as code? See **[infra/hetzner/README.md](../infra/hetzner/README.md)** to provision the server, firewall, Caddy, and backup cron automatically with Terraform + `direnv`.

---

## Prerequisites

- A Hetzner Cloud account and an SSH key pair (`ssh-keygen -t ed25519`).
- A domain or subdomain you control (e.g., `feitin.example.com`).

---

## 1. Create the Hetzner Cloud Server & Firewall

1. In the **Hetzner Cloud Console**, create a **Firewall** named `feitin-fw` with **only** these inbound rules:
   - `TCP 22` (SSH — ideally restricted to your IP or VPN if static)
   - `TCP 80` (HTTP — used by Caddy for ACME Let's Encrypt challenges & HTTPS redirects)
   - `TCP 443` (HTTPS)
   - *(Do **not** open port `8080`; Feitin binds to `127.0.0.1` inside Docker behind Caddy.)*
2. Create a new server:
   - **Image:** Ubuntu 24.04 LTS
   - **Type:** `CAX11` (ARM64, 2 vCPU / 4 GB RAM) or `CX22` (x86_64) — Feitin publishes multi-arch images for both.
   - **SSH Key:** select your public SSH key.
   - **Firewall:** attach `feitin-fw`.
3. Point your DNS record (`A` for IPv4, and optionally `AAAA` for IPv6) for `feitin.example.com` to the server's public IP address.

---

## 2. Harden SSH & Install Docker

SSH into the new server:

```sh
ssh root@<server-ip>
```

Install unattended security updates, `sqlite3` (for hot backups), and Docker:

```sh
apt-get update && apt-get upgrade -y
apt-get install -y ca-certificates curl gnupg sqlite3 unattended-upgrades

# Official Docker installation
curl -fsSL https://get.docker.com | sh
systemctl enable --now docker
```

Optional but recommended — disable password SSH authentication:

```sh
sed -i 's/^#\?PasswordAuthentication .*/PasswordAuthentication no/' /etc/ssh/sshd_config
systemctl reload ssh
```

---

## 3. Configure Feitin + Caddy

Create the deployment directory:

```sh
mkdir -p /opt/feitin/data /opt/feitin/backups
chown -R 10001:10001 /opt/feitin/data
cd /opt/feitin
```

Generate your runtime secrets:

```sh
AUTH_SECRET=$(openssl rand -hex 32)
VAPID_KEYS=$(docker run --rm --entrypoint /usr/local/bin/feitin ghcr.io/squiter/feitin:latest gen-vapid)
```

Create `/opt/feitin/.env` with strict permissions (`chmod 600`):

```sh
cat > /opt/feitin/.env <<EOF
TZ=UTC
FEITIN_DOMAIN=feitin.example.com
FEITIN_PUBLIC_URL=https://feitin.example.com
FEITIN_REGISTRATION_MODE=invite
FEITIN_AUTH_SECRET=${AUTH_SECRET}
FEITIN_VAPID_SUBJECT=mailto:you@example.com
${VAPID_KEYS}
EOF
chmod 600 /opt/feitin/.env
```

*(Change `FEITIN_DOMAIN`, `FEITIN_PUBLIC_URL`, `FEITIN_VAPID_SUBJECT`, and `TZ` to match your domain and timezone.)*

Create `/opt/feitin/Caddyfile` — Caddy automatically obtains and renews Let's Encrypt TLS certificates and streams Server-Sent Events (`/api/v1/sync/events`) with zero buffering out of the box:

```caddyfile
{$FEITIN_DOMAIN} {
    encode zstd gzip

    reverse_proxy /api/v1/sync/events feitin:8080 {
        flush_interval -1
    }

    reverse_proxy feitin:8080
}
```

Create `/opt/feitin/docker-compose.yml`:

```yaml
services:
  feitin:
    image: ghcr.io/squiter/feitin:latest
    container_name: feitin
    restart: unless-stopped
    env_file:
      - .env
    environment:
      FEITIN_ADDR: ":8080"
      FEITIN_DB_PATH: /data/feitin.db
      FEITIN_WEB_DIR: /srv/web
    volumes:
      - /opt/feitin/data:/data
    expose:
      - "8080"
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/healthz"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 10s

  caddy:
    image: caddy:2-alpine
    container_name: feitin-caddy
    restart: unless-stopped
    depends_on:
      feitin:
        condition: service_healthy
    env_file:
      - .env
    ports:
      - "80:80"
      - "443:443"
      - "443:443/udp"
    volumes:
      - /opt/feitin/Caddyfile:/etc/caddy/Caddyfile:ro
      - caddy_data:/data
      - caddy_config:/config

volumes:
  caddy_data:
  caddy_config:
```

---

## 4. Start & Verify

```sh
cd /opt/feitin
docker compose up -d
```

Verify both containers are running and HTTPS is live:

```sh
docker compose ps
curl -sS https://feitin.example.com/healthz
# {"status":"ok"}
curl -sS https://feitin.example.com/api/v1/auth/status
# {"needs_bootstrap":true,"registration_mode":"invite"}
```

Now open `https://feitin.example.com` in your browser, create your admin account, and invite household members from **Configurações → Gerar link de convite**. Because `FEITIN_REGISTRATION_MODE=invite` is active, strangers on the internet cannot register accounts.

---

## 5. Automated Daily Backups (Local + Off-Site)

Create `/usr/local/bin/feitin-backup.sh`:

```sh
#!/usr/bin/env bash
set -euo pipefail

BACKUP_DIR="/opt/feitin/backups"
STAMP="$(date +%F)"
OUT="${BACKUP_DIR}/feitin-${STAMP}.db"

# Safe online SQLite backup (WAL-safe, no downtime)
sqlite3 /opt/feitin/data/feitin.db ".backup '${OUT}'"
gzip -f "${OUT}"

# Keep the last 14 daily backups locally
find "${BACKUP_DIR}" -name 'feitin-*.db.gz' -mtime +14 -delete
```

Make it executable and schedule it daily at 03:30 UTC:

```sh
chmod +x /usr/local/bin/feitin-backup.sh
(crontab -l 2>/dev/null; echo "30 3 * * * /usr/local/bin/feitin-backup.sh") | crontab -
```

### Optional Off-Site Copy (Home NAS or Object Storage)

To replicate `/opt/feitin/backups/` off the VPS:
- **To an S3-compatible bucket (Backblaze B2 / Cloudflare R2 / Hetzner Object Storage):** install `rclone` and append `rclone sync /opt/feitin/backups remote:feitin-backups` to `feitin-backup.sh`.
- **To a home server/NAS over a private VPN (e.g., Tailscale):** append `rsync -az /opt/feitin/backups/ user@nas-tailnet:/path/to/feitin-backups/`.

---

## 6. Upgrading Feitin

### Private Android releases

The upstream tag workflow (`vMAJOR.MINOR.PATCH`) publishes the multi-arch server image, builds and tests the Android release, then verifies and delivers the signed APK directly to the VPS. Only GitHub Actions needs access to the signing key. Never attach this APK to public releases or workflow artifacts: it embeds the instance origin.

- Use a GitHub environment named `android-release`, restricted to version tags. Store `FEITIN_SERVER_URL` (HTTPS origin), `ANDROID_KEYSTORE_BASE64` (base64 PKCS#12, alias `feitin`), `ANDROID_KEYSTORE_PASSWORD` and `DEPLOY_HOST_KEY` (trusted SSH host public key, key type and key data only). Keep a separate secure backup of the signing key. `DEPLOY_HOST`, optional `DEPLOY_USER` and `DEPLOY_SSH_KEY` provide SSH access. Restrict who can create release tags.
- Set `FEITIN_ANDROID_SHA256_CERT_FINGERPRINT` in the VPS `.env` to the matching signing certificate, not a debug key. Use the standard `/opt/feitin/docker-compose.yml` layout with `./data:/data`. The workflow reserves `docker-compose.override.yml` for pinning the image digest. An unmanaged override blocks deployment.
- Share `https://feitin.example.com/android` with testers, substituting your instance origin. Any signed-in user can download the APK. Reopen the link for upgrades. The link is not a bearer credential and does not grant account access.
- The deployment validates the checksum, signing identity and instance origin before switching containers. A failed health or association check restores the prior image and leaves the previous download untouched. One APK lives at `data/android/Feitin.apk`; a second file exists temporarily during transfer. No APK archive accumulates. Older tags cannot replace newer releases.

### Manual upgrades without the tag workflow

```sh
cd /opt/feitin
docker compose pull
docker compose up -d
```

Migrations run automatically on startup. If you want to verify before upgrading, run `/usr/local/bin/feitin-backup.sh` first.
