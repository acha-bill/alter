import { expect, test } from '../support/fixtures'
import { enter, apiFor, expectNoSidewaysScroll } from '../support/me'
import { enter as enterExample } from '../support/discover'
import { expectAccessible } from '../support/axe'
import { compatibilityIntro, reviewPlan, showQuestions } from '../support/onboarding'

test.use({ trace: 'off', screenshot: 'off' })

const relationship = 'What kind of relationship are you looking for?'
const venture = 'Which part of the business would you lead?'

const scenarios = [
  {
    category: 'dating', idea: 'Dating', question: relationship, absent: venture,
    answer: 'Long-term', accept: 'Long-term', ask: false,
  },
  {
    category: 'entrepreneurship', idea: 'Co-founders', question: venture, absent: relationship,
    answer: 'Engineering', accept: 'Sales', ask: true,
  },
]

for (const scenario of scenarios) {
  test(`onboard for ${scenario.category} with private matching, optional follow-up and one active Free search`, async ({ page }) => {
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
    await click(scenario.answer)
    await expect(page.getByText('Preferred · No follow-up', { exact: true })).toBeVisible()
    await expect(page.getByRole('radio', { name: 'Allow follow-up' })).toBeHidden()
    await page.getByRole('button', { name: /Match settings/ }).click()
    await expect(page.getByText(/check existing answers privately/i)).toBeVisible()
    await page.getByRole('radio', { name: 'Required', exact: true }).check()
    await expect(done).toBeDisabled()
    await page.getByRole('checkbox', { name: scenario.accept, exact: true }).check()
    await expect(done).toBeEnabled()
    await expect(advance).toBeHidden()
    const followUp = page.getByRole('radio', { name: 'Allow follow-up' })
    await expect(page.getByRole('radio', { name: 'Keep private' })).toBeChecked()
    await expect(page.getByText(/without an answer that fits, I’ll skip the introduction/i)).toBeVisible()
    await expect(followUp).not.toBeChecked()
    await expect(page.getByRole('checkbox', { name: 'Let my agent ask this question' })).toHaveCount(0)
    if (scenario.ask) {
      await followUp.check()
      await expect(page.getByText(/they may see the question, but your answers and preferences stay private/i)).toBeVisible()
    }
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
    await done.click()
    await expect(advance).toBeEnabled()
    const decision = scenario.ask ? 'Follow-up allowed' : 'No follow-up'
    await page.reload()
    await expect(page.getByText(decision, { exact: true })).toBeVisible()
    await expect(page.getByText('Your answer · ' + scenario.answer)).toBeVisible()
    await expect(page.getByText('Required · ' + scenario.accept)).toBeVisible()
    await advance.click()
    await reviewPlan(page)
    await expect(page.getByText(scenario.question).first()).toBeVisible()
    await expect(page.getByText(decision, { exact: true })).toBeVisible()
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
      items: { id: string; category: string; match_questions: { question: string; answer: string; acceptable: string[]; required: boolean; ask: boolean }[] }[]
      capacity: { used: number; limit: number }
    }
    expect(capacity).toMatchObject({ used: 1, limit: 1 })
    expect(items.length).toBe(1)
    expect(items[0]?.category).toBe(scenario.category)
    const q = items[0]?.match_questions[0]
    expect(q?.question === scenario.question && q?.answer === scenario.answer && q.acceptable.length === 1 &&
      q.acceptable[0] === scenario.accept && q.required && q.ask === scenario.ask).toBe(true)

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
  await page.getByLabel('Your answer').fill('Written notes')
  await page.getByLabel('Answers you’d accept').fill('Live review')
  await page.getByRole('button', { name: /Match settings/ }).click()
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
  await expect(resumed.getByText('No follow-up', { exact: true })).toBeVisible()
  const api = await apiFor(resumed)
  const { items, capacity } = await api('GET', '/v1/intentions') as { items: { status: string }[]; capacity: { used: number } }
  expect(items.map(item => item.status)).toEqual(['draft'])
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
  await page.getByRole('button', { name: /Match settings/ }).click()
  await page.getByRole('radio', { name: 'Allow follow-up' }).check()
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
