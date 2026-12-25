import type { Page } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { expect, test } from '../support/fixtures'
import { addLegacyResult, expectNoSidewaysScroll, settle, shot } from '../support/me'

const tab = (page: Page, name: string | RegExp) => page.getByRole('tab', { name })
const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name })

async function check(page: Page, name: string) {
  await expectAccessible(page)
  await expectNoSidewaysScroll(page)
  await shot(page, name)
}

test.describe.configure({ timeout: 90_000 })

test('the whole animation fits beside the agent card on narrow phones', async ({ page }, info) => {
  await settle(page)
  await page.goto('/agent')
  const stage = page.getByRole('region', { name: 'Pip at home' })
  const canvas = stage.locator('canvas')
  await expect(canvas).toBeVisible()
  for (const width of info.project.name === 'phone' ? [320, 390] : [768, 1440]) {
    await page.setViewportSize({ width, height: 740 })
    await expect.poll(async () => {
      const bounds = await stage.boundingBox()
      const figure = await canvas.boundingBox()
      const card = await stage.getByRole('heading').locator('..').boundingBox()
      return bounds && figure && card && figure.x >= bounds.x && figure.y >= bounds.y &&
        figure.x + figure.width <= bounds.x + bounds.width && figure.y + figure.height <= bounds.y + bounds.height &&
        (width >= 1024 ? figure.y + figure.height <= card.y : figure.x + figure.width <= card.x)
    }).toBe(true)
  }
})

