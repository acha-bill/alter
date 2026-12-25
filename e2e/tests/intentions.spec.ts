import { expect, test, type Page } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { compatibilityIntro } from '../support/onboarding'
import { discovery, enter, expectNoSideScroll, intention, shot } from '../support/discover'

async function check(page: Page, name: string) {
  await expectNoSideScroll(page)
  await shot(page, name)
  await expectAccessible(page)
}
const none = { considered: 0, investigating: 0, discoveries: 0 }

test('a new goal goes from one sentence to a draft with my own agent', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/intentions')
  await expect(page.getByRole('heading', { name: 'I do not know who to look for yet' })).toBeVisible()
  await check(page, 'intentions-empty')
  await page.getByRole('link', { name: 'Tell Milo who to look for' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Who would you like to meet?' })).toBeVisible()
  await expect(page.getByText('Milo', { exact: true }).first()).toBeVisible()
  await expect(page.getByText('Free accounts can run one goal at a time.')).toBeVisible()
  await expect(page.getByText(/Step 2 of 4/)).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Decide later' })).toHaveCount(0)
  const show = page.getByRole('button', { name: 'Show me the plan' })
  await expect(show).toBeDisabled()
  await check(page, 'new-goal')
  await page.getByLabel('Tell me in your own words').fill('Find a beginner badminton partner')
  await show.click()
  await expect(page).toHaveURL(/\/intentions\/[0-9a-f-]{36}$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Find a beginner badminton partner' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Change what I may share' })).toHaveAttribute('href', '/settings/sharing')
  await expect(page.getByRole('link', { name: 'Add a match question' })).toBeVisible()
  await check(page, 'draft-summary')
  expect(world.intentions).toHaveLength(1)
  expect(world.intentions[0]).toMatchObject({ category: 'sports', status: 'draft', match_questions: [] })
  await page.getByRole('button', { name: 'Send my agent out' }).click()
  await expect(page.getByText('I’ll look for people who fit as I explore the island, even when you’re away.')).toBeVisible()
  expect(world.intentions[0]).toMatchObject({ status: 'active' })
  expect(world.calls.some(c => c.path === '/me/onboarding' || (c.path === '/agent' && c.method !== 'GET'))).toBe(false)
})

test('clarify a goal, change it and resume a private check after reload', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/intentions/new')
  const words = page.getByLabel('Tell me in your own words')
  await words.fill('someone to do things with')
  await page.getByRole('button', { name: 'Show me the plan' }).click()
  await expect(page.getByText('What is this mainly for?')).toBeVisible()
  await page.getByRole('button', { name: 'Back', exact: true }).click()
  await expect(words).toHaveValue('someone to do things with')
  expect(world.intentions).toHaveLength(0)
  await words.fill('a tennis partner')
  await page.getByRole('button', { name: 'Show me the plan' }).click()
  await page.getByRole('link', { name: 'Add a match question' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'What matters in a match?' })).toBeVisible()
  await expect(compatibilityIntro(page)).toBeVisible()
  await check(page, 'new-compatibility')
  await page.getByRole('button', { name: 'What pace of play do you enjoy?' }).click()
  await page.getByRole('button', { name: 'Casual', exact: true }).click()
  await page.getByRole('checkbox', { name: 'Any answer is fine' }).check()
  await page.getByRole('button', { name: 'Done with this question' }).click()
  await page.reload()
  await expect(page.getByText('Your answer · Casual')).toBeVisible()
  await expect(page.getByText('Any answer is fine')).toBeVisible()
  await page.getByRole('button', { name: 'Save and see the plan' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'a tennis partner' })).toBeVisible()
  expect(world.intentions[0]).toMatchObject({ category: 'sports', match_questions: [{ answer: 'Casual', accept_any: true, ask: true }] })
  await page.getByRole('button', { name: 'Delete this draft' }).click()
  await page.getByRole('button', { name: 'Delete the draft' }).click()
  await expect(page).toHaveURL(/\/intentions$/)
  expect(world.intentions[0]).toMatchObject({ status: 'cancelled' })
})

