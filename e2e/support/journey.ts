import type { Browser, BrowserContext, Page, TestInfo, WebSocketRoute } from '@playwright/test'
import { expectAccessible } from './axe'
import { expect } from './fixtures'
import { expectNoSidewaysScroll, shot } from './me'
import { register, type Member } from './member'

/** Somebody made up for one run, with their own browser. */
export type Someone = {
  name: string
  agent: string
  page: Page
  context: BrowserContext
  /** Loses the network, live connection included, and gets it back. */
  offline: (gone: boolean) => Promise<void>
  member?: Member
  deleted?: boolean
}
export type Device = 'phone' | 'desktop'
export type Place = { latitude: number; longitude: number }

const devices = {
  desktop: { viewport: { width: 1440, height: 900 } },
  phone: { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true },
} as const

/** Names are letters only and new every time, so nobody from an earlier run is mistaken for them. */
export function unique(prefix: string): string {
  const letters = crypto.getRandomValues(new Uint8Array(5))
  return prefix + [...letters].map((n) => String.fromCharCode(97 + (n % 26))).join('')
}

/** A spot in the open South Atlantic. Searches reach a few kilometres, so only this run's people are near it. */
export function emptySea(): Place {
  return { latitude: -(12 + Math.random() * 35), longitude: -(2 + Math.random() * 20) }
}

/**
 * `setOffline` leaves open WebSockets connected in Chromium. This passes the real live
 * connection through untouched, so that it can also be cut like the rest of the network.
 */
async function cable(context: BrowserContext): Promise<Someone['offline']> {
  let cut = false
  const open = new Set<() => Promise<void>>()
  await context.routeWebSocket('**/v1/realtime', (near: WebSocketRoute) => {
    if (cut) return void near.close({ code: 3000 })
    const far = near.connectToServer()
    const hangUp = async () => {
      await Promise.all([near.close({ code: 3000 }), far.close({ code: 3000 })])
    }
    open.add(hangUp)
  })
  return async (gone) => {
    cut = gone
    await context.setOffline(gone)
    if (gone) await Promise.all([...open].map((hangUp) => hangUp().catch(() => undefined)))
    if (gone) open.clear()
  }
}

/**
 * The people of one run. Closing deletes every account that is still there, also after a
 * failure, and says so when the stack was replaced while the test ran.
 */
export class Cast {
  private people: Someone[] = []
  private refused = new Set<string>()
  constructor(private browser: Browser, private baseURL: string, private place: Place) {}

  async join(prefix: string, device: Device): Promise<Someone> {
    const context = await this.browser.newContext({ baseURL: this.baseURL, ...devices[device], permissions: ['geolocation'], geolocation: this.place })
    // A test that waits on a dead server looks like a broken product. This tells them apart.
    context.on('requestfailed', (request) => {
      const why = request.failure()?.errorText ?? ''
      if (/CONNECTION_REFUSED|CONNECTION_RESET|EMPTY_RESPONSE/.test(why)) this.refused.add(why)
    })
    context.on('response', (response) => {
      if (response.status() === 502 || response.status() === 504) this.refused.add(`gateway answered ${response.status()}`)
    })
    const offline = await cable(context)
    const page = await context.newPage()
    const someone: Someone = { name: unique(prefix), agent: unique('Pip'), page, context, offline }
    this.people.push(someone)
    return someone
  }

  async close(info: TestInfo) {
    const left: string[] = []
    for (const someone of this.people) {
      if (someone.member && !someone.deleted) await deleteAccount(someone).catch(() => left.push(someone.name))
      await someone.context.close()
    }
    if (left.length) info.annotations.push({ type: 'left behind', description: `These test accounts could not be deleted: ${left.join(', ')}` })
    const refused = [...this.refused].join(', ') || (info.errors.some(({ message }) => /ECONNREFUSED|ECONNRESET|ERR_CONNECTION_REFUSED/.test(message ?? '')) ? 'connection refused' : '')
    if (refused && info.status !== info.expectedStatus) throw new Error(`STACK RESTARTED during this run (${refused}). Run it again before looking for a product fault.`)
  }
}

export const heading = (page: Page, name: string | RegExp) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible({ timeout: 20_000 })
export const tap = (page: Page, name: string | RegExp) => page.getByRole('button', { name }).first().click()

