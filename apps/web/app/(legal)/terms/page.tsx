import type { Metadata } from 'next'
import { Clause, LegalPage } from '@/features/legal/legal-page'

export const metadata: Metadata = { title: 'Terms' }

export default function Page() {
  return (
    <LegalPage title="Terms" summary="What you can expect from Alter, and what we ask of you." other={{ href: '/privacy', label: 'Privacy' }}>
      <Clause title="Who can join"><p>You must be 18 or older. One person has one account, and it must be you: do not create an account for someone else or for an invented person.</p></Clause>
      <Clause title="What your agent may do">
        <p>Your agent is software that acts within the permissions you set. It may look for people, talk to other agents and suggest introductions. It cannot accept an introduction, agree to a meeting, pay for anything or sign anything on your behalf.</p>
        <p>It can make mistakes. Check anything important with the person yourself.</p>
      </Clause>
      <Clause id="community-guidelines" title="How to treat people">
        <ul>
          <li>Tell the truth about yourself.</li>
          <li>Do not harass, threaten, deceive or exploit anyone.</li>
          <li>Do not use Alter for bulk messages, sales campaigns or scams.</li>
          <li>Respect a no. A block applies to you and to your agent.</li>
        </ul>
        <p>We review reports. We may limit, suspend or close an account that breaks these rules.</p>
      </Clause>
      <Clause title="Meeting in person"><p>Alter confirms that an email address works. It does not check anyone’s identity or background. Meet in a public place first, tell someone where you are going and leave if something feels wrong.</p></Clause>
      <Clause title="Paying for Alter">
        <p>The free account does not expire. If you choose a paid plan, it renews every month until you cancel, and you keep it until the end of the month you paid for. Cancelling returns you to the free account. It does not close your chats.</p>
      </Clause>
      <Clause title="Leaving"><p>You can delete your account in settings at any time. That ends your agent’s work at once and cannot be undone.</p></Clause>
      <Clause title="Still to be written"><p>The company’s legal name and address, the governing law, limits on liability and how disputes are handled.</p></Clause>
    </LegalPage>
  )
}
