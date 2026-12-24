'use client'

import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, Icon } from '@/components'
import { useNotificationOptions, usePreferences } from '@/features/settings/use-settings'
import { useSession } from '@/lib/auth/session'
import { deviceStatus, disablePush, enablePush, notificationPromptKey } from '@/lib/push'

const guidance = {
  on: 'Notifications are on for this device.',
  rotated: 'Reconnect this device to keep receiving notifications.',
  paused: 'Notifications are on for this device, but delivery is temporarily unavailable.',
  off: 'Find out when your agent meets someone for you or you get a new message. Names and messages stay private.',
  install: 'On iPhone or iPad, open this site in Safari, tap Share, then Add to Home Screen. Open the new app and go to Settings → Notifications to turn on alerts.',
  denied: 'Notifications are blocked on this device. Allow them in your browser or device settings, then return here to turn them on.',
  unsupported: 'This browser doesn’t support notifications. Try another browser on a device you use regularly.',
  unavailable: 'Notifications are unavailable on this device right now. Your updates are still in your inbox.',
}

export function DeviceAlerts({ invitation = false }: { invitation?: boolean }) {
  const { session } = useSession()
  const member = session?.user.id
  return member ? <Alerts key={member} member={member} invitation={invitation} /> : null
}

function Alerts({ member, invitation }: { member: string; invitation: boolean }) {
  const { email } = useNotificationOptions()
  const preferences = usePreferences()
  const promptKey = notificationPromptKey(member)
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
      ? <div><p>We couldn’t check notifications on this device.</p><Button variant="secondary" onClick={() => void device.refetch()}>Try again</Button></div>
      : <p role="status">Checking this device…</p>
  }
  const state = status.state
  const registered = state === 'on' || state === 'paused'
  const canEnable = state === 'off' || state === 'rotated'
  const fallback = email && preferences.data?.email_enabled
    ? 'We’ll email you if none of your devices can receive a notification.'
    : 'You’ll find updates in your inbox.'
  if (invitation && !busy) {
    if (message) return <p role="status" className="mb-6 text-bark">{message}</p>
    if (!canEnable) return null
    try { if (localStorage.getItem(promptKey)) return null } catch { return null }
  }

  async function change() {
    if (busy || !status) return
    setBusy(true)
    setMessage('')
    // A dismissed browser prompt and an explicit turn-off are both choices.
    // Settings stays available if the member wants to try again.
    try { localStorage.setItem(promptKey, '1') } catch { /* Storage can be disabled. */ }
    try {
      if (status.state === 'off' || status.state === 'rotated') {
        const permission = await enablePush(member, status.publicKey)
        if (invitation) setMessage(permission === 'granted' ? guidance.on : fallback)
        else if (permission === 'default') setMessage('Notifications are off on this device.')
      } else if (registered) {
        await disablePush()
        setMessage('Notifications are off on this device.')
      }
    } catch {
      setMessage(invitation
        ? `We couldn’t enable notifications on this device. ${fallback} You can try again in Settings.`
        : 'We couldn’t save this change. Check your connection and try again.')
    } finally {
      await device.refetch()
      setBusy(false)
    }
  }

  const content = (
    <>
      <p className="text-bark">{guidance[state]}</p>
      {(canEnable || (registered && !invitation)) && (
        <Button variant={registered ? 'secondary' : 'primary'} busy={busy} busyLabel={registered ? 'Turning off' : 'Turning on'} onClick={() => void change()}>
          {registered ? 'Turn off on this device' : state === 'rotated' && !invitation ? 'Reconnect this device' : 'Enable notifications'}
        </Button>
      )}
      {!invitation && message && <p role="status" className="font-bold">{message}</p>}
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
