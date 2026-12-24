'use client'

import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ButtonLink, Icon } from '@/components'
import { useNotificationOptions, usePreferences } from '@/features/settings/use-settings'
import { useSession } from '@/lib/auth/session'
import { deviceStatus, disablePush, enablePush } from '@/lib/push'

const guidance = {
  on: 'Push notifications are on. Tap one to open your inbox. Names and messages stay private.',
  rotated: 'Reconnect this device to keep receiving private alerts. We’ve updated how this device connects.',
  paused: 'This device is registered, but push delivery is temporarily unavailable.',
  off: 'Get an alert when your agent finds someone or you have a new message, even when the app is closed. Names and messages stay private.',
  install: 'On iPhone or iPad, open this site in Safari, tap Share, then Add to Home Screen. Open the new app and go to Settings → Notifications to turn on alerts.',
  denied: 'Notifications are blocked. Allow them in your browser or device settings, then return here to turn them on.',
  unsupported: 'This browser doesn’t support push notifications. Try a current browser on a device you use regularly.',
  unavailable: 'Push notifications are unavailable right now. Your updates are still in your inbox.',
}

export function DeviceAlerts({ invitation = false }: { invitation?: boolean }) {
  const { session } = useSession()
  const member = session?.user.id
  return member ? <Alerts key={member} member={member} invitation={invitation} /> : null
}

function Alerts({ member, invitation }: { member: string; invitation: boolean }) {
  const { email } = useNotificationOptions()
  const preferences = usePreferences()
  const dismissedKey = `sayhiforme.push.dismissed.${member}`
  const [hidden, setHidden] = useState(false)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const device = useQuery({
    queryKey: ['device-alerts', member],
    queryFn: ({ signal }) => deviceStatus(member, signal),
    refetchOnWindowFocus: 'always',
    staleTime: 0,
  })
  const status = device.data
  if (!status) {
    if (invitation) return null
    return device.isError
      ? <div><p>We couldn’t check alerts on this device.</p><Button variant="secondary" onClick={() => void device.refetch()}>Try again</Button></div>
      : <p role="status">Checking this device…</p>
  }
  const state = status.state
  const registered = state === 'on' || state === 'paused'
  const canChange = state === 'off' || state === 'rotated' || registered
  const emailOn = email && preferences.data?.email_enabled
  const offerEmail = email && preferences.data?.email_enabled === false && !registered
  if (invitation) {
    if (hidden || state === 'on' || (!offerEmail && state !== 'off' && state !== 'rotated' && state !== 'install' && !message)) return null
    try { if (localStorage.getItem(dismissedKey)) return null } catch { /* Keep the prompt dismissible for this visit. */ }
  }

  async function change() {
    if (busy || !status) return
    setBusy(true)
    setMessage('')
    try {
      if (status.state === 'off' || status.state === 'rotated') {
        const permission = await enablePush(member, status.publicKey)
        if (permission === 'default') setMessage('Alerts are still off. You can try again whenever you’re ready.')
        if (permission === 'denied') setMessage('Alerts are still off.')
      } else if (registered) {
        await disablePush()
        setMessage('Push notifications are off on this device.')
      }
    } catch {
      setMessage('We couldn’t save this change. Check your connection and try again.')
    } finally {
      await device.refetch()
      setBusy(false)
    }
  }

  const content = (
    <>
      <p className="text-bark">{guidance[state]}</p>
      {invitation && !canChange && (
        <p className="text-bark">{emailOn ? 'Email backup is on if none of your devices can receive an alert.' : email ? 'Turn on email backup to hear from your agent when push is unavailable.' : 'Email backup is unavailable. Check your inbox here for updates.'}</p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {canChange && <Button variant={registered ? 'secondary' : 'primary'} busy={busy} busyLabel={registered ? 'Turning off' : 'Turning on'} onClick={() => void change()}>{registered ? 'Turn off on this device' : state === 'rotated' ? 'Reconnect this device' : 'Turn on push notifications'}</Button>}
        {invitation && offerEmail && <ButtonLink href="/settings/notifications#email" variant="secondary">Set up email backup</ButtonLink>}
        {invitation && <Button variant="quiet" onClick={() => {
          setHidden(true)
          try { localStorage.setItem(dismissedKey, '1') } catch { /* Private browsing. */ }
        }}>Not now</Button>}
      </div>
      {message && <p role="status" className="font-bold">{message}</p>}
    </>
  )
  if (!invitation) return <div className="space-y-3">{content}</div>
  return (
    <section className="mb-6 flex items-start gap-3 rounded-lg bg-moss-100 p-4 sm:gap-4 sm:p-5">
      <span className="grid size-10 shrink-0 place-items-center rounded-full bg-paper text-moss-800"><Icon name="bell" size={22} /></span>
      <div className="min-w-0 space-y-2.5">
        <h2 className="display text-[1.375rem]">Hear from your agent while you’re away</h2>
        {content}
      </div>
    </section>
  )
}
