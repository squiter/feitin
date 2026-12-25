#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

fail() {
  echo "FAIL: $1" >&2
  exit 1
}

required_files=(
  "ios/FeitinCore/Package.swift"
  "ios/project.yml"
  "ios/README.md"
  "ios/FeitinApp/LoginView.swift"
  "ios/FeitinApp/LocalNotificationManager.swift"
  "ios/FeitinApp/Feitin.entitlements"
)

for f in "${required_files[@]}"; do
  [[ -f "$f" ]] || fail "Missing required iOS file: $f"
done

# Layer boundary: FeitinCore must not import SwiftUI or UIKit
if grep -rnE '^\s*import\s+(SwiftUI|UIKit)\b' ios/FeitinCore/Sources/ >/dev/null 2>&1; then
  grep -rnE '^\s*import\s+(SwiftUI|UIKit)\b' ios/FeitinCore/Sources/ >&2
  fail "FeitinCore/Sources must not import SwiftUI or UIKit"
fi

# 1Password AutoFill invariant
if ! grep -q '\.textContentType(\.username)' ios/FeitinApp/LoginView.swift; then
  fail "ios/FeitinApp/LoginView.swift must contain .textContentType(.username)"
fi
if ! grep -q '\.textContentType(\.password)' ios/FeitinApp/LoginView.swift; then
  fail "ios/FeitinApp/LoginView.swift must contain .textContentType(.password)"
fi

# Foreground notification invariant
if ! grep -q 'userNotificationCenter' ios/FeitinApp/LocalNotificationManager.swift || \
   ! grep -q 'willPresent' ios/FeitinApp/LocalNotificationManager.swift; then
  fail "ios/FeitinApp/LocalNotificationManager.swift must implement userNotificationCenter willPresent"
fi

# Privacy: no hardcoded private domains or real Apple Team IDs in ios/
if grep -rnE --exclude-dir=.build --exclude-dir=DerivedData '@gmail\.com|@hotmail\.com|192\.168\.|100\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}' ios/ >/dev/null 2>&1; then
  grep -rnE --exclude-dir=.build --exclude-dir=DerivedData '@gmail\.com|@hotmail\.com|192\.168\.|100\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}' ios/ >&2
  fail "Private IP or personal email found in ios/"
fi

echo "OK: iOS harness checks passed"
