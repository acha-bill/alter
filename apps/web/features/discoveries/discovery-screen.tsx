'use client'

import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Avatar, Banner, Button, ButtonLink, ConfirmAction, cx, Icon, SpeechBubble, TestMemberBadge, TextArea, useToast } from '@/components'
import { SafetyMenu } from '@/features/safety'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { isLimit, useMyAgent, type MyAgent } from '@/features/intentions/api'
import { moment } from '@/features/intentions/words'
import { AgentSays, PageError, PageLoading, Problem, Section, Subpage, useCategory } from '@/features/intentions/parts'
import { useAct, useAsk, useDiscovery, useQuestionsLeft, type Discovery } from './api'
import { Feedback } from './feedback'
import { Meeting } from './meeting'
import { facts, questionFrom, replies, unanswered, tellApart } from './words'

export function DiscoveryScreen({ id }: { id: string }) {
  const discovery = useDiscovery(id)
  const agent = useMyAgent()
  return (
    <Subpage back="/discoveries" backLabel="All discoveries" wide>
      {discovery.isPending ? (
        <PageLoading label="Loading this introduction" />
      ) : !discovery.data ? (
        <PageError error={discovery.error} onRetry={() => void discovery.refetch()} missing={{ title: 'This introduction is not available', link: 'See all your discoveries', href: '/discoveries' }} />
      ) : (
        <>
          {discovery.isError && <Banner tone="warning" className="mb-5">This page could not be refreshed, so it may be out of date.</Banner>}
          <Introduction discovery={tellApart(discovery.data, agent.name)} agent={agent} />
        </>
      )}
    </Subpage>
  )
}

type Props = { discovery: Discovery; agent: MyAgent }

function Introduction({ discovery, agent }: Props) {
  const { person, status } = discovery
  const category = useCategory(discovery.category)
  const theirs = person.agent.name
  const name = person.first_name
  const over = status === 'passed' || status === 'closed'
  const undecided = !over && status !== 'connected' && status !== 'accepted'
  const router = useRouter()
  const decision = useRef<HTMLDivElement>(null)
  const last = useRef(status)
  useEffect(() => {
    if (last.current === status) return
    last.current = status
    // The button that was pressed is gone, so focus would fall back to the top of the page.
    if (document.activeElement === document.body) decision.current?.focus({ preventScroll: true })
  }, [status])
  useAnnounceReplies(discovery)

  return (
    <div className="grid gap-x-12 lg:grid-cols-[minmax(0,1fr)_21rem] lg:grid-rows-[auto_1fr]">
      <div className="min-w-0">
        <Meeting agent={agent} person={person} district={category?.district} status={status} />
        <header className="mt-6">
          <p className="text-bark">{category?.label}{discovery.kind === 'serendipitous' && '. You did not ask for this one'}</p>
          <h1 className="display mt-1 text-[2.125rem] sm:text-[3rem]">{discovery.headline}</h1>
        </header>
        <div className="mt-5 flex items-start gap-4">
          {person.photo_url ? (
            <img src={person.photo_url} alt={`${name}`} width={72} height={72} className="size-18 shrink-0 rounded-full object-cover shadow-clay ring-3 ring-paper" />
          ) : (
            <Avatar avatar={person.agent.avatar_id} accent={person.agent.accent} crop="portrait" size={60} />
          )}
          <div className="min-w-0">
            <p className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
              <strong className="text-[1.25rem]">{name}</strong>
              {person.test_member && <TestMemberBadge />}
            </p>
            {person.headline && <p>{person.headline}</p>}
            <p className="text-[0.9375rem] text-bark">{facts(person)}</p>
            <p className="text-[0.9375rem] text-bark">
              {theirs === `${name}’s agent` ? `${theirs} is also called ${agent.name}.` : `${theirs} is ${name}’s agent.`}{person.verified && ' Email address confirmed.'}{!person.photo_url && ' Photos appear after you both say yes.'}
            </p>
          </div>
        </div>
        {!over && (
          <AgentSays agent={agent} className="mt-7">
            {discovery.direction === 'incoming' && status !== 'connected' && <span className="mb-2 block font-bold">{theirs} found you. I did not go looking for this one.</span>}
            <span className="block whitespace-pre-line text-[1.125rem]">{discovery.message}</span>
          </AgentSays>
        )}
      </div>

      <aside aria-label="Your decision" className="mt-8 lg:col-start-2 lg:row-span-2 lg:row-start-1 lg:mt-0">
        <div ref={decision} tabIndex={-1} className="rounded-xl lg:sticky lg:top-8"><Decision discovery={discovery} /></div>
      </aside>

      <div className="min-w-0">
        <Why discovery={discovery} />
        {status !== 'connected' && !over && <Unknowns discovery={discovery} />}
        <Conversation discovery={discovery} agent={agent} />
        {(over || undecided) && (
          <Section title="Help me search better"><Feedback key={String(over)} id={discovery.id} name={name} open={status === 'passed'} /></Section>
        )}
        <div className="mt-10 border-t-2 border-dashed border-ink/15 pt-4">
          <SafetyMenu
            subject={{ kind: 'discovery', id: discovery.id }}
            name={name}
            blockAlso="This introduction disappears from your discoveries."
            // The closing sheet first takes its own step out of the history. Leaving at the same moment would be undone by it.
            onDone={() => setTimeout(() => router.replace('/discoveries'), 120)}
            trigger={(open) => <Button variant="quiet" icon="alert" onClick={() => open()}>Block or report {name}</Button>}
          />
        </div>
      </div>
    </div>
  )
}

