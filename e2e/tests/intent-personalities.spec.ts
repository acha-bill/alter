import { expect, test } from '../support/fixtures'
import { enter, apiFor, expectNoSidewaysScroll } from '../support/me'
import { enter as enterExample } from '../support/discover'
import { expectAccessible } from '../support/axe'
import { compatibilityIntro, reviewPlan, showQuestions } from '../support/onboarding'

test.use({ trace: 'off', screenshot: 'off' })

type Check = { question: string; answer: string; acceptable: string[]; accept_any?: boolean; required: boolean; ask: boolean }

const relationship = 'What kind of relationship are you looking for?'
const askNotice = 'I may ask their agent this question if needed. Your answers stay private.'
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
    await screen('Tell me about yourself')
    await click('Continue')
    await showQuestions(page, { example: scenario.idea })
    await expect(page.getByText('Tell me your answer and what you’d accept. I’ll check both privately.')).toBeVisible()
    await expect(page.getByRole('button', { name: scenario.absent })).toHaveCount(0)
    await click(scenario.question)
    const advance = page.getByRole('button', { name: 'Meet my agent' })
    const done = page.getByRole('button', { name: 'Done with this question' })
    await expect(advance).toBeHidden()
    await expect(compatibilityIntro(page)).toBeHidden()
    await expect(done).toBeDisabled()
    await expect(page.getByText(/If their answer is missing|Match settings|Keep private|follow-up/i)).toHaveCount(0)
    await expect(page.getByText(askNotice)).toBeVisible()
    await expect(page.getByRole('radio', { name: 'Preferred', exact: true })).toBeChecked()
    const any = page.getByRole('checkbox', { name: 'Any answer is fine', exact: true })
    await expect(any).not.toBeChecked()
    await click(scenario.answer)
    await expect(done).toBeDisabled()
    await click(scenario.question)
    await expect(advance).toBeDisabled()
    await click(scenario.question)
    await page.getByRole('radio', { name: 'Required', exact: true }).check()
    await expect(done).toBeDisabled()
    await page.getByRole('checkbox', { name: scenario.accept, exact: true }).check()
    await expect(any).not.toBeChecked()
    await expect(done).toBeEnabled()
    await expect(advance).toBeHidden()
    await expect(page.getByRole('radio', { name: /Keep private|Allow follow-up/ })).toHaveCount(0)
    await expect(page.getByRole('checkbox', { name: 'Let my agent ask this question' })).toHaveCount(0)
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
    await done.click()
    await expect(advance).toBeEnabled()
    await page.reload()
    await expect(page.getByText('Your answer · ' + scenario.answer)).toBeVisible()
    await expect(page.getByText('Required · ' + scenario.accept)).toBeVisible()
    await expect(page.getByText(/No follow-up|Follow-up allowed/i)).toHaveCount(0)
    await advance.click()
    await reviewPlan(page)
    await expect(page.getByText(scenario.question).first()).toBeVisible()
    await expect(page.getByText(/No follow-up|Follow-up allowed/i)).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Edit personality' })).toHaveCount(0)
    await click('Edit intent')
    await screen('What matters in a match?')
    await expect(compatibilityIntro(page)).toBeVisible()
    await expect(page.getByText(scenario.question, { exact: true })).toBeVisible()
    await click(scenario.question)
    await expect(page.getByRole('button', { name: 'Save and review' })).toBeHidden()
    await click('Done with this question')
    await click('Save and review')
    await screen('Here’s my plan')
    await click('Look online instead')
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
  const any = page.getByRole('checkbox', { name: 'Any answer is fine', exact: true })
  const specific = page.getByRole('checkbox', { name: 'Long-term', exact: true })
  const done = page.getByRole('button', { name: 'Done with this question' })
  const required = page.getByRole('radio', { name: 'Required', exact: true })
  await page.getByLabel('First name').fill('Ari')
  await click('Continue')
  await expect(page.getByRole('heading', { name: 'Tell me about yourself' })).toBeVisible()
  await click('Continue')
  await showQuestions(page, { example: 'Dating' })
  await click(relationship)
  await any.check()
  await expect(done).toBeDisabled()
  await expect(required).toBeHidden()
  await click('Long-term')
  await expect(done).toBeEnabled()
  await any.uncheck()
  await expect(done).toBeDisabled()
  await specific.check()
  await required.check()
  await any.check()
  await expect(required).toBeHidden()
  await expect(specific).not.toBeChecked()
  await expectNoSidewaysScroll(page)
  await expectAccessible(page)
  await done.click()
  await page.reload()
  await expect(page.getByText('Your answer · Long-term')).toBeVisible()
  await expect(page.getByText('Any answer is fine', { exact: true })).toBeVisible()
  await click('Meet my agent')
  await reviewPlan(page)
  await expect(page.getByRole('button', { name: 'Edit intent' })).toBeVisible()
  await expect(page.getByRole('radio', { name: /^(Low|Normal|High)$/ })).toHaveCount(0)
  await expect(page.getByText(/^(Low|Normal|High) priority$/)).toHaveCount(0)
  await expect(page.getByText('Any answer is fine', { exact: true })).toBeVisible()
  await click('Look online instead')
  await click('Send Pip out')
  await expect(page.getByRole('heading', { name: 'Pip is out in the World' })).toBeVisible()

  const api = await apiFor(page)
  const { items } = await api('GET', '/v1/intentions') as { items: { id: string; match_questions: Check[] }[] }
  expect(items).toHaveLength(1)
  const intent = items[0]!
  expect('priority' in intent).toBe(false)
  const q = intent.match_questions[0]
  expect(q?.question === relationship && q.answer === 'Long-term' && q.accept_any === true &&
    q.acceptable.length === 0 && !q.required && !q.ask).toBe(true)

  await page.goto(`/intentions/${intent.id}/edit`)
  await click(relationship)
  await expect(any).toBeChecked()
  await expect(page.getByText('Priority for this search')).toHaveCount(0)
  await any.uncheck()
  await expect(specific).not.toBeChecked()
  const save = page.getByRole('button', { name: 'Save changes' })
  await expect(done).toBeDisabled()
  await expect(save).toBeDisabled()
  await any.check()
  await specific.check()
  await expect(any).not.toBeChecked()
  await done.click()
  await save.click()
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
  await expect(page.getByRole('heading', { name: 'Tell me about yourself' })).toBeVisible()
  await click('Continue')
  await showQuestions(page, { example: 'Mentors' })
  await click('Write a question')
  const question = 'What kind of feedback do you prefer?'
  await page.getByLabel('Your question').fill(question)
  await expect(page.getByText(askNotice)).toHaveCount(0)
  await expect(page.getByText(/If their answer is missing|Keep private|follow-up/i)).toHaveCount(0)
  const done = page.getByRole('button', { name: 'Done with this question' })
  await page.getByLabel('Answers you’d accept').fill('Live review')
  await expect(done).toBeDisabled()
  await page.getByLabel('Your answer').fill('   ')
  await expect(done).toBeDisabled()
  await page.getByLabel('Your answer').fill('Not sure')
  await expect(done).toBeDisabled()
  await page.getByLabel('Your answer').fill('Written notes')
  await expect(done).toBeEnabled()
  await page.getByRole('radio', { name: 'Required', exact: true }).check()
  await click('Done with this question')
  await click('Meet my agent')
  await expect(page.getByRole('heading', { level: 1, name: 'Meet your agent' })).toBeVisible()

  // This tab inherits the login, but has no opener whose session drafts it could copy.
  const resumed = await context.newPage()
  await resumed.goto('/onboarding')
  await reviewPlan(resumed)
  await expect(resumed.getByText(/I’ll look for .*mentor/i)).toBeVisible()
  await expect(resumed.getByText(question, { exact: true })).toBeVisible()
  await expect(resumed.getByText('Your answer · Written notes')).toBeVisible()
  await expect(resumed.getByText('Required · Live review')).toBeVisible()
  await expect(resumed.getByText(/No follow-up|Follow-up allowed/i)).toHaveCount(0)
  const api = await apiFor(resumed)
  const { items, capacity } = await api('GET', '/v1/intentions') as { items: { status: string; match_questions: { ask: boolean }[] }[]; capacity: { used: number } }
  expect(items.map(item => item.status)).toEqual(['draft'])
  expect(items[0]?.match_questions.map(q => q.ask)).toEqual([false])
  expect(capacity.used).toBe(0)
})

