/** "America/Port_of_Spain" becomes "Port of Spain, America". */
export function zoneName(zone: string): string {
  const parts = zone.replaceAll('_', ' ').split('/')
  const city = parts.pop()!
  return parts.length ? `${city}, ${parts.reverse().join(', ')}` : city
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
