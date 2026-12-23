import { expect, type Page } from '@playwright/test'
import { expectAccessible } from './axe'
import { enter as signIn, expectNoSideScroll, shot, type World } from './discover'

/**
 * Chats, groups, settings and moderation in memory, on top of the signed-in member from
 * `discover.ts`. Every person is made up. Follows contracts/openapi.yaml.
 */
type Json = Record<string, unknown>
export const uid = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`
export const ME = uid(500)
const minutes = (n: number) => new Date(Date.now() + n * 60_000).toISOString()

const person = (n: number, first_name: string, avatar_id: string, over: Json = {}): Json => ({
  id: uid(n), first_name, age_range: '30 to 35', headline: 'Has just taken up tennis', area_label: 'Mississauga', distance_band: 'Within 10 km', photo_url: null, verified: true, test_member: false,
  agent: { name: `${first_name}’s agent`, avatar_id, accent: 'default', accessory: 'none' }, ...over,
})
export const people = { daniel: person(901, 'Daniel', 'ember', { test_member: true }), priya: person(902, 'Priya', 'quill'), maximiliana: person(903, 'Maximiliana', 'orbit', { headline: null, distance_band: null }) }

export function message(seq: number, sender: string | null, body: string, ago = 60): Json {
  return { seq, id: uid(10_000 + seq), client_id: uid(20_000 + seq), sender_id: sender, body, created_at: minutes(-ago) }
}
export function chat(n: number, over: Json = {}): Json {
  return {
    id: uid(n), kind: 'direct', title: 'Daniel', context: 'You both started tennis this year and are free on Saturday mornings.', members: [people.daniel], connection_id: uid(n + 1000), group_id: null,
    can_send: true, closed_text: null, agent_access: false, agents_reading: [], unread: 0, last_read_seq: 0, last_message: null, updated_at: minutes(-5), ...over,
  }
}
export function plan(n: number, conversation: Json, over: Json = {}): Json {
  return { id: uid(n), conversation_id: conversation.id, proposed_by: uid(901), title: 'Tennis for beginners', place: 'A sports centre: Lorne Park', starts_at: minutes(60 * 26), state: 'proposed', responses: [{ profile_id: uid(901), response: 'yes' }], my_feedback: null, ...over }
}
export function group(n: number, over: Json = {}): Json {
  return { id: uid(n), name: 'Sunday runners', purpose: 'An easy run every Sunday morning, then coffee.', category: 'sports', cadence: 'weekly', target_size: 6, state: 'forming', my_state: 'joined', is_owner: true, joined_count: 1, pending_count: 2, members: [], conversation_id: null, ...over }
}
export function reminder(n: number, over: Json = {}): Json {
  return { id: uid(n), connection_id: null, body: 'Book the court', due_at: minutes(60 * 24 * 3), sent: false, ...over }
}
export function report(n: number, over: Json = {}): Json {
  return { id: uid(n), reason: 'harassment', details: 'Kept writing after I asked them to stop.', state: 'open', subject: people.priya, subject_suspended: false, previous_reports: 1, created_at: minutes(-90), actions: [], ...over }
}

export type Related = World & {
  chats: Json[]; messages: Record<string, Json[]>; plans: Json[]; groups: Json[]; connections: Json[]; blocks: Json[]; reports: Json[]; notifications: Json[]; ideas: Json[]; reminders: Json[]
  preferences: Json; billing: Json
  /** The message is stored but its answer never reaches the browser, as many times as this says. */
  loseAnswers: number
  /** The account is deleted, so every further request is refused. */
  gone?: boolean
}

export const connectionTo = (n: number, who: Json, conversation = uid(1)): Json => ({ id: uid(n), person: who, category: 'sports', summary: 'You both started tennis this year.', connected_at: minutes(-9000), conversation_id: conversation })

export async function enter(page: Page, start: Partial<Omit<Related, 'calls' | 'push'>> = {}): Promise<Related> {
  const world = Object.assign(await signIn(page), {
    chats: [], messages: {}, plans: [], groups: [], connections: [], blocks: [], reports: [], notifications: [], ideas: [], reminders: [], loseAnswers: 0,
    preferences: { email_enabled: false, email_mode: 'summary', muted_kinds: [], quiet_start: null, quiet_end: null, hide_content: true },
    billing: {
      plan: 'free', enabled: false, status: 'none', price: { amount: 999, currency: 'CAD', interval: 'month' }, renews_at: null, cancels_at_period_end: false,
      usage: { intentions: { used: 1, limit: 1, resets_at: null }, discoveries: { used: 1, limit: 3, resets_at: '2027-01-01T00:00:00Z' }, messages: { used: 12, limit: 100, resets_at: '2027-01-01T00:00:00Z' }, investigations: { used: 0, limit: 10, resets_at: '2027-01-01T00:00:00Z' } },
    },
  }) as Related
  const { me, ...rest } = start
  Object.assign(world.me, me)
  Object.assign(world, rest)
  await page.route('**/v1/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname.replace('/v1', '')
    const method = request.method()
    const body = (request.postData() ? request.postDataJSON() : null) as Json
    if (url.pathname.startsWith('/auth/') || world.fail.has(`${method} ${path}`)) return route.fallback()
    if (world.gone) return route.fulfill({ status: 401, json: { error: { code: 'unauthenticated', message: 'Sign in to continue.' } } })
    const answer = respond(world, method, path, url.searchParams, body)
    if (!answer) return route.fallback()
    world.calls.push({ method, path, body })
    if (method === 'POST' && path.endsWith('/messages') && world.loseAnswers-- > 0) return route.abort('connectionreset')
    // Time for the page to react to the event first.
    if (world.gone) await new Promise((resolve) => setTimeout(resolve, 400))
    return route.fulfill(answer.status === 204 ? { status: 204 } : answer)
  })
  return world
}

type Answer = { status: number; json?: unknown }
const ok = (json: unknown): Answer => ({ status: 200, json })
const done: Answer = { status: 204 }
const problem = (status: number, code: string, text: string): Answer => ({ status, json: { error: { code, message: text } } })
const missing = problem(404, 'not_found', 'We could not find that.')

function respond(world: Related, method: string, path: string, query: URLSearchParams, body: Json): Answer | null {
  const [, root, key, action] = path.split('/')
  switch (`${method} /${root}`) {
    case 'GET /connections': return key ? ok(world.connections.find((c) => c.id === key) ?? connectionTo(1, people.daniel)) : ok({ items: world.connections })
    case 'DELETE /connections':
      for (const item of world.chats) if (item.connection_id === key) Object.assign(item, { can_send: false, closed_text: 'This conversation is closed. You can still read it, but new messages cannot be sent.' })
      world.connections = world.connections.filter((c) => c.id !== key)
      return done
    case 'GET /reminders': return ok({ items: world.reminders })
    case 'POST /reminders': {
      const made = reminder(9000 + world.reminders.length, body)
      world.reminders.push(made)
      return { status: 201, json: made }
    }
    case 'DELETE /reminders':
      if (!world.reminders.some((r) => r.id === key)) return missing
      world.reminders = world.reminders.filter((r) => r.id !== key)
      return done
    case 'GET /billing': return ok(world.billing)
    case 'POST /billing': return world.billing.enabled ? ok({ url: '/billing?checkout=cancelled' }) : problem(503, 'billing_disabled', 'Premium cannot be bought here yet. Everything on the Free plan keeps working.')
    case 'GET /blocks': return ok({ items: world.blocks })
    case 'POST /blocks': world.blocks.push(people.daniel); for (const item of world.chats) item.can_send = false; return done
    case 'DELETE /blocks': world.blocks = world.blocks.filter((p) => p.id !== key); return done
    case 'POST /reports': return { status: 201, json: { id: uid(777) } }
    case 'POST /unsubscribe': return key === 'good' ? done : missing
    case 'DELETE /me':
      if (key === 'photo') return done
      // As the real API does: the session is over before the answer arrives.
      world.gone = true
      world.push('me.updated')
      return { status: 202, json: {} }
    case 'POST /agent': return null
  }
  if (path === '/me/export') return ok({ profile: world.me })
  if (root === 'conversations') return conversations(world, method, key, action, query, body)
  if (root === 'activities' && method !== 'GET') {
    const found = world.plans.find((p) => p.id === key)!
    if (body.cancel) found.state = 'cancelled'
    if (body.feedback) found.my_feedback = body.feedback
    if (body.response) {
      found.responses = [...(found.responses as Json[]).filter((r) => r.profile_id !== ME), { profile_id: ME, response: body.response }]
      found.state = (found.responses as Json[]).filter((r) => r.response === 'yes').length > 1 ? 'confirmed' : 'proposed'
    }
    return ok(found)
  }
  if (root === 'groups') return groups(world, method, key, action, body)
  if (root === 'notifications') {
    if (key === 'preferences') return ok(method === 'PUT' ? Object.assign(world.preferences, body) : world.preferences)
    if (key === 'read') { for (const n of world.notifications) if (body.all || (body.ids as string[]).includes(n.id as string)) n.read = true; return done }
    return ok({ items: world.notifications, next_cursor: null, unread: world.notifications.filter((n) => !n.read).length })
  }
  if (root === 'moderation') {
    if (world.me.role !== 'moderator') return missing
    if (method === 'GET') return ok({ items: world.reports.filter((r) => r.state === (query.get('state') ?? 'open')) })
    const found = world.reports.find((r) => r.id === action)!
    ;(found.actions as Json[]).push({ action: body.action, note: body.note, moderator: 'Sam', created_at: minutes(0) })
    found.state = body.action === 'review' ? 'reviewing' : body.action === 'dismiss' ? 'dismissed' : 'actioned'
    if (body.action === 'suspend') found.subject_suspended = true
    return ok(found)
  }
  return null
}

function conversations(world: Related, method: string, key: string | undefined, action: string | undefined, query: URLSearchParams, body: Json): Answer {
  const view = (item: Json) => ({ ...item, last_message: world.messages[item.id as string]?.at(-1) ?? null })
  if (!key) return ok({ items: world.chats.map(view) })
  const found = world.chats.find((item) => item.id === key)
  if (!found) return missing
  const all = (world.messages[key] ??= [])
  if (!action) return ok(view(method === 'PATCH' ? Object.assign(found, body, body.last_read_seq ? { unread: 0 } : { agents_reading: body.agent_access ? [ME] : [] }) : found))
  if (action === 'suggestions') return ok({ items: world.ideas })
  if (action === 'activities') {
    if (method === 'GET') return ok({ items: world.plans.filter((p) => p.conversation_id === key) })
    const made = plan(8000 + world.plans.length, found, { ...body, proposed_by: ME, responses: [{ profile_id: ME, response: 'yes' }] })
    world.plans.push(made)
    return { status: 201, json: made }
  }
  if (method === 'GET') {
    const limit = Number(query.get('limit') ?? 40)
    const after = query.get('after'), before = query.get('before')
    const range = after ? all.filter((m) => (m.seq as number) > Number(after)) : all.filter((m) => !before || (m.seq as number) < Number(before))
    return ok({ items: after ? range.slice(0, limit) : range.slice(-limit), has_more: range.length > limit })
  }
  if (!found.can_send) return problem(409, 'conversation_closed', 'This conversation is closed. You can still read it, but new messages cannot be sent.')
  const same = all.find((m) => m.client_id === body.client_id)
  if (same) return ok(same)
  const made = { ...message(((all.at(-1)?.seq as number) ?? 0) + 1, ME, body.body as string, 0), client_id: body.client_id }
  all.push(made)
  return { status: 201, json: made }
}

function groups(world: Related, method: string, key: string | undefined, action: string | undefined, body: Json): Answer {
  if (!key && method === 'GET') return ok({ items: world.groups })
  if (!key) {
    const made = group(7000 + world.groups.length, { name: body.name, purpose: body.purpose, category: body.category, cadence: body.cadence, target_size: body.target_size, pending_count: (body.invite_connection_ids as string[]).length })
    world.groups.push(made)
    return { status: 201, json: made }
  }
  const found = world.groups.find((g) => g.id === key)
  if (!found) return missing
  if (action === 'invitations') found.pending_count = (found.pending_count as number) + (body.connection_ids as string[]).length
  if (action === 'join') Object.assign(found, { my_state: 'joined', joined_count: (found.joined_count as number) + 1, state: (found.joined_count as number) >= 2 ? 'active' : 'forming' })
  if (action === 'decline') found.my_state = 'declined'
  if (action === 'leave') found.my_state = 'left'
  if (action === 'close') found.state = 'closed'
  return ok(found)
}

/** Sideways scrolling, a picture and accessibility, for the screen as it is now. */
export async function check(page: Page, name: string) {
  await expectNoSideScroll(page)
  await shot(page, name)
  await expectAccessible(page)
}
export const sent = (world: Related, method: string, path: string | RegExp) => world.calls.filter((c) => c.method === method && (typeof path === 'string' ? c.path === path : path.test(c.path))).map((c) => c.body)
export { expect }
