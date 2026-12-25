import { test } from '@playwright/test'
import { chat, check, connectionTo, enter, expect, message, ME, people, plan, reminder, sent, uid } from '../support/relate'

const DANIEL = uid(901)
const daniel = (page: import('@playwright/test').Page) => page.getByRole('region', { name: 'Messages with Daniel' })

test('Chats opens directly to Messages, including links to retired tabs', async ({ page }) => {
  const world = await enter(page)
  for (const path of ['/chats', '/chats?view=people', '/chats?view=groups']) {
    await page.goto(path)
    await expect(page.getByRole('heading', { name: 'Messages', exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'No chats yet' })).toBeVisible()
    await expect(page.getByRole('tab')).toHaveCount(0)
    await expect(page.getByRole('link', { name: /^(Groups|People)$/ })).toHaveCount(0)
  }
  expect(sent(world, 'GET', /^\/(groups|connections)$/)).toEqual([])
  await check(page, 'chats-empty')
})

test('Messages keeps unread, closed and group chats together', async ({ page }) => {
  await enter(page, {
    chats: [chat(1, { unread: 2 }), chat(2, { title: 'Sunday runners', kind: 'group', members: [people.priya, people.maximiliana], connection_id: null, group_id: uid(40) }), chat(3, { title: 'Priya', members: [people.priya], can_send: false })],
    messages: { [uid(1)]: [message(1, DANIEL, 'Shall we say nine?', 3)], [uid(2)]: [message(2, uid(902), 'See you Sunday', 4000)] },
  })
  await page.goto('/chats')
  await expect(page.getByRole('link', { name: /Daniel.*Shall we say nine/ })).toContainText('2')
  await expect(page.getByText('Priya: See you Sunday')).toBeVisible()
  await expect(page.getByText('Closed. You can still read it.')).toBeVisible()
  await check(page, 'chats')
  await page.getByRole('link', { name: /Sunday runners/ }).click()
  await expect(page.getByRole('region', { name: 'Messages with Sunday runners' })).toBeVisible()
})

test('a lost answer is shown as unconfirmed, and sending again never doubles the message', async ({ page }) => {
  const world = await enter(page, { chats: [chat(1)], loseAnswers: 1 })
  await page.goto(`/chats/${uid(1)}`)
  await expect(page.getByRole('heading', { name: 'Why you and Daniel were introduced' }).first()).toBeVisible()
  await check(page, 'chat-empty')
  await page.getByLabel('Message to Daniel').fill('Hello Daniel')
  await page.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.getByText('We could not confirm this was sent.')).toBeVisible()
  await check(page, 'chat-failed')
  await page.getByRole('button', { name: 'Send again' }).click()
  await expect(page.getByText('We could not confirm this was sent.')).toHaveCount(0)
  await expect(daniel(page).getByText('Hello Daniel')).toHaveCount(1)
  const attempts = sent(world, 'POST', /messages$/) as { client_id: string }[]
  expect(attempts).toHaveLength(2)
  expect(attempts[0]!.client_id).toBe(attempts[1]!.client_id)
  expect(world.messages[uid(1)]).toHaveLength(1)
})

test('keeps the reading place, marks what is new and reads while visible', async ({ page }) => {
  const world = await enter(page, { chats: [chat(1, { unread: 1, last_read_seq: 98 })], messages: { [uid(1)]: Array.from({ length: 100 }, (_, i) => message(i + 1, i % 3 ? DANIEL : ME, `Message number ${i + 1}`, 6000 - i * 40)) } })
  await page.goto(`/chats/${uid(1)}`)
  const box = daniel(page)
  await expect(box.getByText('New messages')).toBeVisible()
  await expect(box.getByText('Message number 100', { exact: true })).toBeVisible()
  await expect.poll(() => sent(world, 'PATCH', `/conversations/${uid(1)}`)).toContainEqual({ last_read_seq: 100 })
  await check(page, 'chat-new-marker')
  // Older messages load above without moving what is being read.
  await box.evaluate((element) => element.scrollTo(0, 100))
  await expect(box.getByText('Message number 21', { exact: true })).toBeAttached()
  await expect(box.getByText('Message number 61', { exact: true })).toBeInViewport()
  // Something arrives while looking further up.
  const top = await box.evaluate((element) => element.scrollTop)
  world.messages[uid(1)]!.push(message(101, DANIEL, 'Are you there?', 0))
  world.push('message.created', { conversation_id: uid(1), seq: 101 })
  const jump = page.getByRole('button', { name: '1 new message' })
  await expect(jump).toBeVisible()
  expect(Math.abs((await box.evaluate((element) => element.scrollTop)) - top)).toBeLessThan(3)
  await expect(page.getByRole('status').filter({ hasText: 'Daniel: Are you there?' })).toBeAttached()
  await jump.click()
  await expect(box.getByText('Are you there?')).toBeInViewport()
  await expect.poll(() => sent(world, 'PATCH', `/conversations/${uid(1)}`)).toContainEqual({ last_read_seq: 101 })
})

