import { Brand, ButtonLink } from '@/components'

/** Public, because there is no account to be signed in to any more. */
export function AccountDeletedScreen() {
  return (
    <main id="content" className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-6 px-6 py-12">
      <Brand />
      <h1 className="display text-[2.5rem] sm:text-[3.25rem]">Your account is deleted</h1>
      <p className="text-[1.125rem]">Your sign-in, agent, memories, intentions and one-to-one chats are being erased now. This normally takes a few minutes, and nothing more is needed from you.</p>
      <p className="text-bark">What you wrote in groups stays without your name. Safety reports are kept for 12 months without naming you.</p>
      <ButtonLink href="/" variant="secondary" className="self-start">Go to the start page</ButtonLink>
    </main>
  )
}
