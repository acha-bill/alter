'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState } from 'react'
import { at, Brand, Button, cx, Scene } from '@/components'
import { useAgent, type Catalog } from '@/features/agent/data'
import { Puppet, useCalm } from '@/features/agent/puppet'
import { useArt } from '@/lib/art'
import { keys } from '@/lib/api/keys'
import type { Started } from './intention'

/** The agent steps onto the island. Nothing moves on by itself: the member opens the World. */
export function Arrival({ started, catalog }: { started: Started; catalog: Catalog }) {
  const { data: agent } = useAgent()
  const { data: art } = useArt()
  const client = useQueryClient()
  const router = useRouter()
  const calm = useCalm()
  const [walk, setWalk] = useState<'door' | 'walking' | 'here'>('door')
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    heading.current?.focus({ preventScroll: true })
    const begin = setTimeout(() => setWalk('walking'), 150)
    const end = setTimeout(() => setWalk('here'), 2700)
    return () => {
      clearTimeout(begin)
      clearTimeout(end)
    }
  }, [])
  const home = art?.world?.districts?.home ?? { x: 0.5, y: 0.5 }
  const district = catalog.districts.find(({ id }) => id === started.district)
  const place = district && district.id !== 'home' ? district.name.replace(/^The /, 'the ') : 'the island'
  const name = agent?.name ?? 'Your agent'
  return (
    <main className="relative isolate flex min-h-dvh flex-col justify-end overflow-hidden lg:justify-center">
      <Scene scene="world" focus={{ x: `(${home.x} + var(--dx))`, y: `(${home.y} + var(--dy))` }} zoom={1.7} priority className="-z-10 [--dx:0] [--dy:0.13] lg:[--dx:0.1] lg:[--dy:0]">
        {agent && (
          <div style={at(home.x, home.y)}>
            <div className="-translate-x-1/2 -translate-y-full">
              <div className={cx('transition-[transform,opacity] duration-[2500ms] ease-linear', walk === 'door' && !calm && '-translate-x-28 scale-90 opacity-0')}>
                <Puppet avatar={agent.avatar_id} accent={agent.accent} motion={walk === 'here' || calm ? 'greet' : 'walk'} size={190} alt={`${name}, out on the island`} />
              </div>
            </div>
          </div>
        )}
      </Scene>
      <Brand className="absolute top-3 left-3 bg-cream/90 px-4 text-ink sm:left-6 lg:top-8 lg:left-8" />
      <div className="mx-auto w-full max-w-xl animate-sheet rounded-t-xl bg-cream px-5 pt-7 pb-8 shadow-lift sm:px-8 lg:mr-[6vw] lg:rounded-xl lg:p-9">
        <h1 ref={heading} tabIndex={-1} className="display text-[2.125rem] outline-none sm:text-[2.75rem]">{name} is out in the World</h1>
        <p className="mt-3 text-[1.1875rem] leading-snug">It starts in {place}, looking for: “{started.objective}”.</p>
        <p className="mt-3 text-bark">Finding the right person can take days. You get a notification when there is someone to consider, and you decide what happens then.</p>
        <Button size="lg" block className="mt-6" next="Shows the island and where your agent is on it." onClick={() => { void client.invalidateQueries({ queryKey: keys.me }); router.replace('/world') }}>Open the World</Button>
      </div>
    </main>
  )
}
