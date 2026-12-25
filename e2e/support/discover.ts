import { expect, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'

/**
 * A small in-memory API for the intentions and discoveries screens. Every person in it is
 * made up. It follows contracts/openapi.yaml and the rules in the Go services.
 */
type Json = Record<string, unknown>
const read = (name: string) => JSON.parse(readFileSync(new URL(`../../apps/api/catalog/${name}.json`, import.meta.url), 'utf8')) as Record<string, Json[]>

const categories = read('categories').categories!.map((c) => ({ id: c.id, label: c.label, description: c.description, examples: c.examples, district: c.district_id, sensitive: c.sensitive, notice: c.notice ?? null }))
const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()

export function intention(n: number, over: Json = {}): Json {
  return {
    id: id(n), category: 'sports', objective: 'Find a beginner tennis partner', description: '', mode: 'one_to_one', group_size: null, topics: ['tennis'], level: 'beginner', remote_ok: false,
    max_distance_km: 25, availability: ['sat_morning'], requirements: [], preferences: [{ label: 'Plays for fun', topic: null }], exclusions: [], recurrence: 'recurring', autonomy: null, expires_at: null,
    status: 'active', status_reason: null, last_explored_at: ago(200), created_at: ago(3000),
    progress: { considered: 4, investigating: 1, discoveries: 1, note: 'Most people looking for this are free at other times. More times would help.' }, ...over,
  }
}

const people = [
  { id: id(901), first_name: 'Daniel', age_range: '30 to 35', headline: 'Engineering manager who has just taken up tennis', area_label: 'Mississauga', distance_band: 'Within 10 km', photo_url: null, verified: true, test_member: true, agent: { name: 'Luna', avatar_id: 'ember', accent: 'ember-candlelight', accessory: 'none' } },
  { id: id(902), first_name: 'Priya', age_range: '25 to 30', headline: 'Illustrator', area_label: 'Toronto', distance_band: 'Within 25 km', photo_url: null, verified: true, test_member: false, agent: { name: 'Bramble', avatar_id: 'quill', accent: 'default', accessory: 'none' } },
  { id: id(903), first_name: 'Maximiliana', age_range: null, headline: null, area_label: 'Niagara-on-the-Lake', distance_band: null, photo_url: null, verified: false, test_member: true, agent: { name: 'Bartholomew the Second', avatar_id: 'orbit', accent: 'default', accessory: 'none' } },
]

export function discovery(n: number, person = 0, over: Json = {}): Json {
  return {
    id: id(n), kind: 'intentional', direction: 'outgoing', category: 'sports', status: 'new', headline: 'A relaxed beginner who is free on Saturday mornings', person: people[person], intention_id: id(1), created_at: ago(90),
    message: 'You asked me for a beginner to play tennis with. I spoke to Luna, who works for Daniel. Daniel is a beginner too and is free on Saturday mornings. Daniel does live a little farther away than you wanted.\n\nWould you like me to ask for an introduction?',
    reasons: [{ label: 'Started playing tennis this year', certainty: 'confirmed' }, { label: 'Free on Saturday mornings', certainty: 'confirmed' }, { label: 'Prefers casual games to competition', certainty: 'inferred' }],
    open_questions: ['Whether Daniel would like to play every week'],
    mismatches: ['You prefer “Has a car”. Their agent says: Travels by train'],
    checks: [{ key: 'topic', label: 'You are both looking for tennis', state: 'met' }, { key: 'car', label: 'Has a car', state: 'unmet' }, { key: 'weekly', label: 'Plays every week', state: 'unknown' }],
    exchange: [], follow_ups: [],
    my_decision: 'pending', conversation_id: null, next_step: 'Ask for an introduction and a chat opens only if Daniel also says yes. Pass and Daniel won’t be told.', ...over,
  }
}

/** A shared goal the member said yes to. */
export function invite(over: Json = {}): Json {
  return {
    state: 'open', first_name: 'Nadia', agent: { name: 'Fern', avatar_id: 'fold', accent: 'default', accessory: 'none' }, test_member: true, category: 'sports', text: 'is looking for a badminton partner', code: CODE,
    draft: { category: 'sports', objective: 'Find a badminton partner', topics: ['badminton'], remote_ok: false, preferences: [] }, intention_id: null, matching: null, running: [], ...over,
  }
}
export const CODE = 'abcdefghjkmnpqrs'

export type World = { me: Json; agent: Json; intentions: Json[]; discoveries: Json[]; capacity: number; events: Json[]; allowance: Json; invite: Json | null; relation: Json; fail: Set<string>; calls: { method: string; path: string; body: Json | null }[]; push: (type: string, payload?: Json) => void }

const problem = (status: number, code: string, message: string, extra: Json = {}) => ({ status, json: { error: { code, message, ...extra } } })
const viewOf = (d: Json) => (['passed', 'connected', 'closed'].includes(d.status as string) ? 'history' : d.status === 'saved' ? 'saved' : d.direction === 'incoming' ? 'incoming' : 'new')

/** Signs in without the auth server and answers every API request from `world`. */
export async function enter(page: Page, start: Partial<Omit<World, 'calls' | 'push'>> = {}): Promise<World> {
  const sockets: { send: (message: string) => void }[] = []
  const world: World = {
    me: {
      id: id(500), email: 'sam@alter.test', email_verified: true, first_name: 'Sam', headline: '', area_label: 'Mississauga, Ontario, Canada', has_location: true, timezone: 'UTC', languages: ['en'], photo_url: null, onboarding_step: 'done', discoverable: true,
      dating_opt_in: false, role: 'member', plan: 'free', test_member: false, unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 },
    },
    agent: { id: id(501), name: 'Milo', avatar_id: 'moss', personality_id: 'warm', accent: 'default', accessory: 'none', home_theme: 'default', autonomy: 'balanced', paused: false },
    intentions: [], discoveries: [], capacity: 1, events: [], allowance: { used: 5, limit: null, resets_at: null }, invite: null, relation: { relation: 'new', conversation_id: null, discovery_id: null, intention_id: null }, fail: new Set(), ...start,
    calls: [], push: (type, payload = {}) => sockets.forEach((socket) => socket.send(JSON.stringify({ type, payload }))),
  }
  const payload = Buffer.from(JSON.stringify({ sub: id(500), exp: Math.floor(Date.now() / 1000) + 86_400 })).toString('base64url')
  const session = { access_token: `e30.${payload}.x`, refresh_token: 'none', token_type: 'bearer', expires_in: 86_400, expires_at: Math.floor(Date.now() / 1000) + 86_400, user: { id: id(500), email: 'sam@alter.test', aud: 'authenticated', app_metadata: {}, user_metadata: {}, created_at: ago(9999) } }
  await page.addInitScript((value) => window.localStorage.setItem('alter.session', value), JSON.stringify(session))
  await page.routeWebSocket('**/v1/realtime', (socket) => {
    sockets.push(socket)
    socket.onMessage(() => socket.send(JSON.stringify({ type: 'ready', payload: {} })))
  })
  await page.route('**/auth/v1/**', (route) => route.fulfill({ status: 200, json: {} }))
  await page.route('**/v1/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    if (url.pathname.startsWith('/auth/')) return route.fallback()
    const method = request.method()
    const path = url.pathname.replace('/v1', '')
    const body = (request.postData() ? request.postDataJSON() : null) as Json | null
    world.calls.push({ method, path, body })
    if (world.fail.has(`${method} ${path}`)) return route.fulfill(problem(503, 'unavailable', 'Say Hi For Me isn’t responding. Please try again in a moment.'))
    const answer = respond(world, method, path, url.searchParams, body)
    return route.fulfill('json' in answer || 'status' in answer ? (answer as { status: number; json: Json }) : { json: answer })
  })
  return world
}