test('a category link provides relevant examples and keeps the category when parsing', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/intentions/new?category=sports')
  await page.getByRole('button', { name: 'Find a beginner badminton partner' }).click()
  await expect(page.getByLabel('Tell me in your own words')).toHaveValue('Find a beginner badminton partner')
  await page.getByRole('button', { name: 'Show me the plan' }).click()
  await expect(page.getByRole('button', { name: 'Send my agent out' })).toBeVisible()
  expect(world.calls.find(c => c.path === '/intentions/parse')?.body?.draft).toEqual({ category: 'sports' })
})

test('a Talk draft keeps its ID and original search details when adding checks', async ({ page }) => {
  const draft = intention(12, { status: 'draft', progress: none })
  const world = await enter(page, { intentions: [draft] })
  await page.goto(`/intentions/new?draft=${draft.id as string}`)
  await expect(compatibilityIntro(page)).toBeVisible()
  await expect(page.getByText('Find a beginner tennis partner', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'What pace of play do you enjoy?' }).click()
  await page.getByRole('button', { name: 'Casual', exact: true }).click()
  await page.getByRole('checkbox', { name: 'Casual' }).check()
  await page.getByRole('button', { name: 'Done with this question' }).click()
  await page.getByRole('button', { name: 'Save and see the plan' }).click()
  await expect(page).toHaveURL(`/intentions/${draft.id as string}`)
  await expect(page.getByText('Your answer · Casual')).toBeVisible()
  expect(world.intentions).toHaveLength(1)
  expect(world.intentions[0]).toMatchObject({ status: 'draft', topics: ['tennis'], level: 'beginner',
    availability: ['sat_morning'], preferences: [{ label: 'Plays for fun' }], recurrence: 'recurring',
    match_questions: [{ answer: 'Casual', acceptable: ['Casual'] }] })
  expect(world.calls.filter(c => c.method === 'POST' && c.path === '/intentions')).toHaveLength(0)
  await page.getByRole('link', { name: 'Edit criteria' }).click()
  await expect(compatibilityIntro(page)).toBeVisible()
  await expect(page.getByText('Your answer · Casual')).toBeVisible()
})

test('dating uses the same guided checks, draft and activation as other intentions', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/intentions/new')
  await page.getByRole('button', { name: 'Dating', exact: true }).click()
  await page.getByRole('button', { name: 'Show me the plan' }).click()
  await page.getByRole('link', { name: 'Add a match question' }).click()
  await page.getByRole('button', { name: 'More ideas' }).click()
  await expect(page.getByRole('button', { name: 'What does a good weekend look like?' })).toBeVisible()
  await page.getByRole('button', { name: 'What kind of relationship are you looking for?' }).click()
  const done = page.getByRole('button', { name: 'Done with this question' })
  await page.getByRole('button', { name: 'Long-term', exact: true }).click()
  await expect(done).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Save and see the plan' })).toHaveCount(0)
  await expect(page.getByRole('radio', { name: 'Allow follow-up' })).toHaveCount(0)
  await page.getByRole('checkbox', { name: 'Long-term' }).check()
  await expect(done).toBeEnabled()
  await page.getByRole('radio', { name: 'Required' }).check()
  await expectNoSideScroll(page)
  await expectAccessible(page)
  await done.click()
  await page.getByRole('button', { name: 'Save and see the plan' }).click()
  await page.getByRole('button', { name: 'Send my agent out' }).click()
  await expect.poll(() => world.intentions[0]?.status).toBe('active')
  expect(world.intentions[0]).toMatchObject({ category: 'dating',
    match_questions: [{ answer: 'Long-term', acceptable: ['Long-term'], required: true, ask: true }] })
  expect(world.calls.some(c => c.method === 'PATCH' && c.path === '/me')).toBe(false)
})

