'use client'

import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Button, cx, Icon } from '@/components'
import { Glyph } from '@/features/connections/glyph'
import { Face, type Person } from '@/features/connections/person'
import { useNow } from '@/features/plans/use-now'
import { timeLabel } from '@/features/plans/when'
import { stillSending, timeline, withLinks, type History, type Message, type Outgoing } from './messages'
import { useUpdateConversation, type Conversation } from './use-chat'
import { useVisible } from './use-visible'

type Props = {
  chat: Conversation
  me: string
  history: History
  older: 'idle' | 'loading' | 'failed'
  onOlder: () => void
  outgoing: Outgoing[]
  onRetry: (message: Outgoing) => void
  onDiscard: (message: Outgoing) => void
  /** Sits before the first message once everything has been loaded. */
  introduction: ReactNode
}

const NEAR = 80

export function Thread({ chat, me, history, older, onOlder, outgoing, onRetry, onDiscard, introduction }: Props) {
  const now = useNow()
  const visible = useVisible()
  const { mutate: update } = useUpdateConversation(chat.id)
  const scroller = useRef<HTMLDivElement>(null)
  const pinned = useRef(true)
  const before = useRef<{ first?: number; height: number; sending: number }>(undefined)
  const [atBottom, setAtBottom] = useState(true)
  const { items } = history
  const sending = stillSending(outgoing, items).length
  const lastSeq = items.at(-1)?.seq ?? 0
  const firstSeq = items[0]?.seq

  // Where "New messages" starts. Set on opening, and again when something arrives unseen.
  const [newAfter, setNewAfter] = useState<number | null>(chat.unread > 0 ? chat.last_read_seq : null)
  const [caughtUp, setCaughtUp] = useState(chat.unread === 0)
  const [opened] = useState(lastSeq)
  const [known, setKnown] = useState(lastSeq)
  const [spoken, setSpoken] = useState('')
  if (lastSeq !== known) {
    setKnown(lastSeq)
    const arrived = items.filter((message) => message.seq > known)
    const theirs = arrived.filter((message) => message.sender_id !== me)
    if (theirs.length < arrived.length) setNewAfter(null)
    else if (theirs.length && (!atBottom || !visible) && caughtUp) {
      setNewAfter(known)
      setCaughtUp(false)
    }
    // One announcement for each arrival, however many messages came with it.
    if (theirs.length === 1) setSpoken(`${senderName(chat.members, theirs[0]!.sender_id)}: ${theirs[0]!.body.slice(0, 200)}`)
    else if (theirs.length > 1) setSpoken(`${theirs.length} new messages`)
  }

  const entries = useMemo(() => timeline(items, stillSending(outgoing, items), { now, newAfter, me }), [items, outgoing, now, newAfter, me])
  const below = newAfter === null ? 0 : items.filter((message) => message.seq > newAfter && message.sender_id !== me).length

  // Keeps the place: at the end when it was at the end, otherwise on the same message.
  useLayoutEffect(() => {
    const box = scroller.current!
    const last = before.current
    if (!last) {
      const marker = box.querySelector<HTMLElement>('[data-new]')
      box.scrollTop = marker ? marker.offsetTop - 24 : box.scrollHeight
    } else if (sending > last.sending) {
      pinned.current = true
      box.scrollTop = box.scrollHeight
    } else if (firstSeq !== last.first && last.first !== undefined) box.scrollTop += box.scrollHeight - last.height
    else if (pinned.current) box.scrollTop = box.scrollHeight
    before.current = { first: firstSeq, height: box.scrollHeight, sending }
  }, [entries, firstSeq, sending])

  // The keyboard, a plan above or a taller message field all change the height.
  useEffect(() => {
    const box = scroller.current!
    const observer = new ResizeObserver(() => {
      if (pinned.current) box.scrollTop = box.scrollHeight
    })
    observer.observe(box)
    return () => observer.disconnect()
  }, [])

  // Open in a visible tab counts as read, even while looking further up. The marker and
  // the button below still point at what arrived. A hidden tab has read nothing, so the
  // member is notified about it instead.
  const marked = useRef(0)
  useEffect(() => {
    if (!visible) return
    const timer = setTimeout(() => {
      if (atBottom) setCaughtUp(true)
      if (lastSeq <= chat.last_read_seq || marked.current >= lastSeq) return
      marked.current = lastSeq
      update({ last_read_seq: lastSeq }, { onError: () => { marked.current = 0 } })
    }, 500)
    return () => clearTimeout(timer)
  }, [visible, atBottom, lastSeq, chat.last_read_seq, update])

  return (
    <div className="relative min-h-24 flex-1">
      <div
        ref={scroller}
        tabIndex={0}
        role="region"
        aria-label={`Messages with ${chat.title}`}
        onScroll={({ currentTarget: box }) => {
          pinned.current = box.scrollHeight - box.scrollTop - box.clientHeight < NEAR
          if (pinned.current !== atBottom) setAtBottom(pinned.current)
          if (box.scrollTop < 160 && history.more && older === 'idle') onOlder()
        }}
        className="absolute inset-0 overflow-y-auto overscroll-contain [overflow-anchor:none] focus-visible:-outline-offset-3"
      >
        <div className="mx-auto flex min-h-full max-w-3xl flex-col justify-end px-4 pt-5 pb-4 sm:px-7">
          {history.more ? (
            <div className="flex flex-col items-center gap-2 pb-4">
              {older === 'failed' && <p role="alert" className="font-bold text-clay-600">Earlier messages did not load.</p>}
              <Button variant="secondary" busy={older === 'loading'} busyLabel="Loading earlier messages" onClick={onOlder}>{older === 'failed' ? 'Try again' : 'Show earlier messages'}</Button>
            </div>
          ) : introduction}
          <ol className="flex flex-col">
            {entries.map((entry) => {
              if (entry.type === 'day') return <li key={entry.key} className="my-4 text-center text-[0.875rem] font-bold text-bark">{entry.label}</li>
              if (entry.type === 'new') {
                return (
                  <li key="new" data-new="" className="my-4 flex items-center gap-3 text-[0.9375rem] font-bold text-clay-600">
                    <span aria-hidden="true" className="h-0 flex-1 border-t-2 border-dashed border-clay-400" />New messages<span aria-hidden="true" className="h-0 flex-1 border-t-2 border-dashed border-clay-400" />
                  </li>
                )
              }
              const sent = entry.type === 'message' ? entry.message : undefined
              return (
                <Bubble
                  key={entry.key}
                  message={sent}
                  sending={entry.type === 'outgoing' ? entry.message : undefined}
                  mine={!sent || sent.sender_id === me}
                  first={entry.first}
                  last={entry.type === 'outgoing' || entry.last}
                  fresh={!sent || sent.seq > opened}
                  sender={chat.members.find((person) => person.id === sent?.sender_id)}
                  name={senderName(chat.members, sent?.sender_id ?? null)}
                  group={chat.kind === 'group'}
                  onRetry={onRetry}
                  onDiscard={onDiscard}
                />
              )
            })}
          </ol>
          {!entries.length && !history.more && (
            <p className="mx-auto max-w-sm pt-5 text-center text-bark">{chat.can_send ? `Nobody has written yet. Say hello, and ${chat.kind === 'group' ? 'everyone here' : chat.title} sees it straight away.` : 'Nobody wrote anything here.'}</p>
          )}
        </div>
      </div>
      <p role="status" className="sr-only">{spoken}</p>
      {!atBottom && (
        <button type="button" onClick={() => { scroller.current!.scrollTop = scroller.current!.scrollHeight }} className="absolute bottom-3 left-1/2 flex min-h-11 -translate-x-1/2 items-center gap-2 rounded-full bg-moss-800 px-4.5 font-bold whitespace-nowrap text-paper shadow-lift">
          <Glyph name="down" size={19} />
          {below ? `${below} new ${below === 1 ? 'message' : 'messages'}` : 'Go to the newest'}
        </button>
      )}
    </div>
  )
}

