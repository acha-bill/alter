import { expect, test } from '../support/fixtures'
import { enter, apiFor, expectNoSidewaysScroll } from '../support/me'
import { enter as enterExample } from '../support/discover'
import { expectAccessible } from '../support/axe'
import { describeGoal, openChecks, question as row, skipCompatibility } from '../support/onboarding'

test.use({ trace: 'off', screenshot: 'off' })

type Check = { question: string; answer: string; acceptable: string[]; accept_any?: boolean; required: boolean; ask: boolean }

const relationship = 'What kind of relationship are you looking for?'
const askNotice = /I’ll ask this before I introduce you to anyone/
const venture = 'Which part of the business would you lead?'

const scenarios = [
  {
    category: 'dating', idea: 'Dating', question: relationship, absent: venture,
    answer: 'Long-term', accept: 'Long-term',
  },
  {
    category: 'entrepreneurship', idea: 'Co-founders', question: venture, absent: relationship,
    answer: 'Engineering', accept: 'Sales',
  },
]

for (const scenario of scenarios) {
  test(`onboard for ${scenario.category} with private matching, automatic clarification and one active Free search`, async ({ page }) => {
    test.setTimeout(90_000)
    await enter(page)
    const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
    const screen = (name: string) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
    await page.getByLabel('First name').fill('Ari')
    await click('Continue')
    await describeGoal(page, { example: scenario.idea })
    // Only questions for this goal are offered, and nothing is chosen for the member.
    await expect(row(page, scenario.absent)).toHaveCount(0)
    await row(page, scenario.question).click()
    await screen(scenario.question)
    await expect(page.getByRole('radio', { checked: true })).toHaveCount(0)
    await expect(page.getByText(/If their answer is missing|Match settings|Keep private|follow-up/i)).toHaveCount(0)
    await expect(page.getByText(askNotice)).toBeVisible()
    await expect(page.getByRole('group', { name: /What would you like them to say/ })).toHaveCount(0)
    await page.getByRole('radio', { name: scenario.answer, exact: true }).check()
    const any = page.getByRole('checkbox', { name: 'I don’t mind', exact: true })
    await expect(any).not.toBeChecked()
    const save = page.getByRole('button', { name: 'Save this question' })
    await expect(save).toBeDisabled()
    await page.getByRole('checkbox', { name: scenario.accept, exact: true }).check()
    await expect(any).not.toBeChecked()
    await page.getByRole('checkbox', { name: 'Their answer must match' }).check()
    await expect(save).toBeEnabled()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
    await save.click()
    await skipCompatibility(page)
    await click('Look online instead')
    await page.reload()
    await openChecks(page)
    await expect(row(page, scenario.question)).toContainText(`You: ${scenario.answer} · Them: ${scenario.accept} · Must match`)
    await expect(page.getByText(/No follow-up|Follow-up allowed/i)).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Edit personality' })).toHaveCount(0)
    await click('See my plan')
    await click('Send Pip out')
    await screen('Pip is out in the World')

    const api = await apiFor(page)
    const { items, capacity } = await api('GET', '/v1/intentions') as {
      items: { id: string; category: string; match_questions: Check[] }[]
      capacity: { used: number; limit: number }
    }
    expect(capacity).toMatchObject({ used: 1, limit: 1 })
    expect(items.length).toBe(1)
    expect(items[0]?.category).toBe(scenario.category)
    const q = items[0]?.match_questions[0]
    expect(q?.question === scenario.question && q?.answer === scenario.answer && q.acceptable.length === 1 &&
      q.acceptable[0] === scenario.accept && !q.accept_any && q.required && q.ask === true).toBe(true)

    if (scenario.category === 'dating') {
      const { id } = await api('POST', '/v1/intentions', { category: 'entrepreneurship', objective: 'Find a cofounder for a café project' })
      await page.goto(`/intentions/${id}`)
      await expect(page.getByRole('radio', { name: 'Curious Explorer' })).toHaveCount(0)
      await click('Send my agent out')
      await expect(page.getByRole('dialog')).toContainText(/one thing at a time/i)
      const current = await api('GET', '/v1/intentions/' + items[0]!.id)
      expect(current.status).toBe('active')
    }
  })
}