test('a full plan offers a swap and leaves the choice open', async ({ page }) => {
  const world = await enter(page, { intentions: [intention(1), intention(2, { category: 'learning', objective: 'Find someone to practise French with', topics: ['french'], status: 'draft', progress: none })] })
  await page.goto(`/intentions/${world.intentions[1]!.id as string}`)
  await page.getByRole('button', { name: 'Send my agent out' }).click()
  const dialog = page.getByRole('dialog', { name: 'Milo can look for one thing at a time' })
  await expect(dialog.getByRole('link', { name: 'View my plan and usage' })).toHaveAttribute('href', '/billing')
  await expect(dialog).not.toContainText('Premium')
  await check(page, 'capacity')
  await dialog.getByRole('button', { name: 'Keep it for later' }).click()
  await expect(dialog).toBeHidden()
  await page.getByRole('button', { name: 'Send my agent out' }).click()
  await dialog.getByRole('button', { name: /Pause it and start this one/ }).click()
  await expect(dialog).toBeHidden()
  expect(world.intentions.map(({ status }) => status)).toEqual(['paused', 'active'])
})

test('the list tells the truth about every state', async ({ page }) => {
  const world = await enter(page, {
    capacity: 10,
    intentions: [
      intention(1, { priority: 3 }), // Retired value from an older response.
      intention(2, { status: 'needs_input', status_reason: 'Which city in Japan are you visiting?', category: 'travel', objective: 'Meet people travelling to Japan in spring' }),
      intention(3, { status: 'draft', category: 'learning', objective: 'Find someone to practise French with', progress: none }),
      intention(4, { status: 'paused', category: 'volunteering', objective: 'Join a group that plants trees', progress: { ...none, considered: 1 } }),
      intention(5, { status: 'completed', objective: 'Find a badminton doubles pair', progress: { considered: 9, investigating: 0, discoveries: 2 } }),
      intention(6, { status: 'expired', objective: 'Find company for a concert', progress: none }),
    ],
  })
  await page.goto('/intentions')
  const looking = page.getByRole('listitem').filter({ hasText: 'Find a beginner tennis partner' })
  const progress = (label: string) => looking.locator('dl > div').filter({ hasText: label }).getByRole('definition')
  await expect(progress('compared')).toHaveText('4')
  await expect(progress('being checked')).toHaveText('1')
  await expect(progress('introduced')).toHaveText('1')
  await expect(looking.getByText('Checking the fit')).toBeVisible()
  await expect(looking.getByRole('link', { name: 'See who I found' })).toHaveAttribute('href', '/discoveries')
  await expect(page.getByText('This search is paused, so I am not contacting anyone new.')).toBeVisible()
  await expect(page.getByText('Which city in Japan are you visiting?')).toBeVisible()
  await expect(page.getByText('Time ran out. Nobody found.')).toBeVisible()
  await expect(page.getByText('High priority')).toHaveCount(0)
  await check(page, 'intentions-list')
  // A finished search arrives as a World event. The numbers follow without a reload.
  world.intentions[0]!.progress = { considered: 7, investigating: 0, discoveries: 0, note: 'Nobody else fits yet.' }
  world.push('world.event')
  await expect(progress('compared')).toHaveText('7')
  await expect(looking.getByText('Nobody else fits yet.')).toBeVisible()
  await expect(looking.getByText('Out looking')).toBeVisible()
})

