#!/usr/bin/env bash
# Starts the API image the way production does, in throwaway containers on a private
# network with no internet, and proves that it refuses development secrets and test
# members. Every value below is made up. Usage: scripts/check-production.sh
set -euo pipefail
cd "$(dirname "$0")/.."
image=${API_IMAGE:-alter-api}
id=alter-prodcheck-$$
out=$(mktemp)
cleanup() {
  docker rm -f "$id-api" "$id-db" >/dev/null 2>&1 || true
  docker network rm "$id" >/dev/null 2>&1 || true
  rm -f "$out"
}
trap cleanup EXIT
docker network create --internal "$id" >/dev/null

password=$(openssl rand -hex 16)
good=(
  APP_ENV=production PUBLIC_URL=https://alter.example
  "DATABASE_URL=postgres://railway:$password@$id-db:5432/railway?sslmode=disable"
  "SUPABASE_JWT_SECRET=$(openssl rand -hex 32)" SUPABASE_JWT_ISSUER=https://project.supabase.example/auth/v1
  SUPABASE_ADMIN_URL=https://project.supabase.example/auth/v1 SUPABASE_SERVICE_ROLE_KEY=placeholder-service-key
  "HASH_KEY=$(openssl rand -hex 32)"
  S3_ENDPOINT=https://storage.example S3_BUCKET=placeholder S3_ACCESS_KEY_ID=placeholder-id S3_SECRET_ACCESS_KEY=placeholder-secret
  RESEND_API_KEY=placeholder-resend 'EMAIL_FROM=Say Hi For Me <hello@alter.example>'
)
# alter COMMAND [NAME=value...] runs one command with the good settings, changed as given.
# A name without a value removes it.
alter() {
  local command=$1 args=() v
  shift
  for v in "${good[@]}" "$@"; do args+=(-e "$v"); done
  docker run --rm --network "$id" --read-only --cap-drop ALL "${args[@]}" "$image" $command
}
# refuses TEXT COMMAND [NAME=value...] expects a failure that says TEXT and repeats no value.
refuses() {
  local want=$1 v value
  shift
  if alter "$@" >"$out" 2>&1; then echo "FAILED: started with ${2:-the settings} " >&2; exit 1; fi
  grep -qF -- "$want" "$out" || { echo "FAILED: expected \"$want\", got:" >&2; cat "$out" >&2; exit 1; }
  shift
  for v in "$@"; do
    value=${v#*=}
    if [ ${#value} -gt 8 ] && grep -qF -- "$value" "$out"; then echo "FAILED: the message repeats a configured value" >&2; exit 1; fi
  done
  echo "ok  refused: $want"
}

for command in api worker migrate; do
  refuses "SEED_MEMBERS is only allowed when APP_ENV=development" $command SEED_MEMBERS=true
  refuses "SEED_AUTOPILOT is only allowed when APP_ENV=development" $command SEED_AUTOPILOT=true
  refuses "DATABASE_URL still has a development-only value" $command 'DATABASE_URL=postgres://alter:dev-only-db@db:5432/alter'
done
refuses "SUPABASE_JWT_SECRET still has a development-only value" api SUPABASE_JWT_SECRET=dev-only-jwt-secret-never-use-outside-this-machine
refuses "S3_ACCESS_KEY_ID still has a development-only value" api S3_ACCESS_KEY_ID=dev-only-access
refuses "S3_SECRET_ACCESS_KEY still has a development-only value" api S3_SECRET_ACCESS_KEY=dev-only-storage-secret
refuses "HASH_KEY is required" api HASH_KEY=
refuses "HASH_KEY still has a development-only value" api HASH_KEY=dev-only-hash-key-never-use-outside-this-machine
refuses "HASH_KEY must have at least 32 characters" api HASH_KEY=short-hash-key
refuses "DATABASE_URL has a public host" api DATABASE_URL=postgres://railway:placeholder@db.example.com:5432/railway
refuses "S3_URL_STYLE must be path or virtual" api S3_URL_STYLE=host-style
refuses "SUPABASE_SERVICE_ROLE_KEY is required" api SUPABASE_SERVICE_ROLE_KEY=
refuses "RESEND_API_KEY is required" api RESEND_API_KEY=
refuses "PUBLIC_URL must use https" api PUBLIC_URL=http://alter.example
refuses "APP_ENV is required" api APP_ENV=
refuses "set STRIPE_LIVE_ENABLED=true once live billing is approved" api STRIPE_SECRET_KEY=sk_live_placeholder STRIPE_WEBHOOK_SECRET=whsec_placeholder STRIPE_PRICE_ID=price_placeholder
refuses "STRIPE_SECRET_KEY is a test key" api STRIPE_SECRET_KEY=sk_test_placeholder STRIPE_WEBHOOK_SECRET=whsec_placeholder STRIPE_PRICE_ID=price_placeholder

# The same settings without the mistakes do start, on an empty database of their own.
docker run -d --name "$id-db" --network "$id" --memory 512m --tmpfs /var/lib/postgresql/data \
  -e POSTGRES_USER=railway -e POSTGRES_DB=railway -e POSTGRES_PASSWORD="$password" "${DB_IMAGE:-alter-db}" >/dev/null
for i in $(seq 60); do
  docker exec "$id-db" pg_isready -q -h 127.0.0.1 -U railway && break
  [ "$i" -lt 60 ] || { echo "FAILED: the throwaway database did not start" >&2; exit 1; }
  sleep 0.5
done
alter migrate >"$out" 2>&1 || { cat "$out" >&2; exit 1; }
echo "ok  migrations apply to an empty database"
refuses "STRIPE_API_BASE is only allowed in development and test" api STRIPE_API_BASE=http://stand-in.example
refuses "test members can only be created when APP_ENV=development" seed

args=()
for v in "${good[@]}"; do args+=(-e "$v"); done
docker run -d --name "$id-api" --network "$id" --read-only --cap-drop ALL "${args[@]}" "$image" api >/dev/null
for i in $(seq 40); do
  docker exec "$id-api" /alter healthcheck >/dev/null 2>&1 && break
  [ "$i" -lt 40 ] || { echo "FAILED: the API did not become ready" >&2; docker logs "$id-api" >&2; exit 1; }
  sleep 0.5
done
docker exec "$id-db" bash -c "exec 3<>/dev/tcp/$id-api/8080; printf 'GET /v1/config HTTP/1.0\r\nHost: x\r\n\r\n' >&3; cat <&3" >"$out"
grep -q '"env":"production"' "$out" && grep -q '"test_members":false' "$out" && grep -qi 'strict-transport-security' "$out" ||
  { echo "FAILED: unexpected production configuration" >&2; cat "$out" >&2; exit 1; }
members=$(docker exec "$id-db" psql -U railway -Atc 'SELECT count(*) FROM profiles')
[ "$members" = 0 ] || { echo "FAILED: the production database has $members members" >&2; exit 1; }
echo "ok  production starts, says test_members false, and its database has no members"
for v in "${good[@]}"; do
  value=${v#*=}
  case $v in *SECRET* | *KEY* | DATABASE_URL=*)
    if docker logs "$id-api" 2>&1 | grep -qF -- "$value"; then echo "FAILED: the log repeats ${v%%=*}" >&2; exit 1; fi ;;
  esac
done
echo "ok  the log contains no configured secret"
