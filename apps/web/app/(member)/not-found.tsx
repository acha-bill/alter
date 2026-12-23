import { ButtonLink, Page } from '@/components'

/** The signed-in shell already supplies the main landmark. */
export default function MemberNotFound() {
  return (
    <Page title="Nobody lives here" intro="This page does not exist, or you do not have access to it.">
      <ButtonLink href="/world">Go to your World</ButtonLink>
    </Page>
  )
}
