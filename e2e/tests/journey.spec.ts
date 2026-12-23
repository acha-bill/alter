import { expect, test as base } from '../support/fixtures'
import { Cast, check, deleteAccount, heading, meetAgent, messagesWith, say, sendOut, unique } from '../support/journey'
import { signIn } from '../support/member'

/**
 * The whole product with nothing replaced: three people, three browsers, the real stack.
 * It opens its own phone and desktop windows, so it runs once and not once per project.
 */
const test = base.extend<{ cast: Cast }>({
  cast: [async ({ browser, baseURL }, use, info) => {
    const cast = new Cast(browser, baseURL!)
    await use(cast)
    await cast.close(info)
  }, { timeout: 90_000 }],
})

// A failing run must not capture private chats, memories or credentials.
test.use({ trace: 'off', screenshot: 'off' })

const SEARCH = 'Find an archery partner on Saturday mornings within 10 km'

test('strangers meet, talk, plan, form a group, and part', async ({ cast }, info) => {
  test.skip(info.project.name !== 'desktop', 'it opens both sizes itself')
  test.setTimeout(330_000)
  const ana = await cast.join('Ana', 'desktop')
  const ben = await cast.join('Ben', 'phone')
  const cleo = await cast.join('Cleo', 'desktop')
  const group = unique('Archers ')
  const live = { timeout: 30_000 }

  await test.step('1. sign up, meet an agent, choose privacy, describe a search', async () => {
    await Promise.all([
      meetAgent(ana, { interest: 'Birdwatching', hears: 'Shareable', search: `${SEARCH}. They must enjoy birdwatching` }),
      meetAgent(ben, { interest: 'Birdwatching', hears: 'Ask me first', search: SEARCH }),
      meetAgent(cleo, { interest: 'Birdwatching', hears: 'Shareable', search: SEARCH }),
    ])
    await expect(ana.page.getByText(/birdwatching/i)).toBeVisible()
    // Ben is already looking when Ana starts, so it is Ana's agent that does the finding.
    await sendOut(ben)
    await sendOut(ana)
  })

  await test.step('2. a fact is approved, both say yes, and the chat opens', async () => {
    await ana.page.goto('/discoveries')
    await ben.page.goto('/notifications')
    await ben.page.getByRole('link', { name: /Someone's agent asked a question/ }).click(live)
    await expect(ben.page).toHaveURL(/\/agent\?tab=requests$/)
    await expect(ben.page.getByRole('heading', { name: 'Waiting for your answer' })).toBeVisible()
    await expect(ben.page.getByText('“Enjoys Birdwatching”')).toBeVisible()
    await check(ben.page)
    // Watch the actual exchange across approval, without reading or logging the transcript.
    const map = await ana.page.context().newPage()
    await map.goto('/world')
    await map.getByRole('button', { name: 'Agent chats' }).click()
    const history = map.getByRole('dialog')
    await history.getByRole('button', { name: /Waiting for a reply/ }).click(live)
    await expect(history.getByText(/Some messages are private/)).toBeVisible()
    await expect(history.getByRole('link', { name: 'View introduction' })).toHaveCount(0)
    // Nothing reaches Ana's discoveries before Ben has answered.
    await expect(ana.page.getByText(ben.name)).toHaveCount(0)
    await ben.page.getByRole('button', { name: `Yes, share this with ${ana.name}’s agent` }).click()
    await expect(ben.page.getByText(/You said yes: “Enjoys Birdwatching”/)).toBeVisible()

    await expect(history.getByRole('link', { name: 'View introduction' })).toBeVisible(live)
    await map.close()
    await ana.page.getByRole('link', { name: new RegExp(`Read why and decide about ${ben.name}`) }).click(live)
    await expect(ana.page.getByText(/Enjoys Birdwatching/).first()).toBeVisible()
    await check(ana.page)
    await ana.page.getByRole('button', { name: 'Ask for an introduction' }).click()
    await expect(ana.page.getByRole('heading', { name: 'You said yes' })).toBeVisible()

    await ben.page.goto('/discoveries')
    await ben.page.getByRole('tab', { name: /Incoming/ }).click()
    await ben.page.getByRole('link', { name: new RegExp(`about ${ana.name}`) }).click(live)
    await expect(ben.page.getByRole('button', { name: 'Accept the introduction' })).toBeVisible()
    await check(ben.page)
    await ben.page.getByRole('button', { name: 'Accept the introduction' }).click()
    // Ana's page is not touched: it changes by itself.
    await ana.page.getByRole('link', { name: `Open the chat with ${ben.name}` }).click(live)
    await ben.page.getByRole('link', { name: `Open the chat with ${ana.name}` }).click(live)
    await expect(messagesWith(ana.page, ben.name)).toBeVisible()
    await expect(messagesWith(ben.page, ana.name)).toBeVisible()
  })

  await test.step('3. live messages, offline and back, and a plan', async () => {
    const hers = messagesWith(ana.page, ben.name)
    const his = messagesWith(ben.page, ana.name)
    await say(ana.page, ben.name, 'Hello, shall we shoot on Saturday?')
    await expect(his.getByText('Hello, shall we shoot on Saturday?')).toBeVisible()
    await say(ben.page, ana.name, 'Yes, I would like that.')
    await expect(hers.getByText('Yes, I would like that.')).toBeVisible()
    await check(ana.page)
    await check(ben.page)

    await ben.offline(true)
    await say(ana.page, ben.name, 'I can bring a spare bow.')
    await say(ana.page, ben.name, 'And arrows.')
    await expect(ben.page.getByText(/^Reconnecting\./)).toBeVisible(live)
    await expect(his.getByText('I can bring a spare bow.')).toHaveCount(0)
    await ben.offline(false)
    await expect(his.getByText('I can bring a spare bow.')).toHaveCount(1, live)
    await expect(his.getByText('And arrows.')).toHaveCount(1, live)

    await ana.page.getByRole('button', { name: 'Suggest a plan' }).first().click()
    const sheet = ana.page.getByRole('dialog')
    await sheet.getByRole('button', { name: 'Coffee' }).click()
    await sheet.getByRole('radio', { name: 'Tomorrow' }).check()
    await sheet.getByRole('radio', { name: /^10:00/ }).check()
    await sheet.getByRole('radio', { name: 'A café' }).check()
    await check(ana.page)
    await sheet.getByRole('button', { name: `Send this plan to ${ben.name}` }).click()
    await ben.page.getByRole('button', { name: /Coffee.*Answer/ }).click(live)
    await ben.page.getByRole('dialog').getByRole('radio', { name: 'Yes' }).click()
    await expect(ben.page.getByRole('dialog').getByText('It is on. You both said yes.')).toBeVisible()
    await expect(ana.page.getByLabel('About this chat').getByText('It is on. You both said yes.')).toBeVisible(live)
    await ben.page.keyboard.press('Escape')
  })

  await test.step('4. a third person joins, and a group of three opens', async () => {
    await ana.page.goto('/discoveries')
    await sendOut(cleo)
    await cleo.page.goto('/discoveries')
    await cleo.page.getByRole('link', { name: new RegExp(`about ${ana.name}`) }).click(live)
    await cleo.page.getByRole('button', { name: 'Ask for an introduction' }).click()
    await expect(cleo.page.getByRole('heading', { name: 'You said yes' })).toBeVisible()
    await ana.page.getByRole('tab', { name: /Incoming/ }).click()
    await ana.page.getByRole('link', { name: new RegExp(`about ${cleo.name}`) }).click(live)
    await ana.page.getByRole('button', { name: 'Accept the introduction' }).click()
    await expect(ana.page.getByRole('link', { name: `Open the chat with ${cleo.name}` })).toBeVisible(live)

    await ana.page.goto('/chats?view=groups')
    await ana.page.getByRole('link', { name: 'Start a group' }).click()
    await ana.page.getByLabel('Name', { exact: true }).fill(group)
    await ana.page.getByLabel('What is it for?').fill('Practise together and share the equipment.')
    await ana.page.getByRole('group', { name: 'What kind of group is it?' }).getByRole('radio', { name: 'Sports' }).check()
    await ana.page.getByRole('radio', { name: 'Every week' }).check()
    await ana.page.getByRole('checkbox', { name: new RegExp(ben.name) }).check()
    await ana.page.getByRole('checkbox', { name: new RegExp(cleo.name) }).check()
    await check(ana.page)
    await ana.page.getByRole('button', { name: 'Start the group and invite 2' }).click()
    await expect(ana.page.getByRole('heading', { name: '2 more people and it starts' })).toBeVisible()

    for (const guest of [ben, cleo]) {
      await guest.page.goto('/chats?view=groups')
      await guest.page.getByRole('link', { name: new RegExp(group) }).click(live)
      if (guest === ben) await check(guest.page)
      await guest.page.getByRole('button', { name: 'Join the group' }).click()
      if (guest === ben) await expect(ana.page.getByRole('heading', { name: 'One more person and it starts' })).toBeVisible(live)
    }
    for (const { page } of [ana, ben, cleo]) await page.getByRole('link', { name: 'Open the group chat' }).click(live)
    await say(ana.page, 'the group', 'Welcome, both of you.')
    await say(ben.page, 'the group', 'Glad to be here.')
    await say(cleo.page, 'the group', 'Me too.')
    for (const { page } of [ana, ben, cleo]) {
      for (const words of ['Welcome, both of you.', 'Glad to be here.', 'Me too.']) await expect(messagesWith(page, group).getByText(words)).toBeVisible()
    }
    await check(ben.page)
  })

  await test.step('5. a report and a block', async () => {
    await ben.page.getByRole('button', { name: /^About/ }).click()
    await ben.page.getByRole('button', { name: `Block or report ${cleo.name}` }).click()
    const sheet = ben.page.getByRole('dialog')
    await sheet.getByRole('button', { name: new RegExp(`^Report ${cleo.name}`) }).click()
    await sheet.getByRole('radio', { name: /^Selling, spam or a scam/ }).check()
    await sheet.getByLabel(/What happened/).fill('Automated journey test. No real person is involved.')
    await sheet.getByRole('radio', { name: /^No, only report/ }).check()
    await sheet.getByRole('button', { name: 'Send report', exact: true }).click()
    await expect(sheet.getByRole('heading', { name: 'Your report is in' })).toBeVisible()
    await check(ben.page)
    await sheet.getByRole('button', { name: 'Done' }).click()

    await ana.page.getByRole('button', { name: `Block or report ${cleo.name}` }).click()
    const hers = ana.page.getByRole('dialog')
    await hers.getByRole('button', { name: new RegExp(`^Block ${cleo.name}`) }).click()
    await hers.getByRole('button', { name: `Block ${cleo.name}` }).click()
    await expect(hers.getByRole('heading', { name: `${cleo.name} is blocked` })).toBeVisible()
    await hers.getByRole('button', { name: 'Done' }).click()

    // Cleo is out of the group at once, and nothing says why.
    await expect(cleo.page.getByRole('heading', { name: 'This chat is not here' })).toBeVisible(live)
    await cleo.page.goto('/chats')
    await cleo.page.getByRole('link', { name: new RegExp(ana.name) }).click()
    await expect(cleo.page.getByText('This chat is closed')).toBeVisible()
    // The separate “Block Ana” control stays available to Cleo.
    await expect(cleo.page.getByRole('status').filter({ hasText: 'This chat is closed' })).not.toContainText(/block/i)

    await ana.page.goto('/settings/blocked')
    await expect(ana.page.getByRole('button', { name: `Unblock ${cleo.name}` })).toBeVisible()
    await check(ana.page)
    await ana.page.goto('/chats')
    await ana.page.getByRole('link', { name: new RegExp(cleo.name) }).click()
    await expect(ana.page.getByText('This chat is closed')).toBeVisible()
  })

  await test.step('6. Ben deletes the account', async () => {
    await deleteAccount(ben)
    await check(ben.page)
    await ana.page.goto('/chats')
    await expect(ana.page.getByRole('link', { name: new RegExp(group) })).toBeVisible()
    await expect(ana.page.getByRole('link', { name: new RegExp(ben.name) })).toHaveCount(0)
    await ana.page.getByRole('link', { name: new RegExp(group) }).click()
    const thread = messagesWith(ana.page, group)
    await expect(thread.getByText('Glad to be here.')).toBeVisible()
    await expect(thread.getByText('Former member').first()).toBeVisible()
    await expect(ana.page.getByText(ben.name)).toHaveCount(0)
    await signIn(ben.page, ben.member!)
    await expect(ben.page.getByRole('alert').filter({ hasText: /\w/ })).toBeVisible()
    await expect(ben.page).toHaveURL(/\/sign-in/)
    await heading(ben.page, /./)
  })
})
