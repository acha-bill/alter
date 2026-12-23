'use client'

import { useSyncExternalStore } from 'react'

function subscribe(notify: () => void) {
  document.addEventListener('visibilitychange', notify)
  return () => document.removeEventListener('visibilitychange', notify)
}

/** Whether the member can see this tab. A message in a hidden tab has not been read. */
export const useVisible = () => useSyncExternalStore(subscribe, () => document.visibilityState === 'visible', () => true)
