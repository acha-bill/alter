import type { Point } from '@/lib/art'
import type { Rect } from './art'

/** `x` and `y` are the screen point the label belongs to; it sits just above it. */
export type LabelBox = Point & { id: string; width: number; height: number; priority: number }
/** `clear` is false for a dot that would sit on top of a label that is shown. */
export type Placed = Point & { id: string; slot: number; shown: boolean; clear: boolean }

const GAP = 5
/** Places to try, in label widths and heights away from the usual spot. */
const SLOTS: readonly (readonly [number, number])[] = [[0, 0], [-0.14, 0], [0.14, 0], [-0.24, 0], [0.24, 0], [0, 0.6], [0, -0.7], [-0.35, 0], [0.35, 0], [0, 1.25], [-0.4, 0.7], [0.4, 0.7], [-0.4, -0.7], [0.4, -0.7], [0, -1.4], [-0.8, 0], [0.8, 0]]

const overlap = (a: Rect, b: Rect) => a.x < b.x + b.width + GAP && b.x < a.x + a.width + GAP && a.y < b.y + b.height + GAP && b.y < a.y + a.height + GAP

/**
 * Places labels in order of priority. One that would cover another tries nearby spots
 * and otherwise shrinks to a dot (`shown: false`). A label keeps its last spot while it
 * still fits, so nothing flickers as the map moves.
 */
export function layoutLabels(labels: readonly LabelBox[], obstacles: readonly Rect[], bounds: Rect, previous?: ReadonlyMap<string, Placed>, faces: readonly Rect[] = []): Map<string, Placed> {
  const taken: Rect[] = [...obstacles]
  const result = new Map<string, Placed>()
  for (const label of [...labels].sort((a, b) => b.priority - a.priority)) {
    const last = previous?.get(label.id)
    const order = SLOTS.map((_, slot) => slot)
    if (last?.shown && last.slot > 0) order.unshift(last.slot)
    let placed: Placed | undefined
    // Hide off-screen names at the edge instead of letting a partial label
    // sit under navigation. The button stays available to keyboard users.
    if (label.x < bounds.x || label.x > bounds.x + bounds.width || label.y < bounds.y ||
        label.y > bounds.y + bounds.height || label.width + 8 > bounds.width || label.height + 8 > bounds.height) {
      result.set(label.id, { id: label.id, x: label.x, y: label.y, slot: 0, shown: false, clear: false })
      continue
    }
    let best = Infinity
    for (const slot of order) {
      const [dx, dy] = SLOTS[slot]!
      const half = label.width / 2 + 4
      const x = Math.max(bounds.x + half, Math.min(bounds.x + bounds.width - half, label.x + dx * label.width))
      const y = Math.max(bounds.y + label.height + 4, Math.min(bounds.y + bounds.height - 4, label.y + dy * label.height))
      const box = { x: x - label.width / 2, y: y - label.height, width: label.width, height: label.height }
      if (taken.some((other) => overlap(box, other))) continue
      // Keep the neighbourhood accessible even on a packed island. Prefer
      // the nearest free slot that obscures the fewest faces.
      if (placed && (Math.abs(dx) > 0.4 || Math.abs(dy) > 0.7)) continue
      const covered = faces.reduce((n, face) => n + Number(overlap(box, face)), 0)
      if (covered >= best) continue
      best = covered
      placed = { id: label.id, x, y, slot, shown: true, clear: true }
      if (!covered) break
    }
    if (placed) taken.push({ x: placed.x - label.width / 2, y: placed.y - label.height, width: label.width, height: label.height })
    result.set(label.id, placed ?? { id: label.id, x: label.x, y: label.y, slot: 0, shown: false, clear: true })
  }
  for (const label of result.values()) {
    if (!label.shown && label.clear) label.clear = !taken.some((other) => overlap(other, { x: label.x - 7, y: label.y - 14, width: 14, height: 14 }))
  }
  return result
}
