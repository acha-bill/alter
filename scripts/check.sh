#!/usr/bin/env bash
# Runs the checks that CI runs. Usage: scripts/check.sh [go] [web] [stack] [e2e] [ops]
# With no argument it runs go and web. stack, e2e and ops need the complete product:
# docker compose up -d --build --wait
set -euo pipefail
cd "$(dirname "$0")/.."

check_go() {
  go test infra/auth/templates_test.go
  docker compose up -d --wait db
  (
    cd apps/api
    unformatted=$(gofmt -l .)
    if [ -n "$unformatted" ]; then
      printf 'Run gofmt -w on:\n%s\n' "$unformatted" >&2
      exit 1
    fi
    go vet ./...
    go test ./...
  )
}

check_web() {
  (
    cd apps/web
    [ -d node_modules ] || npm ci --no-audit --no-fund
    npm run lint
    npm run typecheck
    npm test
  )
}

check_stack() {
  node scripts/smoke.mjs
  (cd apps/api && TEST_S3=required go test -count=1 ./internal/platform/storage)
}

check_e2e() {
  if [ ! -f e2e/package.json ]; then
    echo "e2e: no Playwright project yet, skipped"
    return
  fi
  (cd e2e && { [ -d node_modules ] || npm ci --no-audit --no-fund; } && npx playwright test)
}

# Production refuses development settings, its gateway behaves, and a backup restores.
# A few minutes.
check_ops() {
  scripts/check-production.sh
  scripts/check-gateway.sh
  node scripts/restore-drill.mjs
}

[ $# -gt 0 ] || set -- go web
for name in "$@"; do
  case $name in
    go | web | stack | e2e | ops) ;;
    *) echo "unknown check: $name" >&2; exit 2 ;;
  esac
  printf '\n== %s\n' "$name"
  "check_$name"
done
