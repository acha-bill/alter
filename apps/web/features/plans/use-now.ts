'use client'

import { useSyncExternalStore } from 'react'

let current = 0
const listeners = new Set<() => void>()
let timer: ReturnType<typeof setInterval> | undefined

function subscribe(listener: () => void) {
  listeners.add(listener)
  timer ??= setInterval(() => {
    current = Date.now()
    listeners.forEach((notify) => notify())
  }, 30_000)
  return () => {
    listeners.delete(listener)
    if (listeners.size) return
    clearInterval(timer)
    timer = undefined
    current = 0
  }
}

const read = () => (current ||= Date.now())

/** The time, renewed twice a minute, so "Today" never goes stale on an open page. */
export function useNow(): Date {
  return new Date(useSyncExternalStore(subscribe, read, () => 0))
}
