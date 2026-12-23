// Checks the running compose stack the way a new member meets it: sign up, open the
// email, sign in, and make authenticated requests through the gateway.
// Usage: node scripts/smoke.mjs   (Node 22 or later)
import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'

const base = process.env.PUBLIC_URL ?? 'http://localhost:8088'
const mail = process.env.MAIL_URL ?? 'http://127.0.0.1:8026'
const email = `smoke-${randomBytes(6).toString('hex')}@example.test`
const password = randomBytes(16).toString('base64url')

async function call(method, path, { body, token, redirect } = {}) {
  const response = await fetch(path.startsWith('http') ? path : base + path, {
    method,
    redirect: redirect ?? 'follow',
    headers: { 'content-type': 'application/json', ...(token && { authorization: `Bearer ${token}` }) },
    body: body && JSON.stringify(body),
  })
  const text = await response.text()
  let json
  try { json = JSON.parse(text) } catch { /* not JSON */ }
  return { status: response.status, json, headers: response.headers }
}

/** Waits for the newest email to this address and returns its confirmation link. */
async function linkFrom(seen = new Set()) {
  for (let i = 0; i < 40; i++) {
    const { json } = await call('GET', `${mail}/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`)
    const message = json?.messages?.find((m) => !seen.has(m.ID))
    if (message) {
      seen.add(message.ID)
      const full = await call('GET', `${mail}/api/v1/message/${message.ID}`)
      const link = full.json.HTML.match(/href="([^"]+)"/)?.[1].replaceAll('&amp;', '&')
      assert.ok(link?.startsWith(`${base}/`), `the email links to ${link && new URL(link).origin}`)
      return link
    }
    await new Promise((done) => setTimeout(done, 250))
  }
  assert.fail('no email arrived')
}

function realtime(token) {
  return new Promise((resolve, reject) => {
    const socket = new WebSocket(`${base.replace(/^http/, 'ws')}/v1/realtime`)
    const timer = setTimeout(() => reject(new Error('realtime did not answer')), 8000)
    const finish = (value) => { clearTimeout(timer); socket.close(); resolve(value) }
    socket.onopen = () => socket.send(JSON.stringify({ type: 'auth', token }))
    socket.onmessage = (event) => finish(JSON.parse(event.data))
    socket.onclose = (event) => finish({ type: 'closed', code: event.code })
  })
}

const steps = []
async function step(name, run) {
  await run()
  steps.push(name)
  console.log(`ok  ${name}`)
}

const seen = new Set()
let session

await step('web and API answer through the gateway', async () => {
  assert.equal((await call('GET', '/healthz')).status, 200)
  const config = await call('GET', '/v1/config')
  assert.deepEqual(Object.keys(config.json).sort(), ['agent_engine', 'billing_enabled', 'env', 'test_members'])
  assert.equal((await call('GET', '/v1/nothing-here')).json.error.code, 'not_found')
})
await step('sign-up needs a confirmed email', async () => {
  const signup = await call('POST', `/auth/v1/signup?redirect_to=${encodeURIComponent(`${base}/auth/confirm`)}`, { body: { email, password } })
  assert.equal(signup.status, 200)
  assert.equal(signup.json.access_token, undefined)
  assert.equal((await call('POST', '/auth/v1/token?grant_type=password', { body: { email, password } })).status, 400)
})
await step('the emailed link confirms the address', async () => {
  const opened = await call('GET', await linkFrom(seen), { redirect: 'manual' })
  assert.equal(opened.status, 303)
  assert.ok(opened.headers.get('location').startsWith(`${base}/auth/confirm`), opened.headers.get('location').split('#')[0])
  assert.ok(!opened.headers.get('location').includes('error='))
})
await step('sign-in works', async () => {
  const signin = await call('POST', '/auth/v1/token?grant_type=password', { body: { email, password } })
  assert.equal(signin.status, 200)
  session = signin.json
})
await step('realtime accepts the token and refuses a changed one', async () => {
  const live = await realtime(session.access_token)
  assert.equal(live.type, 'ready')
  assert.match(live.payload.profile_id, /^[0-9a-f-]{36}$/)
  assert.equal((await realtime(`${session.access_token.slice(0, -6)}AAAAAA`)).code, 4401)
})
const anonymous = await call('GET', '/v1/me')
if (anonymous.status === 404) console.log('--  skipped: /v1/me is not built yet')
else await step('GET /v1/me requires and accepts the token', async () => {
  assert.equal(anonymous.status, 401)
  const me = await call('GET', '/v1/me', { token: session.access_token })
  assert.equal(me.status, 200)
  assert.equal(me.json.email, email)
})
await step('password recovery sends a working link', async () => {
  await new Promise((done) => setTimeout(done, 1100)) // the auth server spaces out emails
  assert.equal((await call('POST', `/auth/v1/recover?redirect_to=${encodeURIComponent(`${base}/auth/confirm`)}`, { body: { email } })).status, 200)
  const opened = await call('GET', await linkFrom(seen), { redirect: 'manual' })
  assert.ok(opened.headers.get('location')?.startsWith(`${base}/auth/confirm`))
})
console.log(`\n${steps.length} checks passed`)
