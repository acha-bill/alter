import type { Schemas } from '@/lib/api/client'
import { isoDay, momentOf } from '@/features/plans/when'

export type Reminder = Schemas['Reminder']
type Preferences = Schemas['NotificationPreferences']

export const BODY_MAX = 200

export type When = 'tomorrow' | 'week' | 'month' | 'pick'

/** The calendar day a choice means. A month from 31 January is the last day of February. */
export function dayFor(when: Exclude<When, 'pick'>, now: Date): Date {
  const [year, month, day] = [now.getFullYear(), now.getMonth(), now.getDate()]
  if (when === 'tomorrow') return new Date(year, month, day + 1)
  if (when === 'week') return new Date(year, month, day + 7)
  return new Date(year, month + 1, Math.min(day, new Date(year, month + 2, 0).getDate()))
}

/** When the reminder is due, or what still has to be chosen. The API allows up to two years ahead. */
export function dueAt(when: When | null, picked: string | null, time: string, now: Date): { at: Date } | { problem: string } {
  if (!when) return { problem: 'Choose when.' }
  const day = when === 'pick' ? picked : isoDay(dayFor(when, now))
  const at = day && momentOf(day, time)
  if (!at) return { problem: 'Write the day, month and year.' }
  if (at <= now) return { problem: 'That time has already passed. Choose a later day or time.' }
  if (at > new Date(now.getFullYear() + 2, now.getMonth(), now.getDate())) return { problem: 'Choose a day within the next two years.' }
  return { at }
}

/** Not delivered yet, soonest first. */
export const upcoming = (all: readonly Reminder[]) =>
  all.filter(({ sent }) => !sent).sort((a, b) => a.due_at.localeCompare(b.due_at))

/** Where a reminder turns up, for the choices this member has made. */
export function arrival(preferences: Preferences | undefined): string {
  const here = 'At that time, your agent puts it in your notifications here in Say Hi For Me.'
  if (!preferences) return here
  if (!preferences.email_enabled) return `${here} It is not emailed, because your emails are off.`
  if (preferences.muted_kinds.includes('follow_up')) return `${here} It is not emailed, because “Afterwards and reminders” is off in your notification settings.`
  if (preferences.email_mode === 'summary') return `${here} If push can’t reach a device and the reminder is unread, it goes in your next daily email at 18:00.`
  return `${here} If push can’t reach a device, you get an email${preferences.quiet_start ? ', held until your quiet hours end' : ''}.`
}
