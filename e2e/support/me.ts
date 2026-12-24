import { expect, type Page } from '@playwright/test'
import { newestLink } from './mail'
import { signIn, signUp, type Member } from './member'

/** A new member, signed in through the form. Works at any address that reaches the stack. */
export async function enter(page: Page): Promise<Member> {
  const member = await signUp(page)
  await page.request.get(await newestLink(page.request, member.email))
  await signIn(page, member)
  await expect(page).toHaveURL(/\/onboarding/)
  return member
}

/** Saves a picture when SHOTS names a folder. For looking at, never for comparing. */
export async function shot(page: Page, name: string, full = false) {
  if (!process.env.SHOTS) return
  await page.evaluate(() => Promise.allSettled(document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity).map((a) => a.finished)))
  await page.waitForTimeout(500)
  await page.screenshot({ path: `${process.env.SHOTS}/${name}-${page.viewportSize()!.width}.png`, fullPage: full })
}

export async function expectNoSidewaysScroll(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'nothing is wider than the screen').toBeLessThanOrEqual(0)
}

type Call = (method: 'GET' | 'POST' | 'PUT' | 'PATCH', path: string, body?: unknown) => Promise<Record<string, unknown>>

/** The API as this page's member, with the token the page itself uses. */
export async function apiFor(page: Page): Promise<Call> {
  const [request] = await Promise.all([page.waitForRequest((r) => r.url().endsWith('/v1/me') && Boolean(r.headers().authorization)), page.reload()])
  const { authorization } = request.headers()
  return async (method, path, body) => {
    const response = await page.request.fetch(path, { method, headers: { authorization: authorization! }, ...(body !== undefined && { data: body }) })
    expect(response.ok(), `${method} ${path} answered ${response.status()}`).toBe(true)
    return response.status() === 204 ? {} : response.json()
  }
}

/** A real member with a real agent called Pip, a few memories and one search, past onboarding. */
export async function settle(page: Page, place = 'Mississauga, Ontario, Canada'): Promise<Call> {
  await enter(page)
  const api = await apiFor(page)
  await api('POST', '/v1/me/eligibility', { first_name: 'Sam' })
  await api('PATCH', '/v1/me', { area_label: place, timezone: 'America/Toronto', languages: ['English'] })
  await api('POST', '/v1/memories', { category: 'interests', body: 'Enjoys tennis' })
  await api('POST', '/v1/memories', { category: 'availability', body: 'Free on Saturday mornings' })
  await api('POST', '/v1/me/onboarding', { step: 'about' })
  await api('POST', '/v1/me/onboarding', { step: 'criteria' })
  await api('POST', '/v1/me/onboarding', { step: 'voice' })
  await api('PUT', '/v1/agent', { name: 'Pip', avatar_id: 'fold', personality_id: 'dry_wit' })
  await api('POST', '/v1/me/onboarding', { step: 'agent' })
  await api('POST', '/v1/me/onboarding', { step: 'privacy' })
  const { id } = await api('POST', '/v1/intentions', { category: 'sports', objective: 'Find a relaxed tennis partner', topics: ['tennis'] })
  await api('POST', `/v1/intentions/${id}/activate`)
  await api('POST', '/v1/me/onboarding', { step: 'intention' })
  return api
}

/** Recreate an older member's unconfirmed memories for the legacy review flow. */
export async function addLegacyResult(api: Call) {
  const answers: { question: string; choice: string | null }[] = []
  for (;;) {
    const { question } = (await api('POST', '/v1/personality/next', { answers })) as { question: { id: string; choices: { id: string }[] } | null }
    if (!question) break
    answers.push({ question: question.id, choice: question.choices[0]!.id })
  }
  await api('PUT', '/v1/personality', { answers })
}
