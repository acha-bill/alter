import { expect, test } from '../support/fixtures'
import { enter, apiFor, expectNoSidewaysScroll } from '../support/me'
import { enter as enterExample } from '../support/discover'
import { expectAccessible } from '../support/axe'
import { reviewPlan } from '../support/onboarding'

test.use({ trace: 'off', screenshot: 'off' })

const relationship = 'What kind of relationship are you looking for?'
const venture = 'Which part of the business would you lead?'

const scenarios = [
  {
    category: 'dating', idea: 'Find a relationship', question: relationship, absent: venture,
    answer: 'Long-term', accept: 'Long-term', ask: false,
    opening: 'Ask gently about a perfect Sunday', followup: 'Ask what makes them feel at ease',
    voice: 'Warm Encourager', personality: 'warm_encourager',
  },
  {
    category: 'entrepreneurship', idea: 'Build something', question: venture, absent: relationship,
    answer: 'Engineering', accept: 'Sales', ask: true,
    opening: 'Get straight to the business problem', followup: 'Check what each person could commit',
    voice: 'Careful Researcher', personality: 'careful_researcher',
  },
]

for (const scenario of scenarios) {
  test(`onboard for ${scenario.category} with private criteria, tailored personality and one active Free search`, async ({ page }) => {
    test.setTimeout(90_000)
    await enter(page)
    const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
    const screen = (name: string) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
    await click(scenario.idea)
    await click('Continue with this idea')
    await page.getByLabel('First name').fill('Ari')
    await click('Continue')
    await screen('Tell me about yourself')
    await click('Continue')
    await screen('Who would be a good match?')
    await expect(page.getByRole('button', { name: scenario.absent })).toHaveCount(0)
    await click(scenario.question)
    const advance = page.getByRole('button', { name: 'Choose a personality' })
    await expect(advance).toBeDisabled()
    await click(scenario.answer)
    await page.getByRole('radio', { name: 'Required', exact: true }).check()
    await expect(advance).toBeDisabled()
    await page.getByRole('checkbox', { name: scenario.accept, exact: true }).check()
    const mayAsk = page.getByRole('checkbox', { name: 'Let my agent ask this question' })
    await expect(mayAsk).not.toBeChecked()
    if (scenario.ask) await mayAsk.check()
    await click('Done with this question')
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
    await advance.click()
    await screen('How should I approach them?')
    const opening = page.getByRole('radio', { name: scenario.opening })
    const followup = page.getByRole('radio', { name: scenario.followup })
    await opening.check()
    await followup.check()
    await expect(page.getByRole('heading', { level: 2, name: scenario.voice })).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
    await page.reload()
    await expect(opening).toBeChecked()
    await expect(followup).toBeChecked()
    await click('Meet my agent')
    await reviewPlan(page)
    await expect(page.getByText(scenario.question).first()).toBeVisible()
    await expect(page.getByText(scenario.voice).first()).toBeVisible()
    await click('Edit match questions')
    await screen('Who would be a good match?')
    await expect(page.getByText(scenario.question, { exact: true })).toBeVisible()
    await click('Save and review')
    await screen('Here’s my plan')
    await click('Edit personality')
    await screen('How should I approach them?')
    await expect(opening).toBeChecked()
    await expect(followup).toBeChecked()
    await click('Save and review')
    await screen('Here’s my plan')
    await click('Look online instead')
    await click('Send Pip out')
    await screen('Pip is out in the World')

    const api = await apiFor(page)
    const { items, capacity } = await api('GET', '/v1/intentions') as {
      items: { id: string; category: string; personality_id: string; match_questions: { question: string; answer: string; acceptable: string[]; required: boolean; ask: boolean }[] }[]
      capacity: { used: number; limit: number }
    }
    expect(capacity).toMatchObject({ used: 1, limit: 1 })
    expect(items.length).toBe(1)
    expect(items[0]?.category).toBe(scenario.category)
    expect(items[0]?.personality_id).toBe(scenario.personality)
    const q = items[0]?.match_questions[0]
    expect(q?.question === scenario.question && q?.answer === scenario.answer && q.acceptable.length === 1 &&
      q.acceptable[0] === scenario.accept && q.required && q.ask === scenario.ask).toBe(true)

    if (scenario.category === 'dating') {
      const { id } = await api('POST', '/v1/intentions', { category: 'entrepreneurship', objective: 'Find a cofounder for a café project', personality_id: 'curious_explorer' })
      await page.goto(`/intentions/${id}`)
      await expect(page.getByRole('radio', { name: 'Curious Explorer' })).toBeChecked()
      await click('Send my agent out')
      await expect(page.getByRole('dialog')).toContainText(/one thing at a time/i)
      const current = await api('GET', '/v1/intentions/' + items[0]!.id)
      expect(current.status).toBe('active')
    }
  })
}

test('a fresh tab resumes the saved goal, private criteria and personality before activation', async ({ page, context }) => {
  test.setTimeout(90_000)
  await enter(page)
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  await click('Find a mentor')
  await click('Continue with this idea')
  await page.getByLabel('First name').fill('Ari')
  await click('Continue')
  await expect(page.getByRole('heading', { name: 'Tell me about yourself' })).toBeVisible()
  await click('Continue')
  await click('Write a question')
  const question = 'What kind of feedback do you prefer?'
  await page.getByLabel('Your question').fill(question)
  await page.getByLabel('Your answer').fill('Written notes')
  await page.getByLabel('Answers you’d accept').fill('Live review')
  await page.getByRole('radio', { name: 'Required', exact: true }).check()
  await click('Done with this question')
  await click('Choose a personality')
  await click('Choose another personality')
  await page.getByRole('radio', { name: 'Dry Wit' }).check()
  await click('Meet my agent')
  await expect(page.getByRole('heading', { level: 1, name: 'Meet your agent' })).toBeVisible()

  // This tab inherits the login, but has no opener whose session drafts it could copy.
  const resumed = await context.newPage()
  await resumed.goto('/onboarding')
  await reviewPlan(resumed)
  await expect(resumed.getByText(/I’ll look for .*mentor/i)).toBeVisible()
  await expect(resumed.getByText(/Dry Wit/).first()).toBeVisible()
  await expect(resumed.getByText(question, { exact: true })).toBeVisible()
  await expect(resumed.getByText('Your answer · Written notes')).toBeVisible()
  await expect(resumed.getByText('Required · Live review')).toBeVisible()
  await expect(resumed.getByText('Private comparison only')).toBeVisible()
  const api = await apiFor(resumed)
  const { items, capacity } = await api('GET', '/v1/intentions') as { items: { status: string }[]; capacity: { used: number } }
  expect(items.map(item => item.status)).toEqual(['draft'])
  expect(capacity.used).toBe(0)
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
