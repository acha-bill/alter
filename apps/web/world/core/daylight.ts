import type { Phase, PhaseName } from './art'

export type Daylight = { night: number; tint: number; character: number; name: PhaseName }

/** When each look is at its fullest, in hours. In between, one fades into the next. */
const KEYS: [number, PhaseName][] = [
  [0, 'night'], [5, 'night'], [6.5, 'dawn'], [8.5, 'day'], [17, 'day'], [18.75, 'dusk'], [20.5, 'night'], [24, 'night'],
]

/** Hour of the day, with minutes as a fraction, where the member lives. */
export function hourIn(timezone: string | undefined, now: Date): number {
  try {
    const parts = new Intl.DateTimeFormat('en-GB', { hour: 'numeric', minute: 'numeric', hourCycle: 'h23', timeZone: timezone || undefined }).formatToParts(now)
    const value = (type: string) => Number(parts.find((part) => part.type === type)?.value)
    const hour = value('hour') + value('minute') / 60
    if (Number.isFinite(hour)) return hour
  } catch {
    // An unknown timezone name falls back to this device's clock.
  }
  return now.getHours() + now.getMinutes() / 60
}

export function daylightAt(hour: number, phases: Record<PhaseName, Phase>): Daylight {
  const time = ((hour % 24) + 24) % 24
  const next = Math.max(1, KEYS.findIndex(([at]) => at > time))
  const [from, a] = KEYS[next - 1]!
  const [to, b] = KEYS[next]!
  const t = (time - from) / (to - from)
  return {
    night: phases[a].night + (phases[b].night - phases[a].night) * t,
    tint: mix(phases[a].tint, phases[b].tint, t),
    character: mix(phases[a].character, phases[b].character, t),
    name: t < 0.5 ? a : b,
  }
}

const channels = (color: string) => {
  const value = Number.parseInt(color.replace('#', ''), 16)
  return Number.isFinite(value) ? [(value >> 16) & 255, (value >> 8) & 255, value & 255] : [255, 255, 255]
}

function mix(a: string, b: string, t: number): number {
  const from = channels(a)
  const to = channels(b)
  return from.reduce((color, channel, i) => (color << 8) | Math.round(channel + (to[i]! - channel) * t), 0)
}
