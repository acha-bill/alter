import { expect, test, type Page } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { discovery, enter, expectNoSideScroll, intention, shot } from '../support/discover'

async function check(page: Page, name: string) {
  await expectNoSideScroll(page)
  await shot(page, name)
  await expectAccessible(page)
}
const none = { considered: 0, investigating: 0, discoveries: 0 }

test('an intention from a category, through questions, to an agent on its way', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/intentions')
  await expect(page.getByRole('heading', { name: 'I do not know who to look for yet' })).toBeVisible()
  await check(page, 'intentions-empty')
  await page.getByRole('link', { name: 'Tell Milo who to look for' }).click()
  await expect(page.getByRole('heading', { name: 'Who should I look for?' })).toBeVisible()
  // Fifteen categories and "Something else".
  await expect(page.locator('section[aria-labelledby=kinds] li')).toHaveCount(16)
  await check(page, 'new-choose')

  await page.getByRole('button', { name: /^Sports/ }).click()
  await page.getByRole('button', { name: 'Continue' }).click()
  await expect(page.getByText('Write a few words first')).toBeVisible()
  await page.getByRole('button', { name: 'Find a beginner badminton partner' }).click()
  await expect(page.getByLabel('What you would like')).toHaveValue('Find a beginner badminton partner')
  await check(page, 'new-describe')
  await page.getByRole('button', { name: 'Continue' }).click()

  await expect(page.getByText('What level should the other person be?')).toBeVisible()
  await check(page, 'new-question')
  await page.getByRole('button', { name: 'Beginner', exact: true }).click()
  await page.getByRole('checkbox', { name: 'Saturday mornings' }).check()
  await check(page, 'new-times')
  await page.getByRole('button', { name: 'Use these times' }).click()

  await expect(page).toHaveURL(/\/intentions\/[0-9a-f-]{36}$/)
  await expect(page.getByText('I will look for people interested in badminton at beginner level, within 25 km of your city centre. They should be free on Saturday mornings.')).toBeVisible()
  await expect(page.getByText('Free on Saturday mornings', { exact: true })).toBeVisible()
  await check(page, 'draft-summary')
  expect(world.intentions[0]).toMatchObject({ category: 'sports', availability: ['sat_morning'], status: 'draft' })
  await page.getByRole('button', { name: 'Send my agent out' }).click()
  await expect(page.getByText('I’ll look for people who fit as I explore the island, even when you’re away.')).toBeVisible()
  expect(world.intentions[0]).toMatchObject({ status: 'active' })
})

test('own words, going back, and skipping the questions', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/intentions/new')
  await page.getByLabel('In your own words').fill('someone to do things with')
  await page.getByRole('button', { name: 'Continue' }).click()
  await expect(page.getByText('Tap an answer to go on.')).toBeVisible()
  // This question has to be answered, so it cannot be skipped.
  await expect(page.getByRole('button', { name: /^Skip the questions/ })).toBeHidden()
  await page.getByRole('button', { name: 'Go back one step' }).click()
  await expect(page.getByLabel('In your own words')).toHaveValue('someone to do things with')
  await page.getByLabel('In your own words').fill('a tennis partner')
  await page.getByRole('button', { name: 'Continue' }).click()
  await page.getByRole('button', { name: 'Skip the questions and show the summary' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'a tennis partner' })).toBeVisible()
  await page.getByRole('button', { name: 'Delete this draft' }).click()
  await page.getByRole('button', { name: 'Delete the draft' }).click()
  await expect(page).toHaveURL(/\/intentions$/)
  expect(world.intentions[0]).toMatchObject({ status: 'cancelled' })
})

test('dating uses the same setup, private criteria and activation as other intentions', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/intentions/new')
  await page.getByRole('button', { name: /^Relationships/ }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Relationships' })).toBeVisible()
  await page.getByLabel('What you would like').fill('Find someone interested in a serious relationship')
  await page.getByRole('button', { name: 'Continue' }).click()
  await page.getByRole('button', { name: 'Skip the questions and show the summary' }).click()
  await expect(page.getByRole('radio', { name: 'Playful Sidekick' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'See all personalities' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Suggest questions for my goal' }).click()
  await expect(page.getByRole('button', { name: 'What does a good weekend look like?' })).toBeVisible()
  await page.getByRole('button', { name: 'What kind of relationship are you looking for?' }).click()
  const done = page.getByRole('button', { name: 'Done with this question' })
  const send = page.getByRole('button', { name: 'Send my agent out' })
  await page.getByRole('button', { name: 'Long-term', exact: true }).click()
  await expect(done).toBeDisabled()
  await expect(send).toBeDisabled()
  await page.getByRole('radio', { name: 'Allow follow-up' }).check()
  await expect(done).toBeDisabled()
  await expect(send).toBeDisabled()
  await page.getByRole('radio', { name: 'Keep private' }).check()
  await page.getByRole('checkbox', { name: 'Long-term' }).check()
  await expect(done).toBeEnabled()
  await page.getByRole('radio', { name: 'Required' }).check()
  await expect(page.getByRole('radio', { name: 'Keep private' })).toBeChecked()
  await expect(page.getByRole('radio', { name: 'Allow follow-up' })).not.toBeChecked()
  await expectNoSideScroll(page)
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Done with this question' }).click()
  await page.getByRole('button', { name: 'Send my agent out' }).click()
  await expect.poll(() => world.intentions[0]?.status).toBe('active')
  expect(world.intentions[0]).toMatchObject({ category: 'dating',
    match_questions: [{ answer: 'Long-term', acceptable: ['Long-term'], required: true, ask: false }] })
  expect(world.calls.some(c => c.method === 'PATCH' && c.path === '/me')).toBe(false)
})

test('a full plan offers a swap and leaves the choice open', async ({ page }) => {
  const world = await enter(page, { intentions: [intention(1), intention(2, { category: 'learning', objective: 'Find someone to practise French with', topics: ['french'], status: 'draft', progress: none })] })
  await page.goto(`/intentions/${world.intentions[1]!.id as string}`)
  await page.getByRole('button', { name: 'Send my agent out' }).click()
  const dialog = page.getByRole('dialog', { name: 'Milo can look for one thing at a time' })
  await expect(dialog.getByRole('link', { name: 'See what Premium includes' })).toBeVisible()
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
  await expect(page.getByText('I have compared 4 people with what you asked for. I am asking 1 agent about the details now. This has led to 1 introduction in your Discoveries.')).toBeVisible()
  await expect(page.getByText('Which city in Japan are you visiting?')).toBeVisible()
  await expect(page.getByText('Time ran out. Nobody found.')).toBeVisible()
  await expect(page.getByText('High priority')).toHaveCount(0)
  await check(page, 'intentions-list')
  // A finished search arrives as a World event. The numbers follow without a reload.
  world.intentions[0]!.progress = { considered: 7, investigating: 0, discoveries: 0, note: 'Nobody else fits yet.' }
  world.push('world.event')
  await expect(page.getByText('I have compared 7 people with what you asked for. Nobody else fits yet.')).toBeVisible()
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
  await expect(page.getByText('Saved for all your intentions.')).toBeVisible()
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
  await expect(page.getByRole('heading', { name: 'We could not find that intention' })).toBeVisible()
})