test('Talk saves interests, opens the same goal draft and respects private messages', async ({ page }) => {
  const api = await settle(page)
  await page.goto('/agent')
  await expect(page.getByRole('heading', { level: 1, name: 'Pip' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Tell Pip about yourself' })).toBeVisible()
  await check(page, '30-talk-empty')

  const field = page.getByLabel('Message to Pip')
  const send = async (text: string) => {
    await field.fill(text)
    await button(page, 'Send').click()
    await expect(field).toHaveValue('')
    await expect(page.getByText(/Pip is (reading|still)/)).toHaveCount(0)
  }
  await button(page, 'Remember that…').click()
  await expect(field).toHaveValue('Remember that ')
  await send('Remember that I work in publishing')
  await expect(page.getByText('Saved for Pip')).toBeVisible()
  await button(page, 'Edit detail').click()
  await expect(page.getByRole('dialog', { name: 'Edit detail' })).toBeVisible()
  await page.keyboard.press('Escape')

  await send('Remember that I play the cello')
  await expect(page.getByText('Saved to Interests')).toBeVisible()
  await check(page, '33-talk-interest')
  await button(page, 'Edit interest').click()
  await expect(page.getByRole('dialog', { name: 'Edit interest' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(tab(page, 'Talk')).toHaveAttribute('aria-selected', 'true')

  await send('I want to find someone to learn Spanish with on weekday evenings')
  const finish = page.getByRole('link', { name: 'Set up this goal' })
  await expect(finish).toBeVisible()
  await expect(button(page, 'Start looking')).toHaveCount(0)
  await check(page, '31-talk-draft')
  await page.reload()
  await expect(finish).toBeVisible()
  const { items } = await api('GET', '/v1/intentions') as { items: { id: string; status: string }[] }
  const draft = items.find(({ status }) => status === 'draft')
  expect(draft).toBeDefined()
  await expect(finish).toHaveAttribute('href', `/intentions/new?draft=${draft!.id}`)
  await finish.click()
  await expect(page.getByRole('heading', { name: 'What matters in a match?' })).toBeVisible()
  await page.goBack()
  await expect(finish).toBeVisible()

  await page.getByLabel('Don’t remember this').check()
  await tab(page, 'Interests').click()
  await tab(page, 'Talk').click()
  await expect(page.getByLabel('Don’t remember this')).toBeChecked()
  await check(page, '34-off-record')
  await send('Remember that I dislike my neighbour')
  await expect(page.getByText('Not remembered', { exact: true })).toBeVisible()
  await expect(page.getByLabel('Don’t remember this')).not.toBeChecked()

  await button(page, 'Clear conversation').click()
  await page.getByRole('dialog').getByRole('button', { name: 'Clear conversation' }).click()
  await expect(page.getByRole('heading', { name: 'Tell Pip about yourself' })).toBeVisible()
  await tab(page, 'Interests').click()
  await expect(page.getByText(/cello/)).toBeVisible()
  await expect(page.getByText(/publishing/)).toHaveCount(0)
  const saved = await api('GET', '/v1/memories') as { items: { body: string }[] }
  expect(saved.items.some(item => item.body.includes('neighbour'))).toBe(false)
  expect(saved.items.some(item => item.body.includes('publishing'))).toBe(true)
})

test('a message that failed is sent again only once', async ({ page }) => {
  await settle(page)
  await page.goto('/agent')
  const ids: string[] = []
  let broken = true
  await page.route('**/v1/agent/messages', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback()
    ids.push(route.request().postDataJSON().client_id)
    // The message arrives, but its answer is lost on the way back.
    if (broken) {
      await route.fetch()
      return route.abort()
    }
    return route.fallback()
  })
  // Until it is sent again, the list can't load either. It would show that the message did arrive.
  await page.route(/\/v1\/agent\/messages\?/, (route) => (ids.length === 1 ? route.abort() : route.fallback()))
  await page.getByLabel('Message to Pip').fill('How is it going?')
  await button(page, 'Send').click()
  await expect(page.getByText('This was not sent')).toBeVisible()
  await check(page, '35-talk-failed')
  broken = false
  await button(page, 'Send it again').click()
  await expect(page.getByText('This was not sent')).toHaveCount(0)
  await expect(page.getByRole('log').getByText(/How is it going\?$/)).toHaveCount(1)
  expect(new Set(ids).size, 'every try carries the same id').toBe(1)
  await page.reload()
  await expect(page.getByRole('log').getByText(/How is it going\?$/)).toHaveCount(1)
})

test('at the message limit it says when writing is possible again', async ({ page }) => {
  await settle(page)
  const usage = { used: 30, limit: 30, resets_at: new Date(Date.now() + 5 * 3_600_000).toISOString() }
  let spent = false
  await page.route('**/v1/agent/messages*', async (route) => {
    if (route.request().method() === 'POST') {
      spent = true
      return route.fulfill({ status: 402, json: { error: { code: 'limit_reached', message: 'That was your last message for now.', allowance: usage } } })
    }
    const response = await route.fetch()
    return route.fulfill({ response, json: { ...(await response.json()), usage: spent ? usage : { ...usage, used: 29 } } })
  })
  await page.goto('/agent')
  await expect(page.getByText('1 message left')).toBeVisible()
  await page.getByLabel('Message to Pip').fill('Find a chess partner')
  await button(page, 'Send').click()
  await expect(page.getByRole('heading', { name: 'You have used all 30 messages for now' })).toBeVisible()
  await expect(page.getByText(/You can write again .*We kept what you wrote/)).toBeVisible()
  await check(page, '36-talk-limit')
})

test('a finished walk already shows the agent at home', async ({ page }) => {
  await settle(page)
  await page.route('**/v1/world', async (route) => {
    const response = await route.fetch()
    const world = await response.json()
    await route.fulfill({ response, json: { ...world, activity: { state: 'returning', district: 'home', text: 'Pip is on the way home' } } })
  })
  await page.goto('/agent')
  const room = page.getByRole('region', { name: 'Pip at home' })
  await expect(room.getByRole('status')).toHaveText('Pip is at home')
  await expect(room.getByRole('link', { name: 'See it in the World' })).toHaveCount(0)
  // The page keeps asking for the current state. An answer can still be on its way when the test ends.
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('pause and resume', async ({ page }) => {
  await settle(page)
  await page.goto('/agent')
  await button(page, 'Pause all looking').click()
  await expect(page.getByText('Resting. It is not looking for anyone.')).toBeVisible()
  await page.reload()
  await expect(button(page, 'Resume looking')).toBeVisible()
  await check(page, '37-paused')
  await button(page, 'Resume looking').click()
  await expect(button(page, 'Pause all looking')).toBeVisible()
})

test('change the look, personality and name, with a preview first', async ({ page }) => {
  await settle(page)
  await page.goto('/agent?tab=look')
  await page.getByLabel('Your agent’s name').fill('Juniper')
  await page.getByRole('radio', { name: 'Moss' }).check()
  await page.getByRole('radio', { name: /^Storyteller/ }).or(button(page, /Show the other/)).first().click()
  await page.getByRole('radio', { name: /^Storyteller/ }).check()
  await check(page, '38-look')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Pip')
  await page.reload()
  await expect(page.getByLabel('Your agent’s name')).toHaveValue('Juniper')
  await button(page, 'Save changes').click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Juniper')
  await expect(button(page, 'Save changes')).toHaveCount(0)
  await page.reload()
  await expect(page.getByRole('radio', { name: 'Moss' })).toBeChecked()
})

test('Interests: add through Talk, edit, share for a specific goal and forget', async ({ page }) => {
  const api = await settle(page)
  await addLegacyResult(api)
  await api('POST', '/v1/memories', { category: 'background', body: 'Works in publishing' })
  const sent = await countSends(page)
  // Old links land on Interests, without a feed of unrelated personal details.
  await page.goto('/agent?tab=memories')
  await expect(tab(page, 'Interests')).toHaveAttribute('aria-selected', 'true')
  await expect(tab(page, 'Memories')).toHaveCount(0)
  await expect(page.getByText('Enjoys tennis')).toBeVisible()
  await expect(page.getByText('Works in publishing')).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Is this right?' })).toHaveCount(0)
  await check(page, '39-interests')

  const field = page.getByLabel('Message to Pip')
  await button(page, 'Add an interest in Talk').click()
  await expect(field).toHaveValue('I enjoy ')
  await field.fill('I enjoy baking bread')
  await tab(page, 'Interests').click()
  await button(page, 'Add an interest in Talk').click()
  await expect(field).toHaveValue('I enjoy baking bread')
  expect(sent).toHaveLength(0)
  await button(page, 'Send').click()
  await expect(page.getByText('Saved to Interests')).toBeVisible()
  await tab(page, 'Interests').click()
  await button(page, /baking bread/).click()
  await page.getByRole('textbox', { name: 'Interest' }).fill('Bakes bread at weekends')
  await page.getByRole('radio', { name: /^Shareable/ }).check()
  await expect(page.getByText('Yes. “Bakes bread at weekends”')).toBeVisible()
  await check(page, '40-interest-edit')
  await button(page, 'Save changes').click()
  await expect(page.getByRole('dialog')).toHaveCount(0)

  await page.goto('/settings/sharing')
  await button(page, 'What other agents can hear').click()
  await page.getByRole('radio', { name: 'Friendship' }).check()
  const heard = page.getByRole('region', { name: 'They can hear' }).or(page.locator('section', { has: page.getByRole('heading', { name: 'They can hear' }) })).last()
  await expect(heard).toContainText('Bakes bread at weekends')
  await check(page, '41-hearing')
  await button(page, 'Change Interests').click()
  await page.getByRole('group', { name: 'Interests, when looking for Friendship' }).getByRole('radio', { name: /^Private/ }).check()
  await expect(heard).not.toContainText('Bakes bread at weekends')
  await expect(page.getByText('Exception: Private')).toBeVisible()
  await check(page, '42-hearing-exception')
  await page.keyboard.press('Escape')
  // Closing steps back in the history, which would cancel a page load that starts before it.
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => Boolean(window.history.state?.alterDialog))).toBe(false)

  await page.goto('/agent?tab=interests')
  await button(page, /Bakes bread at weekends/).click()
  await button(page, 'Forget this').click()
  await page.getByRole('dialog', { name: 'Forget this?' }).getByRole('button', { name: 'Forget it' }).click()
  await expect(button(page, /Bakes bread at weekends/)).toHaveCount(0)
  await page.reload()
  await expect(page.getByText('Enjoys tennis')).toBeVisible()
  await expect(page.getByText(/bread/)).toHaveCount(0)

  // Existing summaries still have an independent sharing preference.
  await page.goto('/settings/sharing')
  const summary = page.getByRole('switch', { name: 'Share my description' })
  await expect(summary).toBeChecked()
  await summary.click()
  await expect(summary).not.toBeChecked()
  await expect(summary).not.toHaveAttribute('aria-busy', 'true')
  await page.reload()
  await expect(summary).not.toBeChecked()
})

test('requests show exactly what is shared, and wait for an answer', async ({ page }) => {
  await settle(page)
  // A real request needs two agents in the middle of an investigation, so this one is a fixture.
  const request = {
    id: '00000000-0000-4000-8000-0000000000a1', kind: 'share', question: 'When is Sam usually free?', purpose: 'So Dana can decide about an introduction. The subject is sports.', fact: 'Free on Saturday mornings', state: 'pending',
    expires_at: new Date(Date.now() + 5 * 86_400_000).toISOString(),
    recipient: { id: '00000000-0000-4000-8000-0000000000b1', first_name: 'Dana', test_member: true, photo_url: null, agent: { name: 'Sol', avatar_id: 'moss', accent: 'default', accessory: 'none' } },
  }
  const sent: unknown[] = []
  await page.route('**/v1/disclosure/requests', (route) => route.fulfill({ json: { items: [request] } }))
  await page.route(`**/v1/disclosure/requests/${request.id}`, (route) => {
    const body = route.request().postDataJSON()
    sent.push(body)
    if (body.decision === 'revoke') return route.fulfill({ status: 409, json: { error: { code: 'already_shared', message: 'This has already been shared.' } } })
    request.state = 'approved'
    request.fact = body.answer ?? request.fact
    return route.fulfill({ json: request })
  })
  await page.goto('/agent?tab=requests')
  await expect(page.getByText('Exactly what would be shared')).toBeVisible()
  await expect(page.getByText('Test member').first()).toBeVisible()
  await check(page, '43-request')
  await button(page, 'Change the words first').click()
  await page.getByLabel('Share these words instead').fill('Free on Saturdays')
  await button(page, 'Yes, share this with Dana’s agent').click()
  await expect(page.getByText(/You said yes: “Free on Saturdays”/)).toBeVisible()
  expect(sent).toEqual([{ decision: 'approve', answer: 'Free on Saturdays' }])
  await button(page, 'Take back my yes').click()
  await button(page, 'Take it back').click()
  await expect(page.getByText('This has already been shared, so it cannot be taken back.')).toBeVisible()
  await check(page, '44-request-settled')
})

test('a match question is answered with taps, and says that nobody else sees the answer', async ({ page }) => {
  await settle(page)
  const request = {
    id: '00000000-0000-4000-8000-0000000000a2', kind: 'match', question: 'how monogamous are you?', purpose: 'To see whether you and Dana fit. The subject is dating.', fact: null as string | null, state: 'pending',
    expires_at: new Date(Date.now() + 5 * 86_400_000).toISOString(),
    recipient: { id: '00000000-0000-4000-8000-0000000000b1', first_name: 'Dana', test_member: true, photo_url: null, agent: { name: 'Sol', avatar_id: 'moss', accent: 'default', accessory: 'none' } },
  }
  const sent: unknown[] = []
  await page.route('**/v1/disclosure/requests', (route) => route.fulfill({ json: { items: [request] } }))
  await page.route(`**/v1/disclosure/requests/${request.id}`, (route) => {
    const body = route.request().postDataJSON()
    sent.push(body)
    request.state = body.decision === 'revoke' ? 'revoked' : 'approved'
    request.fact = body.answer ?? request.fact
    return route.fulfill({ json: request })
  })
  await page.goto('/agent?tab=requests')
  await expect(page.getByText(/Dana doesn’t see your answer/)).toBeVisible()
  await expect(page.getByText(/would be shared|share this/i)).toHaveCount(0)
  await expect(button(page, 'Save private answer')).toBeDisabled()
  await page.getByRole('group', { name: request.question }).getByRole('radio', { name: 'Somewhat', exact: true }).check()
  await check(page, '44-match-question')
  await button(page, 'Save private answer').click()
  await expect(page.getByText(/You answered “Somewhat”/)).toBeVisible()
  // The answered card is gone, and the focus stays in the list.
  await expect(page.getByRole('group', { name: 'Requests' })).toBeFocused()
  await button(page, 'Take back my answer').click()
  await button(page, 'Take it back').click()
  await expect(page.getByText(/You took your answer back/)).toBeVisible()
  expect(sent).toEqual([{ decision: 'approve', answer: 'Somewhat' }, { decision: 'revoke' }])
})

test('small screen, less motion, keyboard and no connection', async ({ page, context }) => {
  await page.setViewportSize({ width: 320, height: 640 })
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await settle(page)
  await page.goto('/agent')
  await expect(page.getByLabel('Message to Pip')).toBeVisible()
  await check(page, '45-small-talk')
  await tab(page, 'Talk').focus()
  await page.keyboard.press('ArrowRight')
  await expect(tab(page, 'Interests')).toBeFocused()
  await expect(page.getByText('Enjoys tennis')).toBeVisible()
  await check(page, '46-small-interests')
  await page.keyboard.press('End')
  await expect(page.getByLabel('Your agent’s name')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await shot(page, '47-small-look')
  await page.keyboard.press('Home')
  await context.setOffline(true)
  await expect(page.getByText(/You are offline/)).toBeVisible()
  await page.getByLabel('Message to Pip').fill('Are you there?')
  await button(page, 'Send').click()
  await expect(page.getByText('This was not sent')).toBeVisible()
  await context.setOffline(false)
  await button(page, 'Send it again').click()
  await expect(page.getByText('This was not sent')).toHaveCount(0)
})

test('the whole message box stays above a phone keyboard', async ({ page }, info) => {
  test.skip(info.project.name !== 'phone', 'Only phones have a keyboard on the screen')
  await settle(page)
  await page.goto('/agent')
  const field = page.getByLabel('Message to Pip')
  const bar = page.getByRole('navigation', { name: 'Main' })
  await expect(field).toBeVisible()
  await field.click()
  // What is left of the page above a keyboard.
  await page.setViewportSize({ width: 390, height: 400 })
  await expect(bar).toBeHidden()
  await page.keyboard.insertText('I enjoy tennis and long walks by the lake. '.repeat(8))
  for (const part of [field, button(page, 'Send'), page.getByLabel('Don’t remember this')]) await expect(part).toBeInViewport({ ratio: 1 })
  await check(page, '48-talk-keyboard')
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(bar).toBeVisible()
  await expect(page.getByRole('region', { name: 'Pip at home' })).toBeVisible()
})

test('a page that did not load offers another try', async ({ page }) => {
  await settle(page)
  await page.route('**/v1/memories', (route) => route.fulfill({ status: 500, json: { error: { code: 'internal', message: 'Something broke.' } } }))
  await page.goto('/agent?tab=memories')
  await expect(page.getByRole('heading', { name: 'Interests did not load' }).or(page.getByText('Interests did not load')).first()).toBeVisible({ timeout: 20_000 })
  await page.unroute('**/v1/memories')
  await button(page, 'Try again').click()
  await expect(page.getByText('Enjoys tennis')).toBeVisible()
})

/** Counts what is sent, to show that arriving never sends anything. */
async function countSends(page: Page) {
  const bodies: unknown[] = []
  await page.route('**/v1/agent/messages', (route) => {
    if (route.request().method() === 'POST') bodies.push(route.request().postDataJSON())
    return route.fallback()
  })
  return bodies
}

test('arriving about a search: visible context, a draft to edit, nothing sent', async ({ page }) => {
  const api = await settle(page)
  const { items } = (await api('GET', '/v1/intentions')) as { items: { id: string }[] }
  const sent = await countSends(page)
  await page.goto(`/agent?intention=${items[0]!.id}`)
  const field = page.getByLabel('Message to Pip')
  await expect(page.getByText('Your next message is about “Find a relaxed tennis partner”.')).toBeVisible()
  await expect(field).toHaveValue('How is it going with “Find a relaxed tennis partner”?')
  await check(page, '48-about-search')
  expect(sent).toHaveLength(0)
  await field.fill('Only on Sundays, please')
  await page.reload()
  await expect(field).toHaveValue('Only on Sundays, please')
  expect(sent).toHaveLength(0)
  await button(page, 'Send').click()
  await expect(page.getByRole('log').getByText(/Only on Sundays, please$/)).toBeVisible()
  await expect(page.getByText(/Your next message is about/)).toHaveCount(0)
  expect(sent).toMatchObject([{ body: 'Only on Sundays, please', about: { kind: 'intention', id: items[0]!.id } }])
})

test('arriving from a place: visible context, a draft to edit, nothing sent', async ({ page }) => {
  await settle(page)
  const sent = await countSends(page)
  await page.goto('/agent?district=arena')
  const field = page.getByLabel('Message to Pip')
  await expect(page.getByText(/You picked Gym/)).toBeVisible()
  await expect(field).not.toHaveValue('')
  await check(page, '49-about-place')
  await button(page, 'Write about something else').click()
  await expect(field).toHaveValue('')
  await expect(page).toHaveURL(/\/agent$/)
  // Unknown ids open the ordinary conversation.
  for (const query of ['district=nowhere', 'intention=nonsense', 'intention=00000000-0000-4000-8000-00000000dead']) {
    await page.goto(`/agent?${query}`)
    await expect(page.getByRole('heading', { name: 'Tell Pip about yourself' })).toBeVisible()
    await page.waitForLoadState('networkidle').catch(() => undefined)
    await expect(field).toHaveValue('')
    await expect(button(page, 'Write about something else')).toHaveCount(0)
    await expect(page.getByRole('alert').filter({ hasText: /\S/ })).toHaveCount(0)
  }
  expect(sent).toHaveLength(0)
})

test('two agents: one asks first, for real, and hears only what was approved', async ({ page, newDevice }) => {
  test.setTimeout(240_000)
  test.skip(test.info().project.name !== 'desktop', 'once is enough for a wait this long')
  const other = await newDevice()
  // Two different countries keep the setup searches from introducing this pair before the real one does.
  const [mine, theirs] = [await settle(page, 'Norway'), await settle(other, 'Finland')]
  await theirs('PATCH', '/v1/me', { headline: 'Learning weaving' })
  await mine('POST', '/v1/memories', { category: 'experiences', body: 'Owns a loom at home', visibility: 'ask' })
  const search = { category: 'creative_collaboration', mode: 'one_to_one', remote_ok: false, max_distance_km: 5, topics: ['live_music'] }
  for (const [api, objective, requirements] of [[mine, 'Find a partner for loom music', []], [theirs, 'Find someone to play music beside a loom with', [{ label: 'Owns a loom' }]]] as const) {
    const { items } = (await api('GET', '/v1/intentions')) as { items: { id: string; status: string }[] }
    for (const { id, status } of items) if (status === 'active') await api('POST', `/v1/intentions/${id}/pause`)
    await api('PATCH', '/v1/me', { area_label: 'Oslo, Oslo, Norway' })
    const { id } = await api('POST', '/v1/intentions', { ...search, objective, requirements })
    await api('POST', `/v1/intentions/${id}/activate`)
  }
  await page.goto('/agent?tab=requests')
  // Arrives over the realtime connection, without a reload.
  const request = page.getByRole('listitem').filter({ hasText: 'Owns a loom at home' })
  await expect(request).toBeVisible({ timeout: 150_000 })
  await expect(page.getByRole('tab', { name: 'Requests 1' })).toBeVisible()
  await check(page, '50-request-real')
  await request.getByRole('button', { name: /^Yes, share this with/ }).click()
  await expect(page.getByText(/You said yes: “Owns a loom at home”/)).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Nothing needs your answer' }).or(page.getByText('Nothing needs your answer'))).toBeVisible()
  // So that the next run does not meet these two.
  for (const api of [mine, theirs]) await api('POST', '/v1/agent/pause')
})
