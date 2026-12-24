#!/usr/bin/env bash
# The workflow supplies only a production-scoped project token. Runtime
# credentials and migration, health check and startup commands stay on Railway.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${RAILWAY_TOKEN:?Set RAILWAY_TOKEN in the production GitHub environment}"
: "${GITHUB_SHA:?Missing release commit}"
[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" ]] || { echo "Wrong release checkout" >&2; exit 1; }

project=f6db44b2-264a-4c05-b2bc-cd9a1c5aeba6
environment=35e9d71a-2b20-4cf8-8df8-5f1d5a37abc2
site=https://sayhiforme.com

report() {
  printf '%s\n' "$1"
  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    printf '%s\n\n' "$1" >> "$GITHUB_STEP_SUMMARY"
  fi
}

deploy() {
  local service=$1 context=$2 result id status last='' attempt
  local -a target=(--service "$service" --project "$project" --environment "$environment")
  report "Deploying $service from $context at $GITHUB_SHA"
  # Never repeat an upload automatically. A lost response may hide a live deployment.
  result=$(railway up "$context" --path-as-root "${target[@]}" --detach --json \
    --message "GitHub release $GITHUB_SHA")
  id=$(jq -er '.deploymentId | select(type == "string" and length > 0)' <<<"$result") || {
    echo "No deployment ID returned for $service. Check Railway before retrying." >&2
    return 1
  }
  report "Railway deployment for $service: $id"

  # Poll only this ID. The previous release can still be healthy during a failed rollout.
  for ((attempt=1; attempt<=90; attempt++)); do
    status=$(railway deployment list "${target[@]}" --limit 100 --json |
      jq -er --arg id "$id" '.[] | select(.id == $id) | .status') || status=UNAVAILABLE
    if [[ "$status" != "$last" ]]; then
      echo "$service $id $status"
      last=$status
    fi
    case "$status" in
      SUCCESS) report "$service is healthy."; return 0 ;;
      BUILDING|INITIALIZING|QUEUED|WAITING|DEPLOYING|UNAVAILABLE) sleep 10 ;;
      *) report "$service stopped with status $status. Remaining services were not deployed."; return 1 ;;
    esac
  done
  report "$service did not become healthy in time. Check deployment $id in Railway."
  return 1
}

for path in apps/api apps/web infra/gateway apps/admin; do
  [[ -s "$path/Dockerfile" ]] || { echo "Missing $path/Dockerfile" >&2; exit 1; }
done

[[ -s apps/api/Dockerfile.admin ]] || { echo "Missing admin API Dockerfile" >&2; exit 1; }

# Both member Go services run the existing serialized /alter migrate pre-deploy step.
deploy api apps/api
deploy worker apps/api
deploy web apps/web
deploy gateway infra/gateway
# admin-api uses Dockerfile.admin in Railway. The one-off bootstrap job never runs here.
deploy admin-api apps/api
deploy admin apps/admin

unset RAILWAY_TOKEN
curl_args=(--silent --show-error --max-time 20 --retry 3 --retry-delay 3)
health=$(curl "${curl_args[@]}" --fail "$site/healthz")
[[ "$health" == ok ]] || { echo "Unexpected web health response" >&2; exit 1; }
curl "${curl_args[@]}" --fail "$site/v1/config" |
  jq -e '.env == "production" and .test_members == false' >/dev/null
code=$(curl "${curl_args[@]}" --output /dev/null --write-out '%{http_code}' "$site/v1/me")
[[ "$code" == 401 ]] || { echo "Unexpected anonymous member status $code" >&2; exit 1; }
report "Verified $site health, production configuration and authentication."

redirect=$(curl "${curl_args[@]}" --output /dev/null --write-out '%{http_code} %{redirect_url}' https://admin.sayhiforme.com/admin-api/session)
[[ "$redirect" == '302 https://sayhiforme.cloudflareaccess.com/'* ]] || { echo "Expected Cloudflare Access on the admin API" >&2; exit 1; }
report "Verified Cloudflare Access protects the admin API."