/** Someone who left a group or closed their account no longer has a name here. */
const senderName = (members: readonly Person[], id: string | null) => members.find((person) => person.id === id)?.first_name ?? 'Former member'

function Bubble({ message, sending, mine, first, last, fresh, sender, name, group, onRetry, onDiscard }: {
  message?: Message
  sending?: Outgoing
  mine: boolean
  first: boolean
  last: boolean
  fresh: boolean
  sender?: Person
  name: string
  group: boolean
  onRetry: (message: Outgoing) => void
  onDiscard: (message: Outgoing) => void
}) {
  const { body, created_at: at } = (message ?? sending)!
  const failed = sending?.state === 'failed'
  return (
    <li className={cx('flex items-end gap-2.5', mine ? 'justify-end' : 'justify-start', first ? 'mt-3' : 'mt-1', fresh && 'animate-rise')}>
      {group && !mine && <span className="w-9 shrink-0 pb-5">{last && sender && <Face person={sender} size={36} />}</span>}
      <div className={cx('flex max-w-[84%] min-w-0 flex-col sm:max-w-[72%]', mine ? 'items-end' : 'items-start')}>
        {group && !mine && first ? <p className="mb-1 px-1 text-[0.875rem] font-bold text-bark">{name}</p> : <span className="sr-only">{mine ? 'You' : name}:</span>}
        <div
          dir="auto"
          className={cx(
            'max-w-full rounded-lg px-4 py-2.5 leading-snug whitespace-pre-wrap [overflow-wrap:anywhere]',
            failed ? 'bg-paper outline-2 outline-offset-1 outline-clay-500 outline-dashed' : mine ? 'on-dark bg-moss-700 text-paper' : 'bg-paper shadow-clay ring-1 ring-ink/8',
            last && (mine ? 'rounded-br-[5px]' : 'rounded-bl-[5px]'),
          )}
        >
          {withLinks(body).map((part, i) => (part.href ? <a key={i} href={part.href} target="_blank" rel="noopener noreferrer nofollow" className="link">{part.text}</a> : part.text))}
        </div>
        {failed ? (
          <div role="alert" className="mt-1.5 max-w-sm text-right text-[0.9375rem] leading-snug">
            <p className="font-bold text-clay-600"><Icon name="alert" size={17} className="mr-1 inline-block align-[-3px]" />{sending.canRetry ? 'We could not confirm this was sent.' : 'This was not sent.'}</p>
            <p className="text-bark">{sending.canRetry ? 'Sending it again is safe. It cannot arrive twice.' : sending.problem}</p>
            <div className="flex flex-wrap justify-end gap-1">
              {sending.canRetry && <button type="button" className="link min-h-11 px-2 font-bold" onClick={() => onRetry(sending)}>Send again</button>}
              <button type="button" className="link min-h-11 px-2 font-bold" onClick={() => onDiscard(sending)}>Remove from this device</button>
            </div>
          </div>
        ) : last && (
          <p className="mt-1 px-1 text-[0.8125rem] leading-tight text-bark">{sending ? 'Sending' : <time dateTime={at}>{timeLabel(new Date(at))}</time>}</p>
        )}
      </div>
    </li>
  )
}
