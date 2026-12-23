import { expect, type Page } from '@playwright/test'
import { newestLink } from './mail'

export type Member = { email: string; password: string }

/** Synthetic credentials for one run. Nothing here is a real account. */
export function newMember(): Member {
  const id = crypto.randomUUID()
  return { email: `e2e-${id}@alter.test`, password: `e2e ${id}` }
}

export async function signUp(page: Page, member = newMember()): Promise<Member> {
  await page.goto('/sign-up')
  await page.getByLabel('Email').fill(member.email)
  await page.getByLabel('Password', { exact: true }).fill(member.password)
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
  return member
}

/** A new member with a confirmed email, signed in and standing at the start of onboarding. */
export async function register(page: Page): Promise<Member> {
  const member = await signUp(page)
  await page.goto(await newestLink(page.request, member.email))
  await expect(page).toHaveURL(/\/onboarding$/)
  return member
}

export async function signIn(page: Page, { email, password }: Member, path = '/sign-in') {
  await page.goto(path)
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
}
