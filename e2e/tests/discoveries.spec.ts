import type { Page } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { discovery, enter, expectNoSideScroll, intention, shot } from '../support/discover'
import { expect, test } from '../support/fixtures'
import { enter as signUpAndIn } from '../support/me'

async function check(page: Page, name: string) {
  await expectNoSideScroll(page)
  await shot(page, name)
  await expectAccessible(page)
}
const at = (d: Record<string, unknown>) => `/discoveries/${d.id as string}`

test('a seen introduction links to the ongoing intention', async ({ page }) => {
  await enter(page, { intentions: [intention(1)], discoveries: [discovery(10, 0, { status: 'seen' })] })
  await page.goto('/discoveries')
  await expect(page.getByRole('tab', { name: 'For you 1' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByText(/You’ve opened this introduction/)).toBeVisible()
  await expect(page.getByRole('link', { name: 'See your active intention' })).toHaveAttribute('href', /intentions\//)
})

test('a search waiting for input links to the existing request', async ({ page }) => {
  const search = intention(1, { status: 'needs_input' })
  await enter(page, { intentions: [search], discoveries: [] })
  await page.goto('/discoveries')
  await expect(page.getByRole('link', { name: 'Review the search' })).toHaveAttribute('href', `/intentions/${search.id}`)
})

test('four views with counts, and the way back to each', async ({ page }) => {
  const incoming = discovery(12, 1, { direction: 'incoming', category: 'creative_collaboration', headline: 'An illustrator who wants to make a children’s book' })
  await enter(page, {
    intentions: [intention(1)],
    discoveries: [discovery(10), discovery(11, 2, { status: 'accepted', category: 'mentorship', headline: 'Someone who changed careers into data work and enjoys explaining it' }), incoming, discovery(13, 1, { status: 'closed' }), discovery(14, 0, { status: 'connected' })],
  })
  await page.goto('/discoveries')
  await expect(page.getByRole('tab', { name: 'For you 2' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByText('Milo keeps looking as you go about your day.')).toBeVisible()
  await expect(page.getByText(/your plan includes this month|next scheduled search/i)).toHaveCount(0)
  await expect(page.getByText('Test member').first()).toBeVisible()
  await check(page, 'discoveries-new')
  await page.getByRole('tab', { name: 'For you 2' }).focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByText('New. Their agent found you')).toBeVisible()
  await check(page, 'discoveries-incoming')
  await page.getByRole('link', { name: /Read why and decide/ }).click()
  await expect(page.getByText('Bramble found you. I did not go looking for this one.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Accept the introduction' })).toBeVisible()
  await check(page, 'discovery-incoming')
  await page.goBack()
  await expect(page.getByRole('tab', { name: /Incoming/ })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('tab', { name: 'Saved' }).click()
  await expect(page.getByRole('heading', { name: 'Nothing saved' })).toBeVisible()
  await check(page, 'discoveries-saved-empty')
  await page.getByRole('tab', { name: 'History 2' }).click()
  await expect(page.getByText('Not going ahead')).toBeVisible()
  await check(page, 'discoveries-history')
})

test('ask a question and see the answer without disclosing agent dialogue, say yes, and meet', async ({ page }) => {
  const privateLine = crypto.randomUUID()
  const one = discovery(10, 0, {
    // A stale response might still include automated dialogue alongside follow-ups.
    exchange: [{ from: 'theirs', kind: 'answer', body: privateLine, certainty: 'confirmed', created_at: new Date().toISOString() }],
  })
  const world = await enter(page, { discoveries: [one] })
  await page.goto(at(one))
  await expect(page.getByRole('heading', { level: 1, name: one.headline as string })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'A guess' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'What does not fit' })).toBeVisible()
  await expect(page.getByText(privateLine)).toHaveCount(0)
  await check(page, 'discovery')

  await page.getByRole('button', { name: /^Write this question/ }).click()
  await expect(page.getByLabel('Ask Luna a question')).toHaveValue('Can you tell me whether Daniel would like to play every week?')
  await page.getByRole('button', { name: 'Send this question' }).click()
  await expect(page.getByText('Waiting for Luna to answer.')).toBeVisible()
  await check(page, 'discovery-asked')
  ;(one.follow_ups as unknown[]).push({ from: 'theirs', kind: 'answer', body: 'Yes, every week if the weather allows.', certainty: 'confirmed', created_at: new Date().toISOString() })
  one.status = 'seen'
  world.push('discovery.updated', { id: one.id })
  await expect(page.getByText('Luna answered your question.')).toBeVisible()
  await expect(page.getByText('Yes, every week if the weather allows.')).toBeVisible()
  await expect(page.getByText(privateLine)).toHaveCount(0)

  await page.getByRole('button', { name: 'Ask for an introduction' }).click()
  await expect(page.getByRole('heading', { name: 'You said yes' })).toBeVisible()
  await check(page, 'discovery-waiting')
  Object.assign(one, { status: 'connected', conversation_id: '00000000-0000-4000-8000-000000000333' })
  world.push('discovery.updated', { id: one.id })
  await expect(page.getByRole('heading', { name: 'You and Daniel both said yes' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Open the chat with Daniel' })).toHaveAttribute('href', '/chats/00000000-0000-4000-8000-000000000333')
  await check(page, 'discovery-connected')
})

test('save, pass, undo and feedback', async ({ page }) => {
  const one = discovery(10)
  const world = await enter(page, { discoveries: [one] })
  await page.goto(at(one))
  await page.getByRole('button', { name: 'Save for later' }).click()
  await expect(page.getByRole('button', { name: 'Remove from Saved' })).toBeVisible()
  await page.getByRole('button', { name: 'Pass', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'You passed' })).toBeVisible()
  await check(page, 'discovery-passed')
  await page.getByRole('checkbox', { name: 'Too far away' }).check()
  await page.getByRole('button', { name: 'Save this for next time' }).click()
  await expect(page.getByText('It is a private memory now')).toBeVisible()
  expect(world.calls.find(({ path }) => path.endsWith('/feedback'))?.body).toEqual({ reasons: ['too_far'] })
  await page.getByRole('button', { name: 'Undo the pass' }).click()
  await expect(page.getByRole('button', { name: 'Ask for an introduction' })).toBeVisible()
})

test('withdrawing and a closed introduction never say who or why', async ({ page }) => {
  const one = discovery(10, 0, { status: 'accepted', my_decision: 'accepted' })
  const world = await enter(page, { discoveries: [one] })
  await page.goto(at(one))
  await page.getByRole('button', { name: 'Withdraw from this introduction' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Withdraw' }).click()
  await expect(page.getByRole('heading', { name: 'This introduction is not going ahead' })).toBeVisible()
  await check(page, 'discovery-closed')
  const text = await page.getByRole('main').innerText()
  expect(text).not.toMatch(/declined|rejected|said no|withdr(e|a)w/i)
  expect(world.calls.some(({ path }) => path.endsWith('/withdraw'))).toBe(true)
})

test('block and report from a person’s page', async ({ page }) => {
  const world = await enter(page, { discoveries: [discovery(10), discovery(11, 1)] })
  await page.goto(at(world.discoveries[0]!))
  await page.getByRole('button', { name: 'Block or report Daniel' }).click()
  const sheet = page.getByRole('dialog')
  await sheet.getByRole('button', { name: /^Report Daniel/ }).click()
  await sheet.getByRole('radio', { name: /^Selling, spam or a scam/ }).check()
  await check(page, 'safety')
  await sheet.getByRole('button', { name: 'Send report and block' }).click()
  await sheet.getByRole('button', { name: 'Done' }).click()
  await expect(page).toHaveURL(/\/discoveries$/)
  await expect(page.getByRole('main').getByRole('listitem')).toHaveCount(1)
  expect(world.calls.find(({ path }) => path === '/reports')?.body).toMatchObject({ subject: { kind: 'discovery', id: '00000000-0000-4000-8000-000000000010' }, reason: 'spam', also_block: true })
  await page.goto(at(world.discoveries[0]!))
  await page.getByRole('button', { name: 'Block or report Priya' }).click()
  await sheet.getByRole('button', { name: /^Block Priya/ }).click()
  await sheet.getByRole('button', { name: 'Block Priya' }).click()
  await sheet.getByRole('button', { name: 'Done' }).click()
  await expect(page.getByRole('heading', { name: 'Nobody is being looked for' })).toBeVisible()
})

test('empty views give the real reason', async ({ page }) => {
  const world = await enter(page, { intentions: [intention(1)] })
  await page.goto('/discoveries')
  await expect(page.getByText('“Find a beginner tennis partner”')).toBeVisible()
  await expect(page.getByRole('link', { name: 'See how it is going' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'See what Premium includes' })).toHaveCount(0)
  await check(page, 'discoveries-empty')
  world.agent.paused = true
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Milo is paused' })).toBeVisible()
})

test('failure, offline, a missing page and a phone 320 px wide', async ({ page, context }) => {
  const one = discovery(10, 2, { headline: 'Someone who is learning conversational Portuguese before moving abroad' })
  const world = await enter(page, { discoveries: [one], fail: new Set(['GET /discoveries']) })
  await page.goto('/discoveries')
  await expect(page.getByRole('heading', { name: 'This did not load' })).toBeVisible()
  world.fail.clear()
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('heading', { name: one.headline as string })).toBeVisible()
  await page.setViewportSize({ width: 320, height: 640 })
  await check(page, 'narrow-discoveries')
  await page.goto(at(one))
  await expect(page.getByRole('button', { name: 'Ask for an introduction' })).toBeVisible()
  await check(page, 'narrow-discovery')
  await context.setOffline(true)
  await expect(page.getByText('You are offline.')).toBeVisible()
  await context.setOffline(false)
  world.fail.add(`POST ${at(one)}/accept`)
  await page.getByRole('button', { name: 'Ask for an introduction' }).click()
  await expect(page.getByRole('alert').getByText('not responding properly')).toBeVisible()
  await page.goto('/discoveries/00000000-0000-4000-8000-00000000dead')
  await expect(page.getByRole('heading', { name: 'This introduction is not available' })).toBeVisible()
})

/*
 * Nothing is stubbed below: new accounts, the real search, and labelled test members who
 * answer on their own. Names are unique and every account hides itself at the end, because
 * other synthetic accounts live in the same database.
 */
type Send = (method: string, path: string, body?: unknown) => Promise<{ id: string }>

async function newcomer(page: Page, city = 'Toronto'): Promise<{ name: string; send: Send }> {
  const name = `Ash${Array.from({ length: 6 }, () => String.fromCharCode(97 + Math.floor(Math.random() * 26))).join('')}`
  await signUpAndIn(page)
  const send: Send = (method, path, body) =>
    page.evaluate(
      async ([method, path, body]) => {
        const { access_token } = JSON.parse(window.localStorage.getItem('alter.session')!) as { access_token: string }
        const response = await fetch(`/v1${path}`, { method: method!, headers: { authorization: `Bearer ${access_token}`, 'content-type': 'application/json' }, body: body ?? null })
        if (!response.ok) throw new Error(`${method} ${path}: ${response.status} ${await response.text()}`)
        return (await response.json()) as { id: string }
      },
      [method, path, body === undefined ? undefined : JSON.stringify(body)],
    )
  const step = (name: string) => send('POST', '/me/onboarding', { step: name })
  await send('POST', '/me/eligibility', { first_name: name })
  await send('PATCH', '/me', { area_label: `${city}, Ontario, Canada`, timezone: 'America/Toronto' })
  await step('about')
  await step('criteria')
  await step('voice')
  await send('PUT', '/agent', { name: 'Fern', avatar_id: 'moss', personality_id: 'dry_wit' })
  await step('agent')
  await step('privacy')
  // Setup ends with a first search. It is finished again, because the free plan has one place.
  const first = await send('POST', '/intentions', { category: 'volunteering', objective: 'Help at a tree planting day' })
  await send('POST', `/intentions/${first.id}/activate`)
  await step('intention')
  await send('POST', `/intentions/${first.id}/complete`)
  return { name, send }
}

const hide = (send: Send) => send('PATCH', '/me', { discoverable: false }).catch(() => undefined)

/** Writes an intention in the member's own words and stops at the summary. */
async function describeSearch(page: Page, words: string, kind?: string) {
  await page.goto('/intentions/new')
  await page.getByLabel('In your own words').fill(words)
  await page.getByRole('button', { name: 'Continue' }).click()
  const go = page.getByRole('button', { name: 'Send my agent out' })
  const skip = page.getByRole('button', { name: /^Skip the questions/ })
  // The parser may already know the category and go straight to the next question.
  if (kind) {
    const pick = page.getByRole('button', { name: kind, exact: true })
    await expect(pick.or(go).or(skip).first()).toBeVisible()
    if (await pick.isVisible()) await pick.click()
  }
  await expect(go.or(skip)).toBeVisible()
  if (await skip.isVisible()) await skip.click()
  await expect(go).toBeVisible()
}

async function needsTestMembers(page: Page) {
  const config = await page.request.get('/v1/config')
  test.skip(!config.ok() || !((await config.json()) as { test_members: boolean }).test_members, 'needs the running stack with test members')
}

test('with the real services: search, question, introduction and open chat', async ({ page }, info) => {
  test.setTimeout(150_000)
  await needsTestMembers(page)
  // One subject per project, so the two runs do not find each other.
  const { subject, partner } = info.project.name === 'phone' ? { subject: 'climbing', partner: 'Hana' } : { subject: 'yoga', partner: 'Leila' }
  // Each test member must be inside the default 25 km city-centre radius.
  const { send } = await newcomer(page, subject === 'yoga' ? 'Richmond Hill' : 'Toronto')
  try {
    await describeSearch(page, `Find a ${subject} partner`)
    await page.getByRole('button', { name: 'Send my agent out' }).click()
    const card = page.getByRole('listitem').filter({ hasText: partner })
    await expect(card, 'the search page shows who was found without a reload').toBeVisible({ timeout: 30_000 })
    await expect(card.getByText('Test member').first()).toBeVisible()
    await expect(page.getByText(/This has led to \d+ introductions? in your Discoveries\./)).toBeVisible()
    await check(page, 'real-search')

    await card.getByRole('link').click()
    await expect(page.getByRole('heading', { name: 'Why I thought of you two' })).toBeVisible()
    await check(page, 'real-discovery')
    await page.getByLabel(/^Ask .* a question$/).fill(`How long have they been into ${subject}?`)
    await page.getByRole('button', { name: 'Send this question' }).click()
    await expect(page.getByText(`How long have they been into ${subject}?`)).toBeVisible()
    await page.getByRole('button', { name: 'Ask for an introduction' }).click()
    const chat = page.getByRole('link', { name: `Open the chat with ${partner}` })
    await expect(chat).toBeVisible({ timeout: 60_000 })
    await check(page, 'real-connected')
    await chat.click()
    await expect(page).toHaveURL(/\/chats\//)
  } finally {
    await hide(send)
  }
})

test('with the real services: save, pass, undo, a silent no, a full plan and a block', async ({ page }) => {
  test.setTimeout(170_000)
  await needsTestMembers(page)
  const { send } = await newcomer(page)
  try {
    await describeSearch(page, 'Find someone for a pottery class')
    await page.getByRole('button', { name: 'Send my agent out' }).click()
    // Wes is the test member who always says no.
    const card = page.getByRole('listitem').filter({ hasText: 'Wes' })
    await expect(card).toBeVisible({ timeout: 30_000 })
    await card.getByRole('link').click()
    await page.getByRole('button', { name: 'Save for later' }).click()
    await expect(page.getByRole('button', { name: 'Remove from Saved' })).toBeVisible()
    const address = page.url()
    await page.goto('/discoveries')
    await page.getByRole('tab', { name: /^Saved/ }).click()
    await expect(page.getByRole('main').getByRole('listitem').filter({ hasText: 'Wes' })).toBeVisible()
    await check(page, 'real-saved')

    await page.goto(address)
    await page.getByRole('button', { name: 'Pass', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'You passed' })).toBeVisible()
    await page.getByRole('checkbox', { name: 'Too far away' }).check()
    await page.getByRole('button', { name: 'Save this for next time' }).click()
    await expect(page.getByText('It is a private memory now')).toBeVisible()
    await page.getByRole('button', { name: 'Undo the pass' }).click()
    await page.getByRole('button', { name: 'Ask for an introduction' }).click()
    // Wes says no after 20 seconds. That is held for ten minutes, so Wes can undo it, and nothing here may give it away.
    await page.waitForTimeout(30_000)
    await page.reload()
    await expect(page.getByRole('heading', { name: 'You said yes' })).toBeVisible()
    expect(await page.getByRole('main').innerText()).not.toMatch(/declined|rejected|said no|passed on you/i)
    await page.getByRole('button', { name: 'Withdraw from this introduction' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Withdraw' }).click()
    await expect(page.getByRole('heading', { name: 'This introduction is not going ahead' })).toBeVisible()
    await check(page, 'real-closed')

    await describeSearch(page, 'Find someone to try new restaurants with', 'Shared activities')
    await page.getByRole('button', { name: 'Send my agent out' }).click()
    const dialog = page.getByRole('dialog', { name: 'Fern can look for one thing at a time' })
    await expect(dialog).toBeVisible()
    await check(page, 'real-capacity')
    await dialog.getByRole('button', { name: /Pause it and start this one/ }).click()
    await expect(page.getByRole('button', { name: 'Pause this search' })).toBeVisible()
    await page.getByRole('link', { name: 'Change the details' }).click()
    await page.getByRole('radio', { name: 'Within 50 km' }).click()
    await page.getByRole('button', { name: 'Save changes' }).click()
    await expect(page.getByText(/within 50 km of you/)).toBeVisible()
    await page.goto('/intentions')
    await expect(page.getByRole('heading', { name: 'Paused', exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Looking now' })).toBeVisible()
    await check(page, 'real-intentions')

    await page.goto(address)
    await page.getByRole('button', { name: 'Block or report Wes' }).click()
    const sheet = page.getByRole('dialog')
    await sheet.getByRole('button', { name: /^Block Wes/ }).click()
    await sheet.getByRole('button', { name: 'Block Wes' }).click()
    await sheet.getByRole('button', { name: 'Done' }).click()
    await expect(page).toHaveURL(/\/discoveries$/)
    await page.getByRole('tab', { name: /^History/ }).click()
    await expect(page.getByRole('listitem').filter({ hasText: 'Wes' })).toHaveCount(0)
  } finally {
    await hide(send)
  }
})

test('with the real services: found by another member, who then withdraws', async ({ page, newDevice }, info) => {
  test.setTimeout(150_000)
  await needsTestMembers(page)
  const subject = info.project.name === 'phone' ? 'chess' : 'badminton'
  const other = await newDevice()
  const [me, them] = await Promise.all([newcomer(page), newcomer(other)])
  try {
    // I am looking first, so their agent is the one that finds me.
    const mine = await me.send('POST', '/intentions', { category: 'shared_activities', objective: `Find someone for ${subject}`, topics: [subject] })
    await me.send('POST', `/intentions/${mine.id}/activate`)
    await page.goto('/discoveries')
    await page.waitForTimeout(4000)
    const theirs = await them.send('POST', '/intentions', { category: 'shared_activities', objective: `Find someone for ${subject}`, topics: [subject] })
    await them.send('POST', `/intentions/${theirs.id}/activate`)

    await page.getByRole('tab', { name: /^Incoming/ }).click()
    const card = page.getByRole('listitem').filter({ hasText: them.name })
    await expect(card, 'an incoming introduction arrives without a reload').toBeVisible({ timeout: 30_000 })
    await expect(card.getByText('Test member')).toHaveCount(0)
    await check(page, 'real-incoming')
    await card.getByRole('link').click()
    await expect(page.getByText(/found you\. I did not go looking for this one\./)).toBeVisible()
    await check(page, 'real-incoming-detail')

    await other.goto('/discoveries')
    await other.getByRole('listitem').filter({ hasText: me.name }).getByRole('link').click()
    await other.getByRole('button', { name: 'Ask for an introduction' }).click()
    await other.getByRole('button', { name: 'Withdraw from this introduction' }).click()
    await other.getByRole('dialog').getByRole('button', { name: 'Withdraw' }).click()
    await expect(other.getByRole('heading', { name: 'This introduction is not going ahead' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'This introduction is not going ahead' }), 'the other side hears at once').toBeVisible()
    expect(await page.getByRole('main').innerText()).not.toMatch(/declined|rejected|said no|withdr(e|a)w/i)
  } finally {
    await Promise.all([hide(me.send), hide(them.send)])
  }
})