function respond(world: World, method: string, path: string, query: URLSearchParams, body: Json | null): Json {
  const [, root, key, action] = path.split('/')
  const ok = (json: unknown): Json => ({ status: 200, json })
  const missing = problem(404, 'not_found', 'We could not find that.')
  if (root === 'me' && key === 'invite') return invitation(world, method, action, body, ok)
  if (root === 'links') {
    if (key !== CODE || !world.invite) return problem(404, 'not_found', 'This link doesn’t work. It may have been turned off.')
    const { state, first_name, agent, test_member, category, text } = world.invite
    return ok(action === 'you' ? world.relation : { state, first_name, agent, test_member, category, text })
  }
  switch (`${method} /${root}`) {
    case 'GET /world': return key === 'conversations' && !action
      ? ok({ items: [], next_cursor: null, counts: { all: 0, pending: 0, introductions: 0, chats: 0, checks: 0 } })
      : missing
    case 'GET /me': return ok(world.me)
    case 'PATCH /me': return ok(Object.assign(world.me, body))
    case 'GET /agent': return ok(world.agent)
    case 'GET /catalog': return ok({ personality_check: {}, personalities: read('personalities').personalities, avatars: [], categories, districts: [] })
    case 'GET /disclosure': return ok({ shared: ['Started playing tennis this year', 'Free on Saturday mornings'], used_for_matching: ['Prefers small groups'], asked_first: ['Works in software'], never: ['Is looking for a new job'] })
    case 'GET /billing': return ok({ plan: 'free', enabled: false, price: { amount: 999, currency: 'cad', interval: 'month' }, renews_at: null, cancels_at_period_end: false, usage: { intentions: { used: 1, limit: 1, resets_at: null }, discoveries: world.allowance, messages: { used: 0, limit: 100, resets_at: null }, investigations: { used: 3, limit: 10, resets_at: null } } })
    case 'GET /discovery-controls': return ok({ serendipity_enabled: true, serendipity_categories: [], excluded_categories: [], excluded_topics: [], max_distance_km: 25, frequency: 'weekly' })
    case 'PUT /discovery-controls': return ok(body)
    case 'POST /reports': return { status: 201, json: { id: id(777) } }
  }
  if (root === 'intentions') return intentions(world, method, key, action, body, ok, missing)
  if (root === 'discoveries') return discoveries(world, method, key, action, query, body, ok, missing)
  return missing
}

