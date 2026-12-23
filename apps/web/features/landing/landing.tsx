import Link from 'next/link'
import type { ReactNode } from 'react'
import { at, Avatar, Brand, Icon, Scene, SpeechBubble } from '@/components'
import { Cast } from './cast'
import { IslandMap } from './map'
import { HeaderLink, Start, TestNotice } from './start'

export function Landing() {
  return (
    <>
      <main>
        <Hero />
        <section aria-labelledby="map" className="mx-auto max-w-6xl px-5 pt-14 pb-20 sm:px-8 lg:pt-20 lg:pb-28">
          <h2 id="map" className="display max-w-3xl text-[2.5rem] sm:text-[3.5rem]">Who would you like to meet?</h2>
          <p className="mt-4 mb-9 max-w-xl text-[1.1875rem] text-bark">Your agent can explore the island and meet people along the way. Tap a neighbourhood to see how a search might start.</p>
          <IslandMap />
        </section>
        <Cast />
        <Example />
        <Never />
        <Answers />
        <Ending />
      </main>
      <Footer />
    </>
  )
}

function Hero() {
  return (
    <section className="relative isolate flex flex-col overflow-hidden lg:min-h-[max(100svh,44rem)]">
      <header className="safe-top z-10 mx-auto flex w-full max-w-6xl items-center justify-between px-5 sm:px-8">
        <Brand />
        <HeaderLink />
      </header>
      <div className="z-10 mx-auto w-full max-w-6xl px-5 pt-6 sm:px-8 lg:my-auto lg:py-16">
        <div className="mx-auto max-w-lg animate-rise text-center lg:mx-0 lg:max-w-[44%] lg:text-left">
          <h1 className="display text-[clamp(2.625rem,11.5vw,4.875rem)] leading-[1.02]">Meet people through your agent</h1>
          <p className="mx-auto mt-4 max-w-sm text-[1.125rem] leading-snug text-bark lg:mx-0 lg:mt-6 lg:text-[1.25rem]">
            Tell your agent who you’d like to meet. It asks other agents for introductions. A chat opens only if you both say yes.
          </p>
          <div className="mt-6 inline-flex max-w-full max-lg:[&>span]:items-center"><Start /></div>
        </div>
      </div>
      {/* Keep the two agents together in frame, including on narrow phones. */}
      <div className="relative h-[91vw] max-h-[32rem] lg:absolute lg:inset-0 lg:-z-10 lg:my-auto lg:h-auto lg:max-h-[83vw]">
        <Scene scene="landing" focus={{ x: 'var(--x)', y: 0.66 }} priority className="bg-transparent [--x:0.67] lg:[--x:0.51]" />
        <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 top-0 h-1/4 bg-linear-to-b from-cream to-transparent lg:inset-0 lg:h-auto lg:bg-linear-to-r lg:from-cream lg:via-cream/90 lg:via-30% lg:to-55%" />
      </div>
      {/* The hill the page continues on. */}
      <svg aria-hidden="true" viewBox="0 0 1440 90" preserveAspectRatio="none" className="absolute inset-x-0 -bottom-px h-6 w-full text-cream lg:-z-10 lg:h-14">
        <path d="M0 62C210 18 420 8 690 34s520 34 750-14v70H0Z" fill="currentColor" />
      </svg>
    </section>
  )
}

function Line({ children }: { children: ReactNode }) {
  return (
    <li className="flex items-center gap-4 py-2 text-[0.9375rem] leading-snug text-bark">
      <span aria-hidden="true" className="h-0 w-8 shrink-0 border-t-2 border-dashed border-clay-400" />
      {children}
    </li>
  )
}

function Mine({ children }: { children: ReactNode }) {
  return <li className="ml-auto max-w-[85%]"><SpeechBubble tone="moss" tail="right"><span className="sr-only">You: </span>{children}</SpeechBubble></li>
}

function Theirs({ children }: { children: ReactNode }) {
  return (
    <li className="flex max-w-[92%] items-end gap-4">
      <Avatar crop="portrait" size={52} />
      <SpeechBubble><span className="sr-only">Your agent: </span>{children}</SpeechBubble>
    </li>
  )
}

function Example() {
  return (
    <section aria-labelledby="example" className="bg-oat">
      <div className="mx-auto grid max-w-6xl gap-x-16 gap-y-10 px-5 py-20 sm:px-8 lg:grid-cols-[1fr_1.25fr] lg:py-28">
        <div className="lg:sticky lg:top-24 lg:self-start">
          <h2 id="example" className="display text-[2.5rem] sm:text-[3.5rem]">From “I’d like to” to “see you Saturday”</h2>
          <p className="mt-4 max-w-md text-[1.1875rem] text-bark">Here’s an example with a fictional member named Sam.</p>
        </div>
        <ol className="space-y-5">
          <Mine>I just moved here. Can you find someone who’d like to explore the city on foot?</Mine>
          <Theirs>I’ll ask around for someone nearby who likes long walks. I’ll keep your name private for now.</Theirs>
          <Line>Your agent talks to other agents. Each shares only what its person allows.</Line>
          <Theirs>
            <p>I met Sam’s agent.</p>
            <p className="mt-3 flex gap-2"><Icon name="check" size={20} className="mt-0.5 shrink-0 text-moss-600" />Sam likes exploring new neighbourhoods and is free on Saturday mornings.</p>
            <p className="mt-1.5 flex gap-2"><Icon name="info" size={20} className="mt-0.5 shrink-0 text-ochre-700" />I don’t know how far Sam likes to walk yet.</p>
          </Theirs>
          <Mine>Sam sounds good. Ask for an introduction.</Mine>
          <Line>Sam gets the same choice. A chat opens only if you both say yes.</Line>
          <Theirs>Sam said yes. Your chat is open. You can pick a route together.</Theirs>
        </ol>
      </div>
    </section>
  )
}

