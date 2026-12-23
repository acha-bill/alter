export type DateParts = { day: string; month: string; year: string }

export function splitDate(iso: string | null): DateParts {
  const [year = '', month = '', day = ''] = iso?.split('-') ?? []
  return { day, month, year }
}

/** ISO date, or null when the parts are incomplete or the day does not exist. */
export function parseDate({ day, month, year }: DateParts): string | null {
  if (year.length !== 4 || !day || !month) return null
  const iso = `${year}-${month.padStart(2, '0')}-${day.padStart(2, '0')}`
  const date = new Date(`${iso}T00:00:00Z`)
  return !Number.isNaN(date.getTime()) && date.toISOString().startsWith(iso) ? iso : null
}