test('the cursor stays where it was put, and a keyboard suggestion replaces the word', async ({ page }) => {
  await enter(page, { chats: [chat(1)] })
  await page.goto(`/chats/${uid(1)}`)
  const field = page.getByLabel('Message to Daniel')
  const state = () => field.evaluate((element: HTMLTextAreaElement) => [element.value, element.selectionStart])
  const select = (from: number, to = from) => field.evaluate((element: HTMLTextAreaElement, range) => element.setSelectionRange(range[0]!, range[1]!), [from, to])
  await field.fill('See you at the cort tomorrow')
  // Typing in the middle of a word.
  await select(16)
  await page.keyboard.type('ou')
  expect(await state()).toEqual(['See you at the couort tomorrow', 18])
  // Deleting there again.
  await page.keyboard.press('Backspace')
  await page.keyboard.press('Backspace')
  expect(await state()).toEqual(['See you at the cort tomorrow', 16])
  // Phone keyboards replace the word by writing over it.
  await select(15, 19)
  await page.keyboard.insertText('court')
  expect(await state()).toEqual(['See you at the court tomorrow', 20])
  await page.keyboard.type('s')
  expect(await state()).toEqual(['See you at the courts tomorrow', 21])
  // What was written is still there after looking at another page.
  await page.getByRole('link', { name: 'Back to your chats' }).or(page.getByRole('link', { name: 'Chats', exact: true })).first().click()
  await page.getByRole('link', { name: /Daniel/ }).first().click()
  await expect(field).toHaveValue('See you at the courts tomorrow')
})

test('says exactly what the agent can read, and keeps its ideas private', async ({ page, viewport }) => {
  const world = await enter(page, { chats: [chat(1)], ideas: [{ title: 'Play tennis on Saturday', why: 'You are both free on Saturday mornings.', starts_at: null }] })
  await page.goto(`/chats/${uid(1)}`)
  if (viewport!.width < 1280) await page.getByRole('button', { name: /^About/ }).click()
  const toggle = page.getByRole('switch', { name: 'My agent may read this chat' })
  await expect(toggle).not.toBeChecked()
  await expect(toggle).toHaveAccessibleDescription(/reads the last 30 messages, including what others wrote.*Daniel will see that it is on/)
  await toggle.click()
  await expect(page.getByText('Saved. Your agent may read this chat.')).toBeVisible()
  await check(page, 'chat-about')
  if (viewport!.width < 1280) await page.keyboard.press('Escape')
  await expect(page.getByText('Your agent can read this chat.')).toBeVisible()
  await page.getByRole('button', { name: 'Private ideas' }).click()
  await expect(page.getByText('Only you can see this')).toBeVisible()
  await check(page, 'ideas')
  await expect(page.getByText('Play tennis on Saturday')).toBeVisible()
  await expect(page.getByRole('button', { name: /plan|remind/i })).toHaveCount(0)
  expect(sent(world, 'POST', /messages$|\/activities$|\/reminders$/)).toEqual([])
})

test('existing plans and reminders stay out of chat and its details', async ({ page, viewport }) => {
  const one = chat(1)
  const world = await enter(page, { chats: [one], plans: [plan(60, one)], reminders: [reminder(1, { connection_id: one.connection_id })] })
  await page.goto(`/chats/${uid(1)}`)
  await expect(page.getByLabel('Message to Daniel')).toBeVisible()
  const removed = /Suggest a plan|Tennis for beginners|Remind me|Book the court|^Plans$|^Reminders$|\bBlock\b/i
  await expect(page.getByRole('button', { name: removed })).toHaveCount(0)
  if (viewport!.width < 1280) await page.getByRole('button', { name: /^About/ }).click()
  await expect(page.getByRole('button', { name: 'Report Daniel' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'End contact' })).toBeVisible()
  await expect(page.getByRole('button', { name: removed })).toHaveCount(0)
  await expect(page.getByText(removed)).toHaveCount(0)
  expect(sent(world, 'GET', /\/(activities|reminders)$/)).toEqual([])
})

test('ending contact closes the chat neutrally', async ({ page, viewport }) => {
  await enter(page, { chats: [chat(1)], messages: { [uid(1)]: [message(1, DANIEL, 'Hello')] } })
  await page.goto(`/chats/${uid(1)}`)
  if (viewport!.width < 1280) await page.getByRole('button', { name: /^About/ }).click()
  await page.getByRole('button', { name: 'End contact' }).click()
  await expect(page.getByText('Daniel sees that the chat is closed, but not who closed it or why.')).toBeVisible()
  await check(page, 'end-contact')
  await page.getByRole('dialog').last().getByRole('button', { name: 'End contact' }).click()
  await expect(page.getByText('This chat is closed')).toBeAttached()
  await expect(page.getByLabel('Message to Daniel')).toHaveCount(0)
})