type Ok = (json: unknown) => Json

function invitation(world: World, method: string, action: string | undefined, body: Json | null, ok: Ok): Json {
  const saved = world.invite
  if (action === 'send') {
    for (const goal of world.intentions) if ((body!.pause as string[]).includes(goal.id as string)) goal.status = 'paused'
    const goal = world.intentions.find((i) => i.id === body!.intention_id)!
    world.invite = null
    return ok(Object.assign(goal, { status: 'active', invite: { first_name: saved!.first_name, state: 'talking', discovery_id: null } }))
  }
  if (method === 'PATCH') {
    saved!.intention_id = body!.intention_id
    world.intentions.find((i) => i.id === body!.intention_id)!.invite = { first_name: saved!.first_name, state: 'saved', discovery_id: null }
  }
  if (method === 'DELETE') {
    world.invite = null
    for (const goal of world.intentions) goal.invite = null
  }
  return ok({ invite: world.invite, you: method === 'PUT' ? world.relation : null })
}

function intentions(world: World, method: string, key: string | undefined, action: string | undefined, body: Json | null, ok: Ok, missing: Json): Json {
  const active = () => world.intentions.filter((i) => i.status === 'active').length
  const capacity = () => ({ used: active(), limit: world.capacity, resets_at: null })
  if (!key && method === 'GET') return ok({ items: world.intentions, capacity: capacity() })
  if (!key) {
    const made = intention(100 + world.intentions.length, { topics: [], level: null, availability: [], preferences: [], recurrence: 'one_time', ...body, status: 'draft', last_explored_at: null, progress: { considered: 0, investigating: 0, discoveries: 0 } })
    world.intentions.push(made)
    return { status: 201, json: made }
  }
  if (key === 'questions') return ok({ items: ['What does a good weekend look like?'] })
  if (key === 'parse') {
    const prior = (body!.draft ?? {}) as Json
    const text = body!.text as string
    const sport = text.match(/tennis|badminton/i)?.[0].toLowerCase()
    const clarified = text === 'It’s for friendship' ? 'friendship' : text === 'It’s for learning' ? 'learning' : undefined
    const draft: Json = { ...prior, category: clarified ?? prior.category ?? (/date|relationship/i.test(text) ? 'dating' : sport ? 'sports' : '') }
    if (!draft.category) return ok({ draft: { ...draft, objective: text }, understood: false, question: { field: 'category', text: 'What is this mainly for?', choices: [{ label: 'Friendship', value: 'It’s for friendship' }, { label: 'Learning', value: 'It’s for learning' }] } })
    if (!draft.objective) return ok({ draft: { ...draft, objective: text, topics: sport ? [sport] : [] }, understood: true, question: { field: 'level', text: 'What level should the other person be?', choices: ['Beginner', 'Intermediate', 'Advanced', 'Any level'].map((label) => ({ label, value: label })) } })
    if (!draft.level) return ok({ draft: { ...draft, level: /beginner/i.test(text) ? 'beginner' : 'any' }, understood: true, question: { field: 'availability', text: 'When are you usually free?', choices: [{ label: 'Weekday mornings', value: 'Weekday mornings' }] } })
    return ok({ draft, understood: true, question: null })
  }
  const found = world.intentions.find((i) => i.id === key)
  if (!found) return missing
  if (method === 'PATCH') return ok(Object.assign(found, body))
  if (action === 'history') return ok({ events: world.events, discoveries: world.discoveries.filter((d) => d.intention_id === key) })
  if (!action) return ok(found)
  if (action === 'activate' || action === 'resume') {
    if (active() >= world.capacity) return problem(402, 'limit_reached', 'Your free plan covers one active intention. Pause it to start another.', { allowance: capacity() })
    Object.assign(found, { status: 'active' })
  } else Object.assign(found, { status: { pause: 'paused', complete: 'completed', cancel: 'cancelled' }[action] })
  return ok(found)
}

