/**
 * Dates and times as members read them, always in this device's time zone.
 * British day order, and the device's own choice between 14:00 and 2:00 pm.
 */
const DAY = 86_400_000

export const startOfDay = (date: Date) => new Date(date.getFullYear(), date.getMonth(), date.getDate())

/** Whole calendar days from `now` to `date`. Survives the hour that clocks change. */
export function daysFrom(now: Date, date: Date): number {
  return Math.round((startOfDay(date).getTime() - startOfDay(now).getTime()) / DAY)
}

function twelveHour() {
  return typeof navigator !== 'undefined' && Boolean(new Intl.DateTimeFormat(navigator.language, { hour: 'numeric' }).resolvedOptions().hour12)
}

export function timeLabel(date: Date, hour12 = twelveHour()): string {
  return new Intl.DateTimeFormat('en-GB', { hour: hour12 ? 'numeric' : '2-digit', minute: '2-digit', hour12 }).format(date)
}

/** "Today", "Yesterday", "Tomorrow", or "Saturday 27 December", with the year when it is not this one. */
export function dayLabel(date: Date, now: Date): string {
  const days = daysFrom(now, date)
  if (days === 0) return 'Today'
  if (days === 1) return 'Tomorrow'
  if (days === -1) return 'Yesterday'
  return longDay(date, now)
}

export function longDay(date: Date, now: Date): string {
  return new Intl.DateTimeFormat('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: date.getFullYear() === now.getFullYear() ? undefined : 'numeric' }).format(date).replace(',', '')
}

/** For the middle of a sentence: "tomorrow at 10:00". */
export function whenLabel(date: Date, now: Date, hour12?: boolean): string {
  const day = dayLabel(date, now)
  return `${Math.abs(daysFrom(now, date)) <= 1 ? day.toLowerCase() : day} at ${timeLabel(date, hour12)}`
}

export const capital = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)

/** Short, for lists: the time today, a weekday this week, then a date. */
export function shortLabel(date: Date, now: Date, hour12?: boolean): string {
  const days = daysFrom(now, date)
  if (days === 0) return timeLabel(date, hour12)
  if (days === -1) return 'Yesterday'
  if (days > -7 && days < 0) return new Intl.DateTimeFormat('en-GB', { weekday: 'long' }).format(date)
  return new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: date.getFullYear() === now.getFullYear() ? undefined : 'numeric' }).format(date)
}

/** yyyy-mm-dd for the calendar day a date falls on here. */
export function isoDay(date: Date): string {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

/** The moment a day (yyyy-mm-dd) and a time (HH:MM) mean on this device. */
export function momentOf(day: string, time: string): Date | null {
  const [year, month, date] = day.split('-').map(Number)
  const [hour, minute] = time.split(':').map(Number)
  if (year === undefined || month === undefined || date === undefined || hour === undefined || minute === undefined) return null
  const moment = new Date(year, month - 1, date, hour, minute)
  return Number.isNaN(moment.getTime()) ? null : moment
}

/** Today and the days after it. */
export function nextDays(now: Date, count: number): Date[] {
  return Array.from({ length: count }, (_, i) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + i))
}

export const deviceZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone

/** "America/Argentina/Buenos_Aires" as "Buenos Aires". */
export const zoneCity = (zone: string) => (zone.split('/').at(-1) ?? zone).replaceAll('_', ' ')
