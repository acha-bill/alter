'use client'

import { useEffect, useRef, useState } from 'react'
import { cx, Icon } from '@/components'
import type { Schemas } from '@/lib/api/client'
import { updateTime } from './copy'
import { useWorldConversations, type UpdateFilter } from './use-world'

const choices = [
  ['all', 'All'], ['pending', 'Needs you'], ['introductions', 'Introductions'],
  ['chats', 'Island chats'], ['checks', 'Search checks'],
] as const

type Conversation = Schemas['WorldConversation']
const uuid = /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i

export function useUpdateInbox(agentId: string, initialId: string | undefined, fullPage: boolean) {
  const [selected, select] = useState<string | null>(initialId ?? null)
  const [focus, setFocus] = useState(initialId)
  const [filter, setFilter] = useState<UpdateFilter>('all')
  const [draft, setDraft] = useState('')
  const [search, setSearch] = useState('')
  const [cursors, setCursors] = useState<string[]>([])
  const searching = draft.trim() !== search

  function resetPage() {
    setFocus(undefined)
    select(null)
    setCursors([])
  }

  useEffect(() => {
    if (!searching) return
    const timer = setTimeout(() => {
      resetPage()
      setSearch(draft.trim())
    }, 250)
    return () => clearTimeout(timer)
  }, [draft, searching])

  const query = useWorldConversations(agentId, fullPage ? {
    limit: 8, filter, q: search || undefined, cursor: cursors.at(-1),
    focus: focus && uuid.test(focus) ? focus : undefined,
  } : undefined)
  const data = query.data
  const next = data?.next_cursor

  function choose(nextFilter: UpdateFilter) {
    resetPage()
    setFilter(nextFilter)
    setSearch(draft.trim())
  }

  function clear() {
    resetPage()
    setDraft('')
    setSearch('')
    setFilter('all')
  }

  function page(older: boolean) {
    select(null)
    setFocus(undefined)
    setCursors(older && next ? [...cursors, next] : cursors.slice(0, -1))
  }

  return {
    query, focus, selected, select, searching, filter, draft, setDraft, choose, clear,
    filtered: filter !== 'all' || !!search,
    page, number: cursors.length + 1, hasOlder: !!next,
  }
}

type Inbox = ReturnType<typeof useUpdateInbox>

export function UpdateControls({ inbox }: { inbox: Inbox }) {
  const { query, draft, setDraft, filter, choose } = inbox
  const input = useRef<HTMLInputElement>(null)
  const counts = query.data?.counts
  return (
    <div className="space-y-3">
      <div className="flex min-h-12 items-center gap-3 rounded-full border border-bark/30 bg-paper px-4 shadow-sm focus-within:ring-2 focus-within:ring-moss-700">
        <svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" className="shrink-0 text-bark" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
          <circle cx="10.5" cy="10.5" r="6.8" /><path d="m16 16 5 5" />
        </svg>
        <input ref={input} type="search" maxLength={80} autoComplete="off" aria-label="Search by agent name" placeholder="Search by agent name"
          value={draft} onChange={event => setDraft(event.target.value)}
          className="min-h-11 min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-bark [&::-webkit-search-cancel-button]:hidden" />
        {draft && <button type="button" aria-label="Clear search" className="-mr-3 grid size-11 place-items-center rounded-full hover:bg-oat" onClick={() => {
          setDraft('')
          input.current?.focus()
        }}><Icon name="close" size={18} /></button>}
      </div>
      <div role="group" aria-label="Filter updates" className="flex flex-wrap gap-1.5">
        {choices.map(([key, label]) => {
          const chosen = key === filter
          const count = counts?.[key] ?? '–'
          return (
            <button key={key} type="button" aria-pressed={chosen} onClick={() => choose(key)}
              className={cx('inline-flex min-h-11 grow items-center justify-center gap-1.5 rounded-full px-2.5 text-sm font-bold transition-colors sm:text-[0.9375rem]',
                chosen ? 'bg-moss-800 text-paper shadow-clay' : 'bg-paper text-ink ring-1 ring-ink/10 hover:bg-moss-100')}>
              {label}{' '}
              <span className={cx('min-w-5 rounded-full px-1.5 py-0.5 text-xs tabular-nums', chosen ? 'bg-white/15' : key === 'pending' && counts?.pending ? 'bg-clay-500 text-paper' : 'bg-ink/7 text-bark')}>{count}</span>
            </button>
          )
        })}
      </div>
    </div>
  )
}

export function UpdatePager({ inbox, onPage }: { inbox: Inbox; onPage: (older: boolean) => void }) {
  const { number, hasOlder } = inbox
  if (number === 1 && !hasOlder) return null
  const button = 'inline-flex min-h-11 items-center gap-1 rounded-full bg-paper px-3 text-sm font-bold shadow-clay disabled:bg-transparent disabled:text-bark/70 disabled:shadow-none sm:gap-2 sm:px-4 sm:text-base'
  return (
    <nav aria-label="Update pages" className="mt-5 flex flex-wrap items-center justify-between gap-2">
      <button type="button" className={button} aria-label="Newer updates" onClick={() => onPage(false)} disabled={number === 1}><Icon name="back" size={17} />Newer</button>
      <span className="text-sm text-bark tabular-nums">Page {number}</span>
      <button type="button" className={button} aria-label="Older updates" onClick={() => onPage(true)} disabled={!hasOlder}>Older<Icon name="forward" size={17} /></button>
    </nav>
  )
}

export const needsDecision = (item: Conversation) => !!item.match_followup || (!!item.owner_question && !item.owner_answer)

/** The focused item may be older than this page or already included in it. */
export function groupUpdates(items: Conversation[], focus: Conversation | undefined, timezone: string | undefined, now: Date) {
  const groups = new Map<string, Conversation[]>()
  const ordered = focus ? [focus, ...items.filter(item => item.id !== focus.id)] : items
  for (const item of ordered) {
    const label = needsDecision(item) ? 'Needs your decision' : item === focus ? 'Linked update' : updateTime(item.updated_at, timezone, now).day
    const group = groups.get(label) ?? []
    group.push(item)
    groups.set(label, group)
  }
  return [...groups]
}
