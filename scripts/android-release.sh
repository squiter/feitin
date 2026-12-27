#!/usr/bin/env bash
# Sign locally on the ephemeral runner. Never publish the APK as an Actions artifact.
set -euo pipefail
umask 077
: "${ANDROID_KEYSTORE_BASE64:?}" "${ANDROID_KEYSTORE_PASSWORD:?}" "${ANDROID_HOME:?}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
printf '%s' "$ANDROID_KEYSTORE_BASE64" | base64 --decode > "$tmp/release.p12"
unset ANDROID_KEYSTORE_BASE64
signer="$ANDROID_HOME/build-tools/35.0.0/apksigner"
"$signer" sign --ks "$tmp/release.p12" --ks-key-alias feitin \
  --ks-pass env:ANDROID_KEYSTORE_PASSWORD --v4-signing-enabled false \
  --out "$RUNNER_TEMP/Feitin.apk" android/app/build/outputs/apk/release/app-release-unsigned.apk
unset ANDROID_KEYSTORE_PASSWORD
"$signer" verify --print-certs "$RUNNER_TEMP/Feitin.apk" > "$tmp/certs"
awk '/^Signer #1 certificate SHA-256 digest:/ {print $NF}' "$tmp/certs" > "$RUNNER_TEMP/feitin-signer"
grep -Eq '^[a-fA-F0-9]{64}$' "$RUNNER_TEMP/feitin-signer"
