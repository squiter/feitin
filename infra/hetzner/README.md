# Feitin on Hetzner Cloud (Terraform)

Provision a hardened single-node **Hetzner Cloud** VPS running **Feitin + Caddy (automatic HTTPS)** and daily SQLite online backups — configured entirely via environment variables (`direnv`) so no private domain, IP, or secret ever enters Git.

## What This Creates

- `hcloud_ssh_key` — installs your SSH public key
- `hcloud_firewall` — allows only TCP `22` (SSH), `80` (HTTP/ACME), and `443` (HTTPS); port `8080` is never exposed
- `hcloud_server` — Ubuntu 24.04 (`cax11` ARM64 by default) bootstrapped via `cloud-init`:
  - Disables SSH password login
  - Installs Docker, `sqlite3`, and `fail2ban`
  - Writes `/opt/feitin/docker-compose.yml` and `/opt/feitin/Caddyfile` (with `flush_interval -1` for SSE)
  - Generates `FEITIN_AUTH_SECRET` and `FEITIN_VAPID_*` **on the server on first boot** (`/opt/feitin/.env`, mode `0600`) so application secrets never touch `terraform.tfstate` or Hetzner metadata
  - Installs a daily `03:15` online SQLite backup cron (`/usr/local/bin/feitin-backup.sh`, 14-day retention)
- Optional `hcloud_volume` (`TF_VAR_attach_volume=true`) for separate persistent storage

## Quick Start

1. Copy `.envrc.example` to `.envrc` (gitignored), fill in your values, and allow `direnv`:

```sh
cd infra/hetzner
cp .envrc.example .envrc
$EDITOR .envrc
direnv allow
```

2. Initialize, review the plan, and apply:

```sh
terraform init
terraform plan
terraform apply
```

3. Point your DNS `A` / `AAAA` records to the `server_ipv4` / `server_ipv6` outputs. Caddy will automatically issue a Let's Encrypt certificate as soon as DNS propagates.

4. Verify on the server:

```sh
curl -sS https://"$TF_VAR_feitin_domain"/healthz
# {"status":"ok"}
```

## Upgrading Feitin Later

```sh
ssh root@"$(terraform output -raw server_ipv4)" "cd /opt/feitin && docker compose pull && docker compose up -d"
```

## Security Notes

- `.envrc`, `.terraform/`, `*.tfstate*`, and `*.tfvars` are gitignored and blocked by `scripts/check-harness.sh`.
- Application secrets (`FEITIN_AUTH_SECRET`, `FEITIN_VAPID_PRIVATE_KEY`) are generated inside `/opt/feitin/.env` on the VPS itself — never pass them via `TF_VAR_*`.
- For manual step-by-step details (including off-site backup sync), see [docs/hetzner-deploy.md](../../docs/hetzner-deploy.md).
