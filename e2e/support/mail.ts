import { expect, type APIRequestContext } from '@playwright/test'

const MAILPIT = process.env.MAILPIT_URL ?? 'http://127.0.0.1:8026'

type Summary = { ID: string; Subject: string }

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
  expect(HTML.includes('Say Hi For Me') && HTML.includes('<table') && HTML.includes('<h1'), 'branded authentication email').toBe(true)
  const link = /href="([^"]*(?:verify|auth\/confirm)[^"]*)"/.exec(HTML)?.[1] ?? /https?:\/\/\S*(?:verify|auth\/confirm)\S*/.exec(Text)?.[0]
  expect(link, 'the email contains a link').toBeTruthy()
  return link!.replaceAll('&amp;', '&')
}

/** Verify real delivery without logging message bodies, auth links or unsubscribe tokens. */
export async function expectAppMail(request: APIRequestContext, address: string, kind: 'welcome' | 'notification', privateDetail?: string) {
  const welcome = kind === 'welcome'
  const subject = welcome ? 'Welcome to Say Hi For Me' : 'You have an update on Say Hi For Me'
  await expect.poll(async () => {
    const matching = (await messagesTo(request, address)).filter(message => message.Subject === subject)
    if (!matching.length) return false
    expect(matching).toHaveLength(1)
    const response = await request.get(`${MAILPIT}/api/v1/message/${matching[0]!.ID}`)
    const { HTML, Text } = await response.json() as { HTML: string; Text: string }
    const destination = welcome ? '/world' : '/notifications'
    expect(HTML.includes('<table') && HTML.includes('href=') && HTML.includes('/unsubscribe/'), 'branded HTML with opt-out').toBe(true)
    expect(HTML.includes(destination) && Text.includes(destination), 'working HTML and plain text destinations').toBe(true)
    if (privateDetail) expect((HTML + Text).includes(privateDetail), 'email hides the reminder text').toBe(false)
    return true
  }, { message: `a ${kind} email arrived in Mailpit`, timeout: 30_000 }).toBe(true)
}
