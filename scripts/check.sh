#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

export CI=true NEXT_TELEMETRY_DISABLED=1

(cd api && go vet ./... && go test ./...)
node --test fixtures/*.test.mjs

cd web
npm ci
npm run lint
npm run typecheck
npm run build
if [[ "$(uname -s)" == Linux ]]; then
  npx playwright install --with-deps chromium --only-shell
else
  npx playwright install chromium --only-shell
fi
npm run test:smoke
