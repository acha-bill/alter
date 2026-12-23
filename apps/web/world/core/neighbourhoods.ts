import type { Point } from '@/lib/art'
import type { District, WorldArt } from './art'
import { lookingAt, openingZoom, zoomLimits, type View } from './camera'

export type Neighbourhood = Point & { id: string; name: string; caption: string; width: number; height: number; places: District[] }

// Short enough to leave room for the scenery, even at the whole-island scale.
const captions: Record<string, string> = {
  'Town Centre': 'Town',
  'Arts & Culture': 'Arts',
  'Sports & Fitness': 'Sports',
  'Nature & Outdoors': 'Nature',
  'Beach & Waterfront': 'Waterfront',
  'Business & Education': 'Business',
  'Entertainment & Nightlife': 'Nightlife',
  'Community & Everyday Life': 'Community',
  'Leisure & Wellness': 'Leisure',
  'Residential & Travel': 'Travel',
}

export function neighbourhoods(art: WorldArt): Neighbourhood[] {
  const groups = new Map<string, District[]>()
  for (const place of art.districts) {
    if (!place.neighbourhood) continue
    const members = groups.get(place.neighbourhood) ?? []
    members.push(place)
    groups.set(place.neighbourhood, members)
  }
  return [...groups].map(([name, places]) => {
    const left = Math.min(...places.map((place) => place.bounds.x))
    const top = Math.min(...places.map((place) => Math.min(place.label.y, place.bounds.y)))
    const right = Math.max(...places.map((place) => place.bounds.x + place.bounds.width))
    const bottom = Math.max(...places.map((place) => place.bounds.y + place.bounds.height))
    return {
      id: `area-${name}`, name, caption: captions[name] ?? name, places,
      x: (left + right) / 2, y: (top + bottom) / 2, width: right - left, height: bottom - top,
    }
  })
}

// At island scale a place is smaller than its name. Zooming a neighbourhood
// should always bring back its individual labels, including on a wide display.
export function overviewZoom(view: View, art: WorldArt) {
  return Math.max(zoomLimits(view, art).min * 1.15, 19 / art.characterHeight)
}

export function neighbourhoodCamera(view: View, art: WorldArt, area: Neighbourhood) {
  const { top, right, bottom, left } = view.insets
  const fit = Math.min((view.width - left - right - 12) / area.width, (view.height - top - bottom - 48) / area.height)
  const zoom = Math.max(overviewZoom(view, art) * 1.1, Math.min(openingZoom(view, art, art.characterHeight), fit))
  // The labels sit just above the buildings, so leave a little more space there.
  return lookingAt({ x: area.x, y: area.y - 12 / zoom }, zoom, view)
}
