import type { Point } from '@/lib/art'
import type { Rect } from './art'

/** `x` and `y` are the screen point the label belongs to; it sits just above it. */
export type LabelBox = Point & { id: string; width: number; height: number; priority: number }
/** `clear` is false for a dot that would sit on top of a label that is shown. */
export type Placed = Point & { id: string; slot: number; shown: boolean; clear: boolean }

const GAP = 5
/** Places to try, in label widths and heights away from the usual spot. */
const SLOTS: readonly (readonly [number, number])[] = [[0, 0], [0, 0.6], [0, -0.7], [-0.35, 0], [0.35, 0], [0, 1.25], [-0.4, 0.7], [0.4, 0.7], [-0.4, -0.7], [0.4, -0.7], [0, -1.4], [-0.8, 0], [0.8, 0]]

const overlap = (a: Rect, b: Rect) => a.x < b.x + b.width + GAP && b.x < a.x + a.width + GAP && a.y < b.y + b.height + GAP && b.y < a.y + a.height + GAP

/**
 * Places labels in order of priority. One that would cover another tries nearby spots
 * and otherwise shrinks to a dot (`shown: false`). A label keeps its last spot while it
 * still fits, so nothing flickers as the map moves.
 */
export function layoutLabels(labels: readonly LabelBox[], obstacles: readonly Rect[], bounds: Rect, previous?: ReadonlyMap<string, Placed>): Map<string, Placed> {
  const taken: Rect[] = [...obstacles]
  const result = new Map<string, Placed>()
  for (const label of [...labels].sort((a, b) => b.priority - a.priority)) {
    const last = previous?.get(label.id)
    const order = SLOTS.map((_, slot) => slot)
    if (last?.shown && last.slot > 0) order.unshift(last.slot)
    let placed: Placed | undefined
    // Off-screen labels stay on their building; there is nothing to avoid out there.
    const outside = label.x < bounds.x - 40 || label.x > bounds.x + bounds.width + 40 || label.y < bounds.y - 40 || label.y > bounds.y + bounds.height + 80
    for (const slot of outside ? [0] : order) {
      const [dx, dy] = SLOTS[slot]!
      const half = label.width / 2 + 4
      let x = label.x + dx * label.width
      let y = label.y + dy * label.height
      // A building at the edge keeps its whole name on screen.
      if (label.x >= bounds.x && label.x <= bounds.x + bounds.width) x = Math.max(bounds.x + half, Math.min(bounds.x + bounds.width - half, x))
      if (label.y >= bounds.y && label.y <= bounds.y + bounds.height) y = Math.max(bounds.y + label.height + 4, y)
      const box = { x: x - label.width / 2, y: y - label.height, width: label.width, height: label.height }
      if (!outside && taken.some((other) => overlap(box, other))) continue
      placed = { id: label.id, x, y, slot, shown: true, clear: true }
      if (!outside) taken.push(box)
      break
    }
    result.set(label.id, placed ?? { id: label.id, x: label.x, y: label.y, slot: 0, shown: false, clear: true })
  }
  for (const label of result.values()) {
    if (!label.shown) label.clear = !taken.some((other) => overlap(other, { x: label.x - 7, y: label.y - 14, width: 14, height: 14 }))
  }
  return result
}
