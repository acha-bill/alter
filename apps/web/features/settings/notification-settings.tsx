'use client'

import { useState } from 'react'
import Link from 'next/link'
import { Banner, Button, ErrorState, FieldError, Loading, Segmented, Skeleton } from '@/components'
import { DeviceAlerts } from '@/features/notifications/device-alerts'
import { zoneName } from '@/features/onboarding/places'
import type { Me } from '@/lib/me'
import { Saved } from './saved'
import { Part } from './sections'
import { Switch } from './switch'
import { useNotificationOptions, usePreferences, useSavePreferences, type Preferences } from './use-settings'

/** Safety is not here because it cannot be turned off. */
const kinds: { value: string; label: string; on: string }[] = [
  { value: 'message', label: 'New messages', on: 'Someone wrote to you and you have not read it after 10 minutes.' },
  { value: 'discovery', label: 'People your agent found', on: 'Your agent has someone to show you.' },
  { value: 'introduction', label: 'Introductions', on: 'Someone would like to meet you, or you both said yes.' },
  { value: 'investigation', label: 'Other agents asking about you', on: 'Another agent wants to know something you have not allowed yet.' },
  { value: 'clarification', label: 'Questions from your agent', on: 'Your agent needs an answer before it can go on.' },
  { value: 'group', label: 'Groups', on: 'You are invited, a group starts, or it closes.' },
  { value: 'activity', label: 'Plans', on: 'Someone suggests, answers or cancels a plan.' },
  { value: 'follow_up', label: 'Afterwards and reminders', on: 'Your agent asks how a plan went. Reminders you set always appear in Say Hi For Me.' },
  { value: 'intention', label: 'Your intentions', on: 'One pauses, ends or needs you.' },
  { value: 'summary', label: 'Weekly summary', on: 'What your agent did this week.' },
  { value: 'billing', label: 'Billing', on: 'A payment, or a change to your plan.' },
]

export function NotificationSettings({ me }: { me: Me }) {
  const preferences = usePreferences()
  if (!preferences.data) {
    return preferences.isError ? <ErrorState error={preferences.error} onRetry={() => void preferences.refetch()} /> : <Loading label="Loading your choices" className="space-y-4"><Skeleton className="h-24" /><Skeleton className="h-40" /></Loading>
  }
  return <Choices me={me} now={preferences.data} />
}

function Choices({ me, now }: { me: Me; now: Preferences }) {
  const { email, billing } = useNotificationOptions()
  const kind = useSavePreferences()
  const muted = kind.isPending ? (kind.variables.muted_kinds ?? now.muted_kinds) : now.muted_kinds
  return (
    <>
      <Part title="On this device"><DeviceAlerts /></Part>
      {email ? <div id="email" className="scroll-mt-24"><EmailChoices me={me} now={now} /></div> : <Part title="Email backup"><p className="text-bark">Email backup is unavailable. All your updates stay in your inbox here.</p></Part>}
      <Quiet me={me} now={now} />
      <Part title="What to tell you about">
        <p className="text-bark">Turning a category off stops those updates in your inbox and on all your devices{email ? ', including email' : ''}.</p>
        <ul className="space-y-2.5">
          {kinds.map(({ value, label, on }) => {
            if (value === 'billing' && !billing && me.plan !== 'premium') return null
            const checked = !muted.includes(value)
            return (
              <li key={value}>
                <Switch label={label} checked={checked} busy={kind.isPending} description={on} onChange={(want) => kind.mutate({ muted_kinds: want ? now.muted_kinds.filter((item) => item !== value) : [...now.muted_kinds, value] })} />
              </li>
            )
          })}
        </ul>
        <Saved save={kind} />
        <Banner title="Safety notices always arrive">Messages from our moderators cannot be turned off, because they can be about your account.</Banner>
      </Part>
      <Link href="/notifications" className="link inline-flex min-h-11 items-center font-bold">Go to your notifications</Link>
    </>
  )
}

