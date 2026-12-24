'use client'

import { useId, useState } from 'react'
import { Avatar, cx, Icon, SpeechBubble } from '@/components'
import { sourcesOf, useArt } from '@/lib/art'
import { places, type PlaceId } from './places'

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
      </div>
    </div>
  )
}