/** Tells the member when an answer arrives while they are on the page. */
function useAnnounceReplies({ exchange, person }: Discovery) {
  const toast = useToast()
  const count = replies(exchange)
  const seen = useRef(count)
  useEffect(() => {
    if (count > seen.current) toast({ message: `${person.agent.name} answered your question.` })
    seen.current = count
  }, [count, person.agent.name, toast])
}

function Panel({ tone = 'paper', title, children }: { tone?: 'paper' | 'moss' | 'dark'; title: ReactNode; children: ReactNode }) {
  return (
    <section className={cx('rounded-xl p-5 sm:p-6', tone === 'paper' && 'bg-paper shadow-lift', tone === 'moss' && 'bg-moss-100', tone === 'dark' && 'on-dark animate-pop bg-moss-800 text-paper shadow-lift')}>
      <h2 className="display text-[1.625rem]">{title}</h2>
      {children}
    </section>
  )
}

function Decision({ discovery }: { discovery: Discovery }) {
  const act = useAct(discovery.id)
  const toast = useToast()
  const { status, next_step: next, conversation_id: chat } = discovery
  const name = discovery.person.first_name
  const incoming = discovery.direction === 'incoming'
  const doing = (action: typeof act.variables) => act.isPending && act.variables === action
  const tooLate = isApiError(act.error) && act.error.code === 'too_late'
  // Withdrawing reports its own failure inside its dialog.
  const problem = act.isError && act.variables !== 'withdraw' && <Problem>{errorMessage(act.error)}</Problem>
  const undo = () => act.mutate('undo_pass', { onSuccess: () => toast({ message: `${name} is back in your discoveries.` }) })

  if (status === 'connected') {
    return (
      <Panel tone="dark" title={`You and ${name} both said yes`}>
        <p className="mt-3 text-paper/90">Your agents have done their part. From here it is between the two of you.</p>
        {chat && <div className="mt-5"><ButtonLink size="lg" block href={`/chats/${chat}`} next="Only the two of you can write there.">Open the chat with {name}</ButtonLink></div>}
      </Panel>
    )
  }
  if (status === 'closed') {
    return (
      <Panel tone="moss" title="This introduction is not going ahead">
        <p className="mt-3">There is nothing you need to do. It stays in your history, and your agent keeps working on your intentions.</p>
        <div className="mt-5"><ButtonLink variant="secondary" block href="/discoveries">See your other discoveries</ButtonLink></div>
      </Panel>
    )
  }
  if (status === 'passed') {
    return (
      <Panel tone="moss" title="You passed">
        <p className="mt-3 mb-5">{next}</p>
        {tooLate ? <p className="font-bold">It is too late to undo this pass.</p> : <Button variant="secondary" block busy={doing('undo_pass')} busyLabel="Undoing" onClick={undo} next="Works for 10 minutes after you pass.">Undo the pass</Button>}
        {!tooLate && problem && <div className="mt-4">{problem}</div>}
      </Panel>
    )
  }
  if (status === 'accepted') {
    return (
      <Panel tone="moss" title="You said yes">
        <p role="status" className="mt-3 mb-5">{next}</p>
        {problem && <div className="mb-4">{problem}</div>}
        <ConfirmAction
          trigger={(open) => <Button variant="secondary" block onClick={open} next="Asks you once more first, then ends it for good.">Withdraw from this introduction</Button>}
          title="Withdraw from this introduction?"
          consequence={`This ends the introduction, and no chat will open. ${name} is only told that it is not going ahead, never who decided or why. You cannot undo this.`}
          confirmLabel="Withdraw"
          cancelLabel="Keep waiting"
          danger
          errorMessage={errorMessage}
          onConfirm={() => act.mutateAsync('withdraw')}
        />
      </Panel>
    )
  }
  const saved = status === 'saved'
  return (
    <Panel title="What would you like to do?">
      {status === 'investigating' && <p role="status" className="mt-3">{next}</p>}
      <div className="mt-5 space-y-5">
        {problem}
        <Button size="lg" block className="px-5" busy={doing('accept')} busyLabel="Sending your yes" onClick={() => act.mutate('accept')} next={`A chat opens only if ${name} says yes too. Until then you can withdraw.`}>
          {incoming ? 'Accept the introduction' : 'Ask for an introduction'}
        </Button>
        {saved ? (
          <Button variant="secondary" block busy={doing('unsave')} busyLabel="Moving it" onClick={() => act.mutate('unsave', { onSuccess: () => toast({ message: `Moved back to ${incoming ? 'Incoming' : 'New'}.` }) })} next={`Moves it back to ${incoming ? 'Incoming' : 'New'}. ${name} is not told.`}>Remove from Saved</Button>
        ) : (
          <Button variant="secondary" block busy={doing('save')} busyLabel="Saving" onClick={() => act.mutate('save', { onSuccess: () => toast({ message: 'Saved. You find it under Saved.' }) })} next={`Keeps it under Saved until you decide. ${name} is not told.`}>Save for later</Button>
        )}
        <Button variant="quiet" block busy={doing('pass')} busyLabel="Passing" onClick={() => act.mutate('pass', { onSuccess: () => toast({ message: `You passed on ${name}.`, action: { label: 'Undo', onClick: undo } }) })} next={`Ends this introduction. ${name} is not told. You can undo it for 10 minutes.`}>Pass</Button>
      </div>
    </Panel>
  )
}

