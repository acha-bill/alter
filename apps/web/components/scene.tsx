'use client'

import type { ReactNode } from 'react'
import { sourcesOf, useArt } from '@/lib/art'
import { cx } from './cx'

type Props = {
  /** A name from `scenes` in the art manifest, or `world` for the island map. */
  scene: string
  /** The point of the painting to keep in the middle, from 0 to 1. A CSS `var()` can differ by breakpoint. */
  focus?: { x: number | string; y: number | string }
  zoom?: number | string
  /** Rough share of the window this covers, for picking an image size. */
  sizes?: string
  priority?: boolean
  className?: string
  /** Placed on the painting. Position with `at()`, so they stay on the same spot at any crop. */
  children?: ReactNode
}

/**
 * A painting that covers its positioned parent, like `object-fit: cover`, with children
 * that move with it. Shows open water until it loads. The painting itself is decorative.
 */
export function Scene({ scene, focus = { x: 0.5, y: 0.5 }, zoom = 1, sizes = '100vw', priority, className, children }: Props) {
  const { data } = useArt()
  const picture = sourcesOf(scene === 'world' ? data?.world : data?.scenes?.[scene])
  const ratio = picture ? picture.width / picture.height : 1
  const width = `(max(100cqw, ${100 * ratio}cqh) * ${zoom})`
  const height = `(max(${100 / ratio}cqw, 100cqh) * ${zoom})`
  return (
    <div className={cx('absolute inset-0 overflow-hidden bg-sea-300 [container-type:size]', className)}>
      {picture && (
        <div
          className="absolute"
          style={{
            width: `calc${width}`,
            height: `calc${height}`,
            left: `clamp(100cqw - ${width}, 50cqw - ${focus.x} * ${width}, 0px)`,
            top: `clamp(100cqh - ${height}, 50cqh - ${focus.y} * ${height}, 0px)`,
          }}
        >
          <img {...picture} sizes={sizes} alt="" loading={priority ? 'eager' : 'lazy'} fetchPriority={priority ? 'high' : undefined} className="size-full" />
          {children}
        </div>
      )}
    </div>
  )
}

/** Small painting for an empty or failed state, from `spots` in the art manifest. */
export function useSpot(name: string | undefined) {
  const { data } = useArt()
  return name ? data?.spots?.[name] : undefined
}