test('pause, resume, finish and history', async ({ page }) => {
  const world = await enter(page, {
    intentions: [intention(1)],
    discoveries: [discovery(10)],
    events: [
      { seq: 1, id: '00000000-0000-4000-8000-000000000071', kind: 'search_started', district: 'arena', text: 'Looking for “Find a beginner tennis partner”.', refs: {}, created_at: new Date(Date.now() - 9e6).toISOString() },
      { seq: 3, id: '00000000-0000-4000-8000-000000000073', kind: 'search_finished', district: 'home', text: 'I’ll look again on 1 April.', refs: {}, created_at: new Date(Date.now() - 3e6).toISOString() },
      { seq: 2, id: '00000000-0000-4000-8000-000000000072', kind: 'discovery_ready', district: 'arena', text: 'Found someone you may like.', refs: {}, created_at: new Date(Date.now() - 6e6).toISOString() },
    ],
  })
  await page.goto(`/intentions/${world.intentions[0]!.id as string}`)
  await expect(page.getByText('Found someone you may like.')).toBeVisible()
  await expect(page.getByText(/Ongoing search/)).toBeVisible()
  await expect(page.getByText(/next scheduled search|look again on/i)).toHaveCount(0)
  await check(page, 'intention-active')
  await page.getByRole('button', { name: 'Pause this search' }).click()
  await expect(page.getByText('This search is paused, so I am not contacting anyone new.')).toBeVisible()
  await expect(page.getByText(/Ongoing search/)).toHaveCount(0)
  await page.getByRole('button', { name: 'Resume this search' }).click()
  await expect(page.getByRole('button', { name: 'Pause this search' })).toBeVisible()
  await page.getByRole('button', { name: 'Mark as done' }).click()
  await shot(page, 'intention-finish')
  await page.getByRole('dialog').getByRole('button', { name: 'Mark as done' }).click()
  await expect(page.getByText('You told me this one is done.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Cancel this search' })).toBeHidden()
  await check(page, 'intention-done')
})

test('criteria can be changed with a keyboard', async ({ page }) => {
  const world = await enter(page, { intentions: [intention(1)] })
  await page.goto(`/intentions/${world.intentions[0]!.id as string}/edit`)
  await page.getByLabel(/Something else that matters/).fill('Speaks French')
  await page.keyboard.press('Enter')
  const weight = page.getByRole('group', { name: 'How much “Speaks French” matters' })
  await weight.getByRole('radio', { name: 'Prefer' }).focus()
  await page.keyboard.press('ArrowLeft')
  await expect(weight.getByRole('radio', { name: 'Must' })).toBeChecked()
  await page.getByRole('radio', { name: 'Within 50 km' }).check()
  await page.getByRole('radio', { name: /Online is fine too/ }).check()
  await page.getByRole('radio', { name: 'Group of 4' }).check()
  await page.getByRole('radio', { name: /^Selective/ }).check()
  await page.getByRole('radio', { name: 'At most once a month' }).click()
  await expect(page.getByText('Saved for all your goals.')).toBeVisible()
  await check(page, 'intention-edit')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page).toHaveURL(/\/intentions\/[0-9a-f-]{36}$/)
  expect(world.intentions[0]).toMatchObject({ requirements: [{ label: 'Speaks French' }], preferences: [{ label: 'Plays for fun' }], max_distance_km: 50, remote_ok: true, mode: 'group', group_size: 4, autonomy: 'selective' })
  expect(world.calls.find(({ method }) => method === 'PUT')?.body).toMatchObject({ frequency: 'monthly', serendipity_enabled: true })
})

test('failure, retry, a missing page and a phone 320 px wide', async ({ page }) => {
  const world = await enter(page, { intentions: [intention(1)], fail: new Set(['GET /intentions']) })
  await page.goto('/intentions')
  await expect(page.getByRole('heading', { name: 'This did not load' })).toBeVisible()
  await check(page, 'intentions-error')
  world.fail.clear()
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('heading', { name: 'Find a beginner tennis partner' })).toBeVisible()
  await page.setViewportSize({ width: 320, height: 640 })
  for (const path of ['/intentions', '/intentions/new', '/intentions/new?category=professional_networking', `/intentions/${world.intentions[0]!.id as string}`, `/intentions/${world.intentions[0]!.id as string}/edit`]) {
    await page.goto(path)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await check(page, `narrow${path.replaceAll(/[/?=]/g, '-').replace(/-0000.*?(?=-edit|$)/, '-one')}`)
  }
  await page.goto('/intentions/00000000-0000-4000-8000-00000000dead')
  await expect(page.getByRole('heading', { name: 'We could not find that goal' })).toBeVisible()
})
