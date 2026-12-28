#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

errors=0

fail() {
  echo "FAIL: $1" >&2
  errors=$((errors + 1))
}

pass() {
  echo "OK:   $1"
}

# 1. Required harness files
required_files=(
  "AGENTS.md"
  "README.md"
  "LICENSE"
  ".gitignore"
  ".env.example"
  "docker-compose.yml"
  "Makefile"
  "docs/architecture.md"
  "docs/go-standards.md"
  "docs/code-review.md"
  "docs/testing.md"
  "docs/security.md"
  "docs/implementation-plan.md"
  "docs/feature-matrix.md"
  ".agents/skills/feitin-change/SKILL.md"
  ".agents/skills/feitin-review/SKILL.md"
)

for f in "${required_files[@]}"; do
  if [[ ! -f "$f" ]]; then
    fail "missing required harness file: $f"
  fi
done
if [[ "$errors" -eq 0 ]]; then
  pass "all required harness files present"
fi

# 2. .gitignore must protect secrets, local deployment overrides, and SQLite DBs
required_ignores=(".env" ".envrc" "*.tfstate" "*.tfvars" "docker-compose.override.yml" "*.db" "*.db-wal" "*.db-shm" "data/")
for pattern in "${required_ignores[@]}"; do
  if ! grep -Fxq "$pattern" .gitignore; then
    fail ".gitignore is missing required privacy pattern: $pattern"
  fi
done
pass ".gitignore protects secrets, overrides, and SQLite data"

# 3. Tracked-file hygiene (when inside a git repo)
if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  forbidden_tracked=$(git ls-files | grep -E '(^\.env$|\.env\.[^e]|(^|/)\.envrc$|docker-compose\.override\.yml$|\.(db|db-wal|db-shm|sqlite|sqlite3|pem|key|tfstate|tfvars)$|\.tfstate\.)' || true)
  if [[ -n "$forbidden_tracked" ]]; then
    fail "forbidden local/secret files are tracked in git: $forbidden_tracked"
  else
    pass "no forbidden local/secret files tracked in git"
  fi
fi

# 3b. Ensure npm lockfiles resolve exclusively from the public npm registry
for lockfile in web/package-lock.json raycast/package-lock.json; do
  if [[ -f "$lockfile" ]]; then
    bad_registry=$(grep -E '"resolved":' "$lockfile" | grep -v '"https://registry\.npmjs\.org/' | head -n 3 || true)
    if [[ -n "$bad_registry" ]]; then
      fail "$lockfile contains non-public registry URLs:
$bad_registry"
    else
      pass "$lockfile resolves only from public registry.npmjs.org"
    fi
  fi
done

# 4. Go architecture layer boundary enforcement (active as soon as backend/internal exists)
if [[ -d "backend/internal" ]]; then
  check_forbidden_import() {
    local dir="$1"
    local forbidden_regex="$2"
    local rule="$3"
    if [[ ! -d "$dir" ]]; then
      return
    fi
    local matches
    matches=$(grep -rnE --include="*.go" --exclude="*_test.go" "$forbidden_regex" "$dir" || true)
    if [[ -n "$matches" ]]; then
      fail "[$rule] forbidden import/usage in $dir:
$matches"
    fi
  }

  # logic must stay pure: no database/sql, net/http, context, db, diplomat, controllers, or components
  check_forbidden_import "backend/internal/logic" '"database/sql"|"net/http"|"context"|/internal/(db|diplomat|controllers|components)' "layer-flow-direction / logic-means-pure"

  # models must stay plain domain structs: no database/sql, net/http, db, diplomat, controllers, adapters
  check_forbidden_import "backend/internal/models" '"database/sql"|"net/http"|/internal/(db|diplomat|controllers|adapters|components)' "placement-models"

  # controllers must not import net/http or database/sql directly
  check_forbidden_import "backend/internal/controllers" '"database/sql"|"net/http"|/internal/diplomat/http_in' "layer-flow-direction / wire-types-stop-at-diplomat"

  # diplomat/http_in must not import database/sql or internal/db directly
  check_forbidden_import "backend/internal/diplomat/http_in" '"database/sql"|/internal/db' "layer-flow-direction / diplomat-thin-shim"

  # adapters must not import database/sql, net/http, controllers, or components
  check_forbidden_import "backend/internal/adapters" '"database/sql"|"net/http"|/internal/(controllers|components)' "placement-adapters"

  pass "Go layer boundary imports verified"
else
  pass "Go layer boundary check skipped (backend/internal not scaffolded yet)"
fi

# 5. Mobile iOS Safari anti-zoom guard on all form controls
if [[ -f "web/src/styles.css" ]]; then
  if grep -q 'font-size: max(16px, 1rem) !important;' "web/src/styles.css"; then
    pass "iOS Safari anti-zoom mobile input font-size guard (>=16px) present"
  else
    fail "web/src/styles.css is missing the mobile iOS anti-zoom guard (input, select, textarea { font-size: max(16px, 1rem) !important; })"
  fi
fi

if [[ "$errors" -gt 0 ]]; then
  echo "Harness check failed with $errors error(s)." >&2
  exit 1
fi

echo "All Feitin harness checks passed."