function discoveries(world: World, method: string, key: string | undefined, action: string | undefined, query: URLSearchParams, body: Json | null, ok: Ok, missing: Json): Json {
  if (!key) {
    const counts = { new: 0, incoming: 0, saved: 0, history: 0 }
    for (const d of world.discoveries) counts[viewOf(d)]++
    return ok({ items: world.discoveries.filter((d) => viewOf(d) === (query.get('view') ?? 'new')), next_cursor: null, counts, allowance: world.allowance })
  }
  const found = world.discoveries.find((d) => d.id === key)
  if (!found) return missing
  if (!action) {
    if (method === 'GET' && found.status === 'new') found.status = 'seen'
    return ok(found)
  }
  const name = (found.person as Json).first_name as string
  switch (action) {
    case 'feedback': return { status: 204 }
    case 'questions':
      ;(found.follow_ups as Json[]).push({ from: 'mine', kind: 'question', body: body!.question, certainty: 'unknown', created_at: ago(0) })
      return ok(Object.assign(found, { status: 'investigating', next_step: 'I’ve passed on your question. I’ll tell you when there is an answer. You can also decide now.' }))
    case 'save': return ok(Object.assign(found, { status: 'saved' }))
    case 'unsave': return ok(Object.assign(found, { status: 'seen' }))
    case 'pass': return ok(Object.assign(found, { status: 'passed', my_decision: 'declined', next_step: `You passed. ${name} won’t be told. You can undo this for a few minutes.` }))
    case 'undo_pass': return ok(Object.assign(found, { status: 'seen', my_decision: 'pending' }))
    case 'accept': return ok(Object.assign(found, { status: 'accepted', my_decision: 'accepted', next_step: `You said yes. If ${name} says yes too, a chat opens and I’ll tell you. You can still change your mind.` }))
    case 'withdraw': return ok(Object.assign(found, { status: 'closed', my_decision: 'withdrawn' }))
  }
  return missing
}

/** Nothing may stick out sideways, at any width. */
export async function expectNoSideScroll(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
}

/** Saves a full-page picture when SHOTS names a folder. */
export async function shot(page: Page, name: string) {
  if (!process.env.SHOTS) return
  await page.evaluate(() => Promise.allSettled(document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity).map((a) => a.finished)))
  await page.waitForLoadState('networkidle')
  await page.screenshot({ path: `${process.env.SHOTS}/${name}-${page.viewportSize()!.width}.png`, fullPage: true })
}
