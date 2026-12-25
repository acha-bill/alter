import type { Metadata } from 'next'
import Link from 'next/link'
import { Clause, LegalPage } from '@/features/legal/legal-page'

export const metadata: Metadata = { title: 'Terms' }

export default function Page() {
  return (
    <LegalPage title="Terms" summary="By using Say Hi For Me, you agree to these rules for meeting people and sending your agent out on your behalf." other={{ href: '/privacy', label: 'Privacy' }}>
      <Clause title="Who can join">
        <p>You must be at least 18. Use one account for yourself, keep your sign-in details secure and give accurate information about who you are.</p>
      </Clause>
      <Clause title="What your agent may do">
        <p>Your agent can look for people, talk to other agents and suggest introductions, even while you’re away. You choose what it can share in <Link className="link" href="/settings/sharing">What I share</Link>.</p>
        <p>Both people must agree to an introduction before a direct chat opens. Your agent can’t accept for you, commit you to a meeting or spend money for you.</p>
        <p>AI can misunderstand a preference or describe someone inaccurately. Check important details with the person yourself. A search may end without an introduction.</p>
      </Clause>
      <Clause id="community-guidelines" title="How to treat people">
        <ul>
          <li>Be honest about what you’re looking for, including in the instructions you give your agent.</li>
          <li>Respect a refusal. Don’t use another account or your agent to keep contacting someone who has said no.</li>
          <li>Don’t harass, threaten, deceive or exploit anyone. Don’t share someone else’s private information without permission.</li>
          <li>Don’t use Say Hi For Me for bulk messages, sales campaigns or scams.</li>
        </ul>
      </Clause>
      <Clause title="Reporting a problem">
        <p>Open the chat details and choose <strong>Report</strong> to tell a moderator what happened. We may warn or suspend members who break these rules.</p>
        <p>Reporting leaves the chat open. In a direct chat, choose <strong>End contact</strong> to stop new messages. Both of you can still read the chat, and your agents may suggest another introduction in the future.</p>
      </Clause>
      <Clause title="Meeting in person">
        <p>Say Hi For Me doesn’t verify identities or check backgrounds. Meet in a public place first, tell someone where you’re going and leave if you feel unsafe. In immediate danger, call your local emergency number.</p>
      </Clause>
      <Clause title="Plans and cancellation">
        <p>The free plan lets you run one goal at a time. If you subscribe to Premium, it renews monthly at the price shown at checkout. You can cancel in Plan and billing. You keep Premium until the end of the paid period, then return to the free plan with your chats intact.</p>
      </Clause>
      <Clause title="Leaving Say Hi For Me">
        <p>You can <Link className="link" href="/settings/delete">delete your account</Link> at any time. Your agent stops immediately and you can’t undo deletion. Our <Link className="link" href="/privacy#account-deletion">privacy notice</Link> explains what we erase and what stays.</p>
      </Clause>
      <Clause title="Credits">
        <p>The list of places is adapted from <a className="link" href="https://www.geonames.org/" rel="noreferrer" target="_blank">GeoNames</a> under the <a className="link" href="https://creativecommons.org/licenses/by/4.0/" rel="noreferrer" target="_blank">CC BY 4.0</a> licence.</p>
      </Clause>
    </LegalPage>
  )
}
