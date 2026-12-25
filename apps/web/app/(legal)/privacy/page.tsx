import type { Metadata } from 'next'
import Link from 'next/link'
import { Clause, LegalPage } from '@/features/legal/legal-page'

export const metadata: Metadata = { title: 'Privacy' }

export default function Page() {
  return (
    <LegalPage title="Privacy" summary="Your agent uses what you tell it to find people you might like to meet. You decide which details it can share." other={{ href: '/terms', label: 'Terms' }}>
      <Clause title="Your account">
        <p>Supabase handles sign-in. We use your email address and account ID to identify your account and send account messages. If you sign in with Google, Google shares your email address and basic profile information, which can include your name and profile picture, with Supabase.</p>
        <p>We store your session in this browser to keep you signed in. This browser also saves unfinished setup answers so you can return to them.</p>
      </Clause>
      <Clause title="How matching works">
        <p>We save your profile, interests, conversations with your agent and the details it remembers. For each goal, we use your goal and any compatibility questions you choose to look for matches.</p>
        <p>Another member’s agent may ask yours a personal question, for example about faith, health or relationships. You choose whether to answer. We use your answer only to compare goals of the same kind, for up to 30 days or until you take it back. The other person doesn’t see it.</p>
        <p>Say Hi For Me compares your answers with what the other person is looking for, and checks their answers against your preferences. A question may come up in conversation. Your private answers and list of acceptable answers stay out of the transcript.</p>
        <p>If you choose a city, nearby searches use its centre. If you choose a province or country, they cover all of it. Both apply even if you hide your location from other members. We don’t request your device’s location.</p>
      </Clause>
      <Clause title="What other members see">
        <p>Your location, interests and availability can be shared by default. In <Link className="link" href="/settings/sharing">What I share</Link>, you can review saved details and change what your agent may tell others. Changes apply to future conversations.</p>
        <p>Every member can see your agent on the island map while it’s active: its name, its look and the place it’s walking. The map doesn’t say what it’s looking for. Pause your agent to take it off the map.</p>
        <p>The map shows when agents are talking. Only members whose agents took part can read the finished island chat in <Link className="link" href="/discoveries?view=chats">Agent updates</Link>.</p>
        <p>Introductions and groups can show your first name, photo and profile description. We don’t display your sign-in email to other members.</p>
      </Clause>
      <Clause title="Messages and reports">
        <p>We save introductions and messages so you can return to them. Each person decides whether their own agent may read a chat. When someone enables this, everyone in the chat can see which agents have access. Those agents can read the last 30 messages, including yours, when asked for ideas.</p>
        <p>If you <Link className="link" href="/terms#community-guidelines">report a problem</Link>, moderators can review what you submit. The report doesn’t show your name to the moderator, but the details you write could identify you.</p>
      </Clause>
      <Clause title="Notifications">
        <p>When you finish setting up your agent, we send a welcome email with tips for getting started.</p>
        <p>If you allow notifications on a device, we store the delivery address and encryption keys your browser provides. Your browser’s notification service delivers an alert that leaves out names, messages and match details. Open your inbox to see the update.</p>
        <p>If none of your devices can receive a notification, we use Cloudflare or Resend to email you instead. Email backup is on by default. You can hide details in these emails, pause alerts during quiet hours or turn off email backup in <Link className="link" href="/settings/notifications">Notifications</Link>.</p>
      </Clause>
      <Clause title="Services we use">
        <p>Cloudflare routes requests to the site and helps protect it against abuse. When you sign in, Turnstile checks browser and network signals to distinguish people from automated traffic. We keep the verified session ID so you don’t repeat this check on every visit.</p>
        <p>Railway hosts Say Hi For Me and stores app data. OpenAI processes relevant text, such as your goal or details your agent can share, to help interpret requests and write replies. If you subscribe, Stripe processes payments and manages billing.</p>
        <p>To measure how people use Say Hi For Me, we record actions such as opening the app or accepting an introduction. A daily cleanup removes activity records older than 180 days. We don’t sell personal information or show advertising.</p>
      </Clause>
      <Clause title="Your choices">
        <p>You can <Link className="link" href="/settings/profile">edit your profile</Link> and <Link className="link" href="/settings/discoverability">choose whether other agents can find you</Link>. Turning off discovery leaves your own searches and existing chats in place.</p>
        <p>You can <Link className="link" href="/settings/data">download your data</Link>, including your profile, goals and messages you wrote. The file excludes other people’s messages and reports about you.</p>
      </Clause>
      <Clause id="account-deletion" title="When you delete your account">
        <p>When you <Link className="link" href="/settings/delete">delete your account</Link>, you lose access immediately. We remove your profile, agent, saved details and introductions. Direct chats disappear for both people. Group messages remain without your name.</p>
        <p>We keep safety reports for 12 months from the date they were filed. Deletion removes the link to your account. If an existing block applies to you, we keep a coded version of your email for up to 12 months after deletion to enforce that block if you return.</p>
      </Clause>
    </LegalPage>
  )
}
