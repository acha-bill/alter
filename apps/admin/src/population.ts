export const times = ['morning', 'afternoon', 'evening', 'night'] as const
export type Period = (typeof times)[number]
export type Settings = {
  enabled: boolean
  maximum: number
  automatic: boolean
  activity: 'low' | 'normal' | 'high'
  idle_min: number
  idle_max: number
  move_min: number
  move_max: number
  schedule: boolean
}
export type Resident = {
  id: string
  name: string
  avatar_id: string
  accent: string
  accessory: string
  active: boolean
  districts: string[]
  pace: 'relaxed' | 'normal' | 'brisk'
  idle: number
  move: number
  schedule: Record<Period, string>
}
export type Options = {
  avatars: string[]
  accents: string[]
  accessories: string[]
  districts: { id: string; name: string }[]
}
export type Configuration = { revision: number; settings: Settings; residents: Resident[]; options: Options }
export const defaults: Settings = {
  enabled: true,
  maximum: 10,
  automatic: true,
  activity: 'normal',
  idle_min: 30,
  idle_max: 180,
  move_min: 120,
  move_max: 300,
  schedule: true,
}
export function population(settings: Settings, active: number, walkers: number) {
  if (!settings.enabled) return 0
  const ceiling =
    !settings.automatic || walkers <= 5
      ? settings.maximum
      : walkers <= 10
        ? 7
        : walkers <= 15
          ? 4
          : walkers <= 20
            ? 2
            : 0
  return Math.min(settings.maximum, active, ceiling)
}
export const periodAt = (hour: number): Period =>
  hour < 6 || hour >= 22 ? 'night' : hour < 12 ? 'morning' : hour < 18 ? 'afternoon' : 'evening'
export const anchor = (r: Resident, enabled: boolean, period: Period) =>
  (enabled && r.schedule[period]) || r.districts[0]
export function newResident(options: Options): Resident {
  return {
    id: '',
    name: '',
    avatar_id: options.avatars[0],
    accent: 'default',
    accessory: 'none',
    active: true,
    districts: [],
    pace: 'normal',
    idle: 0,
    move: 0,
    schedule: { morning: '', afternoon: '', evening: '', night: '' },
  }
}
