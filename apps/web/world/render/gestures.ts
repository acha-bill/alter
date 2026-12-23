import type { Point } from '@/lib/art'

type Handlers = {
  /** A finger or button went down: stop whatever the camera was doing. */
  onHold: () => void
  onDrag: (dx: number, dy: number) => void
  /** Speed in pixels a second when the last finger lifts. */
  onRelease: (vx: number, vy: number) => void
  /** Two fingers: where their middle is now, how far it moved and how much they spread. */
  onPinch: (at: Point, dx: number, dy: number, factor: number) => void
  onZoom: (at: Point, factor: number) => void
  onTap: (at: Point) => void
  onDoubleTap: (at: Point) => void
}

const SLOP = 7
const DOUBLE = 280

/** Mouse, touch, pen, wheel and trackpad on one element. Returns the function that removes it all. */
export function listenForGestures(element: HTMLElement, handlers: Handlers): () => void {
  const pointers = new Map<number, Point>()
  let start: Point = { x: 0, y: 0 }
  let moved = false
  let trail: { x: number; y: number; at: number }[] = []
  let lastTap: (Point & { at: number }) | null = null
  let pending: ReturnType<typeof setTimeout> | undefined
  let box = element.getBoundingClientRect()

  const local = (event: { clientX: number; clientY: number }): Point => ({ x: event.clientX - box.left, y: event.clientY - box.top })
  const middle = () => {
    const [a, b] = [...pointers.values()]
    return { x: (a!.x + b!.x) / 2, y: (a!.y + b!.y) / 2, spread: Math.hypot(a!.x - b!.x, a!.y - b!.y) }
  }

  function down(event: PointerEvent) {
    if (event.pointerType === 'mouse' && event.button !== 0) return
    if (pointers.size === 0) {
      box = element.getBoundingClientRect()
      moved = false
      start = local(event)
      trail = []
    }
    if (pointers.size >= 2) return
    pointers.set(event.pointerId, local(event))
    if (pointers.size === 2) {
      moved = true
      capture()
    }
    handlers.onHold()
  }

  function capture() {
    for (const id of pointers.keys()) {
      try {
        element.setPointerCapture(id)
      } catch {
        // The pointer already left; its up event will follow.
      }
    }
  }

  function move(event: PointerEvent) {
    const last = pointers.get(event.pointerId)
    if (!last) return
    const now = local(event)
    if (pointers.size === 2) {
      const before = middle()
      pointers.set(event.pointerId, now)
      const after = middle()
      handlers.onPinch(after, after.x - before.x, after.y - before.y, before.spread > 0 ? after.spread / before.spread : 1)
      return
    }
    if (!moved) {
      if (Math.hypot(now.x - start.x, now.y - start.y) < SLOP) return
      moved = true
      // Taken only once it is a drag, so a tap still reaches the button under it.
      capture()
    }
    pointers.set(event.pointerId, now)
    handlers.onDrag(now.x - last.x, now.y - last.y)
    trail.push({ ...now, at: event.timeStamp })
    trail = trail.filter((point) => event.timeStamp - point.at < 90)
  }

  function up(event: PointerEvent) {
    if (!pointers.delete(event.pointerId)) return
    if (pointers.size > 0) {
      trail = []
      return
    }
    if (event.type === 'pointercancel') return handlers.onRelease(0, 0)
    if (moved) {
      const first = trail[0]
      const last = trail.at(-1)
      const seconds = first && last ? (last.at - first.at) / 1000 : 0
      const resting = !last || event.timeStamp - last.at > 60
      return handlers.onRelease(resting || !seconds ? 0 : (last.x - first!.x) / seconds, resting || !seconds ? 0 : (last.y - first!.y) / seconds)
    }
    handlers.onRelease(0, 0)
    // Labels are real buttons and handle their own click.
    if ((event.target as Element | null)?.closest('button')) return
    const at = local(event)
    if (lastTap && event.timeStamp - lastTap.at < DOUBLE && Math.hypot(at.x - lastTap.x, at.y - lastTap.y) < 30) {
      clearTimeout(pending)
      lastTap = null
      return handlers.onDoubleTap(at)
    }
    lastTap = { ...at, at: event.timeStamp }
    // Waits to be sure it is not the first half of a double tap.
    clearTimeout(pending)
    pending = setTimeout(() => handlers.onTap(at), DOUBLE)
  }

  /** The click that ends a drag must not press the button it ended on. */
  function click(event: MouseEvent) {
    if (!moved || event.detail === 0) return
    moved = false
    event.preventDefault()
    event.stopPropagation()
  }

  function wheel(event: WheelEvent) {
    event.preventDefault()
    box = element.getBoundingClientRect()
    const unit = event.deltaMode === 1 ? 18 : event.deltaMode === 2 ? 300 : 1
    const dx = event.deltaX * unit
    const dy = event.deltaY * unit
    // A sideways swipe on a trackpad moves the map. Everything else zooms, and pinching zooms faster.
    if (!event.ctrlKey && Math.abs(dx) > Math.abs(dy)) return handlers.onDrag(-dx, -dy)
    const amount = Math.max(-240, Math.min(240, dy)) * (event.ctrlKey ? 0.011 : 0.0021)
    handlers.onZoom(local(event), Math.exp(-amount))
  }

  element.addEventListener('pointerdown', down)
  element.addEventListener('pointermove', move)
  element.addEventListener('pointerup', up)
  element.addEventListener('pointercancel', up)
  element.addEventListener('click', click, true)
  element.addEventListener('wheel', wheel, { passive: false })
  return () => {
    clearTimeout(pending)
    element.removeEventListener('pointerdown', down)
    element.removeEventListener('pointermove', move)
    element.removeEventListener('pointerup', up)
    element.removeEventListener('pointercancel', up)
    element.removeEventListener('click', click, true)
    element.removeEventListener('wheel', wheel)
  }
}