test('any answer is an explicit preference that survives review and can be replaced in the app', async ({ page }) => {
  test.setTimeout(90_000)
  await enter(page)
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  const any = page.getByRole('checkbox', { name: 'I don’t mind', exact: true })
  const specific = page.getByRole('checkbox', { name: 'Long-term', exact: true })
  const save = page.getByRole('button', { name: 'Save this question' })
  const must = page.getByRole('checkbox', { name: 'Their answer must match' })
  await page.getByLabel('First name').fill('Ari')
  await click('Continue')
  await describeGoal(page, { example: 'Dating' })
  await skipCompatibility(page)
  await click('Look online instead')
  await openChecks(page)
  await row(page, relationship).click()
  await expect(any).toHaveCount(0)
  await page.getByRole('radio', { name: 'Long-term', exact: true }).check()
  await expect(save).toBeDisabled()
  await any.check()
  await expect(must).toHaveCount(0)
  await expect(save).toBeEnabled()
  await any.uncheck()
  await expect(save).toBeDisabled()
  await specific.check()
  await must.check()
  await any.check()
  await expect(must).toHaveCount(0)
  await expect(specific).not.toBeChecked()
  await expectNoSidewaysScroll(page)
  await expectAccessible(page)
  await save.click()
  await skipCompatibility(page)
  await page.reload()
  await openChecks(page)
  await expect(row(page, relationship)).toContainText('You: Long-term · Them: any answer')
  await click('See my plan')
  await click('Send Pip out')
  await expect(page.getByRole('heading', { name: 'Pip is out in the World' })).toBeVisible()

  const api = await apiFor(page)
  const { items } = await api('GET', '/v1/intentions') as { items: { id: string; match_questions: Check[] }[] }
  expect(items).toHaveLength(1)
  const intent = items[0]!
  expect('priority' in intent).toBe(false)
  const q = intent.match_questions[0]
  expect(q?.question === relationship && q.answer === 'Long-term' && q.accept_any === true &&
    q.acceptable.length === 0 && !q.required && q.ask).toBe(true)

  await page.goto(`/intentions/${intent.id}/edit`)
  await click(relationship)
  const anyAnswer = page.getByRole('checkbox', { name: 'Any answer is fine' })
  await expect(anyAnswer).toBeChecked()
  await expect(page.getByText('Priority for this search')).toHaveCount(0)
  await anyAnswer.uncheck()
  await expect(specific).not.toBeChecked()
  const changes = page.getByRole('button', { name: 'Save changes' })
  const done = page.getByRole('button', { name: 'Done with this question' })
  await expect(done).toBeDisabled()
  await expect(changes).toBeDisabled()
  await anyAnswer.check()
  await specific.check()
  await expect(anyAnswer).not.toBeChecked()
  await done.click()
  await changes.click()
  await expect(page).toHaveURL(`/intentions/${intent.id}`)
  const updated = await api('GET', '/v1/intentions/' + intent.id) as { match_questions: Check[] }
  const changed = updated.match_questions[0]
  expect(changed?.answer === 'Long-term' && !changed.accept_any &&
    changed.acceptable.length === 1 && changed.acceptable[0] === 'Long-term').toBe(true)
})