test('unknown chat, failed load and retry', async ({ page }) => {
  const world = await enter(page, { chats: [chat(1)] })
  await page.goto(`/chats/${uid(99)}`)
  await expect(page.getByRole('heading', { name: 'This chat is not here' })).toBeVisible()
  await check(page, 'chat-missing')
  for (const path of ['', '/messages']) world.fail.add(`GET /conversations/${uid(1)}${path}`)
  world.fail.add('GET /conversations')
  await page.goto(`/chats/${uid(1)}`)
  const retry = page.getByRole('button', { name: /try again/i }).first()
  await expect(retry).toBeVisible({ timeout: 20_000 })
  world.fail.clear()
  await retry.click()
  await expect(page.getByLabel('Message to Daniel')).toBeVisible()
})

test('the message field stays on screen on a small phone with its keyboard open', async ({ page }) => {
  await enter(page, { chats: [chat(1, { title: 'Maximiliana', members: [people.maximiliana] })], messages: { [uid(1)]: [message(1, uid(903), 'A'.repeat(300))] } })
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.setViewportSize({ width: 320, height: 568 })
  await page.goto(`/chats/${uid(1)}`)
  await expect(page.getByLabel('Message to Maximiliana')).toBeVisible()
  await check(page, 'chat-small')
  await page.setViewportSize({ width: 320, height: 300 })
  await expect(page.getByLabel('Message to Maximiliana')).toBeInViewport({ ratio: 1 })
  await expect(page.getByRole('button', { name: 'Suggest a plan' })).toHaveCount(0)
  await check(page, 'chat-keyboard')
})

test('the message field grows with the text, and the newest message stays in view', async ({ page }) => {
  await enter(page, { chats: [chat(1)], messages: { [uid(1)]: Array.from({ length: 30 }, (_, i) => message(i + 1, uid(901), `Message ${i + 1}`)) } })
  await page.goto(`/chats/${uid(1)}`)
  const field = page.getByLabel('Message to Daniel')
  const newest = page.getByRole('region', { name: 'Messages with Daniel' }).getByText('Message 30', { exact: true })
  const height = async () => (await field.boundingBox())!.height
  await expect(newest).toBeInViewport()
  const line = await height()
  await field.click()
  await page.keyboard.insertText('One\nTwo\nThree')
  await expect.poll(height).toBeGreaterThan(line + 30)
  await page.keyboard.insertText('\nFour\nFive\nSix\nSeven\nEight\nNine')
  await expect.poll(height).toBe(168)
  // Below the last line there is as much room as there is above the first.
  expect(await field.evaluate((element) => element.scrollHeight - element.clientHeight - element.scrollTop)).toBeLessThanOrEqual(1)
  await expect(newest).toBeInViewport()
  await expect(page.getByRole('button', { name: 'Go to the newest' })).toHaveCount(0)
  await field.fill('')
  await expect.poll(height).toBe(line)
})

test('Notifications still shows and cancels existing reminders', async ({ page }) => {
  await enter(page, {
    connections: [connectionTo(1001, people.daniel)],
    reminders: [reminder(1), reminder(2, { body: 'Already arrived', sent: true }), reminder(3, {
      connection_id: uid(1001), body: 'Write to Daniel', due_at: new Date(Date.now() + 7 * 86_400_000).toISOString(),
    })],
  })
  await page.goto('/notifications')
  await page.getByRole('link', { name: 'See your reminders' }).click()
  await expect(page).toHaveURL(/\/notifications\/reminders$/)
  const items = page.getByRole('main').getByRole('listitem')
  await expect(items).toHaveCount(2)
  await expect(items.nth(0)).toContainText('Book the court')
  await expect(items.nth(1).getByRole('link', { name: 'Open your chat with Daniel' })).toBeVisible()
  await check(page, 'reminders')
  await items.nth(1).getByRole('button', { name: /^Cancel reminder/ }).click()
  await check(page, 'reminder-cancel')
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel reminder' }).click()
  await expect(items).toHaveCount(1)
  await items.getByRole('button', { name: /^Cancel reminder/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel reminder' }).click()
  await expect(page.getByRole('heading', { name: 'No reminders waiting' })).toBeVisible()
  await check(page, 'reminders-empty')
  await page.setViewportSize({ width: 320, height: 568 })
  await check(page, 'reminders-small')
})

test('reminders that do not load say so and can be tried again', async ({ page }) => {
  const world = await enter(page, { reminders: [reminder(1)] })
  world.fail.add('GET /reminders')
  await page.goto('/notifications/reminders')
  const retry = page.getByRole('button', { name: /try again/i })
  await expect(retry).toBeVisible({ timeout: 20_000 })
  world.fail.clear()
  await retry.click()
  await expect(page.getByRole('heading', { name: 'Book the court' })).toBeVisible()
})
