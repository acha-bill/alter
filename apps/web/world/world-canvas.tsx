'use client'

import { useCallback, useEffect, useEffectEvent, useImperativeHandle, useMemo, useRef, useState, useSyncExternalStore, type KeyboardEvent, type ReactNode, type Ref } from 'react'
import { cx } from '@/components'
import { lookOf, type ArtManifest } from '@/lib/art'
import { parseWorldArt, type Rect, type WorldArt } from './core/art'
import { noInsets, type Insets } from './core/camera'
import { daylightAt, hourIn } from './core/daylight'
import { Director } from './core/director'
import { agentLabel, companions, publicWalkers, whereabouts, type World, type WorldEvent } from './core/events'
import { neighbourhoods } from './core/neighbourhoods'
import type { Replay } from './core/replay'
import { Residents } from './core/residents'
import type { Stage, StageStats, Target } from './render/stage'

export type WorldHandle = {
  /** Go to the member's agent and stay with it. */
  follow: () => void
  /** Bring a district to the middle of the map. */
  lookAt: (district: string) => void
  /** Centre on an island visitor, or their last reported place if they left. */
  lookAtWalker: (id: string, district: string) => void
  /** Stop following and fit the full island above the controls. */
  showAll: () => void
  zoomBy: (factor: number) => void
  /** Act out real events. `onEnd` runs once, when it finishes or is skipped. False when the map cannot play it. */
  play: (replay: Replay, onStep: (index: number, event: WorldEvent) => void, onEnd: () => void) => boolean
  stopReplay: () => void
  /** Frame cost since the last call, and memory in use now. */
  stats: () => StageStats | null
}

export type WorldCanvasProps = {
  art: ArtManifest
  world: World
  /** Real events in any order. Only those newer than `world.last_seq` at first render are acted out. */
  events: readonly WorldEvent[]
  /** Names from the catalog, in the order Tab visits them. */
  places: readonly { id: string; name: string }[]
  onDistrictTap: (id: string) => void
  onAgentTap: () => void
  onPartnerTap: () => void
  onNeighbourTap: (id: string) => void
  onFollowingChange?: (following: boolean) => void
  /** `picture` when this device cannot draw the live map. */
  onModeChange?: (mode: 'loading' | 'live' | 'picture') => void
  /** Edges covered by other controls, in pixels. */
  insets?: Insets
  /** Controls floating over the map, in pixels from its top left corner. Labels avoid them. */
  obstacles?: readonly Rect[]
  /** Where the member lives, for day and night. */
  timezone?: string
  /** The current time. Only tests replace it. */
  now?: () => Date
  className?: string
  ref?: Ref<WorldHandle>
}

const noObstacles: readonly Rect[] = []
const deviceTime = () => new Date()
const query = '(prefers-reduced-motion: reduce)'
const subscribeStill = (notify: () => void) => {
  const media = window.matchMedia(query)
  media.addEventListener('change', notify)
  return () => media.removeEventListener('change', notify)
}
const useStill = () => useSyncExternalStore(subscribeStill, () => window.matchMedia(query).matches, () => false)

const PAN = 110
const keys: Record<string, (stage: Stage) => void> = {
  ArrowLeft: (stage) => stage.moveBy(PAN, 0),
  ArrowRight: (stage) => stage.moveBy(-PAN, 0),
  ArrowUp: (stage) => stage.moveBy(0, PAN),
  ArrowDown: (stage) => stage.moveBy(0, -PAN),
  '+': (stage) => stage.zoomBy(1.35),
  '=': (stage) => stage.zoomBy(1.35),
  '-': (stage) => stage.zoomBy(1 / 1.35),
  '0': (stage) => stage.showAll(),
}

