import type { Page } from '@playwright/test'

type Update = {
  id: string
  partner: { name: string }
  participants?: { name: string }[]
  spontaneous?: boolean
  discovery_id?: string | null
  owner_question?: string
  owner_answer?: string
}

/** Serve separate pages so a client that only filters its first page can't find older results. */
export async function mockUpdates(page: Page, entries: () => Update[]) {
  await page.route(/\/v1\/world\/conversations(?:\?.*)?$/, route => {
    const params = new URL(route.request().url()).searchParams
    const limit = Number(params.get('limit') || 30)
    const offset = Number(params.get('cursor')?.replace('after-', '') || 0)
    const q = params.get('q')?.trim().toLowerCase() ?? ''
    const all = entries()
    const matches = all.filter(item => (item.participants ?? [item.partner]).some(person => person.name.toLowerCase().includes(q)))
    const groups = {
      all: matches,
      pending: matches.filter(item => item.owner_question && !item.owner_answer),
      introductions: matches.filter(item => item.discovery_id),
      chats: matches.filter(item => item.spontaneous),
      checks: matches.filter(item => !item.spontaneous),
    }
    const results = groups[(params.get('filter') || 'all') as keyof typeof groups]
    const items = results.slice(offset, offset + limit)
    const focused = !offset && all.find(item => item.id === params.get('focus'))
    return route.fulfill({ json: {
      items, next_cursor: offset + limit < results.length ? `after-${offset + limit}` : null,
      counts: Object.fromEntries(Object.entries(groups).map(([key, values]) => [key, values.length])),
      focused: focused && !items.includes(focused) ? focused : undefined,
    } })
  })
}
