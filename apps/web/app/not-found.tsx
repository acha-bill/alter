import { Avatar, Brand, ButtonLink } from '@/components'

export const metadata = { title: 'Page not found' }

export default function NotFound() {
  return (
    <main className="flex min-h-dvh flex-col px-5 pt-3 sm:px-8">
      <Brand />
      <div className="m-auto max-w-md py-10 text-center">
        <Avatar size={170} />
        <h1 className="display mt-6 text-[2.5rem]">Nobody lives here</h1>
        <p className="mt-3 mb-7 text-bark">This page does not exist, or it is not yours to open. If someone sent you the link, check that all of it was copied.</p>
        <ButtonLink href="/">Go to the start page</ButtonLink>
      </div>
    </main>
  )
}