/** The living map. Everything social on it comes from `world` and `events`. */
export function WorldCanvas(props: WorldCanvasProps) {
  const art = useMemo(() => parseWorldArt(props.art), [props.art])
  const [failures, setFailures] = useState(0)
  const live = art !== null && failures < 3
  const { onModeChange } = props

  useEffect(() => {
    if (!live) onModeChange?.('picture')
  }, [live, onModeChange])

  if (!live) return <WorldPicture {...props} map={art} />
  // A lost graphics context gets two fresh starts. No WebGL at all goes straight to the picture.
  return <LiveWorld key={failures} {...props} map={art} onFail={(final) => setFailures((n) => (final ? 3 : n + 1))} />
}

function LiveWorld({ map, onFail, art, world, events, places, insets = noInsets, obstacles = noObstacles, timezone, now = deviceTime, className, ref, onFollowingChange, onModeChange, ...taps }: WorldCanvasProps & { map: WorldArt; onFail: (final: boolean) => void }) {
  const still = useStill()
  const host = useRef<HTMLDivElement>(null)
  const mount = useRef<HTMLDivElement>(null)
  const elements = useRef(new Map<string, HTMLElement>())
  const [stage, setStage] = useState<Stage | null>(null)
  const [ready, setReady] = useState(false)

  useEffect(() => onModeChange?.(stage && ready ? 'live' : 'loading'), [stage, ready, onModeChange])

  const tap = (target: Target) => {
    if (target.kind === 'agent') taps.onAgentTap()
    else if (target.kind === 'partner') taps.onPartnerTap()
    else if (target.kind === 'neighbour' || target.kind === 'walker') taps.onNeighbourTap(target.id)
    else if (target.kind === 'neighbourhood') stage?.showNeighbourhood(target.id)
    else taps.onDistrictTap(target.id)
  }
  const tapped = useEffectEvent(tap)
  const following = useEffectEvent((value: boolean) => onFollowingChange?.(value))
  const failed = useEffectEvent((final: boolean) => onFail(final))
  const opening = useEffectEvent(() => ({ world, insets, now }))

  useEffect(() => {
    let current: Stage | null = null
    let left = false
    void (async () => {
      try {
        if (!hasWebGL()) throw new Error('no WebGL')
        const { Stage } = await import('./render/stage')
        if (left) return
        const created = await Stage.create({
          ...opening(), host: host.current!, mount: mount.current!, art: map, manifest: art, timezone, still,
          onTap: tapped,
          onFollowing: following,
          onLost: () => failed(false),
          onReady: () => setReady(true),
        })
        if (left) return created.destroy()
        current = created
        setStage(created)
      } catch {
        if (!left) failed(true)
      }
    })()
    return () => {
      left = true
      setStage(null)
      setReady(false)
      // A motion preference or graphics context change replaces the stage.
      // Finish its replay so the new stage never inherits a stale Stop button.
      current?.stopReplay()
      current?.destroy()
    }
  }, [art, map, still, timezone])

  // State first, then what happened: the end position is known before anything is acted out.
  useEffect(() => stage?.setWorld(world), [stage, world])
  useEffect(() => stage?.setEvents(events), [stage, events])
  useEffect(() => stage?.setInsets(insets), [stage, insets])
  useEffect(() => stage?.setObstacles(obstacles), [stage, obstacles])

  const labels = useMemo(() => labelsFor(world, places, map, stage?.visibleNeighbours(world.neighbours) ?? []), [world, places, map, stage])
  const names = labels.map((label) => `${label.id}:${label.look}:${label.text}`).join('|')
  useEffect(() => {
    if (!stage) return
    // Fonts, phone rotation and wrapping long names can all change the
    // measured buttons after the first paint. Transforms don't resize them.
    const measure = () => stage.setLabels(elements.current)
    const observer = new ResizeObserver(measure)
    for (const button of elements.current.values()) observer.observe(button)
    measure()
    return () => observer.disconnect()
  }, [stage, names])

  useImperativeHandle(ref, () => ({
    follow: () => stage?.follow(),
    lookAt: (district) => stage?.lookAt(district),
    lookAtWalker: (id, district) => stage?.lookAtWalker(id, district),
    showAll: () => stage?.showAll(),
    zoomBy: (factor) => stage?.zoomBy(factor),
    play(replay, onStep, onEnd) {
      stage?.play(replay, onStep, onEnd)
      return stage !== null
    },
    stopReplay: () => stage?.stopReplay(),
    stats: () => stage?.stats() ?? null,
  }), [stage])

  function onKeyDown(event: KeyboardEvent) {
    const move = keys[event.key]
    if (!move || !stage || event.metaKey || event.ctrlKey || event.altKey) return
    event.preventDefault()
    move(stage)
  }

  const register = useCallback((id: string) => (element: HTMLElement | null) => {
    if (element) elements.current.set(id, element)
    else elements.current.delete(id)
  }, [])

  return (
    <div
      ref={host}
      role="group"
      aria-label="Map of the World. Arrow keys move it, plus and minus zoom, zero shows the whole island. Select a neighbourhood to zoom in. Press Tab to visit each place."
      tabIndex={0}
      onKeyDown={onKeyDown}
      className={cx('relative size-full cursor-grab touch-none overflow-clip bg-[#3db0a8] outline-none select-none active:cursor-grabbing', className)}
    >
      <div ref={mount} className={cx('absolute inset-0 transition-opacity duration-700 [&>canvas]:block', !ready && 'opacity-0')} />
      {!ready && <span className="sr-only">Opening the map</span>}
      {labels.map((label) => (
        <MapLabel
          key={label.id}
          {...label}
          ref={register(label.id)}
          onClick={() => tap(label.target)}
          onFocus={(event) => {
            if (!event.currentTarget.matches(':focus-visible')) return
            stage?.setFocus(label.id)
            if (label.target.kind === 'agent' || label.target.kind === 'partner') stage?.follow()
          }}
          onBlur={() => stage?.setFocus(null)}
        />
      ))}
      {/* Drawn above the labels because the canvas would cover an outline of the map itself. */}
      <span aria-hidden="true" className="pointer-events-none absolute inset-1.5 rounded-lg [div:focus-visible>&]:ring-4 [div:focus-visible>&]:ring-ink [div:focus-visible>&]:ring-inset" />
    </div>
  )
}

