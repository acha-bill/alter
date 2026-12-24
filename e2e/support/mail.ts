import { expect, type APIRequestContext } from '@playwright/test'

const MAILPIT = process.env.MAILPIT_URL ?? 'http://127.0.0.1:8026'

type Summary = { ID: string }

async function messagesTo(request: APIRequestContext, address: string): Promise<Summary[]> {
  const response = await request.get(`${MAILPIT}/api/v1/search`, { params: { query: `to:"${address}"` } })
  expect(response.ok(), 'Mailpit answers').toBeTruthy()
  return ((await response.json()) as { messages: Summary[] }).messages
}

/** Waits until `count` emails have reached this address and returns the first link in the newest one. */
export async function newestLink(request: APIRequestContext, address: string, count = 1): Promise<string> {
  await expect.poll(async () => (await messagesTo(request, address)).length, { message: `email ${count} for ${address}`, timeout: 20_000 }).toBeGreaterThanOrEqual(count)
  const [latest] = await messagesTo(request, address)
  const { HTML, Text } = (await (await request.get(`${MAILPIT}/api/v1/message/${latest!.ID}`)).json()) as { HTML: string; Text: string }
  const link = /href="([^"]*(?:verify|auth\/confirm)[^"]*)"/.exec(HTML)?.[1] ?? /https?:\/\/\S*(?:verify|auth\/confirm)\S*/.exec(Text)?.[0]
  expect(link, 'the email contains a link').toBeTruthy()
  return link!.replaceAll('&amp;', '&')
}

/** Check the local worker's actual delivery without logging a message or its unsubscribe token. */
export async function expectPrivateNotification(request: APIRequestContext, address: string, privateDetail: string) {
  await expect.poll(async () => {
    const [latest] = await messagesTo(request, address)
    if (!latest) return false
    const response = await request.get(`${MAILPIT}/api/v1/message/${latest.ID}`)
    const { HTML, Text } = await response.json() as { HTML: string; Text: string }
    if (!HTML.includes('/unsubscribe/')) return false
    expect((HTML + Text).includes(privateDetail), 'email hides the reminder text').toBe(false)
    return true
  }, { message: 'a private fallback email arrived in Mailpit', timeout: 30_000 }).toBe(true)
}
