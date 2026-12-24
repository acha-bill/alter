import { render, screen, within } from '@testing-library/react'
import { expect, it } from 'vitest'
import Privacy from '@/app/(legal)/privacy/page'
import Terms from '@/app/(legal)/terms/page'

it.each([
  { title: 'Terms', Page: Terms, other: 'Privacy' },
  { title: 'Privacy', Page: Privacy, other: 'Terms' },
])('publishes $title without draft notices and links to $other', ({ title, Page, other }) => {
  render(<Page />)
  expect(screen.getByRole('heading', { level: 1, name: title })).toBeVisible()
  expect(screen.getByRole('link', { name: other })).toHaveAttribute('href', '/' + other.toLowerCase())
  expect(screen.getByRole('main')).not.toHaveTextContent(/draft|still to be written|legal review|placeholder/i)
})

it('keeps community guidelines and account deletion reachable across both notices', () => {
  const { rerender } = render(<Terms />)
  const guidelines = document.getElementById('community-guidelines')!
  expect(within(guidelines).getByRole('heading', { name: 'How to treat people' })).toBeVisible()
  expect(screen.getByRole('link', { name: 'privacy notice' })).toHaveAttribute('href', '/privacy#account-deletion')
  rerender(<Privacy />)
  expect(screen.getByRole('link', { name: 'report a problem' })).toHaveAttribute('href', '/terms#community-guidelines')
  const deletion = document.getElementById('account-deletion')!
  expect(within(deletion).getByRole('link', { name: 'delete your account' })).toHaveAttribute('href', '/settings/delete')
})

it('explains sign-in and points to the member’s actual privacy controls', () => {
  render(<Privacy />)
  const notice = screen.getByRole('main')
  expect(notice).toHaveTextContent(/sign in with Google.*Supabase/)
  expect(screen.getByRole('link', { name: 'What I share' })).toHaveAttribute('href', '/settings/sharing')
  expect(screen.getByRole('link', { name: 'Agent updates' })).toHaveAttribute('href', '/discoveries?view=chats')
  expect(screen.getByRole('link', { name: 'download your data' })).toHaveAttribute('href', '/settings/data')
})
