'use client'

import { useId, useState } from 'react'
import { Avatar, Button, cx, FitMeter, FitPoint, Icon, Scene, SpeechBubble } from '@/components'
import { sourcesOf, useArt } from '@/lib/art'
import { exampleChecks, places, type PlaceId } from './places'

/** Tap a place on the island to see what an agent would do there. */
export function IslandMap() {
  const id = useId()
  const { data } = useArt()
  const [chosen, setChosen] = useState<PlaceId>('cafe')
  const picture = sourcesOf(data?.world)
  const place = places.find((item) => item.id === chosen) ?? places[0]
  const venue = data?.world?.districts?.[place.id]

  return (
    <div className="grid items-center gap-x-10 gap-y-6 md:grid-cols-[minmax(0,46%)_minmax(0,1fr)] lg:gap-x-16">
      <fieldset className="relative @container -mx-3 aspect-[7/8] min-w-0 overflow-hidden rounded-lg bg-sea-500 shadow-lift ring-4 ring-paper sm:mx-0 sm:rounded-xl">
        <legend className="sr-only">Places on the island</legend>
        {picture && <img {...picture} sizes="(min-width: 768px) 496px, 100vw" alt="" loading="lazy" className="size-full object-cover" />}
        {venue && (
          <svg aria-hidden="true" viewBox="0 0 350 400" className="pointer-events-none absolute inset-0 size-full">
            <path d={`M${place.x * 350} ${place.y * 400} L${venue.x * 350} ${venue.y * 400}`} stroke="currentColor" strokeWidth="2.5" />
            <circle cx={venue.x * 350} cy={venue.y * 400} r="5" stroke="currentColor" strokeWidth="2.5" className="fill-ochre-400" />
          </svg>
        )}
        {places.map((item) => {
          const checked = item.id === chosen
          return (
            <label
              key={item.id}
              data-choice=""
              style={{ left: `${item.x * 100}%`, top: `${item.y * 100}%` }}
              className={cx(
                'absolute flex min-h-[44px] -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full text-center text-[clamp(12px,3.4cqw,15px)] leading-none font-bold whitespace-nowrap has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink',
                checked && 'z-10',
              )}
            >
              <input type="radio" name={id} checked={checked} onChange={() => setChosen(item.id)} className="peer absolute inset-0 z-10 size-full cursor-pointer appearance-none rounded-full outline-none" />
              <span className={cx(
                'flex items-center gap-[4px] rounded-full p-[10px] shadow-[0_2px_6px_#102f3966] transition-colors',
                checked ? 'bg-sea-900 text-paper ring-2 ring-paper' : 'bg-paper text-ink peer-hover:bg-white',
              )}>
                {checked && <Icon name="check" size={14} className="text-ochre-400" />}
                {item.seeks}
              </span>
            </label>
          )
        })}
      </fieldset>
      <div aria-live="polite" aria-atomic="true" className="min-w-0 md:min-h-80">
        <div key={place.id} className="animate-rise">
          <p className="flex items-center gap-2 text-[0.9375rem] font-bold text-sea-700">
            <Icon name="world" size={22} className="shrink-0" />
            An example at the {place.name}
          </p>
          <blockquote className="display mt-4 text-[clamp(1.5rem,3vw,2.25rem)] leading-[1.14]">“{place.ask}”</blockquote>
          <div className="mt-5 flex items-end gap-3 sm:gap-5">
            <Avatar size={112} className="max-sm:h-[72px]! max-sm:[&_img]:h-full! max-sm:[&_img]:w-auto!" />
            <SpeechBubble speaker="Your agent" className="mb-2 min-w-0">{place.reply}</SpeechBubble>
          </div>
        </div>
        <a href="#example-discovery" className="mt-4 inline-flex min-h-12 items-center gap-2 font-bold text-sea-700 underline decoration-2 underline-offset-4 hover:text-sea-900">
          See what your agent found
          <Icon name="forward" size={19} className="shrink-0 rotate-90" />
        </a>
      </div>
      <ExampleDiscovery key={place.id} place={place} />
    </div>
  )
}

function ExampleDiscovery({ place }: { place: (typeof places)[number] }) {
  const [showOpener, setShowOpener] = useState(false)
  const openerId = useId()
  const checks = exampleChecks(place)
  return (
    <section id="example-discovery" aria-label="Example discovery" tabIndex={-1}
      className="mt-3 grid min-w-0 overflow-hidden rounded-lg bg-paper shadow-lift ring-1 ring-ink/10 [overflow-wrap:anywhere] sm:rounded-xl md:col-span-2 md:mt-10 md:grid-cols-[46%_minmax(0,1fr)]">
      <div className="relative flex min-w-0 flex-col items-center justify-center gap-3 px-5 py-6 sm:gap-4 sm:py-9">
        <Scene scene="home" sizes="(min-width: 768px) 500px, 100vw" />
        <SpeechBubble tail="bottom" speaker="Your agent is back" className="z-10 max-w-[18rem] sm:ml-[10%]">
          <p className="display text-[1.3125rem] leading-tight sm:text-[1.5rem]">{place.found}</p>
        </SpeechBubble>
        <div className="relative -ml-[18%] flex justify-center">
          <span aria-hidden="true" className="absolute inset-x-[10%] bottom-0 h-[9%] rounded-[50%] bg-ink/35 blur-sm" />
          <Avatar size={188} className="relative max-sm:h-[132px]! max-sm:[&_img]:h-full! max-sm:[&_img]:w-auto!" />
        </div>
      </div>
      <div className="min-w-0 self-center p-5 sm:p-8 lg:p-12">
        <p className="flex items-center gap-2 font-bold text-clay-600">
          <Icon name="discoveries" size={22} className="shrink-0" />
          Example discovery
        </p>
        <h3 className="display mt-3 text-[2rem] text-moss-900 sm:text-[2.625rem]">Meet {place.nameForExample}</h3>
        <p className="mt-3 text-[1.125rem] leading-snug text-bark sm:text-[1.1875rem]">{place.why}</p>
        <FitMeter checks={checks} className="mt-5" />
        <ul className="mt-3 space-y-2">
          {checks.map(({ key, label, state }) => <FitPoint key={key} state={state} note={state === 'unknown' ? 'Still to find out:' : undefined}>{label}</FitPoint>)}
        </ul>
        <div className="mt-6 border-t border-ink/15 pt-5">
          <p className="mb-4 flex items-start gap-2 text-bark">
            <Icon name="lock" size={18} className="mt-0.5 shrink-0" />
            A private chat opens only if you both say yes.
          </p>
          <Button icon="chats" aria-expanded={showOpener} aria-controls={openerId} onClick={() => setShowOpener(!showOpener)}>
            {showOpener ? 'Hide conversation starter' : 'See a conversation starter'}
          </Button>
          <blockquote id={openerId} hidden={!showOpener} className="mt-4 rounded-lg rounded-tr-sm bg-moss-100 px-5 py-4 text-[1.0625rem] leading-snug">
            “{place.opener}”
          </blockquote>
        </div>
      </div>
    </section>
  )
}
