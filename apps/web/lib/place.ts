import type { Me } from './me'

/** Where a member looks. A city is searched by distance from its centre, a province or country as a whole. */
export type Place = { label: string; name: string; wide: boolean }

/** The place without the areas it lies in: "Toronto, Ontario, Canada" is Toronto. */
export const shortPlace = (label: string) => label.split(', ')[0]!.trim()

/** Null when nothing usable is chosen. An old city name without its province could be several places. */
export function placeOf(me: Pick<Me, 'area_label' | 'has_location' | 'wide_area'>): Place | null {
  if (!me.area_label || !me.has_location && !me.wide_area) return null
  return { label: me.area_label, name: shortPlace(me.area_label), wide: !me.has_location }
}

/** The larger areas a place lies in, for saying that people who look across them can match too. */
export function widerAreas({ label, name }: Place): string {
  return [...new Set(label.split(', ').slice(1).map((part) => part.trim()))].filter((part) => part !== name).join(' or ')
}
