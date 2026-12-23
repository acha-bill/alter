import type { Metadata } from 'next'
import { Clause, LegalPage } from '@/features/legal/legal-page'

export const metadata: Metadata = { title: 'Privacy' }

export default function Page() {
  return (
    <LegalPage title="Privacy" summary="Your agent knows more about you than it may tell. This is where the line is, and how you move it." other={{ href: '/terms', label: 'Terms' }}>
      <Clause title="What we keep">
        <ul>
          <li>Your email address and first name. We don’t ask for your birth date.</li>
          <li>Your answers, what you tell your agent, and what it remembers about you.</li>
          <li>The city, province or country you choose. For nearby searches we use the city centre. We don’t request your device location.</li>
          <li>Your searches, introductions, chats and reports.</li>
        </ul>
      </Clause>
      <Clause title="What other people’s agents can learn">
        <p>Your chosen place, interests, availability and optional personality description are shared by default during introductions. Turn individual details off in Settings under What I share. Your answers to the personality questions and private chats stay private.</p>
      </Clause>
      <Clause title="What other people can see"><p>Before an introduction, people see what you have marked as fine to share. People may see your chosen place. Your email stays private. We do not show who declined.</p></Clause>
      <Clause title="Your chats with people"><p>Your agent does not read them unless you switch that on for a chat, and the other person can see when it is on. Moderators see messages only when they are part of a report.</p></Clause>
      <Clause title="Companies that help us run Alter">
        <p>Supabase handles sign-in. Railway hosts the app and its data. Resend delivers email. Stripe handles payments, so we never see your card number. When the language service is switched on, OpenAI processes the text your agent needs to understand or write a reply.</p>
        <p>We do not sell your data and we do not show advertising.</p>
      </Clause>
      <Clause title="After you delete your account"><p>If someone blocked you, we keep a coded version of your email address for up to 12 months after deletion. This keeps the block in place if you sign up again with the same address.</p></Clause>
      <Clause title="On this device"><p>We store what keeps you signed in. There are no advertising or tracking cookies.</p></Clause>
      <Clause title="Your choices"><p>In settings you can correct or delete anything your agent remembers, download everything we hold about you, or delete your account.</p></Clause>
      <Clause title="Still to be written"><p>Who the data controller is and how to contact them, how long each kind of record is kept, the legal basis for each use, and international transfers.</p></Clause>
    </LegalPage>
  )
}