type Label = { id: string; text: string; spoken: string; target: Target; look: 'agent' | 'partner' | 'neighbour' | 'here' | 'place' | 'neighbourhood' | 'chat' }

function currentSpeaker(activity: World['activity']) {
  if (!activity.encounter_id || activity.state !== 'investigating') return
  const others = companions(activity)
  if (!others.length || activity.speaker === undefined || activity.speaker > others.length) return
  return ['agent', 'partner', 'companion'][activity.speaker]
}

function labelsFor(world: World, places: WorldCanvasProps['places'], map: WorldArt, neighbours: World['neighbours']): Label[] {
  const { agent, activity } = world
  const speaker = currentSpeaker(activity)
  const district = whereabouts(world)
  return [
    { id: 'agent', text: agent.name, spoken: `${agent.name}, your agent`, target: { kind: 'agent' }, look: speaker === 'agent' ? 'chat' : 'agent' },
    ...companions(activity).map((partner, index): Label => ({ id: index === 0 ? 'partner' : 'companion', text: agentLabel(partner), spoken: `${agentLabel(partner)}, the agent ${agent.name} is ${activity.state === 'waiting' ? 'waiting to hear from' : 'talking to'}`, target: { kind: 'partner' }, look: speaker === (index === 0 ? 'partner' : 'companion') ? 'chat' : 'partner' })),
    ...neighbourhoods(map).map(({ id, name, caption }): Label => ({
      id, text: caption, spoken: `Zoom in on ${name}`, target: { kind: 'neighbourhood', id }, look: 'neighbourhood',
    })),
    ...places.filter((place) => map.districts.some((item) => item.id === place.id)).map((place): Label => ({
      id: place.id,
      text: place.name,
      spoken: place.id === district ? `${place.name}. ${agent.name} is here` : place.name,
      target: { kind: 'district', id: place.id },
      look: place.id === district ? 'here' : 'place',
    })),
    ...publicWalkers(world, map).map(({ id, district, look, conversation, speaking }): Label => ({
      id, text: look.test_member ? `${look.name} · Test` : look.name,
      spoken: `${agentLabel(look)}, ${conversation ? 'chatting at ' : ''}${places.find((place) => place.id === district)?.name ?? 'on the island'}`,
      target: { kind: 'walker', id }, look: conversation && speaking ? 'chat' : 'neighbour',
    })),
    ...neighbours.map(({ connection_id: id, look, district }): Label => {
      const place = places.find((item) => item.id === district)?.name
      return { id, text: agentLabel(look), spoken: `${agentLabel(look)}, agent of someone you are connected with${place ? `, ${place}` : ''}`, target: { kind: 'neighbour', id }, look: 'neighbour' }
    }),
  ]
}

