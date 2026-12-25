'use client'

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState } from 'react'
import { Brand, Button, cx, Scene, useToast } from '@/components'
import { useAgent, type Catalog } from '@/features/agent/data'
import { Puppet, useCalm } from '@/features/agent/puppet'
import { useNotificationOptions, usePreferences } from '@/features/settings/use-settings'
import { useArt } from '@/lib/art'
import { keys } from '@/lib/api/keys'
import { useSession } from '@/lib/auth/session'
import { deviceStatus, enablePush, notificationPromptKey } from '@/lib/push'
import type { Started } from './intention'
import { districtName } from './plan'

/** Mounted only after the server has accepted the final onboarding step. */
function EnableNotifications({ member }: { member: string }) {
  const client = useQueryClient()
  const router = useRouter()
  const toast = useToast()
  const { email } = useNotificationOptions()
  const preferences = usePreferences()
  const emailOn = email && preferences.data?.email_enabled
  const [busy, setBusy] = useState(false)
  const active = useRef(true)
  useEffect(() => {
    active.current = true
    return () => { active.current = false }
  }, [])
  // Check availability ahead of the click so permission opens directly from the gesture.
  const device = useQuery({
    queryKey: ['device-alerts', member],
    queryFn: ({ signal }) => deviceStatus(member, signal),
    staleTime: 0,
    refetchOnWindowFocus: false,
  })
  async function enterWorld() {
    setBusy(true)
    try { localStorage.setItem(notificationPromptKey(member), '1') } catch { /* Private browsing. */ }
    const status = device.data
    let enabled = status?.state === 'on'
    if (status?.state === 'off' || status?.state === 'rotated') {
      try {
        enabled = await enablePush(member, status.publicKey) === 'granted'
      } catch {
        // Delivery falls back automatically. A failed subscription must never block entry.
      }
    }
    if (!active.current) return
    toast({ message: enabled ? 'Notifications are on for this device.' : emailOn ? 'We’ll email you if none of your devices can receive a notification.' : 'You’ll find updates in your inbox.' })
    void client.invalidateQueries({ queryKey: keys.me })
    router.replace('/world')
  }
  return (
    <Button
      size="lg" block icon="bell" className="mt-6"
      busy={busy || device.isPending} busyLabel={busy ? 'Opening the World…' : 'Checking this device…'}
      next={emailOn ? 'If we can’t reach any of your devices, we’ll email you. You can turn this off in Settings.' : 'You can manage notifications in Settings.'}
      onClick={enterWorld}
    >
      Enable notifications
    </Button>
  )
}

/** The agent steps onto the island. Nothing moves on by itself: the member opens the World. */
export function Arrival({ started, catalog }: { started: Started; catalog: Catalog }) {
  const { data: agent } = useAgent()
  const { data: art } = useArt()
  const { session } = useSession()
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
  const place = district && district.id !== 'home' ? districtName(district.name) : 'the island'
  const name = agent?.name ?? 'Your agent'
  return (
    <main className="relative isolate flex min-h-dvh flex-col lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] lg:items-center">
      <Scene scene="world" focus={{ x: home.x, y: home.y }} zoom={1.7} priority className="-z-10" />
      <div className="relative flex min-h-[max(310px,43svh)] flex-1 flex-col items-center justify-center gap-2 px-3 pb-8 lg:min-h-dvh">
        <Brand className="mt-3 mr-auto bg-cream/95 px-4 text-ink lg:mt-8 lg:ml-5" />
        {agent && (
          <div className={cx('my-auto flex transition-[translate,opacity] duration-[2500ms] ease-linear', walk === 'door' && !calm && '-translate-x-[min(12vw,112px)] opacity-0')}>
            <Puppet avatar={agent.avatar_id} accent={agent.accent} motion={walk === 'here' || calm ? 'greet' : 'walk'} size={176} alt={`${name}, out on the island`} />
          </div>
        )}
      </div>
      <div className="mx-auto w-full max-w-xl animate-sheet rounded-t-xl bg-cream px-5 pt-7 pb-8 shadow-lift sm:px-8 lg:mx-0 lg:w-[92%] lg:rounded-xl lg:p-9">
        <h1 ref={heading} tabIndex={-1} className="display text-[2.125rem] outline-none sm:text-[2.75rem]">{name} {started.objective ? 'is out in the World' : 'is ready'}</h1>
        <p className="mt-3 text-[1.1875rem] leading-snug">{started.to ? `I’m on my way to ${started.to}’s agent. If you’re a good fit, you both get an introduction. I’ll look for other people too.` : started.objective ? `I’m starting at ${place}. I’ll let you know when I find someone you might like to meet.` : 'Set your first goal whenever you’re ready. I’ll let you know when I find someone you might like to meet.'}</p>
        {session && <EnableNotifications key={session.user.id} member={session.user.id} />}
      </div>
    </main>
  )
}