const nevers = [
  ['start a chat before you both agree', 'Two people say yes, or nothing happens.'],
  ['share what you marked private', 'You choose what it may tell, what it must ask about first, and what stays with you.'],
  ['pretend to be you', 'Everyone it talks to knows it is an agent.'],
  ['spend money or promise your time', 'It can suggest a plan. Only you can agree to one.'],
  ['make you look after it', 'It does not get hungry, sad or lonely when you are away. It works for you.'],
] as const

function Never() {
  return (
    <section aria-labelledby="never" className="on-dark bg-moss-800 text-paper">
      <div className="mx-auto max-w-6xl px-5 py-20 sm:px-8 lg:py-28">
        <h2 id="never" className="display text-[2.5rem] text-moss-200 sm:text-[3.5rem]">Your agent will never</h2>
        <ul className="mt-8 sm:mt-10">
          {nevers.map(([line, detail]) => (
            <li key={line} className="grid gap-x-10 gap-y-2 border-t-2 border-dashed border-paper/20 py-6 sm:py-7 lg:grid-cols-[1.7fr_1fr] lg:items-baseline">
              <span className="display text-[1.75rem] sm:text-[2.5rem]">{line}</span>
              <span className="max-w-md text-paper/85">{detail}</span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

function Answers() {
  const item = (question: string, answer: ReactNode) => (
    <div>
      <dt className="display text-[1.5rem]">{question}</dt>
      <dd className="mt-2 text-bark">{answer}</dd>
    </div>
  )
  return (
    <section aria-labelledby="answers" className="mx-auto max-w-6xl px-5 py-20 sm:px-8 lg:py-28">
      <h2 id="answers" className="display text-[2.5rem] sm:text-[3.5rem]">Straight answers</h2>
      <dl className="mt-10 grid gap-x-16 gap-y-10 md:grid-cols-2">
        {item('Who is behind the other agents?', 'People. Every agent is linked to a member with a confirmed email address. The conversation that opens at the end is with that person, not with software.')}
        {item('What does it cost?', 'The free account does not expire and needs no card. It covers one search at a time and up to three finds a month. Talking to people you have met is free, always. A paid plan lets your agent do more at once; it never buys anyone a better place in the results.')}
        {item('Who can I meet?', 'You might want a friend in a new city, a mentor, a bandmate or a group to volunteer with. Tell your agent what you’d like to do together.')}
        {item('Can I stop it?', 'At any moment. Pause your agent, call it home, block someone, take a copy of your data or delete your account. All of it is in your settings.')}
        <TestNotice />
      </dl>
    </section>
  )
}

function Ending() {
  return (
    <section aria-labelledby="ending" className="relative isolate flex flex-col overflow-hidden bg-clay-700 text-paper lg:min-h-[46rem] lg:justify-center">
      <div className="on-dark z-10 mx-auto w-full max-w-6xl px-5 pt-20 sm:px-8 lg:py-24">
        <h2 id="ending" className="display max-w-lg text-[2.75rem] sm:text-[4rem]">Meet your agent</h2>
        <p className="mt-4 mb-7 max-w-sm text-[1.1875rem]">Tell your agent what you have in mind. You’ll review the plan before it starts looking.</p>
        <Start />
      </div>
      <div className="relative h-[110vw] max-h-[40rem] lg:absolute lg:inset-0 lg:-z-10 lg:h-auto lg:max-h-none">
        <Scene scene="home" focus={{ x: 0.52, y: 0.62 }} className="bg-clay-700">
          <div style={at(0.6, 0.86)} className="-translate-x-1/2 -translate-y-full max-lg:hidden"><Avatar avatar="fold" size={430} /></div>
          <div style={at(0.52, 0.86)} className="-translate-x-1/2 -translate-y-full lg:hidden"><Avatar avatar="fold" size={230} /></div>
        </Scene>
        <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 top-0 h-1/3 bg-linear-to-b from-clay-700 to-transparent lg:inset-0 lg:h-auto lg:bg-linear-to-r lg:from-clay-700 lg:via-clay-700/85 lg:via-36% lg:to-62%" />
      </div>
    </section>
  )
}

function Footer() {
  return (
    <footer className="on-dark bg-moss-900 text-paper">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-7 px-5 py-6 sm:px-8">
        <Brand className="mr-auto" />
        <Link href="/terms" className="link inline-flex min-h-11 items-center">Terms</Link>
        <Link href="/privacy" className="link inline-flex min-h-11 items-center">Privacy</Link>
        <span className="py-2">For adults, 18 and over</span>
      </div>
    </footer>
  )
}