const looks: Record<Label['look'], string> = {
  chat: '',
  agent: 'bg-clay-500 text-paper',
  partner: 'bg-moss-800 text-paper',
  neighbour: 'bg-ink/90 text-paper',
  here: 'bg-paper text-ink ring-2 ring-clay-500',
  place: 'bg-paper/95 text-ink ring-1 ring-ink/15',
  neighbourhood: 'bg-moss-800 text-paper ring-1 ring-paper/90',
}

/** A tail points to the last speaker. The dots are decorative and reveal no words. */
function ChatBubble() {
  return (
    <span data-chat-marker="" aria-hidden="true" className="relative block h-8 w-10 drop-shadow-[0_2px_2px_#102f3966]">
      <svg viewBox="0 0 40 32" fill="none" className="absolute inset-0 size-full" strokeLinejoin="round" strokeWidth="2">
        <path d="M16 3h13a9 9 0 0 1 9 9v3a9 9 0 0 1-5 8l1 5-8-5H16Z" fill="#ffd06e" stroke="#143d40" />
        <path d="M12 2h10a11 11 0 0 1 0 22h-1l-7 6 1-6h-3a11 11 0 0 1 0-22Z" fill="#fbfffb" stroke="#143d40" />
      </svg>
      <span className="absolute top-[11px] left-[9px] flex gap-0.5">
        {[0, 1, 2].map(dot => <span key={dot} className="size-1 rounded-full bg-[#075e60] motion-safe:animate-bounce" style={{ animationDelay: `${dot * 140}ms` }} />)}
      </span>
    </span>
  )
}

function MapLabel({ id, text, spoken, look, target, ref, ...events }: Label & { ref: Ref<HTMLButtonElement>; onClick: () => void; onFocus: (event: React.FocusEvent<HTMLButtonElement>) => void; onBlur: () => void }) {
  return (
    <button
      ref={ref}
      type="button"
      data-label={id}
      data-kind={target.kind}
      data-chatting={look === 'chat' ? 'true' : undefined}
      aria-label={look === 'chat' && target.kind !== 'walker' ? `${spoken}, speaking` : spoken}
      aria-haspopup={look === 'neighbourhood' ? undefined : 'dialog'}
      {...events}
      // The button keeps its size when it shrinks to a dot, so measuring it is always right.
      className="group absolute top-0 left-0 grid min-h-6 min-w-6 place-items-center rounded-full outline-none before:absolute before:top-1/2 before:left-1/2 before:size-full before:min-h-11 before:min-w-11 before:-translate-1/2 not-data-[state=shown]:pointer-events-none not-data-[state=shown]:before:hidden"
    >
      {look === 'chat' ? (
        <span className="pointer-events-none invisible group-data-[state=shown]:visible group-focus-visible:outline-2 group-focus-visible:outline-ink"><ChatBubble /></span>
      ) : <span className={cx('block rounded-full font-bold opacity-0 shadow-[0_1px_4px_#20291d40] group-data-[state=shown]:transition-opacity group-data-[state=shown]:duration-150 group-data-[state=shown]:opacity-100 group-focus-visible:outline-3 group-focus-visible:outline-offset-2 group-focus-visible:outline-ink',
        look === 'neighbourhood' ? 'px-2 py-1.5 text-xs leading-none whitespace-nowrap sm:text-[0.8125rem]'
          : look === 'place' || look === 'here' ? 'w-max max-w-[5.75rem] px-1.5 py-1 text-xs leading-tight text-balance min-[375px]:max-w-[6.5rem] sm:max-w-36 sm:px-2 sm:text-[0.8125rem]'
          : look === 'neighbour' ? 'px-2 py-1 text-xs leading-tight whitespace-nowrap'
          : 'px-2.5 py-1.5 text-sm leading-none whitespace-nowrap', looks[look])}>
        {text}
        {look === 'neighbourhood' && <span aria-hidden="true" className="ml-1 text-moss-100">+</span>}
      </span>}
      <span aria-hidden="true" className="absolute bottom-0 left-1/2 hidden size-3.5 -translate-x-1/2 rounded-full bg-paper shadow-lift ring-2 ring-ink/50 before:absolute before:-inset-3 group-data-[state=dot]:pointer-events-auto group-data-[state=dot]:block" />
    </button>
  )
}

