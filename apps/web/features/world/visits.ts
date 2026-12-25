/** Which moments this device has already shown. Only sequence numbers are kept, never what happened. */
type Visit = { seq: number; at: number }

const WEEK = 7 * 24 * 3_600_000
const keyFor = (agentId: string) => `alter.world.${agentId}`

function read(agentId: string): Visit[] {
  try {
    const value: unknown = JSON.parse(window.localStorage.getItem(keyFor(agentId)) ?? '[]')
    return Array.isArray(value) ? value.filter((visit): visit is Visit => typeof visit?.seq === 'number' && typeof visit?.at === 'number') : []
  } catch {
    return []
  }
}

/** Last moment shown on this device. Null on the first visit. */
export const lastSeen = (agentId: string): number | null => read(agentId).at(-1)?.seq ?? null

/** Where to start reading so the last week or so is available to look back on. */
export function historyStart(agentId: string, now: number): number {
  const visits = read(agentId)
  const old = visits.filter((visit) => now - visit.at > WEEK).at(-1)
  return old?.seq ?? 0
}

export function markSeen(agentId: string, seq: number, now: number) {
  const visits = read(agentId)
  const last = visits.at(-1)
  if (last && last.seq >= seq) return
  // One mark a day is enough to know where last week began.
  const kept = last && now - last.at < 24 * 3_600_000 && visits.length > 1 ? visits.slice(0, -1) : visits
  try {
    window.localStorage.setItem(keyFor(agentId), JSON.stringify([...kept, { seq, at: now }].slice(-20)))
  } catch {
    // Storage is full or blocked. The next visit simply offers the same moments again.
  }
}

const CARD = 'alter.world-card'

/** On a wide screen the card starts open. Someone who puts it away finds it that way again. */
export function cardHidden(): boolean {
  try {
    return window.localStorage.getItem(CARD) === 'hidden'
  } catch {
    return false
  }
}

export function keepCardHidden(hidden: boolean) {
  try {
    if (hidden) window.localStorage.setItem(CARD, 'hidden')
    else window.localStorage.removeItem(CARD)
  } catch {
    // Storage is blocked. The card simply starts open next time.
  }
}
