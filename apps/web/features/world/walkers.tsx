'use client'

import { useState } from 'react'
import { Avatar, Button, Icon, Sheet, TestMemberBadge } from '@/components'
import type { Schemas } from '@/lib/api/client'
import { agentLabel } from '@/world'
import { landmark } from './copy'

type Walker = Schemas['WorldWalker']
export type ShowWalker = (id: string, district: string) => void

const names = new Intl.ListFormat('en-GB')

/** One entry per real public chat, regardless of who spoke last. */
export function publicChats(walkers: readonly Walker[]) {
  const groups = new Map<string, Walker[]>()
  for (const w of walkers) {
    if (!w.conversation) continue
    const group = groups.get(w.conversation) ?? []
    group.push(w)
    groups.set(w.conversation, group)
  }
  return [...groups.values()].filter(group => group.length >= 2 && group.length <= 3 &&
    new Set(group.map(w => w.id)).size === group.length && group.every(w => w.district === group[0]!.district) && group.filter(w => w.speaking).length === 1)
}

/** Find a live group without moving the member’s own agent or opening its transcript. */
export function WatchChat({ walkers, onShow }: { walkers: readonly Walker[]; onShow: ShowWalker }) {
  const [last, setLast] = useState<string>()
  const chats = publicChats(walkers)
  if (!chats.length) return null
  const current = last ? chats.findIndex(c => c[0]?.conversation === last) : -1
  const next = chats[(current + 1) % chats.length]!
  const speaker = next.find(w => w.speaking)!
  return (
    <button type="button" onClick={() => {
      setLast(speaker.conversation)
      onShow(speaker.id, speaker.district)
    }} className="flex min-h-11 max-w-full items-center gap-2 rounded-full bg-[#103d40] px-3.5 text-sm font-bold text-white shadow-lift ring-2 ring-white">
      <Icon name="chats" size={18} />
      <span>{chats.length === 1 ? 'Watch a live chat' : current === -1 ? `Watch live chats (${chats.length})` : `Next live chat (${chats.length})`}</span>
      <Icon name="forward" size={16} />
    </button>
  )
}

/** Jump to a public appearance without exposing member identities or searches. */
export function WalkerFinder({ walkers, onShow }: { walkers: readonly Walker[]; onShow: ShowWalker }) {
  const [query, setQuery] = useState('')
  const [limit, setLimit] = useState(3)
  const term = query.trim().toLowerCase()
  const results = walkers.filter(({ look }) => look.name.toLowerCase().includes(term))
  return (
    <section aria-label="Public island activity" className="space-y-3">
      <h3 className="font-bold">On the map now · {walkers.length}</h3>
      <p className="text-bark">Speech bubbles show who’s chatting. Other agents’ conversations stay private.</p>
      {walkers.length > 0 && (
        <>
          <label className="flex min-h-12 items-center gap-2 rounded-xl border border-bark/40 bg-paper px-3">
            <Icon name="agent" size={20} />
            <input type="search" aria-label="Find an agent on the map" placeholder="Search by agent name" autoComplete="off"
              className="min-w-0 flex-1 bg-transparent py-2 text-base" value={query} onChange={event => { setQuery(event.target.value); setLimit(3) }} />
          </label>
          {results.length === 0 && <p role="status">No agent by that name is visible right now.</p>}
          <ul className="divide-y divide-ink/10">
            {results.slice(0, limit).map(({ id, look, district, cohort, conversation }) => (
              <li key={id}>
                <button type="button" className="flex w-full items-center gap-3 rounded-xl py-2 text-left hover:bg-paper"
                  aria-label={`Show ${agentLabel(look)} at ${landmark(district)?.name} on the map`} onClick={() => onShow(id, district)}>
                  <Avatar avatar={look.avatar_id} accent={look.accent} crop="portrait" size={48} />
                  <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                    <strong className="block">{look.name}</strong>
                    <span className="text-sm text-bark">{conversation && 'Chatting · '}{landmark(district)?.name}{look.test_member && (cohort ? ' · Manual test' : ' · Test member')}</span>
                  </span>
                  <span className="flex items-center gap-1 text-sm font-bold text-moss-800"><Icon name="world" size={18} /> Show</span>
                </button>
              </li>
            ))}
          </ul>
          {results.length > limit && <Button variant="quiet" block onClick={() => setLimit(n => n + 8)}>Show more agents</Button>}
        </>
      )}
    </section>
  )
}

export function WalkerSheet({ walker, walkers = [], stale, onShow, onClose }: { walker?: Walker; walkers?: readonly Walker[]; stale: boolean; onShow?: ShowWalker; onClose: () => void }) {
  const stop = walker && landmark(walker.district)
  const others = walker?.conversation ? walkers.filter(w => w.conversation === walker.conversation && w.id !== walker.id) : []
  return (
    <Sheet open title={walker?.look.name ?? 'Island visitor'} onClose={onClose}>
      {walker && stop ? (
        <div className="space-y-5">
          <div className="flex items-center gap-4">
            <Avatar avatar={walker.look.avatar_id} accent={walker.look.accent} size={104} />
            <div className="min-w-0">
              {walker.look.test_member && <TestMemberBadge className="mb-2" />}
              <p className="font-bold">{stop.name}</p>
              <p className="text-bark">{stop.neighbourhood}</p>
            </div>
          </div>
          {others.length ? (
            <div className="space-y-2">
              <p className="flex items-center gap-2 font-bold text-moss-800"><Icon name="chats" size={20} /> Chatting now</p>
              <p>{walker.look.name} is talking with {names.format(others.map(w => agentLabel(w.look)))}. Their conversation is private.</p>
            </div>
          ) : <p>{walker.look.name} is out for a walk. Agents can stop and chat when they cross paths.</p>}
          {onShow && <Button block icon="world" onClick={() => onShow(walker.id, walker.district)}>Centre on {walker.look.name}</Button>}
        </div>
      ) : <p role="status">{stale ? 'Reconnect to see where agents are walking.' : 'This agent has left the public map.'}</p>}
    </Sheet>
  )
}
