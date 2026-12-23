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
    <div className="grid items-center gap-x-10 gap-y-6 lg:grid-cols-[1.65fr_1fr]">
      <fieldset className="relative -mx-5 aspect-4/3 min-w-0 overflow-hidden bg-sea-500 sm:mx-0 sm:rounded-xl sm:shadow-lift">
        <legend className="sr-only">Places on the island</legend>
        {picture && <img {...picture} sizes="(min-width: 1024px) 60vw, 100vw" alt="" loading="lazy" className="size-full object-cover" />}
        {places.map((item) => {
          const district = data?.world?.districts?.[item.id]
          // Above the building, so the painting stays visible. The harbour's label would meet its neighbour there.
          const at = { x: district?.x ?? item.x, y: (item.id === 'harbour' ? district?.y : district?.label?.y) ?? item.y }
          const checked = item.id === chosen
          return (
            <label
              key={item.id}
              data-choice=""
              // Shifting by the same share of its own size keeps a label near an edge inside the picture.
              style={{ left: `${at.x * 100}%`, top: `${at.y * 100}%`, transform: `translate(${-at.x * 100}%, ${-at.y * 100}%)` }}
              className={cx(
                'absolute flex min-h-11 items-center justify-center rounded-full px-2.5 text-center text-[0.8125rem] max-[359px]:px-2 max-[359px]:text-[0.75rem] leading-none font-bold whitespace-nowrap shadow-lift transition-[background-color,color,scale] duration-300 ease-settle has-focus-visible:outline-3 has-focus-visible:outline-offset-3 has-focus-visible:outline-ink sm:px-4 sm:text-[0.9375rem]',
                checked ? 'z-10 scale-108 bg-clay-500 text-paper' : 'bg-paper text-ink hover:bg-white',
              )}
            >
              <input type="radio" name={id} checked={checked} onChange={() => setChosen(item.id)} className="absolute inset-0 size-full cursor-pointer appearance-none rounded-full outline-none" />
              {'short' in item ? <><span className="sm:hidden">{item.short}</span><span className="max-sm:hidden">{item.seeks}</span></> : item.seeks}
            </label>
          )
        })}
      </fieldset>
      <div aria-live="polite" className="min-h-72">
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
