import type { Page } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { CODE, enter, expectNoSideScroll, intention, invite, shot } from '../support/discover'
import { expect, test } from '../support/fixtures'
import { settle } from '../support/me'
import { newestLink } from '../support/mail'
import { newMember } from '../support/member'

const title = (page: Page, name: string | RegExp) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
const tap = (page: Page, name: string | RegExp) => page.getByRole('button', { name }).first().click()

async function check(page: Page, name: string) {
  const { width, height } = page.viewportSize()!
  await expectNoSideScroll(page)
  await shot(page, name)
  await expectAccessible(page)
  if (width === 320) return
  await page.setViewportSize({ width: 320, height })
  // The scene moves for a moment after the size changes.
  await expect(() => expectNoSideScroll(page)).toPass({ timeout: 3000 })
  await page.setViewportSize({ width, height })
}

test('share a goal, and someone new sends their agent', async ({ page, newDevice }) => {
  test.setTimeout(150_000)
  const api = await settle(page)
  await api('PATCH', '/v1/me', { first_name: 'Nadia' })
  const { items } = await api('GET', '/v1/intentions') as { items: { id: string }[] }
  await page.goto(`/intentions/${items[0]!.id}`)
  await page.getByRole('link', { name: /Share this goal/ }).click()
  await title(page, 'Share this goal')
  // The goal says it all, so there is nothing to type.
  const preview = page.getByRole('figure', { name: 'A preview of your page' })
  await expect(preview).toContainText('Nadia is looking for a relaxed tennis partner.')
  await expect(page.getByRole('textbox')).toHaveCount(0)
  await check(page, 'share-01-new')

  // A goal with a way to reach somebody can't be public.
  const change = async (goal: string) => {
    await page.getByRole('link', { name: 'Change your goal' }).click()
    await page.getByLabel('What you want').fill(goal)
    await page.getByRole('button', { name: 'Save changes' }).click()
    await page.getByRole('link', { name: /Share this goal/ }).click()
  }
  await change('Find a tennis partner, call 416 555 0199 22')
  await tap(page, 'Create link')
  await expect(page.getByRole('alert').getByText(/Leave addresses, links and contact details out of it/)).toBeVisible()
  await change('Play relaxed tennis with someone in Mississauga')
  await expect(preview).toContainText('Nadia wants to play relaxed tennis with someone in Mississauga.')
  await tap(page, 'Create link')
  await title(page, 'Your link')
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
  await expect(page.getByText('Nobody has sent their agent yet.')).toBeVisible()
  await check(page, 'share-02-link')
  const path = new URL(await page.getByLabel('Your link').innerText()).pathname
  expect(path).toMatch(/^\/meet\/[a-z2-9]{16}$/)

  // The owner sees the page as others do, without the buttons.
  await page.goto(path)
  await expect(page.getByText('This is your link')).toBeVisible()
  await expect(page.getByRole('button', { name: /Let my agent/ })).toHaveCount(0)

  const guest = await newDevice()
  const response = await guest.goto(path)
  // A preview kept by a chat app must not outlive the link.
  expect(await response!.text()).not.toContain('Nadia')
  await expect(guest.locator('meta[name="robots"]')).toHaveAttribute('content', /noindex/)
  await expect(guest.locator('meta[property="og:image"]')).toHaveAttribute('content', /^http.*\/share\.jpg$/)
  await title(guest, 'Nadia wants to play relaxed tennis with someone in Mississauga.')
  await check(guest, 'share-03-page')
  await tap(guest, /^Let my agent talk to Nadia’s/)

  await title(guest, 'Create your account')
  await expect(guest.getByText(/your own agent can go and talk to Nadia’s/)).toBeVisible()
  await expect(guest.getByRole('link', { name: 'Sign in' })).toHaveAttribute('href', '/sign-in?next=%2Finvite')
  const member = newMember()
  await guest.getByLabel('Email').fill(member.email)
  await guest.getByLabel('Password', { exact: true }).fill(member.password)
  await tap(guest, 'Create account')
  await title(guest, 'Check your email')
  await guest.goto(await newestLink(guest.request, member.email))
  await title(guest, 'What should I call you?')
  await expect(guest.getByText(/ready to talk to Nadia’s/)).toBeVisible()
  await guest.getByLabel('First name').fill('Omar')
  await tap(guest, 'Continue')

  // The same goal, filled in and theirs to change. It is on the account, so a reload keeps it.
  await title(guest, 'What are you looking for?')
  await guest.reload()
  await expect(guest.getByLabel('Your goal')).toHaveValue('Play relaxed tennis with someone in Mississauga')
  await expect(guest.getByRole('button', { name: 'Decide later' })).toHaveCount(0)
  await check(guest, 'share-04-goal')
  await tap(guest, 'Next: compatibility')
  await title(guest, 'What makes a good match?')
  await expect(guest.getByText(/I’ll ask Nadia’s agent and compare the two/)).toBeVisible()
  await tap(guest, 'Skip and see my plan')
  await guest.getByLabel('City, province or country').fill('Mississauga')
  await tap(guest, 'Mississauga, Ontario, Canada')
  await expect(guest.getByText('First I’ll talk to Nadia’s agent')).toBeVisible()
  await check(guest, 'share-05-plan')
  await tap(guest, 'Send Pip to Nadia’s agent')
  await title(guest, 'Pip is out in the World')
  await expect(guest.getByText(/I’m on my way to Nadia’s agent/)).toBeVisible()

  // Now they have an account, the link says where they stand.
  await expect(async () => {
    await guest.goto(path)
    await expect(guest.getByRole('link', { name: 'See your introduction to Nadia' })).toBeVisible({ timeout: 3000 })
  }).toPass({ timeout: 40_000 })
  await page.goto('/discoveries?view=incoming')
  await expect(page.getByRole('listitem').filter({ hasText: 'Omar' }).getByText('New. Came through your link')).toBeVisible()
  await page.goto(`/intentions/${items[0]!.id}/share`)
  await expect(page.getByText('1 person has sent their agent. 1 was a good fit and got an introduction.')).toBeVisible()

  await tap(page, 'Turn off link')
  await page.getByRole('dialog').getByRole('button', { name: 'Turn off link' }).click()
  await title(page, 'Share this goal')
  const stranger = await newDevice()
  await stranger.goto(path)
  await title(stranger, 'This link doesn’t work')
  await check(stranger, 'share-06-gone')
})

