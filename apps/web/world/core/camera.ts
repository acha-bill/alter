import type { Point } from '@/lib/art'
import type { Rect } from './art'

/** `x` and `y` are the world point in the middle of the screen. `zoom` is CSS pixels per world pixel. */
export type Camera = Point & { zoom: number }
export type Insets = { top: number; right: number; bottom: number; left: number }
export type View = { width: number; height: number; insets: Insets }
export type Size = { width: number; height: number }

export const noInsets: Insets = { top: 0, right: 0, bottom: 0, left: 0 }
const clamp = (value: number, low: number, high: number) => Math.min(high, Math.max(low, value))

const safeWidth = (view: View) => Math.max(80, view.width - view.insets.left - view.insets.right)
const safeHeight = (view: View) => Math.max(80, view.height - view.insets.top - view.insets.bottom)

/** From the whole island in view to a character about a quarter of a phone tall. */
export function zoomLimits(view: View, world: Size, density = 1): { min: number; max: number } {
  const clear = Math.min(safeWidth(view) / world.width, safeHeight(view) / world.height)
  // On a very short screen the cards leave little room. The island may then run under them.
  const min = Math.max(clear, Math.min(view.width / world.width, view.height / world.height) * 0.92)
  return { min, max: Math.max(clamp(1.5 / density, 0.75, 1.25), min * 1.5) }
}

/** Close enough to read an agent's face, and filled with island rather than sea. */
export function openingZoom(view: View, world: Size, characterHeight: number, density = 1): number {
  const { min, max } = zoomLimits(view, world, density)
  const cover = Math.max(view.width / world.width, view.height / world.height)
  return clamp(Math.max(64 / characterHeight, cover * 1.12), min, max)
}

export const toScreen = (camera: Camera, view: View, point: Point): Point => ({
  x: (point.x - camera.x) * camera.zoom + view.width / 2,
  y: (point.y - camera.y) * camera.zoom + view.height / 2,
})

export const toWorld = (camera: Camera, view: View, point: Point): Point => ({
  x: (point.x - view.width / 2) / camera.zoom + camera.x,
  y: (point.y - view.height / 2) / camera.zoom + camera.y,
})

/** The part of the world on screen. */
export const visible = (camera: Camera, view: View): Rect => ({
  ...toWorld(camera, view, { x: 0, y: 0 }),
  width: view.width / camera.zoom,
  height: view.height / camera.zoom,
})

/** Sea that can be seen past the island's picture, in CSS pixels. */
const SHORE = 48

/** Range the middle of the screen may move in along one axis. */
function range(size: number, screen: number, before: number, after: number, zoom: number): [number, number] {
  // The whole island fits: keep it centred in the part of the screen nothing covers.
  if (size * zoom <= screen - before - after + 1) {
    const middle = size / 2 + (after - before) / 2 / zoom
    return [middle, middle]
  }
  const half = screen / 2 / zoom
  const low = half - (before + SHORE) / zoom
  const high = size - half + (after + SHORE) / zoom
  return [low, high]
}

export function clampCamera(camera: Camera, view: View, world: Size, density = 1): Camera {
  const { min, max } = zoomLimits(view, world, density)
  const zoom = clamp(camera.zoom, min, max)
  const [left, right] = range(world.width, view.width, view.insets.left, view.insets.right, zoom)
  const [top, bottom] = range(world.height, view.height, view.insets.top, view.insets.bottom, zoom)
  return { x: clamp(camera.x, left, right), y: clamp(camera.y, top, bottom), zoom }
}

/** Moves the picture with the finger. */
export const panBy = (camera: Camera, dx: number, dy: number): Camera => ({ ...camera, x: camera.x - dx / camera.zoom, y: camera.y - dy / camera.zoom })

/** Changes the zoom while the world point under `at` stays under it. */
export function zoomAt(camera: Camera, view: View, at: Point, zoom: number): Camera {
  const anchor = toWorld(camera, view, at)
  return { x: anchor.x - (at.x - view.width / 2) / zoom, y: anchor.y - (at.y - view.height / 2) / zoom, zoom }
}

/** Camera that puts `point` in the middle of the uncovered part of the screen. */
export function lookingAt(point: Point, zoom: number, view: View): Camera {
  return {
    x: point.x + (view.insets.right - view.insets.left) / 2 / zoom,
    y: point.y + (view.insets.bottom - view.insets.top) / 2 / zoom,
    zoom,
  }
}

/** Frame-rate independent glide. `time` is roughly how many seconds it takes to get two thirds there. */
export function glide(camera: Camera, target: Camera, dt: number, time = 0.22): Camera {
  const t = 1 - Math.exp(-dt / time)
  const zoom = camera.zoom * Math.pow(target.zoom / camera.zoom, t)
  const next = { x: camera.x + (target.x - camera.x) * t, y: camera.y + (target.y - camera.y) * t, zoom }
  return isNear(next, target) ? { ...target } : next
}

export const isNear = (a: Camera, b: Camera) => Math.hypot(a.x - b.x, a.y - b.y) * b.zoom < 0.3 && Math.abs(a.zoom / b.zoom - 1) < 0.001

/** Speed left after `dt` seconds of coasting, in the same unit it came in. */
export const coast = (speed: number, dt: number) => (Math.abs(speed) < 12 ? 0 : speed * Math.exp(-dt / 0.32))