const states = {
  met: { icon: 'check', look: 'text-moss-600', words: 'Fits' },
  unmet: { icon: 'close', look: 'text-clay-600', words: 'Does not fit' },
  unknown: { icon: 'info', look: 'text-ochre-700', words: 'Not known yet' },
} as const

/** Confirmed facts, guesses and mismatches look and read differently, so none can pass for another. */
function Why({ discovery: { reasons, mismatches, checks, person } }: { discovery: Discovery }) {
  const confirmed = reasons.filter(({ certainty }) => certainty === 'confirmed')
  const guessed = reasons.filter(({ certainty }) => certainty === 'inferred')
  return (
    <Section title="Why I thought of you two">
      <div className="space-y-6">
        {!reasons.length && <p className="text-bark">I have not confirmed anything beyond what I wrote above.</p>}
        {confirmed.length > 0 && (
          <div>
            <h3 className="font-bold">Confirmed</h3>
            <p className="text-[0.9375rem] text-bark">From what you and {person.first_name} told your agents.</p>
            <ul className="mt-2.5 space-y-2">{confirmed.map(({ label }) => <Fact key={label} icon="check" look="bg-moss-600 text-paper">{label}</Fact>)}</ul>
          </div>
        )}
        {guessed.length > 0 && (
          <div>
            <h3 className="font-bold">A guess</h3>
            <p className="text-[0.9375rem] text-bark">It seems likely, but {person.first_name} has not confirmed it.</p>
            <ul className="mt-2.5 space-y-2">{guessed.map(({ label }) => <Fact key={label} icon="more" look="border-2 border-dashed border-ochre-700 text-ochre-700">{label}</Fact>)}</ul>
          </div>
        )}
        {mismatches.length > 0 && (
          <div className="rounded-lg bg-clay-100 p-4.5 text-clay-700">
            <h3 className="font-bold">What does not fit</h3>
            <ul className="mt-2.5 space-y-2 text-ink">{mismatches.map((label) => <Fact key={label} icon="close" look="bg-clay-600 text-paper">{label}</Fact>)}</ul>
          </div>
        )}
        {checks.length > 0 && (
          <details className="group">
            <summary className="flex min-h-12 w-fit cursor-pointer list-none items-center gap-2 font-bold [&::-webkit-details-marker]:hidden">
              <Icon name="forward" size={18} className="transition-transform duration-200 group-open:rotate-90" />
              See everything I checked ({checks.length})
            </summary>
            <ul className="mt-2 divide-y divide-ink/10">
              {checks.map(({ key, label, state }) => (
                <li key={`${key}${label}`} className="flex items-start justify-between gap-4 py-2.5 leading-snug">
                  <span>{label}</span>
                  <span className={cx('flex shrink-0 items-center gap-1.5 text-[0.9375rem] font-bold', states[state].look)}><Icon name={states[state].icon} size={17} />{states[state].words}</span>
                </li>
              ))}
            </ul>
          </details>
        )}
      </div>
    </Section>
  )
}

