import { expectAccessible } from '../support/axe'
import { enter, expectNoSideScroll } from '../support/discover'
import { expect, test } from '../support/fixtures'
import { mockUpdates } from '../support/updates'

test.use({ trace: 'off', screenshot: 'off' })

test('Agent updates prioritizes decisions, pages through history and finds older agents', async ({ page }, info) => {
  await enter(page)
  const names = ['Fern', 'Pip', 'Mina', 'Clover', 'Otto', 'Sage', 'Willow', 'Moss', 'Quill', 'Juniper', 'Iris', 'Birch']
  const pending = 'Pending decision'
  const entries = names.map((name, i) => ({
    id: crypto.randomUUID(),
    partner: { name, avatar_id: ['moss', 'ember', 'dusk', 'quill'][i % 4], accent: 'default', accessory: 'none', test_member: true },
    district: ['cafe', 'pier', 'bakery', 'library'][i % 4], updated_at: new Date(Date.now() - (i === 0 ? 1500 : i * 12) * 60_000).toISOString(),
    checks: [], exchange: [], spontaneous: i !== 2 && i !== 9,
    status: i === 1 ? 'talking' : i === 2 ? 'ready' : i === 9 ? 'waiting' : 'closed',
    discovery_id: i === 2 ? crypto.randomUUID() : null, owner_question: i === 0 ? pending : undefined,
  }))
  await mockUpdates(page, () => entries)
  const linked = entries.at(-1)!
  const requested: string[] = []
  await page.route('**/v1/world/conversations/*/transcript', route => {
    requested.push(new URL(route.request().url()).pathname.split('/').at(-2)!)
    return route.fulfill({ json: { items: [{
      from: 'theirs', speaker: linked.partner.name, body: crypto.randomUUID(), kind: 'statement', certainty: 'unknown', created_at: linked.updated_at,
    }] } })
  })

  await page.goto('/discoveries?view=chats')
  const rows = page.locator('button[aria-expanded]').filter({ hasText: new RegExp(names.join('|')) })
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await expect(rows).toHaveCount(8)
  await expect(rows.first()).toContainText('Fern')
  await expect(rows.last()).toContainText('Moss')
  for (const label of ['All 12', 'Needs you 1', 'Introductions 1', 'Island chats 10', 'Search checks 2']) {
    await expect(button(label)).toHaveAttribute('aria-pressed', String(label === 'All 12'))
  }
  await expectNoSideScroll(page)
  if (process.env.UPDATES_PREVIEW) {
    // Only collapsed, synthetic metadata. No transcripts, questions or account details.
    await page.screenshot({ path: `/tmp/alter-updates-${info.project.name}.png`, fullPage: true, mask: [page.getByText(pending, { exact: true })], maskColor: '#eee9da' })
  }
  await expectAccessible(page)
  await button('Older updates').click()
  await expect(rows).toHaveCount(4)
  await expect(rows.first()).toContainText('Quill')
  await expect(rows.last()).toContainText('Birch')
  await button('Newer updates').click()
  await expect(rows).toHaveCount(8)
  await expect(rows.first()).toContainText('Fern')

  await button('Needs you 1').click()
  await expect(rows).toHaveCount(1)
  await expect(rows).toContainText('Fern')
  await button('Introductions 1').click()
  await expect(rows).toHaveCount(1)
  await expect(rows).toContainText('Mina')
  await button('Search checks 2').click()
  await expect(rows).toHaveCount(2)
  await expect(rows.last()).toContainText('Juniper')
  await button('Island chats 10').click()
  await expect(rows).toHaveCount(8)
  await expect(rows.last()).toContainText('Quill')
  await button('Older updates').click()
  await expect(rows).toHaveCount(2)
  const search = page.getByRole('searchbox', { name: 'Search by agent name' })
  await search.fill('iRc')
  await expect(rows).toHaveCount(1)
  await expect(rows).toContainText('Birch')
  await expect(button('Island chats 1')).toHaveAttribute('aria-pressed', 'true')
  await expectNoSideScroll(page)
  expect(requested).toEqual([])

  // The linked record is outside the first page. Only its transcript may be fetched.
  await page.goto(`/discoveries?view=chats&chat=${linked.id}`)
  await expect(page.getByRole('button', { name: /Birch/ })).toHaveAttribute('aria-expanded', 'true')
  const history = page.getByRole('list', { name: 'Conversation history' })
  await expect(history).toContainText('Birch')
  expect(new Set(requested)).toEqual(new Set([linked.id]))
  await expectNoSideScroll(page)
  await button('Search checks 2').click()
  await expect(rows).toHaveCount(2)
  await expect(history).toHaveCount(0)
  await expect(page.getByRole('button', { name: /Birch/ })).toHaveCount(0)
})