/** The painted island with the same places to tap, for devices that cannot draw the live map. */
function WorldPicture({ art, map, world, places, insets = noInsets, className, ref, onDistrictTap, onAgentTap, onNeighbourTap, now = deviceTime, timezone }: WorldCanvasProps & { map: WorldArt | null }) {
  const frame = useRef<HTMLDivElement>(null)
  const [selected, setSelected] = useState<string>()
  const { walkers, scenery } = useMemo(() => {
    // A picture shows only agents whose place is known.
    const neighbours = world.neighbours.filter(({ district }) => district)
    if (!map || (!world.walkers?.length && !neighbours.length && !world.ambient)) return { walkers: [], scenery: [] }
    const director = new Director(map, { still: true })
    director.setWorld({ ...world, neighbours }, selected)
    const residents = new Residents(map, director, true)
    residents.setWorld(world, 0)
    const walkers = director.views().filter(({ kind }) => kind === 'walker' || kind === 'neighbour').map((actor) => ({
      ...actor, portrait: lookOf(art, actor.look.avatar_id, actor.look.accent).portrait,
    }))
    return { walkers, scenery: residents.views(0) }
  }, [art, map, world, selected])
  const at = (x: number, y: number) => ({ left: `${(x / map!.width) * 100}%`, top: `${(y / map!.height) * 100}%` })
  const { agent, activity } = world
  const district = whereabouts(world)
  const here = map?.districts.find((item) => item.id === district)
  const scrollToPoint = useCallback((spot: { x: number; y: number }) => {
    const element = frame.current
    const island = element?.firstElementChild
    if (!element || !island || !map) return
    const visibleHeight = element.clientHeight - insets.top - insets.bottom
    element.scrollLeft = island.clientWidth * spot.x / map.width - element.clientWidth / 2
    element.scrollTop = island.clientHeight * spot.y / map.height - visibleHeight / 2
  }, [map, insets.top, insets.bottom])
  const centre = useCallback((id: string, agent = false) => {
    const spot = map?.districts.find((item) => item.id === id)
    if (spot) scrollToPoint({ x: spot.x, y: agent ? spot.bounds.y + spot.bounds.height : spot.label.y })
  }, [map, scrollToPoint])
  const visitor = walkers.find((item) => item.id === selected)
  const x = visitor?.x
  const y = visitor?.y
  useEffect(() => {
    if (x !== undefined && y !== undefined) scrollToPoint({ x, y })
    else if (selected === undefined) centre(district, true)
  }, [district, centre, selected, scrollToPoint, x, y])
  useImperativeHandle(ref, () => ({
    follow() { setSelected(undefined); centre(district, true) },
    lookAt(id) { setSelected(''); centre(id) },
    showAll() {}, zoomBy() {}, play: () => false, stopReplay() {}, stats: () => null,
    lookAtWalker(id, district) {
      setSelected(id)
      if (id === selected && visitor) scrollToPoint(visitor)
      else centre(district)
    },
  }), [centre, district, scrollToPoint, selected, visitor])
  let body: ReactNode = null
  if (map) {
    const plate = map.night && daylightAt(hourIn(timezone, now()), map.phases).night > 0.5 ? map.night : map.day
    body = (
      <div className="relative w-full" style={{ minWidth: Math.max(736, map.width * 0.4), aspectRatio: `${map.width} / ${map.height}` }}>
        <img src={plate.sizes.at(-1)!.src} width={map.width} height={map.height} alt="" className="size-full" />
        {scenery.map(({ id, x, y, look }) => {
          const still = lookOf(art, look.avatar_id, look.accent).still
          return still && <img key={id} alt="" aria-hidden="true" draggable={false} src={still.src} style={{ ...at(x, y), height: `${map.characterHeight / map.height * 100}%` }} className="pointer-events-none absolute min-h-7 -translate-x-1/2 -translate-y-full" />
        })}
        {here && (
          <button type="button" onClick={onAgentTap} aria-haspopup="dialog" style={at(here.x, here.bounds.y + here.bounds.height)} className="absolute z-10 min-h-11 -translate-x-1/2 -translate-y-1/2 rounded-full bg-clay-500 px-4 font-bold text-paper shadow-lift">
            {currentSpeaker(activity) && <span className="pointer-events-none absolute bottom-full left-1/2 -translate-x-1/2"><ChatBubble /><span className="sr-only">Chatting. </span></span>}
            {agent.name} is here
          </button>
        )}
        {walkers.map(({ id, kind, x, y, look, portrait, conversation, speaking }) => (
          <button key={id} type="button" data-kind={kind} data-label={id} aria-haspopup="dialog" aria-label={agentLabel(look) + (conversation ? ', chatting' : '')} onClick={() => onNeighbourTap(id)} style={at(x, y)} className={cx('absolute grid size-11 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full bg-paper shadow-[0_2px_4px_#10373999] ring-2 ring-paper', selected === id && 'z-20 outline-3 outline-moss-800')}>
            {portrait ? <img src={portrait.src} alt="" width={40} height={40} className="rounded-full" /> : look.name.slice(0, 1)}
            {conversation && speaking ? <span className="pointer-events-none absolute bottom-full"><ChatBubble /></span> : selected === id ? <span className="absolute bottom-full mb-1 w-max rounded-full bg-ink px-2 py-1 text-sm font-bold text-paper">{agentLabel(look)}</span> : look.test_member && <span className="absolute -bottom-1 rounded-full bg-ink px-1 text-xs font-bold text-paper">Test</span>}
          </button>
        ))}
        {places.map((place) => {
          const spot = map.districts.find((item) => item.id === place.id)
          return spot && (
            <button key={place.id} type="button" onClick={() => onDistrictTap(place.id)} aria-haspopup="dialog" style={at(spot.label.x, spot.label.y)} className="absolute min-h-11 min-w-11 -translate-x-1/2 -translate-y-1/2">
              <span className="block w-max max-w-36 rounded-3xl bg-paper/95 px-2 py-1 text-xs leading-tight font-bold text-ink shadow-sm sm:text-[0.8125rem]">{place.name}</span>
            </button>
          )
        })}
      </div>
    )
  }
  return (
    <div ref={frame} role="group" aria-label="Picture of the World" className={cx('size-full overflow-auto overscroll-contain bg-[#3db0a8]', className)} style={{ paddingTop: insets.top, paddingBottom: insets.bottom, scrollPaddingTop: insets.top, scrollPaddingBottom: insets.bottom }}>
      {body}
    </div>
  )
}

function hasWebGL() {
  try {
    const context = document.createElement('canvas').getContext('webgl2')
    context?.getExtension('WEBGL_lose_context')?.loseContext()
    return context !== null
  } catch {
    return false
  }
}
