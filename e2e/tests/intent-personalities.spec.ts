import { expect, test } from '../support/fixtures'
import { enter, apiFor, expectNoSidewaysScroll } from '../support/me'
import { enter as enterExample } from '../support/discover'
import { expectAccessible } from '../support/axe'

test.use({ trace: 'off', screenshot: 'off' })

test('onboard with a relationship intent, save a private answer and keep Free at one active search', async ({ page }) => {
  test.setTimeout(90_000)
  await enter(page)
  const click = (name: string) => page.getByRole('button', { name, exact: true }).first().click()
  await click('Find a relationship')
  await click('Continue with this idea')
  await page.getByLabel('First name').fill('Ari')
  await page.getByRole('button', { name: /^(Continue|Show me what you heard)$/ }).click()
  await click('Show me the plan')
  await expect(page.getByRole('heading', { name: 'Here’s my plan' })).toBeVisible()
  await click('Look online instead')
  await expect(page.getByRole('radio', { name: 'Playful Sidekick' })).toBeChecked()
  await page.getByRole('radio', { name: 'Straight Shooter' }).check()
  await click('What kind of relationship are you looking for?')
  await click('Long-term')
  await page.getByRole('checkbox', { name: 'Long-term' }).check()
  await page.getByRole('radio', { name: 'Required', exact: true }).check()
  await click('Done with this question')
  await expectNoSidewaysScroll(page)
  await expectAccessible(page)
  await page.reload()
  await expect(page.getByRole('radio', { name: 'Straight Shooter' })).toBeChecked()
  await click('Send Pip out')
  await expect(page.getByRole('heading', { name: 'Pip is out in the World' })).toBeVisible()
  const api = await apiFor(page)
  const { items, capacity } = await api('GET', '/v1/intentions') as { items: {id: string, category: string, personality_id: string, match_questions: {answer: string, required: boolean, ask: boolean}[]}[], capacity: {used: number, limit: number} }
  expect(capacity).toMatchObject({ used: 1, limit: 1 })
  expect(items[0]?.category).toBe('dating')
  expect(items[0]?.personality_id).toBe('straight_shooter')
  const q = items[0]?.match_questions[0]
  expect(q?.answer === 'Long-term' && q.required && !q.ask).toBe(true)
  const { id } = await api('POST','/v1/intentions',{ category:'entrepreneurship', objective:'Find a cofounder for a café project', personality_id:'curious_explorer' })
  await page.goto(`/intentions/${id}`)
  await expect(page.getByRole('radio', { name:'Curious Explorer' })).toBeChecked()
  await click('Send my agent out')
  await expect(page.getByRole('dialog')).toContainText(/one thing at a time/i)
  const current = await api('GET','/v1/intentions/'+items[0]!.id)
  expect(current.status).toBe('active')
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
