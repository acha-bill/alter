'use client'

import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { Avatar, cx } from '@/components'
import { lookOf, useArt, type AvatarMotion } from '@/lib/art'

type Frame = { frame: { x: number; y: number; w: number; h: number }; spriteSourceSize: { x: number; y: number }; sourceSize: { w: number; h: number }; anchor?: { x: number; y: number } }
type Sheet = { image: HTMLImageElement; frames: Record<string, Frame> }

const calm = '(prefers-reduced-motion: reduce)'
function subscribeCalm(notify: () => void) {
  const query = window.matchMedia?.(calm)
  query?.addEventListener('change', notify)
  return () => query?.removeEventListener('change', notify)
}
export const useCalm = () => useSyncExternalStore(subscribeCalm, () => window.matchMedia?.(calm).matches ?? true, () => true)

async function loadSheet({ image: src, data }: { image: string; data: string }, signal: AbortSignal): Promise<Sheet> {
  const response = await fetch(data, { signal })
  if (!response.ok) throw new Error(`atlas returned ${response.status}`)
  const { frames } = (await response.json()) as { frames: Record<string, Frame> }
  const image = new Image()
  image.src = src
  await image.decode()
  return { image, frames }
}

type Props = {
  avatar: string
  accent?: string | null
  motion?: AvatarMotion
  /** Height of the tallest figure, in pixels. Shorter ones stand on the same line. */
  size: number
  alt?: string
  className?: string
}

/**
 * The agent, alive: blinking, talking, waving or resting. It stands still when the
 * member prefers less motion, and falls back to the still picture while frames load.
 */
export function Puppet({ avatar, accent, motion = 'idle', size, alt = '', className }: Props) {
  const { data: art } = useArt()
  const still = useCalm()
  const look = lookOf(art, avatar, accent)
  const sharp = size * (typeof window === 'undefined' ? 1 : Math.min(window.devicePixelRatio || 1, 2)) > 330
  const files = (sharp ? look.atlas : look.atlasSmall) ?? look.atlas ?? look.atlasSmall
  const { data: sheet } = useQuery({
    queryKey: ['art', 'atlas', files?.image],
    enabled: Boolean(files),
    staleTime: Infinity,
    gcTime: 60_000,
    queryFn: ({ signal }) => loadSheet(files!, signal),
  })
  const canvas = useRef<HTMLCanvasElement>(null)
  const clip = art?.avatars?.[avatar]?.animations?.[motion] ?? art?.avatars?.[avatar]?.animations?.idle
  // The tallest character fills 84% of a frame.
  const side = Math.round(size / 0.84)
  const ready = Boolean(sheet && clip?.frames.length)

  useEffect(() => {
    const element = canvas.current
    const context = element?.getContext('2d')
    if (!element || !context || !sheet || !clip) return
    const density = Math.min(window.devicePixelRatio || 1, 2)
    element.width = element.height = Math.round(side * density)
    let shown = ''
    let request = 0
    const start = performance.now()
    const draw = (now: number) => {
      const index = still ? 0 : Math.floor(((now - start) / 1000) * clip.fps)
      const name = clip.frames[clip.loop ? index % clip.frames.length : Math.min(index, clip.frames.length - 1)]!
      const frame = sheet.frames[name]
      if (frame && name !== shown) {
        shown = name
        const scale = element.width / frame.sourceSize.w
        // Feet stand on the bottom edge, whatever empty space the frame has under them.
        const drop = (1 - (frame.anchor?.y ?? 1)) * frame.sourceSize.h
        context.clearRect(0, 0, element.width, element.height)
        context.imageSmoothingQuality = 'high'
        const { x, y, w, h } = frame.frame
        context.drawImage(sheet.image, x, y, w, h, frame.spriteSourceSize.x * scale, (frame.spriteSourceSize.y + drop) * scale, w * scale, h * scale)
      }
      if (!still) request = requestAnimationFrame(draw)
    }
    draw(start)
    return () => cancelAnimationFrame(request)
  }, [sheet, clip, side, still])

  return (
    <span className={cx('relative inline-flex items-end justify-center', className)} style={{ height: size, width: Math.round(size * 0.9) }}>
      <span aria-hidden="true" className="absolute -bottom-[3%] left-1/2 h-[9%] w-[62%] -translate-x-1/2 rounded-[50%] bg-ink/25 blur-[5px]" />
      {ready ? (
        <canvas
          ref={canvas}
          role={alt ? 'img' : undefined}
          aria-label={alt || undefined}
          aria-hidden={alt ? undefined : true}
          style={{ width: side, height: side }}
          className={cx('pointer-events-none absolute bottom-0 left-1/2 max-w-none -translate-x-1/2')}
        />
      ) : (
        <Avatar avatar={avatar} accent={accent} size={size} alt={alt} className="relative" />
      )}
    </span>
  )
}

/** Plays `motion` for a moment whenever `cue` changes, then returns to `rest`. */
export function useMoment(cue: unknown, motion: AvatarMotion, ms: number, rest: AvatarMotion = 'idle'): AvatarMotion {
  const [playing, setPlaying] = useState<{ cue: unknown; on: boolean }>({ cue, on: true })
  if (playing.cue !== cue) setPlaying({ cue, on: true })
  useEffect(() => {
    const timer = setTimeout(() => setPlaying({ cue, on: false }), ms)
    return () => clearTimeout(timer)
  }, [cue, ms])
  return playing.on ? motion : rest
}
