'use client'

import { useId, useState } from 'react'
import { Avatar, cx, SpeechBubble } from '@/components'
import { sourcesOf, useArt } from '@/lib/art'
import { places, type PlaceId } from './places'

/** Tap a place on the island to see what an agent would do there. */
export function IslandMap() {
  const id = useId()
  const { data } = useArt()
  const [chosen, setChosen] = useState<PlaceId>('cafe')
  const picture = sourcesOf(data?.world)
  const place = places.find((item) => item.id === chosen) ?? places[0]

  return (
    <div className="grid items-center gap-x-10 gap-y-6 md:grid-cols-[minmax(0,31rem)_minmax(18rem,1fr)]">
      <fieldset className="relative @container -mx-5 aspect-[3312/4864] min-w-0 overflow-hidden bg-sea-500 sm:mx-0 sm:rounded-xl sm:shadow-lift">
        <legend className="sr-only">Places on the island</legend>
        {picture && <img {...picture} sizes="(min-width: 768px) 496px, 100vw" alt="" loading="lazy" className="size-full object-cover" />}
        {places.map((item) => {
          const checked = item.id === chosen
          return (
            <label
              key={item.id}
              data-choice=""
              style={{ left: `${item.x * 100}%`, top: `${item.y * 100}%` }}
              className={cx(
                'absolute flex min-h-[44px] -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full text-center text-[clamp(12px,3.4cqw,15px)] leading-none font-bold whitespace-nowrap transition-transform duration-300 ease-settle has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink',
                checked && 'z-10 scale-108',
              )}
            >
              <input type="radio" name={id} checked={checked} onChange={() => setChosen(item.id)} className="absolute inset-0 size-full cursor-pointer appearance-none rounded-full outline-none" />
              <span className={cx('rounded-full px-2.5 py-2.5 shadow-lift', checked ? 'bg-clay-500 text-paper' : 'bg-paper text-ink hover:bg-white')}>{item.seeks}</span>
            </label>
          )
        })}
      </fieldset>
      <div aria-live="polite" className="min-h-72 md:sticky md:top-20">
        <div key={place.id} className="animate-rise">
          <p className="text-[0.9375rem] font-bold text-clay-600">An example at {place.name.replace('The', 'the')}</p>
          <SpeechBubble tone="moss" tail="right" className="mt-3 ml-10">“{place.ask}”</SpeechBubble>
          <div className="mt-6 flex items-end gap-4">
            <Avatar size={128} />
            <SpeechBubble className="mb-8 min-w-0">{place.reply}</SpeechBubble>
          </div>
        </div>
      </div>
    </div>
  )
}
