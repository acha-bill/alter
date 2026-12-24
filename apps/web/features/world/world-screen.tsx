'use client'

import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react'
import { Avatar, Banner, Button, ButtonLink, ConfirmAction, cx, ErrorState, Icon, Loading, TestMemberBadge, useOnline } from '@/components'
import { errorMessage } from '@/lib/api/errors'
import { useArt } from '@/lib/art'
import { useMe } from '@/lib/me'
import { buildReplay, companions, eventsAfter, liveTurn, noInsets, summarise, WorldCanvas, type Insets, type Replay, type World, type WorldEvent, type WorldHandle } from '@/world'
import { WalkerSheet, WatchChat } from './walkers'
import { ConversationsSheet, WorldInfoSheet } from './conversations'
import { activityTitle, isOut, isStrolling, PLACES, when } from './copy'
import { ActivitySheet, DistrictSheet, FindPlaceSheet, NeighbourSheet, WordsSheet } from './sheets'
import { useIntentionList, usePause, usePlaces, useResume, useWorldEvents, useWorldState } from './use-world'
import { lastSeen, markSeen } from './visits'

/** The member's living map. */
export function WorldScreen() {
  const world = useWorldState()
  if (world.data) return <LoadedWorld key={world.data.agent.id} world={world.data} stale={world.isError} onRetry={() => void world.refetch()} />
  return (
    <div className="grid flex-1 place-content-center bg-[#3db0a8] pt-(--shell-top) pb-(--shell-bottom)">
      <h1 className="sr-only">World</h1>
      {world.isError ? (
        <div className="mx-5 rounded-xl bg-cream shadow-lift"><ErrorState error={world.error} onRetry={() => void world.refetch()} /></div>
      ) : (
        <Loading label="Opening your World" className="text-paper"><span aria-hidden="true" className="mx-auto block size-9 animate-spin rounded-full border-3 border-paper border-r-transparent" /></Loading>
      )}
    </div>
  )
}

type Open = { kind: 'info' | 'find' } | { kind: 'conversations'; id?: string } | { kind: 'activity' } | { kind: 'words' } | { kind: 'district'; id: string } | { kind: 'neighbour' | 'walker'; id: string } | null
type Playing = { index: number; total: number; event: WorldEvent } | null

const RECENT = 12