test('a member whose goal already fits sends it straight away', async ({ page }) => {
  const goal = intention(1, { objective: 'Find people to play badminton with' })
  const world = await enter(page, { intentions: [goal], invite: invite({ matching: { id: goal.id, objective: goal.objective } }) })
  await page.goto(`/meet/${CODE}`)
  await expect(page.getByText('Test member').first()).toBeVisible()
  await tap(page, /^Let my agent talk/)
  await title(page, 'You already have a goal for this')
  await check(page, 'share-10-matching')
  await tap(page, 'Send Milo to Nadia’s agent')
  await expect(page).toHaveURL(`/intentions/${goal.id}`)
  await expect(page.getByText('I’m going to Nadia’s agent first')).toBeVisible()
  await expect(page.getByText('Milo is on the way to Nadia’s agent.')).toBeVisible()
  expect(world.calls.find(({ path }) => path === '/me/invite/send')!.body).toEqual({ intention_id: goal.id, pause: [] })
})

test('a member with another goal running chooses what pauses', async ({ page }) => {
  const busy = intention(1, { objective: 'Practise Spanish', category: 'learning' })
  const world = await enter(page, { intentions: [busy], invite: invite({ running: [{ id: busy.id, objective: busy.objective }] }) })
  await page.goto('/invite')
  await title(page, 'What are you looking for?')
  await check(page, 'share-11-goal')
  await tap(page, 'Next: compatibility')
  await title(page, 'What matters in a match?')
  await tap(page, 'Save and see the plan')
  await expect(page.getByText(/Sending Milo to Nadia’s agent pauses Practise Spanish/)).toBeVisible()
  await check(page, 'share-12-plan')
  await tap(page, 'Keep it running')
  await expect(page).toHaveURL('/intentions')
  expect(busy.status).toBe('active')
  expect(world.calls.some(({ path }) => path === '/me/invite/send')).toBe(false)

  // The draft is still theirs to send, from the same link or from their goals.
  await page.goto('/invite')
  await expect(page).toHaveURL(new RegExp(`/intentions/${world.invite!.intention_id as string}$`))
  await tap(page, 'Pause it and send Milo')
  await expect(page.getByText('I’m going to Nadia’s agent first')).toBeVisible()
  expect(busy.status).toBe('paused')
})

