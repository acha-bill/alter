export const LANGUAGES = ['English', 'French', 'Spanish', 'Portuguese', 'Arabic', 'Hindi', 'Punjabi', 'Mandarin', 'Cantonese', 'Tagalog', 'Italian', 'German']

export const browserZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'

/** "America/Port_of_Spain" becomes "Port of Spain, America". */
export function zoneName(zone: string): string {
  const parts = zone.replaceAll('_', ' ').split('/')
  const city = parts.pop()!
  return parts.length ? `${city}, ${parts.reverse().join(', ')}` : city
}

export function clockIn(zone: string, now = new Date()): string {
  try {
    return new Intl.DateTimeFormat('en-GB', { timeZone: zone, hour: '2-digit', minute: '2-digit' }).format(now)
  } catch {
    return new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' }).format(now)
  }
}

export function matchZones(query: string, all: string[] = Intl.supportedValuesOf('timeZone')): string[] {
  const words = query.trim().toLowerCase()
  if (words.length < 2) return []
  const rank = (zone: string) => {
    const name = zone.replaceAll('_', ' ').toLowerCase()
    const city = name.split('/').at(-1)!
    return city.startsWith(words) ? 0 : name.includes(words) ? 1 : 2
  }
  return all.map((zone) => ({ zone, rank: rank(zone) })).filter((item) => item.rank < 2).sort((a, b) => a.rank - b.rank).slice(0, 8).map((item) => item.zone)
}

const special: Record<string, string> = { zh: 'Mandarin', cmn: 'Mandarin', yue: 'Cantonese', fil: 'Tagalog', tl: 'Tagalog' }
const plainName = (code: string) => special[code] ?? new Intl.DisplayNames(['en'], { type: 'language', fallback: 'none' }).of(code)

/** "en", "en-GB" and "English" all become "English". A name somebody typed stays as it is, such as "Ga", which is not the code "ga". */
export function languageName(stored: string): string {
  const text = stored.trim()
  const code = /^([a-z]{2,3}|[A-Z]{2,3})([-_][A-Za-z0-9]+)*$/.exec(text)?.[1]
  return (code && plainName(code.toLowerCase())) || text
}

/** For showing and saving: every language once, by name, whichever form is stored. */
export const languageNames = (stored: readonly string[]) => [...new Set(stored.map(languageName))]

/** Languages the browser asks for, in English, limited to ones we can name plainly. */
export function browserLanguages(codes: readonly string[] = typeof navigator === 'undefined' ? [] : navigator.languages): string[] {
  const found = codes.map((code) => plainName(code.split('-')[0]!))
  return [...new Set(found.filter((name): name is string => Boolean(name)))].slice(0, 5)
}