function LoadedWorld({ world, stale, onRetry }: { world: World; stale: boolean; onRetry: () => void }) {
  const { agent, activity } = world
  const { data: me } = useMe()
  const art = useArt()
  const events = useWorldEvents(agent.id)
  const intentions = useIntentionList()
  const places = usePlaces().data ?? PLACES
  const online = useOnline()

  const map = useRef<WorldHandle>(null)
  const screen = useRef<HTMLDivElement>(null)
  const top = useRef<HTMLDivElement>(null)
  const bottom = useRef<HTMLDivElement>(null)
  const { insets, obstacles } = useCovered(screen, top, bottom)

  const [open, setOpen] = useState<Open>(null)
  const [expanded, expand] = useState(false)
  useEffect(() => {
    if (!expanded || open) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') expand(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [expanded, open])
  const [following, setFollowing] = useState(true)
  const [mode, setMode] = useState<'loading' | 'live' | 'picture'>('loading')
  const [playing, setPlaying] = useState<Playing>(null)
  // What was new when the World opened. Later events are acted out as they happen instead.
  const [opened] = useState(() => ({ seen: lastSeen(agent.id), last: world.last_seq }))
  const [caughtUp, setCaughtUp] = useState(opened.seen === null || opened.seen >= opened.last)

  const history = useMemo(() => events.data?.events ?? [], [events.data])
  const missed = useMemo(() => (caughtUp ? [] : eventsAfter(history, opened.seen ?? 0).filter((event) => event.seq <= opened.last)), [caughtUp, history, opened])

  useEffect(() => {
    if (caughtUp && document.visibilityState === 'visible') markSeen(agent.id, world.last_seq, Date.now())
  }, [caughtUp, agent.id, world.last_seq])

  const play = useCallback((replay: Replay | null) => {
    if (!replay) return
    expand(false)
    if (map.current?.play(replay, (index, event) => setPlaying({ index, total: replay.events.length, event }), () => setPlaying(null))) {
      setCaughtUp(true)
      setOpen(null)
    }
  }, [])

  const close = () => setOpen(null)
  const show = () => {
    setOpen(null)
    map.current?.follow()
  }
  const visit = mode === 'live' && !playing ? (district: string) => {
    close()
    map.current?.lookAt(district)
  } : undefined
  const intention = intentions.data?.items.find((item) => item.id === activity.intention_id)
  const nothingToDo = activity.state === 'home' && !activity.intention_id && intentions.isSuccess && !intentions.data.items.some((item) => ['active', 'paused', 'needs_input'].includes(item.status))
  const neighbour = open?.kind === 'neighbour' ? world.neighbours.find((item) => item.connection_id === open.id) : undefined
  const walker = open?.kind === 'walker' ? world.walkers?.find(item => item.id === open.id) : undefined
  const place = open?.kind === 'district' ? places.find((item) => item.id === open.id) : undefined

  const unavailable = stale || !online
  // Public presence is only meaningful on a connected, live map.
  const mapWorld = useMemo(() => unavailable || playing ? { ...world, walkers: [] } : world, [unavailable, playing, world])
  const canWatch = !unavailable && mode !== 'loading' && !playing
  const focusWalker = (id: string, district: string) => {
    close()
    map.current?.lookAtWalker(id, district)
  }
  const showWalker = canWatch ? focusWalker : undefined
  const turn = !unavailable && !playing && following ? liveTurn(world) : undefined
  const readChat = () => setOpen({ kind: 'conversations', id: activity.encounter_id })
  const details = () => activity.encounter_id ? readChat() : setOpen({ kind: 'activity' })
  let card: ReactNode
  if (playing) {
    card = <ReplayCard {...playing} timezone={me?.timezone} onStop={() => map.current?.stopReplay()} />
  } else if (missed.length && !nothingToDo && !activity.encounter_id) {
    card = (
      <AwayCard
        world={world}
        missed={missed}
        canPlay={mode === 'live'}
        onPlay={() => play(buildReplay(missed, history))}
        onRead={() => {
          setCaughtUp(true)
          setOpen({ kind: 'words' })
        }}
        onSkip={() => setCaughtUp(true)}
      />
    )
  } else {
    card = <StatusCard world={world} nothingToDo={nothingToDo} onDetails={details} stale={unavailable} />
  }

  const count = world.totals.online_now
  const navigation = (
    <button
      type="button"
      data-floating=""
      hidden={mode !== 'live' || !!playing}
      onClick={() => following ? setOpen({ kind: 'find' }) : map.current?.follow()}
      className="pointer-events-auto flex min-h-[44px] max-w-full items-center justify-center gap-1.5 rounded-full bg-paper px-2 py-1 text-sm leading-tight font-bold text-sea-900 shadow-lift ring-1 ring-ink/10 hover:bg-white active:bg-sea-100 min-[380px]:px-3 lg:min-h-13 lg:px-5 lg:text-base"
    >
      <span className="[overflow-wrap:anywhere]">{following ? 'Find a place' : `Follow ${agent.name}`}</span>
    </button>
  )
  const controls = (
    <MapControls live={mode === 'live'} map={map} expanded={expanded} onFit={() => {
      if (window.matchMedia('(max-width: 63.99rem)').matches) expand(true)
      map.current?.showAll()
    }} toggle={playing ? undefined : () => expand(!expanded)} onWords={() => setOpen({ kind: 'words' })} />
  )
  return (
    <div data-expanded-world={expanded || undefined} ref={screen} className="relative min-h-[26rem] flex-1 overflow-clip bg-[#3db0a8]">
      <h1 className="sr-only">World</h1>
      {/* Read out when it changes. The card shows the same words, with its buttons, below. */}
      <p role="status" className="sr-only">{playing ? playing.event.text : activity.text}</p>

      <div className="absolute inset-0">
        {art.data ? (
          <WorldCanvas
            ref={map}
            art={art.data}
            world={mapWorld}
            events={history}
            places={places}
            insets={insets}
            obstacles={obstacles}
            timezone={me?.timezone}
            onDistrictTap={(id) => setOpen({ kind: 'district', id })}
            onAgentTap={() => setOpen({ kind: 'activity' })}
            showSpeech={!!turn}
            onPartnerTap={details}
            onNeighbourTap={(id) => setOpen({ kind: world.walkers?.some(item => item.id === id) ? 'walker' : 'neighbour', id })}
            onFollowingChange={setFollowing}
            onModeChange={setMode}
          />
        ) : art.isError ? (
          <div className="grid h-full place-content-center px-5">
            <Banner tone="warning" title="The map did not load" action={<Button variant="secondary" onClick={() => void art.refetch()}>Load the map again</Button>}>
              Everything else still works, and {agent.name} carries on.
            </Banner>
          </div>
        ) : null}
      </div>

      <span className="sr-only" role="status">{turn && !open ? `${turn.name} says “${turn.line}”` : ''}</span>
      <div ref={top} className="pointer-events-none absolute inset-x-0 top-0 grid justify-items-center gap-2 px-3 pt-(--shell-top) lg:pt-4 [&>*]:pointer-events-auto">
        <div className="flex max-w-full flex-wrap items-center justify-center gap-2 rounded-[1.75rem] bg-paper/95 p-1 text-[0.9375rem] font-bold shadow-lift ring-1 ring-ink/10 backdrop-blur-sm">
          <button type="button" className="flex min-h-11 items-center justify-center gap-2 rounded-full px-3 hover:bg-oat" onClick={() => setOpen({ kind: 'info' })}>
            <span aria-hidden="true" className={cx('size-2.5 shrink-0 rounded-full', !unavailable && count ? 'bg-moss-600 ring-4 ring-moss-100' : 'bg-bark/50')} />
            {unavailable || count === undefined ? 'World stats' : count === null ? 'Under 10 online' : `${count.toLocaleString()} online`}
          </button>
          <button type="button" className="flex min-h-11 items-center justify-center gap-2 rounded-full bg-moss-700 px-3.5 text-paper hover:bg-moss-800" onClick={() => setOpen({ kind: 'conversations' })}>
            <Icon name="chats" size={20} /> Agent chats
          </button>
        </div>
        {canWatch && <WatchChat walkers={mapWorld.walkers ?? []} onShow={focusWalker} />}
        {(stale || !online) && (
          <Banner tone="warning" className="max-w-xl shadow-lift" action={online ? <Button variant="secondary" onClick={onRetry}>Check again</Button> : undefined}>
            {online ? 'This may be out of date. Alter did not answer the last time we checked.' : `You are offline. The map shows ${agent.name}’s last position and updates when you reconnect.`}
          </Banner>
        )}
        {mode === 'picture' && (
          <Banner className="max-w-xl shadow-lift">This device cannot draw the moving map, so you see a picture. Tap a place, or read what is happening in words.</Banner>
        )}
      </div>

      <div ref={bottom} className="pointer-events-none absolute inset-x-0 bottom-0 flex flex-col gap-3 px-3 pb-[calc(var(--shell-bottom)+0.5rem)] lg:right-auto lg:w-[28rem] lg:p-5 [&>*]:pointer-events-auto">
        <div className="flex flex-wrap-reverse items-end justify-between gap-2 lg:hidden [&&]:pointer-events-none [&>*]:pointer-events-auto">
          <div className="min-w-16 flex-1 [&&]:pointer-events-none">{navigation}</div>
          {controls}
        </div>
        <section hidden={expanded} aria-label={playing ? 'Replay' : `What ${agent.name} is doing`} className="max-h-[45dvh] overflow-y-auto rounded-xl bg-paper/95 p-3 text-ink shadow-lift backdrop-blur-sm sm:p-4 ring-1 ring-ink/10">{card}</section>
      </div>
      <div className="pointer-events-none absolute right-5 bottom-5 hidden items-end gap-3 lg:flex [&>*]:pointer-events-auto">
        {navigation}
        {controls}
      </div>

      {open?.kind === 'find' && <FindPlaceSheet onVisit={(id) => { close(); map.current?.lookAt(id) }} onClose={close} />}
      {open?.kind === 'info' && <WorldInfoSheet world={world} stale={unavailable} onShow={showWalker} onClose={close} />}
      {open?.kind === 'conversations' && <ConversationsSheet initialId={open.id} agent={agent} places={places} timezone={me?.timezone} onShow={visit} onClose={close} />}
      {open?.kind === 'activity' && <ActivitySheet onTalks={readChat} world={world} intention={intention} onClose={close} onShow={show} onWords={() => setOpen({ kind: 'words' })} />}
      {open?.kind === 'words' && (
        <WordsSheet
          world={mapWorld}
          events={history}
          loading={events.isPending}
          timezone={me?.timezone}
          canPlay={mode === 'live'}
          onPlay={() => play(buildReplay(history.slice(-RECENT), history))}
          onClose={close}
        />
      )}
      {place && <DistrictSheet events={history} timezone={me?.timezone} onVisit={visit} onReplay={mode === 'live' && !playing ? (event) => play(buildReplay([event], history)) : undefined} place={place} places={places} world={mapWorld} onClose={close} onShow={show} />}
      {open?.kind === 'walker' && <WalkerSheet walkers={mapWorld.walkers} walker={unavailable ? undefined : walker} stale={unavailable} onClose={close} onShow={showWalker} />}
      {neighbour && <NeighbourSheet look={neighbour.look} agentName={agent.name} onClose={close} />}
    </div>
  )
}

function StatusCard({ world, nothingToDo, onDetails, stale }: { world: World; nothingToDo: boolean; onDetails: () => void; stale: boolean }) {
  const { agent, activity } = world
  const { name } = agent
  const pause = usePause()
  const resume = useResume()
  const out = isOut(world)
  const paused = activity.state === 'paused'
  const place = PLACES.find((p) => p.id === activity.district)
  const title = nothingToDo ? `Who should ${name} look for?` : activityTitle(world)
  return (
    <>
      <div className="flex items-center gap-3">
        <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={52} />
        <div className="min-w-0 flex-1 leading-snug [overflow-wrap:anywhere]">
          {companions(activity).some((look) => look.test_member) && <TestMemberBadge />}
          {place && out && activity.state !== 'returning' && <p className="text-sm font-bold text-moss-700">{place.name}</p>}
          <p className="font-bold">{title}</p>
          {!stale && activity.encounter_id && activity.line && activity.phase !== 'goodbye' && <p className="text-[0.9375rem] text-bark">Waiting for a reply</p>}
        </div>
      </div>
      {resume.isError && <p role="alert" className="mt-2 font-bold text-clay-600">{errorMessage(resume.error)}</p>}
      <div className="mt-3 flex flex-wrap gap-2 [&>*]:flex-1">
        {nothingToDo ? (
          <ButtonLink href="/agent" block>Tell {name} what you want</ButtonLink>
        ) : paused ? (
          <Button block busy={resume.isPending} busyLabel={`Waking ${name}`} onClick={() => resume.mutate()}>Send {name} out again</Button>
        ) : (
          <>
            <Button className="min-w-0 [overflow-wrap:anywhere] max-[359px]:px-2.5 max-[359px]:text-[0.9375rem]" onClick={onDetails}>{activity.encounter_id ? 'Read chat' : out && !isStrolling(world) ? 'See progress' : 'See details'}</Button>
            <ConfirmAction
              trigger={(ask) => <Button variant="secondary" className="min-w-0 [overflow-wrap:anywhere] max-[359px]:px-2.5 max-[359px]:text-[0.9375rem]" onClick={ask}>{out ? `Call ${name} home` : `Pause ${name}`}</Button>}
              title={out ? `Call ${name} home?` : `Pause ${name}?`}
              consequence={`${name} ${out ? 'walks home and ' : ''}stops looking and stops talking to other agents, for all your intentions. Your chats and discoveries stay as they are. ${name} rests until you send it out again.`}
              confirmLabel={out ? `Call ${name} home` : `Pause ${name}`}
              cancelLabel={`Let ${name} carry on`}
              onConfirm={() => pause.mutateAsync()}
              errorMessage={errorMessage}
            />
          </>
        )}
      </div>
    </>
  )
}

function AwayCard({ world, missed, canPlay, onPlay, onRead, onSkip }: { world: World; missed: readonly WorldEvent[]; canPlay: boolean; onPlay: () => void; onRead: () => void; onSkip: () => void }) {
  const { agent } = world
  const shown = Math.min(missed.length, RECENT)
  return (
    <>
      <div className="flex items-center gap-3.5">
        <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={52} />
        <p className="min-w-0 flex-1 leading-snug font-bold">{summarise(agent.name, missed)}</p>
      </div>
      <p className="mt-2 text-[0.9375rem] leading-snug text-bark">
        {canPlay
          ? `Watch ${agent.name} act out ${missed.length > shown ? `the ${shown} main moments of ${missed.length}` : shown === 1 ? 'that moment' : `those ${shown} moments`} on the map, or go straight to now.`
          : 'Read each step, or go straight to now.'}
      </p>
      <div className="mt-3 flex flex-wrap gap-2 [&>*]:flex-1">
        <Button onClick={canPlay ? onPlay : onRead}>{canPlay ? 'Watch' : 'Read it'}</Button>
        <Button variant="secondary" onClick={onSkip}>Skip to now</Button>
      </div>
    </>
  )
}

function ReplayCard({ index, total, event, timezone, onStop }: NonNullable<Playing> & { timezone?: string; onStop: () => void }) {
  return (
    <>
      <div className="flex items-baseline justify-between gap-3 text-[0.9375rem] text-bark">
        <p className="font-bold text-clay-600">Replay: {when(event.created_at, timezone, new Date())}</p>
        <p className="shrink-0 tabular-nums">{index + 1} of {total}</p>
      </div>
      <p className="mt-1 min-h-[2.75em] leading-snug">{event.text}</p>
      <div aria-hidden="true" className="mt-2 flex gap-1">
        {Array.from({ length: total }, (_, i) => <span key={i} className={cx('h-1.5 flex-1 rounded-full transition-colors duration-300', i <= index ? 'bg-clay-500' : 'bg-oat')} />)}
      </div>
      <Button variant="secondary" className="mt-3 w-full" onClick={onStop}>Stop and go to now</Button>
    </>
  )
}

const controls = {
  in: 'M12 5v14M5 12h14',
  out: 'M5 12h14',
  fit: 'M3 14c1.4-4 4.3-6 9-6s7.6 2 9 6M3 18q2 2 4.5 0t4.5 0 4.5 0 4.5 0M12 8V3l4 2-4 2',
  expand: 'M9 4H4v5M15 4h5v5M4 15v5h5M20 15v5h-5',
  shrink: 'M4 9h5V4M20 9h-5V4M9 20v-5H4M15 20v-5h5',
  words: 'M5 7h14M5 12h14M5 17h9',
}

function MapControls({ live, map, onFit, onWords, expanded, toggle }: { onFit: () => void; expanded: boolean; toggle?: () => void; live: boolean; map: RefObject<WorldHandle | null>; onWords: () => void }) {
  const button = (label: string, icon: keyof typeof controls, onClick: () => void) => (
    <button type="button" aria-label={label} title={label} onClick={onClick} className="grid size-[44px] place-items-center transition-colors hover:bg-white active:bg-oat">
      <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.1" strokeLinecap="round" aria-hidden="true"><path d={controls[icon]} /></svg>
    </button>
  )
  return (
    <div data-floating="" className="flex max-w-full flex-wrap divide-ink/10 overflow-hidden max-lg:divide-x lg:flex-col lg:divide-y rounded-[1.5rem] bg-paper text-ink shadow-lift ring-1 ring-ink/10 lg:[&>button]:size-13">
      {live && button('Zoom in', 'in', () => map.current?.zoomBy(1.5))}
      {live && button('Zoom out', 'out', () => map.current?.zoomBy(1 / 1.5))}
      {live && button('Show whole island', 'fit', onFit)}
      {toggle && button(expanded ? 'Exit expanded map' : 'Expand map', expanded ? 'shrink' : 'expand', toggle)}
      {button('Read the World in words', 'words', onWords)}
    </div>
  )
}

type Covered = { insets: Insets; obstacles: { x: number; y: number; width: number; height: number }[] }

/** What the header, navigation, cards and buttons cover, so the map centres in the rest and labels stay readable. */
function useCovered(screen: RefObject<HTMLElement | null>, top: RefObject<HTMLElement | null>, bottom: RefObject<HTMLElement | null>): Covered {
  const [covered, setCovered] = useState<Covered>({ insets: noInsets, obstacles: [] })
  useLayoutEffect(() => {
    const root = screen.current
    if (!root) return
    const measure = () => {
      const wide = window.matchMedia('(min-width: 64rem)').matches
      const card = bottom.current?.lastElementChild
      const box = root.getBoundingClientRect()
      const cardTop = card && !card.hasAttribute('hidden') ? box.bottom - card.getBoundingClientRect().top : 0
      const next: Covered = {
        insets: { top: Math.round(top.current?.offsetHeight ?? 0), right: 0, bottom: wide ? 24 : cardTop ? Math.round(cardTop) : Math.round(bottom.current?.offsetHeight ?? 0), left: 0 },
        obstacles: [...root.querySelectorAll('[data-floating]')].map((element) => element.getBoundingClientRect()).filter((rect) => rect.width > 0)
          .map((rect) => ({ x: Math.round(rect.x - box.x), y: Math.round(rect.y - box.y), width: Math.round(rect.width), height: Math.round(rect.height) })),
      }
      setCovered((old) => (JSON.stringify(old) === JSON.stringify(next) ? old : next))
    }
    measure()
    // Fires for size changes only, never while the map moves.
    const observer = new ResizeObserver(measure)
    for (const element of [root, top.current, bottom.current, ...root.querySelectorAll('[data-floating], section')]) if (element) observer.observe(element)
    return () => observer.disconnect()
  }, [screen, top, bottom])
  return covered
}
