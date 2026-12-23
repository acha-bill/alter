import { test as base, type Browser, type BrowserContext, type Page } from '@playwright/test'

/**
 * While the API has no profile service, a new member's profile is stubbed so that the
 * sign-in flow can still be tested against the real auth server. Once GET /v1/me exists
 * (it answers 401 without a token), the real one is used and this does nothing.
 */
async function withProfile(context: BrowserContext, baseURL: string) {
  const probe = await context.request.get(`${baseURL}/v1/me`)
  if (probe.status() !== 404) return
  base.info().annotations.push({ type: 'stub', description: 'GET /v1/me is not implemented yet' })
  await context.route('**/v1/me', (route) =>
    route.fulfill({
      json: {
        id: '00000000-0000-4000-8000-000000000001', email: 'e2e@alter.test', email_verified: true, first_name: '', headline: '', area_label: '', timezone: 'UTC', languages: [],
        photo_url: null, onboarding_step: 'eligibility', discoverable: false, dating_opt_in: false, role: 'member', plan: 'free', test_member: false,
        unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 },
      },
    }),
  )
}

export const test = base.extend<{ newDevice: () => Promise<Page> }>({
  context: async ({ context, baseURL }, use) => {
    await withProfile(context, baseURL!)
    await use(context)
  },
  /** A page in a separate browser profile, like a second phone. */
  newDevice: async ({ browser, baseURL }: { browser: Browser; baseURL?: string }, use) => {
    const contexts: BrowserContext[] = []
    await use(async () => {
      const context = await browser.newContext({ baseURL })
      contexts.push(context)
      await withProfile(context, baseURL!)
      return context.newPage()
    })
    await Promise.all(contexts.map((context) => context.close()))
  },
})
export { expect } from '@playwright/test'
