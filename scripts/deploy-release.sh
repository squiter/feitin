#!/usr/bin/env bash
# Runs on the VPS over SSH. stdin is the APK, never the signing key.
set -euo pipefail
cd "${FEITIN_DEPLOY_DIR:-/opt/feitin}"
exec 9>.release.lock
flock -n 9 || { echo 'Another release is in progress' >&2; exit 1; }
image="${FEITIN_IMAGE_REPOSITORY:-ghcr.io/squiter/feitin}@$1"
version=$2
checksum=$3
signer=$4
origin_hash=$5
[[ $1 =~ ^sha256:[a-f0-9]{64}$ && $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
[[ $checksum =~ ^[a-f0-9]{64}$ && $signer =~ ^[a-f0-9]{64}$ ]]

# Only touch our own files; never prune a shared Docker host or the database volume.
dir=data/android
mkdir -p "$dir"
current=$dir/Feitin.apk
incoming=$dir/.incoming
config=docker-compose.override.yml
marker='# Managed by Feitin release automation'
if [[ -e $config ]] && ! grep -Fxq "$marker" "$config"; then
  echo 'Refusing to overwrite an unmanaged Compose override' >&2
  exit 1
fi
if [[ -f $config ]]; then
  previous_version=$(sed -n 's/^# version: //p' "$config")
  [[ $(printf '%s\n' "$version" "$previous_version" | sort -V | tail -1) == "$version" ]] || {
    echo 'Refusing to downgrade the installed release' >&2; exit 1;
  }
fi
trap 'rm -f "$incoming" "$config.next"' EXIT
cat > "$incoming"
printf '%s  %s\n' "$checksum" "$incoming" | sha256sum -c -
chmod 644 "$incoming"

# The running instance owns its domain and trusted certificate. A bad CI secret
# must not silently switch either identity or distribute an incompatible update.
container=$(docker compose ps -q feitin)
old_image=$(docker inspect --format '{{.Image}}' "$container")
old_ref=$(docker inspect --format '{{.Config.Image}}' "$container")
origin=$(docker exec "$container" printenv FEITIN_PUBLIC_URL)
[[ $(printf '%s' "${origin%/}" | sha256sum | cut -d' ' -f1) == "$origin_hash" ]]
fingerprint=$(docker exec "$container" printenv FEITIN_ANDROID_SHA256_CERT_FINGERPRINT)
[[ $(printf '%s' "$fingerprint" | tr -d ':' | tr 'A-F' 'a-f') == "$signer" ]]
docker pull "$image"
printf '%s\n# version: %s\nservices:\n  feitin:\n    image: %s\n' "$marker" "$version" "$image" > "$config.next"
docker compose -f docker-compose.yml -f "$config.next" config -q

# Keep the last known-good image for rollback. Compose must deploy the tag's exact
# multi-arch digest, never whatever happens to be :latest when the job starts.
rollback_image="${COMPOSE_PROJECT_NAME:-feitin}:previous"
older=$(docker image inspect --format '{{.Id}}' "$rollback_image" 2>/dev/null || true)
docker tag "$old_image" "$rollback_image"
rollback() {
  trap - ERR
  echo 'Deploy failed; restoring previous container and retaining previous APK' >&2
  printf '%s\n# version: %s\nservices:\n  feitin:\n    image: %s\n' "$marker" "${previous_version:-0.0.0}" "$rollback_image" > "$config.next"
  mv -f "$config.next" "$config"
  docker compose up -d --no-deps --pull never --wait --wait-timeout 90 feitin
  if [[ $image != "$old_ref" ]]; then
    docker image rm "$image" 2>/dev/null || echo 'Failed digest still in use.'
  fi
  exit 1
}
trap rollback ERR
docker compose -f docker-compose.yml -f "$config.next" up -d --no-deps --pull never --wait --wait-timeout 90 feitin
container=$(docker compose -f docker-compose.yml -f "$config.next" ps -q feitin)
docker exec "$container" wget -qO- http://127.0.0.1:8080/healthz | grep -q '"status":"ok"'
docker exec "$container" wget -qO- http://127.0.0.1:8080/.well-known/assetlinks.json | grep -Fiq "$fingerprint"
docker exec "$container" test -r /data/android/.incoming
mv -f "$config.next" "$config"
mv -f "$incoming" "$current"
trap - ERR
# Remove just the detached Feitin digest reference; the previous tag keeps rollback available.
if [[ $old_ref == "${image%@*}@sha256:"* && $old_ref != "$image" ]]; then
  docker image rm "$old_ref" 2>/dev/null || echo 'Previous digest still in use.'
fi
if [[ -n $older && $older != "$old_image" ]] && docker image inspect "$older" >/dev/null 2>&1; then
  docker image rm "$older" 2>/dev/null || echo 'Previous image still referenced; left intact.'
fi
