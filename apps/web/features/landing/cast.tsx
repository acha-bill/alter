'use client'

import { useQuery } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import { Avatar, cx, IconButton } from '@/components'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import { useArt } from '@/lib/art'

const nameFrom = (id: string) => id.charAt(0).toUpperCase() + id.slice(1)

/** Every agent look there is art for, in one line. Tap one to have it step forward. */
export function Cast() {
  const id = useId()
  const { data: art } = useArt()
  // Names and descriptions belong to the catalog. The line-up works without them.
  const { data: catalog } = useQuery({ queryKey: keys.catalog, queryFn: ({ signal }) => call(api.GET('/v1/catalog', { signal })), staleTime: Infinity })
  const [chosen, setChosen] = useState('fold')
  const ids = Object.keys(art?.avatars ?? {})
  const ready = ids.length > 2
  const line = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const box = line.current
    const figure = box?.querySelector<HTMLElement>(`[data-avatar=${chosen}]`)
    if (box && figure) box.scrollTo({ left: figure.offsetLeft + figure.offsetWidth / 2 - box.clientWidth / 2, behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
  }, [chosen, ready])

  if (!ready) return null
  const step = (by: number) => setChosen(ids[(ids.indexOf(chosen) + by + ids.length) % ids.length]!)
  const details = catalog?.avatars.find((item) => item.id === chosen)

  return (
    <section aria-labelledby="cast" className="overflow-hidden bg-ochre-100">
      <div className="mx-auto max-w-6xl px-5 pt-20 sm:px-8 lg:pt-28">
        <h2 id="cast" className="display max-w-3xl text-[2.5rem] sm:text-[3.5rem]">Give your agent a look</h2>
        <p className="mt-4 max-w-xl text-[1.1875rem] text-bark">Try a few looks here. Once you join, you can choose your agent’s name, appearance and voice.</p>
      </div>
      <fieldset className="relative mt-4 min-w-0">
        <legend className="sr-only">Agents to choose from</legend>
        <div aria-hidden="true" className="absolute inset-x-0 bottom-0 h-24 bg-ochre-400/35" />
        <div ref={line} className="relative overflow-x-auto overscroll-x-contain [scrollbar-width:none]">
          <div className="mx-auto flex w-max items-end px-[max(2rem,calc(50vw-5rem))] pt-16 pb-10 lg:px-8">
            {ids.map((avatar) => {
              const checked = avatar === chosen
              return (
                <label key={avatar} data-choice="" data-avatar={avatar} className="relative rounded-lg px-1.5 has-focus-visible:outline-3 has-focus-visible:-outline-offset-3 has-focus-visible:outline-sea-700 sm:px-2.5">
                  <input type="radio" name={id} checked={checked} aria-label={nameFrom(avatar)} onChange={() => setChosen(avatar)} className="absolute inset-0 z-10 size-full cursor-pointer appearance-none outline-none" />
                  <span className={cx('block origin-bottom transition-transform duration-500 ease-settle', checked ? 'translate-y-3 scale-122' : 'hover:-translate-y-1')}>
                    <Avatar avatar={avatar} size={170} />
                  </span>
                </label>
              )
            })}
          </div>
        </div>
      </fieldset>
      <div className="bg-ochre-400/35">
        <div className="mx-auto flex min-h-40 max-w-xl items-start justify-between gap-3 px-5 pt-3 pb-14 text-center">
          <IconButton icon="back" label="Previous agent" onClick={() => step(-1)} />
          <div aria-live="polite" className="min-w-0">
            <div key={chosen} className="animate-rise">
              <p className="display pt-1.5 text-[1.75rem]">{details?.name ?? nameFrom(chosen)}</p>
              {details && <p className="mt-2">{details.description}</p>}
            </div>
          </div>
          <IconButton icon="forward" label="Next agent" onClick={() => step(1)} />
        </div>
      </div>
    </section>
  )
}
