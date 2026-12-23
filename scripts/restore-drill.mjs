// Proves on the local stack that a backup can be restored and that a member who deletes
// their account after the backup stays erased. It creates one member, one backup, one
// database, one bucket and one worker container, and removes all of them again. The
// running database and bucket are only read.
// Usage: node scripts/restore-drill.mjs   (Node 22 or later, about a minute)
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdtempSync, readdirSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const base = 'http://localhost:8088'
const mail = 'http://127.0.0.1:8026'
const root = new URL('..', import.meta.url).pathname
const backups = mkdtempSync(join(tmpdir(), 'alter-drill-'))
const started = Date.now()
const wait = (ms) => new Promise((done) => setTimeout(done, ms))
const ok = (text) => console.log(`ok  ${text}`)

// The drill always means the local stack, whatever this shell is set up for.
const env = { ...process.env, BACKUP_DIR: backups }
for (const name of Object.keys(env)) if (/^(DATABASE_URL|TARGET_|S3_)/.test(name)) delete env[name]

const run = (command, args, options = {}) => execFileSync(command, args, { cwd: root, env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'], ...options })
const sql = (database, query) => run('docker', ['compose', 'exec', '-T', 'db', 'psql', '-X', '-U', 'alter', '-At', '-d', database, '-c', query]).trim()
const refused = (args, extra, pattern) => {
  const r = spawnSync('scripts/restore.sh', args, { cwd: root, env: { ...env, ...extra }, encoding: 'utf8' })
  assert.notEqual(r.status, 0, 'the restore should have been refused')
  assert.match(r.stderr, pattern)
}

let member, database, bucket, worker, deleted

async function call(method, path, token, body) {
  const response = await fetch(base + path, { method, headers: { 'content-type': 'application/json', ...(token && { authorization: `Bearer ${token}` }) }, body: body && JSON.stringify(body) })
  const text = await response.text()
  assert.ok(response.ok, `${method} ${path} answered ${response.status}`)
  return text ? JSON.parse(text) : undefined
}

async function newMember() {
  const email = `drill-${randomBytes(6).toString('hex')}@example.test`
  const password = randomBytes(16).toString('base64url')
  await call('POST', '/auth/v1/signup', undefined, { email, password })
  for (let i = 0; ; i++) {
    assert.ok(i < 40, 'no confirmation email arrived')
    const found = await (await fetch(`${mail}/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`)).json()
    if (found.messages?.length) {
      const message = await (await fetch(`${mail}/api/v1/message/${found.messages[0].ID}`)).json()
      await fetch(message.HTML.match(/href="([^"]+)"/)[1].replaceAll('&amp;', '&'), { redirect: 'manual' })
      break
    }
    await wait(250)
  }
  const { access_token: token } = await call('POST', '/auth/v1/token?grant_type=password', undefined, { email, password })
  await call('GET', '/v1/me', token)
  const subject = JSON.parse(Buffer.from(token.split('.')[1], 'base64url')).sub
  assert.match(subject, /^[0-9a-f-]{36}$/)
  member = { token, subject }
  await call('POST', '/v1/me/eligibility', token, { first_name: 'Drill', birth_date: '1990-01-01' })
  const photo = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64') // one pixel
  const upload = await call('POST', '/v1/me/photo', token, { content_type: 'image/png', size: photo.length })
  assert.equal((await fetch(upload.url, { method: 'PUT', headers: upload.headers, body: photo })).status, 200)
  await call('PUT', '/v1/me/photo', token, { key: upload.key })
  // The API may keep a cleaned copy under another name.
  member.key = sql('alter', `SELECT photo_key FROM profiles WHERE auth_subject = '${subject}'`)
  assert.match(member.key, /^members\/[\w./-]+$/)
}

try {
  await newMember()
  ok('a member signed up and stored a photo')

  process.stdout.write(run('scripts/backup.sh', []))
  const folder = join(backups, readdirSync(backups).find((f) => f.startsWith('alter-')))
  const open = run('find', [backups, '-perm', '+077']).trim()
  assert.equal(open, '', 'part of the backup can be read by others')
  assert.equal(statSync(folder).mode & 0o777, 0o700)
  ok('the backup can be read by its owner only')

  await call('DELETE', '/v1/me', member.token, { confirm: 'DELETE' })
  deleted = true
  for (let i = 0; sql('alter', `SELECT count(*) FROM profiles WHERE auth_subject = '${member.subject}'`) !== '0'; i++) {
    assert.ok(i < 60, 'the running stack did not erase the member')
    await wait(500)
  }
  ok('the member deleted their account after the backup')

  // The destination's addressing style must override the source setting.
  const out = run('scripts/restore.sh', [folder], {
    env: { ...env, S3_URL_STYLE: 'virtual', TARGET_S3_URL_STYLE: 'path' },
  })
  process.stdout.write(out)
  database = out.match(/^New database: (alter_restore_\d{14}) /m)[1]
  bucket = out.match(/^Bucket: (alter-restore-\d{14})$/m)[1]
  ok('every table and file matches the backup')
  assert.match(out, /1 members had come back and are hidden now/)
  assert.equal(sql(database, `SELECT count(*) FROM profiles WHERE auth_subject = '${member.subject}' AND deleted_at IS NOT NULL`), '1')
  ok('the erased member came back with the backup and was hidden at once')

  const at = (name) => ({ TARGET_DATABASE_URL: `postgres://alter:dev-only-db@db:5432/${name}?sslmode=disable` })
  refused([folder, '--database-only'], at(database), /not empty\. Nothing was changed/)
  refused([folder], { TARGET_S3_BUCKET: bucket }, /already holds files/)
  refused([folder, '--overwrite'], {}, /needs TARGET_DATABASE_URL/)
  ok('a database or bucket that is not empty is refused')

  const store = `/data/${bucket}/${member.key}`
  const stored = () => spawnSync('docker', ['compose', 'exec', '-T', 'storage', 'test', '-e', store], { cwd: root }).status === 0
  assert.ok(stored(), 'the photo was not restored')
  worker = `alter-drill-${database.slice(-14)}`
  // Email goes nowhere: the restored queue may hold messages that were already sent.
  run('docker', ['run', '-d', '--name', worker, '--network', 'alter_default', '--memory', '256m', '-e', 'APP_ENV=development',
    '-e', `DATABASE_URL=${at(database).TARGET_DATABASE_URL}`, '-e', 'S3_ENDPOINT=http://storage:9000', '-e', `S3_BUCKET=${bucket}`,
    '-e', 'SUPABASE_ADMIN_URL=http://auth:9999', '-e', 'SMTP_ADDR=127.0.0.1:1', 'alter-api', 'worker'])
  for (let i = 0; sql(database, `SELECT count(*) FROM account_deletions WHERE auth_subject = '${member.subject}' AND completed_at IS NOT NULL`) !== '1'; i++) {
    assert.ok(i < 120, 'the worker did not finish the erasure')
    await wait(500)
  }
  assert.equal(sql(database, `SELECT count(*) FROM profiles WHERE auth_subject = '${member.subject}'`), '0')
  assert.ok(!stored(), 'the photo is still there')
  ok('the worker on the restored database erased their data and photo')

  refused([folder, '--database-only', '--overwrite'], at(database), /still connected/)
  run('docker', ['rm', '-f', worker])
  worker = undefined
  await wait(500)
  run('scripts/restore.sh', [folder, '--database-only', '--overwrite'], { env: { ...env, ...at(database) } })
  ok('--overwrite waits until nothing is connected, then replaces the database')
  console.log(`\nThe drill passed in ${Math.round((Date.now() - started) / 1000)} seconds.`)
} finally {
  // Only what this run created, each name checked against the form it was given.
  const quietly = (...args) => spawnSync('docker', args, { cwd: root })
  if (worker) quietly('rm', '-f', worker)
  if (/^alter_restore_\d{14}$/.test(database ?? '')) sql('alter', `DROP DATABASE IF EXISTS ${database} WITH (FORCE)`)
  if (/^alter-restore-\d{14}$/.test(bucket ?? '')) quietly('compose', 'exec', '-T', 'storage', 'rm', '-rf', `/data/${bucket}`)
  if (member && !deleted) await call('DELETE', '/v1/me', member.token, { confirm: 'DELETE' }).catch(() => console.error('The drill member could not be deleted.'))
  rmSync(backups, { recursive: true, force: true })
}