/** A main screen: accessible, and nothing sticks out sideways. */
export async function check(page: Page, name: string) {
  await expectAccessible(page)
  await expectNoSidewaysScroll(page)
  await shot(page, `journey-${name}`)
}

type Story = { interest: string; hears: 'Shareable' | 'Ask me first'; search: string }

/** From the sign-up form to a plan that waits for one last tap, all through the interface. */
export async function meetAgent(someone: Someone, { interest, hears, search }: Story) {
  const { page, name, agent } = someone
  someone.member = await register(page)

  await heading(page, /Let’s find the agent/)
  await tap(page, 'Start')
  await heading(page, 'First, who are you?')
  await page.getByLabel('First name').fill(name)
  await page.getByLabel('Day').fill('24')
  await page.getByLabel('Month').fill('6')
  await page.getByLabel('Year').fill('1991')
  await tap(page, 'Save and continue')

  await heading(page, 'Where are you?')
  await tap(page, 'Add my approximate position')
  await expect(page.getByText('Your approximate position is included')).toBeVisible()
  await tap(page, 'Save and continue')

  await heading(page, 'How do you like to be with people?')
  await tap(page, 'Start the questions')
  await answerQuestions(page)
  await tap(page, 'See my result')
  await expect(page.getByRole('heading', { name: 'Why we say this' })).toBeVisible()
  await tap(page, 'Meet your agent')

  await heading(page, 'Meet your agent')
  await tap(page, /^Choose /)
  await heading(page, 'Choose its look')
  await tap(page, 'Keep this look')
  await heading(page, 'What will you call it?')
  await page.getByLabel('Your agent’s name').fill(agent)
  await tap(page, `Create ${agent}`)

  await heading(page, 'Tell your agent about you')
  await page.getByLabel(/Something else you enjoy/).fill(interest)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('checkbox', { name: interest })).toBeChecked()
  await page.getByRole('checkbox', { name: 'Saturday mornings' }).check()
  await tap(page, 'Save and continue')

  await heading(page, `What may ${agent} say about you?`)
  const level = page.getByRole('group', { name: 'Who may hear this: Interests' }).getByRole('radio', { name: new RegExp(hears) })
  await level.check()
  await expect(page.getByRole('button', { name: 'Keep these settings' })).toBeEnabled()
  await expect(level).toBeChecked()
  await tap(page, 'Keep these settings')

  await heading(page, `What should ${agent} look for first?`)
  await tap(page, /^Sports/)
  await page.getByLabel(new RegExp(`What should ${agent} look for`)).fill(search)
  await tap(page, 'Show me the plan')
  await heading(page, 'Here is the plan')
}

async function answerQuestions(page: Page) {
  const last = page.getByRole('heading', { name: 'That was the last question' })
  const left = page.getByText(/questions? left|Last question/)
  for (let i = 0; i < 15; i++) {
    await expect(last.or(left)).toBeVisible()
    if (await last.isVisible()) return
    const before = await page.getByRole('heading', { level: 1 }).textContent()
    await page.locator('main li button').first().click()
    await expect(page.getByRole('heading', { level: 1 })).not.toHaveText(before!)
  }
  throw new Error('The personality check never reached its last question')
}

/** The last tap of onboarding. From here on the agent is searching. */
export async function sendOut({ page, agent }: Someone) {
  await tap(page, `Send ${agent} out`)
  await heading(page, `${agent} is out in the World`)
  await tap(page, 'Open the World')
  await expect(page).toHaveURL(/\/world$/)
}

export const messagesWith = (page: Page, title: string) => page.getByRole('region', { name: `Messages with ${title}` })

export async function say(page: Page, to: string, words: string) {
  await page.getByLabel(`Message to ${to}`).fill(words)
  await page.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.getByLabel(`Message to ${to}`)).toHaveValue('')
}

/** Through Settings, as a member would. */
export async function deleteAccount(someone: Someone) {
  const { page } = someone
  await page.goto('/settings/delete')
  await page.getByRole('button', { name: 'Delete my account' }).click({ timeout: 10_000 })
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('textbox').fill('DELETE')
  await dialog.getByRole('button', { name: 'Delete everything now' }).click()
  await expect(page).toHaveURL(/\/account-deleted$/)
  await heading(page, 'Your account is deleted')
  someone.deleted = true
}
