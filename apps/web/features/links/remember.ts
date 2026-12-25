import { useMemo, useSyncExternalStore } from 'react'

/** A yes given before there was an account. Signing up can leave this page, or finish in a new tab. */
export type Remembered = { code: string; name: string; at: number }

const KEY = 'alter.invite'
const DAY = 86_400_000

function raw() {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null // private browsing
  }
}

function parse(text: string | null): Remembered | null {
  try {
    const kept = JSON.parse(text ?? 'null') as Remembered | null
    // On a shared device it must not wait for the next person.
    return kept && typeof kept.code === 'string' && typeof kept.name === 'string' && Date.now() - kept.at < DAY ? kept : null
  } catch {
    return null
  }
}

export const remembered = () => parse(raw())

export function remember(code: string, name: string) {
  try {
    localStorage.setItem(KEY, JSON.stringify({ code, name, at: Date.now() } satisfies Remembered))
  } catch { /* The link can be opened again after signing in. */ }
}

export function forget() {
  try {
    localStorage.removeItem(KEY)
  } catch { /* Nothing was kept. */ }
}

const never = () => () => {}

export function useRemembered() {
  const text = useSyncExternalStore(never, raw, () => null)
  return useMemo(() => parse(text), [text])
}
