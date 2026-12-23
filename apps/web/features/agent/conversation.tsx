'use client'

import { Fragment, useEffect, useLayoutEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Banner, Button, ButtonLink, ConfirmAction, cx, ErrorState, Icon, Loading, Skeleton } from '@/components'
import type { Context } from './arrival-context'
import type { Agent, AgentMessage, Allowance } from './data'
import { MessageCard } from './cards'
import { dayLabel, whenResets, type About } from './messages'
import type { Conversation } from './use-conversation'

const MAX = 2000
const starters = ['Help me find someone to play tennis with', 'How is it going?', 'What do you know about me?', 'I am free on Saturday mornings']

type Props = {
  agent: Agent
  talk: Conversation
  context?: Context
  about?: About
  onContextDone: () => void
  onMemory: (id: string) => void
}

export function ConversationPanel({ agent, talk, context, about, onContextDone, onMemory }: Props) {
  const { history, messages, usage, outgoing, waiting, fresh } = talk
  const scroller = useRef<HTMLDivElement>(null)
  const last = messages.at(-1)
  const spent = usage ? usage.limit !== null && usage.used >= usage.limit : false

  // Shows the newest exchange from its start, and keeps it there while cards load.
  // Once the member scrolls, their place is left alone until something new is said.
  const placed = useRef<number | null>(null)
  const count = `${last?.id}/${outgoing?.client_id}/${waiting}`
  useLayoutEffect(() => {
    const element = scroller.current
    const content = element?.firstElementChild
    if (!element || !content) return
    placed.current = null
    const place = () => {
      if (placed.current !== null && Math.abs(element.scrollTop - placed.current) > 2) return
      const mine = [...content.querySelectorAll<HTMLElement>('[data-mine]')].at(-1)
      element.scrollTop = mine ? element.scrollTop + mine.getBoundingClientRect().top - element.getBoundingClientRect().top - 14 : 0
      placed.current = element.scrollTop
    }
    place()
    if (typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(place)
    observer.observe(content)
    observer.observe(element)
    return () => observer.disconnect()
  }, [count])

  const older = () => {
    const element = scroller.current!
    const below = element.scrollHeight - element.scrollTop
    void history.fetchNextPage().then(() => requestAnimationFrame(() => { element.scrollTop = element.scrollHeight - below }))
  }
  const say = (body: string) => {
    talk.send(body, true, about)
    onContextDone()
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div ref={scroller} role="region" aria-label={`Messages with ${agent.name}`} tabIndex={0} className="relative min-h-32 flex-1 overflow-y-auto focus-visible:-outline-offset-3 px-5 py-5 sm:px-8">
        <div className="mx-auto flex min-h-full max-w-2xl flex-col justify-end">
          {history.isError && !history.data ? <ErrorState title="Your conversation did not load" error={history.error} onRetry={() => void history.refetch()} /> : !history.data ? (
            <Loading label="Loading your conversation" className="space-y-3"><Skeleton className="h-14 w-3/5" /><Skeleton className="ml-auto h-12 w-1/2" /><Skeleton className="h-20 w-2/3" /></Loading>
          ) : (
            <>
              {messages.length > 0 && (
                <div className="mb-5 flex flex-wrap items-center justify-center gap-2.5">
                  {history.hasNextPage && <Button variant="secondary" busy={history.isFetchingNextPage} busyLabel="Loading" onClick={older}>Show earlier messages</Button>}
                  <ConfirmAction
                    trigger={(open) => <Button variant="quiet" onClick={open}>Clear conversation</Button>}
                    title="Clear this conversation?" danger
                    consequence={`Every message between you and ${agent.name} is deleted for good. Memories and searches stay. You can delete those on their own pages.`}
                    confirmLabel="Clear conversation" cancelLabel="Keep it"
                    onConfirm={talk.clear}
                  />
                </div>
              )}
              {!messages.length && !outgoing && (
                <section className="py-4">
                  <h2 className="display text-[1.625rem]">Say what you are looking for</h2>
                  <p className="mt-2 text-bark">This conversation is private. {agent.name} never starts a search or shares anything because of a message alone. It asks you first.</p>
                  {!spent && (
                    <>
                      <p className="mt-5 mb-3 font-bold">Tap one to send it, or write your own below</p>
                      <div className="flex flex-wrap gap-2.5">{starters.map((text) => <Button key={text} variant="secondary" onClick={() => say(text)}>{text}</Button>)}</div>
                    </>
                  )}
                </section>
              )}
              <div role="log" aria-label={`Conversation with ${agent.name}`}><ol className="space-y-3">
                {messages.map((message, index) => {
                  const day = dayLabel(message.created_at)
                  const before = messages[index - 1]
                  const repeated = message.card && messages.slice(index + 1).some(({ card }) => card?.id === message.card!.id)
                  return (
                    <Fragment key={message.id}>
                      {(!before || dayLabel(before.created_at) !== day) && <li className="py-2 text-center text-[0.9375rem] font-bold text-bark">{day}</li>}
                      <Bubble mine={message.role === 'human'} name={agent.name} note={message.role === 'human' && message.remember === false ? 'Not remembered' : undefined}>
                        {message.id === fresh ? <Spoken text={message.body} /> : message.body}
                      </Bubble>
                      {/* A newer message shows the same thing as it is now. */}
                      {message.card && !repeated && <li className="max-w-[36rem] sm:mr-12"><MessageCard card={message.card} agent={agent} onMemory={onMemory} /></li>}
                    </Fragment>
                  )
                })}
                {outgoing && <Bubble mine name={agent.name} note={outgoing.remember ? undefined : 'Not remembered'}>{outgoing.body}</Bubble>}
                {outgoing && waiting && <Thinking name={agent.name} />}
              </ol></div>
              {outgoing && !waiting && (
                <Banner
                  tone="problem" className="mt-3" title={outgoing.problem ? 'This was not sent' : 'We do not know if this was sent'}
                  action={<div className="flex flex-wrap gap-2.5"><Button variant="secondary" onClick={() => talk.retry()}>Send it again</Button><Button variant="quiet" onClick={talk.takeBack}>Put it back in the field</Button></div>}
                >
                  {outgoing.problem ?? 'The page closed before an answer came.'} Sending again never sends it twice.
                </Banner>
              )}
              {!outgoing && !spent && last?.role === 'agent' && last.suggestions.length > 0 && <Suggestions message={last} onSend={say} />}
            </>
          )}
        </div>
      </div>
      {usage && spent ? <Spent usage={usage} agent={agent} kept={talk.text} /> : (
        <Composer agent={agent} talk={talk} usage={usage} context={context} about={about} onContextDone={onContextDone} />
      )}
    </div>
  )
}

function Bubble({ mine, name, note, children }: { mine: boolean; name: string; note?: string; children: ReactNode }) {
  return (
    <li data-mine={mine || undefined} className={cx('flex max-w-[88%] flex-col sm:max-w-[80%]', mine ? 'ml-auto items-end' : 'items-start')}>
      <div dir="auto" className={cx('rounded-lg px-4.5 py-3 leading-snug break-words whitespace-pre-wrap', mine ? 'rounded-br-[5px] bg-moss-700 text-paper' : 'rounded-bl-[5px] bg-paper shadow-clay ring-1 ring-ink/8')}>
        <span className="sr-only">{mine ? 'You' : name}: </span>{children}
      </div>
      {note && <p className="mt-1 text-[0.875rem] text-bark">{note}</p>}
    </li>
  )
}

/** The whole reply is already here. It is only shown a word at a time, at reading pace. */
function Spoken({ text }: { text: string }) {
  const words = text.split(/(?<=\s)/)
  const pace = Math.min(38, 1500 / words.length)
  return (
    <>
      <span className="sr-only">{text}</span>
      <span aria-hidden="true">{words.map((word, index) => <span key={index} className="motion-safe:animate-[rise_0.3s_ease-out_both] motion-safe:inline-block motion-safe:whitespace-pre-wrap" style={{ animationDelay: `${Math.round(index * pace)}ms` }}>{word}</span>)}</span>
    </>
  )
}

function Thinking({ name }: { name: string }) {
  const [slow, setSlow] = useState(false)
  useEffect(() => {
    const timer = setTimeout(() => setSlow(true), 6000)
    return () => clearTimeout(timer)
  }, [])
  return (
    <li className="flex w-fit items-center gap-3 rounded-lg rounded-bl-[5px] bg-paper px-4.5 py-3 shadow-clay ring-1 ring-ink/8">
      <span aria-hidden="true" className="flex gap-1.5">{[0, 1, 2].map((dot) => <span key={dot} className="size-2.5 animate-shimmer rounded-full bg-clay-500" style={{ animationDelay: `${dot * 220}ms` }} />)}</span>
      {slow ? `${name} is still working on an answer` : `${name} is reading your message`}
    </li>
  )
}

function Suggestions({ message, onSend }: { message: AgentMessage; onSend: (text: string) => void }) {
  return (
    <section aria-label="Quick answers" className="mt-4">
      <p className="mb-2 text-[0.9375rem] text-bark">Tap an answer to send it</p>
      <div className="flex flex-wrap gap-2.5">
        {message.suggestions.map(({ label, value }) => <Button key={value} variant="secondary" onClick={() => onSend(value)}>{label}</Button>)}
      </div>
    </section>
  )
}

function Spent({ usage, agent, kept }: { usage: Allowance; agent: Agent; kept: string }) {
  return (
    <section aria-label="Message allowance" className="border-t border-ink/10 bg-ochre-100 px-5 py-4 sm:px-8">
      <div className="mx-auto max-w-2xl">
        <h2 className="font-bold">You have used all {usage.limit} messages for now</h2>
        <p className="mt-1 leading-snug">
          {usage.resets_at ? `You can write again ${whenResets(usage.resets_at)}. ` : ''}{agent.name} carries on with your searches, and your memories and requests still work.{kept && ' We kept what you wrote.'}
        </p>
        <ButtonLink href="/billing" variant="secondary" className="mt-3">See what Premium adds</ButtonLink>
      </div>
    </section>
  )
}

function Composer({ agent, talk, usage, context, about, onContextDone }: { agent: Agent; talk: Conversation; usage?: Allowance; context?: Context; about?: About; onContextDone: () => void }) {
  const { text, setText, outgoing } = talk
  const [offRecord, setOffRecord] = useState(false)
  const field = useRef<HTMLTextAreaElement>(null)
  useLayoutEffect(() => {
    const element = field.current!
    element.style.height = 'auto'
    element.style.height = `${Math.min(element.scrollHeight, 150)}px`
  }, [text])
  const submit = (event?: FormEvent) => {
    event?.preventDefault()
    if (text.trim() && !outgoing) {
      talk.send(text.trim(), !offRecord, about)
      setText('')
      setOffRecord(false)
      onContextDone()
    }
    field.current?.focus()
  }
  const left = usage?.limit != null ? usage.limit - usage.used : null
  return (
    <form onSubmit={submit} className={cx('border-t border-ink/10 px-4 pt-2.5 pb-2.5 transition-colors sm:px-8 lg:pb-5', offRecord ? 'bg-sea-100' : 'bg-oat/60')}>
      <div className="mx-auto max-w-2xl">
        {context && <ContextLine context={context} onRemove={() => { if (text === context.draft) setText(''); onContextDone(); field.current?.focus() }} />}
        <div className="flex items-end gap-2">
          <label htmlFor="to-agent" className="sr-only">Message to {agent.name}</label>
          <textarea
            id="to-agent" ref={field} rows={1} dir="auto" value={text} maxLength={MAX} placeholder={`Message ${agent.name}`} aria-describedby="to-agent-help"
            onChange={(event) => setText(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || !window.matchMedia('(pointer: fine)').matches) return
              event.preventDefault()
              submit()
            }}
            className="block min-h-13 w-full min-w-0 resize-none rounded-lg bg-white px-4 py-3 leading-snug ring-1 ring-ink/45 placeholder:text-bark focus:ring-2 focus:ring-sea-700 focus:outline-none"
          />
          <button type="submit" aria-disabled={Boolean(outgoing) || undefined} className={cx('flex min-h-13 shrink-0 items-center gap-2 rounded-full bg-clay-500 px-4 font-bold text-paper shadow-clay transition-[transform,background-color] duration-200 ease-settle hover:bg-clay-600 active:scale-95 sm:px-6', outgoing && 'opacity-60')}>
            Send<Icon name="forward" size={20} className="max-[359px]:hidden" />
          </button>
        </div>
        <div className="mt-1.5 flex flex-wrap items-center justify-between gap-x-2 text-[0.9375rem]">
          <label className="flex min-h-11 cursor-pointer items-center gap-2.5 font-bold">
            <input type="checkbox" checked={offRecord} onChange={(event) => setOffRecord(event.target.checked)} className="size-5 accent-moss-700" />
            Don’t remember this
          </label>
          {left !== null && <span className="text-bark">{left} {left === 1 ? 'message' : 'messages'} left</span>}
        </div>
        <p id="to-agent-help" className={cx('text-[0.9375rem] leading-snug text-bark', !offRecord && 'sr-only')}>
          {offRecord ? `${agent.name} answers, then leaves it out of memory and later answers. You still see it here until you clear the conversation.` : 'Only you and your agent can read this.'}
        </p>
        {text.length > MAX - 200 && <p role="status" className="text-right text-[0.875rem] text-bark">{MAX - text.length} characters left</p>}
      </div>
    </form>
  )
}

/** Why the member is here, when a link brought them. */
function ContextLine({ context, onRemove }: { context: Context; onRemove: () => void }) {
  return (
    <p className="mb-2 flex items-center justify-between gap-3 rounded-md bg-paper py-1 pr-1 pl-4 text-[0.9375rem] leading-snug ring-1 ring-ink/10">
      <span className="min-w-0 py-1">{context.note}</span>
      <button type="button" onClick={onRemove} className="grid size-11 shrink-0 place-items-center"><Icon name="close" size={18} /><span className="sr-only">Write about something else</span></button>
    </p>
  )
}