function EmailChoices({ me, now }: { me: Me; now: Preferences }) {
  const emails = useSavePreferences()
  const shown = emails.isPending ? { ...now, ...emails.variables } : now
  return (
    <Part title="Email backup">
      <Switch
        label="Send me backup emails"
        checked={shown.email_enabled}
        busy={emails.isPending}
        onChange={(email_enabled) => emails.mutate({ email_enabled })}
        description={shown.email_enabled ? `If none of your devices can receive an alert, we’ll email ${me.email}. You can unsubscribe in any email.` : `Get an email at ${me.email} if none of your devices can receive a push notification.`}
      />
      {shown.email_enabled && (
        <div className="animate-rise space-y-3">
          <Segmented<Preferences['email_mode']>
            label="How often"
            value={shown.email_mode}
            onChange={(email_mode) => emails.mutate({ email_mode })}
            options={[{ value: 'summary', label: 'Once a day' }, { value: 'immediate', label: 'As it happens' }]}
          />
          <p className="text-[0.9375rem] text-bark">{shown.email_mode === 'summary' ? 'One email at 18:00 with unread updates that couldn’t reach a device.' : 'One email for each update that couldn’t reach a device, after quiet hours if needed.'}</p>
          <Switch
            label="Hide private details in emails"
            checked={shown.hide_content}
            busy={emails.isPending}
            onChange={(hide_content) => emails.mutate({ hide_content })}
            description={shown.hide_content ? 'Emails say only that something is waiting. No names, and nothing about what it is.' : 'Emails can include first names and what happened. Anyone who sees your inbox can read that.'}
          />
        </div>
      )}
      <Saved save={emails}>{now.email_enabled ? 'Saved. Emails are on.' : 'Saved. Emails are off.'}</Saved>
    </Part>
  )
}

function Quiet({ me, now }: { me: Me; now: Preferences }) {
  const save = useSavePreferences()
  const on = Boolean(now.quiet_start && now.quiet_end)
  const [start, setStart] = useState(now.quiet_start ?? '22:00')
  const [end, setEnd] = useState(now.quiet_end ?? '08:00')
  const [error, setError] = useState<string>()
  const shown = save.isPending ? Boolean(save.variables.quiet_start) : on
  const dirty = on && (start !== now.quiet_start || end !== now.quiet_end)
  function set() {
    if (!start || !end) return setError('Fill in both times.')
    if (start === end) return setError('The two times must be different.')
    setError(undefined)
    save.mutate({ quiet_start: start, quiet_end: end })
  }
  return (
    <Part title="Quiet hours">
      <Switch
        label="Pause alerts during quiet hours"
        checked={shown}
        busy={save.isPending}
        onChange={(want) => (want ? set() : save.mutate({ quiet_start: null, quiet_end: null }))}
        description={shown ? 'Push notifications and backup emails wait until quiet hours end. Your inbox still updates right away.' : 'Alerts can arrive at any hour.'}
      />
      {shown && (
        <form className="space-y-3" onSubmit={(event) => { event.preventDefault(); set() }}>
          <div className="flex flex-wrap items-end gap-4">
            <Time label="From" value={start} onChange={setStart} />
            <Time label="Until" value={end} onChange={setEnd} />
            {dirty && <Button type="submit" variant="secondary">Save times</Button>}
          </div>
          <FieldError>{error}</FieldError>
          <p className="text-[0.9375rem] text-bark">Quiet hours follow {zoneName(me.timezone)} time.</p>
        </form>
      )}
      <Saved save={save}>{on ? `Saved. Alerts pause from ${now.quiet_start} until ${now.quiet_end}.` : 'Saved. Quiet hours are off.'}</Saved>
    </Part>
  )
}

function Time({ label, value, onChange }: { label: string; value: string; onChange: (value: string) => void }) {
  return (
    <label className="block font-bold">{label}
      <input type="time" value={value} onChange={(event) => onChange(event.target.value)} className="mt-1.5 block min-h-13 rounded-lg bg-white px-4 font-normal ring-1 ring-ink/45 focus:ring-2 focus:ring-sea-700 focus:outline-none" />
    </label>
  )
}
