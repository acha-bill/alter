'use client'

import { useCallback, useState } from 'react'

const name = (key: string) => `alter.draft.${key}`

function read<T>(key: string): T | null {
  try {
    const text = window.sessionStorage.getItem(name(key))
    return text ? (JSON.parse(text) as T) : null
  } catch {
    return null // private browsing, or something unreadable
  }
}

function write(key: string, value: unknown) {
  try {
    if (value === null) window.sessionStorage.removeItem(name(key))
    else window.sessionStorage.setItem(name(key), JSON.stringify(value))
  } catch {
    // The page still works; only a reload would lose the draft.
  }
}

/**
 * What someone has typed or tapped but not saved yet. It survives a reload and Back in
 * this tab, and goes when the tab closes. Include the member's id in the key, so that
 * nobody who signs in next sees it. Setting null forgets it.
 */
export function useDraft<T>(key: string): [T | null, (value: T | null) => void] {
  const [held, setHeld] = useState(() => ({ key, value: read<T>(key) }))
  if (held.key !== key) setHeld({ key, value: read<T>(key) })
  const set = useCallback(
    (value: T | null) => {
      write(key, value)
      setHeld({ key, value })
    },
    [key],
  )
  return [held.key === key ? held.value : null, set]
}