function Fact({ icon, look, children }: { icon: 'check' | 'close' | 'more'; look: string; children: ReactNode }) {
  return (
    <li className="flex gap-3 leading-snug">
      <span aria-hidden="true" className={cx('grid size-6 shrink-0 place-items-center rounded-full', look)}><Icon name={icon} size={14} strokeWidth={3} /></span>
      <span>{children}</span>
    </li>
  )
}

const LONGEST = 300

function Unknowns({ discovery }: { discovery: Discovery }) {
  const { open_questions: open, person } = discovery
  const ask = useAsk(discovery.id)
  const left = useQuestionsLeft()
  const toast = useToast()
  const [text, setText] = useState('')
  const [tried, setTried] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const their = person.agent.name
  const name = person.first_name
  const short = text.trim().length < 3

  function submit(event: FormEvent) {
    event.preventDefault()
    setTried(true)
    if (short || ask.isPending) return
    ask.mutate(text.trim(), {
      onSuccess: () => {
        setText('')
        setTried(false)
        toast({ message: `Your question is on its way to ${their}.` })
      },
    })
  }

  return (
    <Section title={open.length ? 'What I still do not know' : 'Is there anything else you want to know?'}>
      {open.length > 0 && (
        <ul className="mb-6 space-y-2.5">
          {open.map((item) => (
            <li key={item} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 rounded-lg bg-ochre-100 py-2 pr-2 pl-4.5">
              <span className="min-w-0 flex-1 basis-48 leading-snug">{item}</span>
              <button
                type="button"
                onClick={() => {
                  setText(questionFrom(item).slice(0, LONGEST))
                  box.current?.querySelector('textarea')?.focus()
                }}
                className="min-h-11 rounded-full px-3 font-bold text-[#573a05] max-sm:-ml-3 hover:bg-ink/7"
              >
                Write this question<span className="sr-only">: {item}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      <form onSubmit={submit} noValidate className="space-y-4">
        <div ref={box}>
          <TextArea
            label={`Ask ${their} a question`}
            hint={`Your words are passed on as you write them, so leave out anything private. ${their} answers with what ${name} allows, or asks ${name} first.`}
            rows={2}
            maxLength={LONGEST}
            value={text}
            onChange={(event) => setText(event.target.value)}
            error={tried && short && 'Write your question first.'}
          />
        </div>
        {ask.isError && (
          <div className="space-y-2">
            <Problem>{errorMessage(ask.error)}</Problem>
            {isLimit(ask.error) && <p>You can still decide without another answer, or <a href="/billing" className="link font-bold">see what Premium includes</a>.</p>}
          </div>
        )}
        <Button type="submit" variant="secondary" busy={ask.isPending} busyLabel="Passing it on" next={`The answer appears on this page, and I tell you when it is here.${left?.limit ? ` ${Math.max(0, left.limit - left.used)} of ${left.limit} questions left this month.` : ''}`}>Send this question</Button>
      </form>
    </Section>
  )
}

const SHOWN = 4

/** What the two agents really said, word for word. */
function Conversation({ discovery, agent }: Props) {
  const { exchange, person, status } = discovery
  const [all, setAll] = useState(false)
  if (!exchange.length) return null
  const their = person.agent.name
  const waiting = status !== 'closed' && status !== 'passed' && unanswered(exchange) > 0
  const lines = all ? exchange : exchange.slice(-SHOWN)
  const now = new Date()
  return (
    <Section title="What our agents said">
      <p className="mb-5 text-bark">Every word {agent.name === 'Your agent' ? 'your agent' : agent.name} and {their} exchanged about the two of you.</p>
      {exchange.length > SHOWN && <Button variant="quiet" className="mb-4 -ml-3" aria-expanded={all} onClick={() => setAll(!all)}>{all ? 'Show only the latest' : `Show all ${exchange.length} messages`}</Button>}
      <ol className="space-y-5">
        {lines.map((line, index) => {
          const mine = line.from === 'mine'
          return (
            <li key={`${line.created_at}${index}`} className={cx('flex items-end gap-4', mine ? 'ml-auto max-w-[92%] flex-row-reverse' : 'max-w-[92%]')}>
              <Avatar crop="portrait" size={44} avatar={mine ? agent.avatar : person.agent.avatar_id} accent={mine ? agent.accent : person.agent.accent} />
              <SpeechBubble speaker={mine ? agent.name : their} tone={mine ? 'moss' : 'paper'} tail={mine ? 'right' : 'left'} className="shadow-clay">
                {line.body}
                <span className={cx('mt-1.5 block text-[0.875rem]', mine ? 'text-paper/85' : 'text-bark')}>
                  {line.kind === 'declined' ? 'Not something it may share. ' : line.certainty === 'inferred' ? 'A guess, not confirmed. ' : line.certainty === 'unknown' && line.kind !== 'question' ? 'Not known. ' : ''}
                  <time dateTime={line.created_at}>{sentence(moment(line.created_at, now))}</time>
                </span>
              </SpeechBubble>
            </li>
          )
        })}
      </ol>
      <p role="status" className={cx(waiting && 'mt-5 flex items-center gap-3 rounded-lg border-2 border-dashed border-ink/20 px-4.5 py-3 text-bark')}>
        {waiting && <><span aria-hidden="true" className="size-2.5 shrink-0 animate-shimmer rounded-full bg-ochre-400" />Waiting for {their} to answer. It may need to ask {person.first_name}. You can leave this page.</>}
      </p>
    </Section>
  )
}

const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)