test('changing the goal replaces its questions and follow-up permissions before review', async ({ page }) => {
  test.setTimeout(90_000)
  await enter(page)
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  await page.getByLabel('First name').fill('Ari')
  await click('Continue')
  await expect(page.getByRole('heading', { name: 'Tell me about yourself' })).toBeVisible()
  await click('Continue')
  await showQuestions(page, { example: 'Dating' })
  await click(relationship)
  await click('Long-term')
  await page.getByRole('checkbox', { name: 'Long-term', exact: true }).check()
  await click('Done with this question')
  await click('Meet my agent')
  await reviewPlan(page)
  await click('Edit intent')
  await click('Remove question 1')
  await click('Back')
  await expect(page.getByRole('heading', { level: 1, name: 'Here’s my plan' })).toBeVisible()
  await expect(page.getByText(relationship, { exact: true })).toBeVisible()
  await click('Edit intent')
  await expect(page.getByText(relationship, { exact: true })).toBeVisible()
  await click('Change goal')
  await showQuestions(page, { example: 'Co-founders' })
  await expect(page.getByRole('button', { name: venture })).toBeVisible()
  await expect(page.getByText(relationship, { exact: true })).toHaveCount(0)
  await expect(page.getByText('Follow-up allowed', { exact: true })).toHaveCount(0)
  await click('Save and review')
  await expect(page.getByRole('heading', { level: 1, name: 'Here’s my plan' })).toBeVisible()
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
  await page.getByLabel(question).fill('Casual')
  await expectNoSidewaysScroll(page)
  await page.getByRole('button', { name: 'Save private answer' }).click()
  await expect(page.getByRole('button', { name: 'Needs you 0' })).toBeVisible()
  await expect(page.getByLabel(question)).toHaveCount(0)
  expect(saved).toBe(true)
})