test('a different kind of goal never reaches the owner’s agent', async ({ page }) => {
  const world = await enter(page, { invite: invite() })
  await page.goto('/invite')
  await page.getByLabel('Your goal').fill('I want to date someone kind')
  await tap(page, 'Next: compatibility')
  await title(page, 'This isn’t what Nadia is looking for')
  await check(page, 'share-13-different')
  await tap(page, 'Go back to Nadia’s goal')
  await expect(page.getByLabel('Your goal')).toHaveValue('Find a badminton partner')
  await page.getByLabel('Your goal').fill('I want to date someone kind')
  await tap(page, 'Next: compatibility')
  await tap(page, 'Continue with my own goal')
  await title(page, 'What matters in a match?')
  expect(world.invite).toBeNull()
  await tap(page, 'Save and see the plan')
  await expect(page.getByRole('button', { name: 'Send my agent out' })).toBeVisible()
  await expect(page.getByText('Nadia')).toHaveCount(0)
})

test('looking for something else starts a blank goal', async ({ page }) => {
  const world = await enter(page, { invite: invite() })
  await page.goto(`/meet/${CODE}`)
  await tap(page, 'I’m looking for something else')
  await title(page, 'Who would you like to meet?')
  await expect(page.getByLabel('Tell me in your own words')).toHaveValue('')
  expect(world.invite).toBeNull()
})

for (const [state, heading] of [['paused', 'Nadia has paused this for now'], ['ended', 'Nadia has stopped looking for this']] as const) {
  test(`a link to a goal that is ${state} says so`, async ({ page }) => {
    await enter(page, { invite: invite({ state, text: '' }) })
    await page.goto(`/meet/${CODE}`)
    await title(page, heading)
    await expect(page.getByRole('button', { name: /Let my agent/ })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Set up my own goal' })).toBeVisible()
    await check(page, `share-14-${state}`)
  })
}

test('the World reminds a member with nobody found yet to share', async ({ page }) => {
  await enter(page, { intentions: [intention(1, { progress: { considered: 2, investigating: 0, discoveries: 0 } })] })
  const agent = { id: 'share-card', name: 'Milo', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  await page.route('**/v1/world', route => route.fulfill({ json: { agent, neighbours: [], last_seq: 0, activity: { state: 'exploring', district: 'cafe', intention_id: 'x', text: 'Milo is looking around.' } } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [], last_seq: 0 } }))
  await page.goto('/world')
  const card = page.getByRole('region', { name: 'What Milo is doing' })
  const head = card.locator('button[aria-expanded]')
  if (await head.getAttribute('aria-expanded') === 'false') await head.click()
  await expect(card.getByRole('link', { name: 'Share your goal' })).toHaveAttribute('href', /\/intentions\/.*\/share$/)
})

test('inside another app, the page says to open a browser first', async ({ browser, baseURL }) => {
  const context = await browser.newContext({ baseURL, userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Instagram 350.0' })
  const page = await context.newPage()
  await page.route(`**/v1/links/${CODE}`, route => route.fulfill({ json: { state: 'open', first_name: 'Nadia', agent: { name: 'Fern', avatar_id: 'fold', accent: 'default', accessory: 'none' }, test_member: false, category: 'sports', text: 'is looking for a badminton partner' } }))
  await page.goto(`/meet/${CODE}`)
  await expect(page.getByText('Open this page in your browser first')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Copy the link' })).toBeVisible()
  await context.close()
})
