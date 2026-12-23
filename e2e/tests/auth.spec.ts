import { expect, test } from '../support/fixtures'
import { newestLink } from '../support/mail'
import { newMember, register, signIn, signUp } from '../support/member'

test('registers, confirms by email and starts onboarding', async ({ page }) => {
  const member = await signUp(page)
  await expect(page.getByText(member.email)).toBeVisible()
  await page.goto(await newestLink(page.request, member.email))
  await expect(page).toHaveURL(/\/onboarding$/)
  expect(page.url()).not.toContain('token')
})

test('confirming on another device works, and the link works once', async ({ page, newDevice }) => {
  const member = await signUp(page)
  const link = await newestLink(page.request, member.email)
  const phone = await newDevice()
  await phone.goto(link)
  await expect(phone).toHaveURL(/\/onboarding$/)

  await page.goto(link)
  await expect(page.getByRole('heading', { name: 'This link no longer works' })).toBeVisible()
  await expect(page.getByLabel('Or get a new confirmation link')).toBeVisible()
  expect(page.url()).not.toMatch(/error|token/)
})

test('an unconfirmed member is told why and can get a new link', async ({ page }) => {
  const member = await signUp(page)
  await signIn(page, member)
  await expect(page.getByRole('alert').filter({ hasText: 'not confirmed yet' })).toBeVisible()
  await page.waitForTimeout(1100) // The local server allows one email a second.
  await page.getByRole('button', { name: 'Send a new link' }).click()
  await expect(page.getByText('A new link is on its way')).toBeVisible()
  await page.goto(await newestLink(page.request, member.email, 2))
  await expect(page).toHaveURL(/\/onboarding$/)
})

test('explains mistakes next to the field and keeps focus there', async ({ page }) => {
  await page.goto('/sign-up')
  await page.getByLabel('Email').fill('sam@')
  await page.getByLabel('Password', { exact: true }).fill('short')
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByText('That address is not complete')).toBeVisible()
  await expect(page.getByText('This one has 5')).toBeVisible()
  await expect(page.getByLabel('Email')).toBeFocused()
})

test('does not say whether an account exists', async ({ page }) => {
  await signIn(page, newMember())
  await expect(page.getByRole('alert').filter({ hasText: 'do not match an account' })).toBeVisible()
  await page.goto('/forgot-password')
  await page.getByLabel('Email').fill(newMember().email)
  await page.getByRole('button', { name: 'Email me a link' }).click()
  await expect(page.getByText('has an account, a reset link is on its way')).toBeVisible()
})

test('resets a forgotten password', async ({ page, newDevice }) => {
  const member = await register(page)
  const fresh = await newDevice()
  await fresh.goto('/forgot-password')
  await fresh.getByLabel('Email').fill(member.email)
  await fresh.getByRole('button', { name: 'Email me a link' }).click()
  await expect(fresh.getByRole('heading', { name: 'Check your email' })).toBeVisible()
  await fresh.goto(await newestLink(fresh.request, member.email, 2))
  await expect(fresh.getByRole('heading', { name: 'Choose a new password' })).toBeVisible()
  const changed = { ...member, password: `${member.password} changed` }
  await fresh.getByLabel('New password').fill(changed.password)
  await fresh.getByRole('button', { name: 'Save new password' }).click()
  await expect(fresh).toHaveURL(/\/onboarding$/)

  const last = await newDevice()
  await signIn(last, member)
  await expect(last.getByRole('alert').filter({ hasText: 'do not match an account' })).toBeVisible()
  await signIn(last, changed)
  await expect(last).toHaveURL(/\/onboarding$/)
})

test('an expired reset link offers a new one', async ({ page }) => {
  await page.goto('/auth/confirm?flow=recovery#error=access_denied&error_code=otp_expired&error_description=expired')
  await expect(page.getByText('Reset links work once')).toBeVisible()
  await page.getByRole('link', { name: 'Get a new link' }).click()
  await expect(page).toHaveURL(/\/forgot-password$/)
})

test('a signed-out visitor is sent to sign in and never to another site', async ({ page }) => {
  await page.goto('/chats')
  await expect(page).toHaveURL(/\/sign-in\?next=%2Fchats$/)
  const member = await register(page)
  await page.evaluate(() => localStorage.clear())
  await signIn(page, member, '/sign-in?next=https://example.com')
  await expect(page).toHaveURL(/\/onboarding$/)
})

test('a session that has ended returns to sign in with the reason', async ({ page }) => {
  await register(page)
  // Signing out in another tab ends the session in this one.
  const other = await page.context().newPage()
  await other.goto('/')
  await other.evaluate(() => {
    localStorage.removeItem('alter.session')
    new BroadcastChannel('alter.session').postMessage({ event: 'SIGNED_OUT', session: null })
  })
  await expect(page).toHaveURL(/\/sign-in\?.*reason=ended/)
  await expect(page.getByText('Your session ended')).toBeVisible()
})