test('a fresh tab resumes the saved goal and private criteria before activation', async ({ page, context }) => {
  test.setTimeout(90_000)
  await enter(page)
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  await page.getByLabel('First name').fill('Ari')
  await click('Continue')
  await describeGoal(page, { example: 'Mentors' })
  await skipCompatibility(page)
  await click('Look online instead')
  await openChecks(page)
  await row(page, 'Write your own question').click()
  const question = 'What kind of feedback do you prefer?'
  await page.getByLabel('Your question', { exact: true }).fill(question)
  await expect(page.getByText(askNotice)).toBeVisible()
  await expect(page.getByText(/If their answer is missing|Keep private|follow-up/i)).toHaveCount(0)
  const save = page.getByRole('button', { name: 'Save this question' })
  const answer = page.getByLabel('Your answer', { exact: true })
  await expect(save).toBeDisabled()
  await answer.fill('Not sure')
  await expect(page.getByText(/I can’t compare that answer/)).toBeVisible()
  await answer.fill('Written notes')
  await page.getByRole('checkbox', { name: 'A different answer' }).check()
  await page.getByLabel('The answer you’d like from them').fill('Live review')
  await page.getByRole('checkbox', { name: 'Their answer must match' }).check()
  await expect(page.getByText(/or they skip it, I won’t introduce you/)).toBeVisible()
  const kept = page.waitForResponse(response => response.request().method() === 'PATCH' && /\/v1\/intentions\//.test(response.url()))
  await save.click()
  expect((await kept).ok()).toBe(true)
  await skipCompatibility(page)

  // This tab inherits the login, but has no opener whose session drafts it could copy.
  const resumed = await context.newPage()
  await resumed.goto('/onboarding')
  await expect(resumed.getByRole('heading', { level: 1, name: 'Here’s my plan' })).toBeVisible()
  await expect(resumed.getByText(/I’ll look for .*mentor/i)).toBeVisible()
  await openChecks(resumed)
  await expect(row(resumed, question)).toContainText('You: Written notes · Them: Live review · Must match')
  await expect(resumed.getByText(/No follow-up|Follow-up allowed/i)).toHaveCount(0)
  const api = await apiFor(resumed)
  const { items, capacity } = await api('GET', '/v1/intentions') as { items: { status: string; match_questions: { ask: boolean }[] }[]; capacity: { used: number } }
  expect(items.map(item => item.status)).toEqual(['draft'])
  expect(items[0]?.match_questions.map(q => q.ask)).toEqual([true])
  expect(capacity.used).toBe(0)
})

test('changing the goal replaces its questions and follow-up permissions before it starts', async ({ page }) => {
  test.setTimeout(90_000)
  await enter(page)
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  await page.getByLabel('First name').fill('Ari')
  await click('Continue')
  await describeGoal(page, { example: 'Dating' })
  await skipCompatibility(page)
  await click('Look online instead')
  await openChecks(page)
  await row(page, relationship).click()
  await page.getByRole('radio', { name: 'Long-term', exact: true }).check()
  await page.getByRole('checkbox', { name: 'Long-term', exact: true }).check()
  await click('Save this question')
  await expect(row(page, relationship)).toContainText('You: Long-term')
  await click('Back')
  await describeGoal(page, { example: 'Co-founders' })
  await skipCompatibility(page)
  await click('Look online instead')
  await openChecks(page)
  await expect(row(page, venture)).toBeVisible()
  await expect(row(page, relationship)).toHaveCount(0)
  await expect(page.getByText('Follow-up allowed', { exact: true })).toHaveCount(0)
  const api = await apiFor(page)
  const { items } = await api('GET', '/v1/intentions') as { items: { category: string; status: string; match_questions: unknown[] }[] }
  expect(items.map(i => [i.category, i.status, i.match_questions.length])).toEqual([['entrepreneurship', 'draft', 0]])
})

test('private answer from Agent updates only goes to the match-answer endpoint', async ({ page }) => {
  await enterExample(page)
  const id = crypto.randomUUID()
  const question = 'What pace of play do you enjoy?'
  let saved = false
  await page.route(/\/v1\/world\/conversations\?.*$/, route => route.fulfill({ json: {
    items: [{ id, district:'cafe', updated_at:new Date().toISOString(), status:'closed', spontaneous:true, checks:[], exchange:[],
      intention_id:crypto.randomUUID(), intention_label:'Find a tennis partner', match_followup: saved ? undefined : question,
      partner:{ name:'Fern', avatar_id:'moss', accent:'default', accessory:'none', test_member:true } }],
    counts:{ all:1,pending:saved?0:1,introductions:0,chats:1,checks:0 }, next_cursor:null,
  } }))
  await page.route('**/v1/world/conversations/*/transcript', route => route.fulfill({ json: { items: [] } }))
  await page.route('**/v1/world/conversations/*/match-answer', route => {
    saved = route.request().method() === 'POST' && route.request().postDataJSON().answer === 'Casual'
    return route.fulfill({ status: 204 })
  })
  await page.goto('/discoveries?view=chats')
  await page.getByRole('button', { name: /Fern/ }).click()
  // The same answers its owner chose from, so the two can be compared.
  await page.getByRole('group', { name: question }).getByRole('radio', { name: 'Casual', exact: true }).check()
  await expectNoSidewaysScroll(page)
  await page.getByRole('button', { name: 'Save private answer' }).click()
  await expect(page.getByRole('button', { name: 'Needs you 0' })).toBeVisible()
  await expect(page.getByRole('group', { name: question })).toHaveCount(0)
  expect(saved).toBe(true)
})
