#!/usr/bin/env bash
# Tests infra/gateway/Caddyfile.production with the real web and API images behind it and
# a stand-in for Railway's proxy in front. Two clients with different addresses check rate
# limits, forged addresses, HTTPS-only headers and the WebSocket. Everything runs in
# throwaway containers without internet. Usage: scripts/check-gateway.sh
set -euo pipefail
cd "$(dirname "$0")/.."
id=alter-gwcheck-$$
work=$(mktemp -d)
cleanup() {
  docker rm -f "$id-edge" "$id-gateway" "$id-web" "$id-api" "$id-db" >/dev/null 2>&1 || true
  docker network rm "$id-a" "$id-b" "$id-edge" "$id-inside" >/dev/null 2>&1 || true
  docker image rm "$id" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
fail() { echo "FAILED: $*" >&2; exit 1; }

docker build -q -t "$id" infra/gateway >/dev/null
# Clients need addresses that look public. These ranges are reserved for documentation.
docker network create --internal --subnet 203.0.113.0/24 "$id-a" >/dev/null
docker network create --internal --subnet 198.51.100.0/24 "$id-b" >/dev/null
docker network create --internal --subnet 100.64.77.0/24 "$id-edge" >/dev/null
docker network create --internal "$id-inside" >/dev/null

password=$(openssl rand -hex 16)
secret=$(openssl rand -hex 32)
issuer=https://project.supabase.example/auth/v1
api_env=(
  -e APP_ENV=production -e PUBLIC_URL=https://alter.example
  -e "DATABASE_URL=postgres://railway:$password@$id-db:5432/railway?sslmode=disable"
  -e "SUPABASE_JWT_SECRET=$secret" -e "SUPABASE_JWT_ISSUER=$issuer"
  -e "SUPABASE_ADMIN_URL=$issuer" -e SUPABASE_SERVICE_ROLE_KEY=placeholder-service-key
  -e "HASH_KEY=$(openssl rand -hex 32)"
  -e S3_ENDPOINT=https://storage.example -e S3_BUCKET=placeholder -e S3_ACCESS_KEY_ID=placeholder-id -e S3_SECRET_ACCESS_KEY=placeholder-secret
  -e RESEND_API_KEY=placeholder-resend -e 'EMAIL_FROM=Say Hi For Me <hello@alter.example>'
)
docker run -d --name "$id-db" --network "$id-inside" --memory 512m --tmpfs /var/lib/postgresql/data \
  -e POSTGRES_USER=railway -e POSTGRES_DB=railway -e POSTGRES_PASSWORD="$password" alter-db >/dev/null
for i in $(seq 120); do
  docker exec "$id-db" pg_isready -q -h 127.0.0.1 -U railway && break
  [ "$i" -lt 120 ] || fail "the throwaway database did not start"
  sleep 0.5
done
docker run --rm --network "$id-inside" "${api_env[@]}" alter-api migrate >"$work/out" 2>&1 || { cat "$work/out" >&2; exit 1; }
# The services answer to the names they have on Railway, so the file is tested unchanged.
docker run -d --name "$id-api" --network "$id-inside" --network-alias api.railway.internal "${api_env[@]}" alter-api api >/dev/null
docker run -d --name "$id-web" --network "$id-inside" --network-alias web.railway.internal --memory 512m \
  -e APP_ENV=production -e PUBLIC_AUTH_URL=https://project.supabase.example -e PUBLIC_AUTH_ANON_KEY=sb_publishable_synthetic_gateway_fixture -e PORT=3000 alter-web >/dev/null
docker create --name "$id-gateway" --network "$id-inside" -e PORT=9000 "$id" >/dev/null
docker network connect --alias gateway "$id-edge" "$id-gateway"
docker start "$id-gateway" >/dev/null

# Port 80 behaves as Railway documents: it sets X-Real-IP. Port 81 leaves that out. Both
# keep the X-Forwarded-For a client sent and add the real address, the harder case.
cat > "$work/Caddyfile" <<'CADDY'
{
	auto_https off
	admin off
}
(edge) {
	header_up X-Forwarded-For "{header.X-Forwarded-For}, {remote_host}"
	header_up X-Forwarded-Proto https
	header_up X-Forwarded-Host {host}
}
:80 {
	reverse_proxy gateway:9000 {
		import edge
		header_up X-Real-IP {remote_host}
	}
}
:81 {
	reverse_proxy gateway:9000 {
		import edge
		header_up -X-Real-IP
	}
}
CADDY
chmod 755 "$work"; chmod 644 "$work/Caddyfile"
docker create --name "$id-edge" --network "$id-edge" -v "$work/Caddyfile:/etc/caddy/Caddyfile:ro" caddy:2-alpine >/dev/null
docker network connect --alias alter.example "$id-a" "$id-edge"
docker network connect --alias alter.example "$id-b" "$id-edge"
docker start "$id-edge" >/dev/null

cat > "$work/client.mjs" <<'JS'
import assert from 'node:assert/strict'
import { createHmac, randomUUID } from 'node:crypto'
const [step, port = '80'] = process.argv.slice(2)
const base = `http://alter.example${port === '80' ? '' : `:${port}`}`
const get = async (path, headers) => {
  const r = await fetch(base + path, { headers })
  return { status: r.status, headers: r.headers, text: await r.text() }
}
const [first, second] = [process.env.FIRST, process.env.SECOND]
const claim = (ip) => ({ 'x-forwarded-for': ip, 'x-real-ip': ip })

const steps = {
  async ready() {
    for (let i = 0; ; i++) {
      const codes = await Promise.all(['/healthz', '/v1/config'].map((p) => get(p).then((r) => r.status, () => 0)))
      if (codes.every((c) => c === 200)) return
      assert.ok(i < 60, `not ready: ${codes}`)
      await new Promise((done) => setTimeout(done, 500))
    }
  },
  async pages() {
    // A joined value such as "a, a" would mean that the header was sent twice.
    const page = await get('/')
    for (const [path, r] of [['/', page], ...await Promise.all(['/config.json', '/manifest.webmanifest', '/sw.js', '/nothing-here', '/v1/config', '/v1/me'].map(async (p) => [p, await get(p)]))]) {
      assert.equal(r.headers.get('strict-transport-security'), 'max-age=31536000; includeSubDomains', `HSTS on ${path}`)
      assert.equal(r.headers.get('x-content-type-options'), 'nosniff', `nosniff on ${path}`)
      assert.equal(r.headers.get('server'), null, `Server on ${path}`)
    }
    assert.equal(page.status, 200)
    const config = await get('/config.json')
    assert.equal(config.status, 200)
    assert.equal(JSON.parse(config.text).auth_url, 'https://project.supabase.example')
    assert.equal(JSON.parse(config.text).auth_anon_key, 'sb_publishable_synthetic_gateway_fixture')
    assert.match(page.headers.get('content-security-policy'), /https:\/\/project\.supabase\.example/)
    assert.match(page.headers.get('content-security-policy'), /wss:\/\/alter\.example.*upgrade-insecure-requests/)
  },
  async socket() {
    const part = (v) => Buffer.from(JSON.stringify(v)).toString('base64url')
    const now = Math.floor(Date.now() / 1000)
    const body = `${part({ alg: 'HS256', typ: 'JWT' })}.${part({ sub: randomUUID(), email: 'gateway@example.test', role: 'authenticated', aud: 'authenticated', iss: process.env.ISSUER, iat: now, exp: now + 600 })}`
    const token = `${body}.${createHmac('sha256', process.env.SECRET).update(body).digest('base64url')}`
    const open = (origin) => new Promise((resolve) => {
      const ws = new WebSocket(base.replace('http', 'ws') + '/v1/realtime', { headers: { origin } })
      const timer = setTimeout(() => resolve('timeout'), 8000)
      const end = (v) => { clearTimeout(timer); resolve(v); ws.close() }
      ws.onopen = () => ws.send(JSON.stringify({ type: 'auth', token }))
      ws.onmessage = (e) => end(JSON.parse(e.data).type)
      ws.onerror = () => end('refused')
    })
    assert.equal(await open('https://alter.example'), 'ready')
    assert.equal(await open('https://elsewhere.example'), 'refused')
  },
  // The API allows 1,200 requests a minute from one address. Every request here claims
  // another one, so the limit is reached only when the claims are ignored.
  async exhaust() {
    let limited = 0, sent = 0
    const until = Date.now() + 40_000
    await Promise.all(Array.from({ length: 40 }, async () => {
      while (!limited && Date.now() < until) {
        const n = sent++
        if ((await get('/v1/config', claim(`192.0.2.${n % 250}`))).status === 429) limited++
      }
    }))
    assert.ok(limited > 0, `${sent} requests with forged addresses were never limited`)
    assert.ok(sent >= 1200, `limited after only ${sent} requests`)
    console.error(`    limited after about ${sent} requests`)
  },
  async limited() {
    // The allowance refills by 20 a second, so a few in a row may pass.
    const codes = await Promise.all(Array.from({ length: 200 }, () => get('/v1/config', claim(second)).then((r) => r.status)))
    assert.ok(codes.includes(429), 'the first client escaped its limit')
  },
  async free() {
    for (const headers of [{}, claim(first), { 'x-forwarded-for': `${first}, 10.0.0.1` }])
      for (let i = 0; i < 10; i++) assert.equal((await get('/v1/config', headers)).status, 200)
  },
}
await steps[step]()
JS
chmod 644 "$work/client.mjs"
client() { # client NETWORK ADDRESS STEP [PORT]
  local net=$1 ip=$2
  shift 2
  SECRET=$secret ISSUER=$issuer FIRST=203.0.113.$host SECOND=198.51.100.$host docker run --rm --network "$id-$net" --ip "$ip" -e SECRET -e ISSUER -e FIRST -e SECOND \
    -v "$work/client.mjs:/client.mjs:ro" --entrypoint node alter-web /client.mjs "$@" || fail "step $1"
}
one() { client a "203.0.113.$host" "$@"; }
two() { client b "198.51.100.$host" "$@"; }

host=10
two ready
two pages
echo "ok  HSTS, once, on pages, static files, errors and the API; pages know they are on HTTPS"
two socket
echo "ok  a WebSocket signs in through the gateway, and another site's is refused"
for port in 80 81; do
  host=$port # fresh addresses, with their full allowance
  one exhaust "$port"
  two free "$port"
  one limited "$port"
  [ "$port" = 80 ] && how="with X-Real-IP" || how="with X-Forwarded-For only"
  echo "ok  $how: forged addresses do not avoid the limit, and the second client is not affected"
done
