'use client'

import { useState } from 'react'
import { lookOf, useArt } from '@/lib/art'
import { cx } from './cx'

type Props = {
  /** Avatar id from the catalog. */
  avatar?: string
  /** Accent id from the catalog. An unknown one shows the default look. */
  accent?: string | null
  /** `portrait` is the round head crop for lists and headers. `full` is the whole figure. */
  crop?: 'full' | 'portrait'
  /** Side of the square the figure fits in, in pixels. Figures stand on its bottom edge. */
  size?: number
  /** Leave empty when the agent's name is written next to it. */
  alt?: string
  className?: string
  priority?: boolean
}

/** Any agent on any static screen. Shows a drawn figure while art loads or if it is missing. */
export function Avatar({ avatar = 'moss', accent, crop = 'full', size = 96, alt = '', className, priority }: Props) {
  const { data, isPending } = useArt()
  const [failed, setFailed] = useState<string>()
  const look = lookOf(data, avatar, accent)
  const picture = crop === 'portrait' ? (look.portrait ?? look.still) : (look.still ?? look.portrait)
  const usable = picture && picture.src !== failed ? picture : undefined
  // Exact pixels, so nothing moves when the picture arrives.
  const scale = usable && crop === 'full' ? size / Math.max(usable.width, usable.height) : 0
  return (
    <span
      style={{ height: size, width: crop === 'portrait' ? size : undefined }}
      className={cx('inline-flex shrink-0 items-end justify-center', crop === 'portrait' ? 'overflow-hidden rounded-full bg-moss-100 ring-2 ring-paper' : 'origin-bottom animate-breathe', className)}
    >
      {usable ? (
        <img
          src={usable.src}
          width={scale ? Math.round(usable.width * scale) : size}
          height={scale ? Math.round(usable.height * scale) : size}
          alt={alt}
          draggable={false}
          fetchPriority={priority ? 'high' : undefined}
          onError={() => setFailed(usable.src)}
          style={scale ? { width: Math.round(usable.width * scale), height: Math.round(usable.height * scale) } : undefined}
          className={cx('max-w-none', crop === 'portrait' && 'size-full object-cover')}
        />
      ) : (
        // Holds the space without flashing a different figure for a few milliseconds.
        <span className={cx('h-full transition-opacity duration-300', isPending && 'opacity-0')}><Drawn alt={alt} /></span>
      )}
    </span>
  )
}

function Drawn({ alt }: { alt: string }) {
  return (
    <svg viewBox="0 0 120 150" className="h-full w-auto" role={alt ? 'img' : undefined} aria-label={alt || undefined} aria-hidden={alt ? undefined : true}>
      <ellipse cx="60" cy="144" rx="38" ry="5" fill="#222b1c" opacity=".14" />
      <path d="M38 40C14 38 5 62 9 88c16-3 28-16 31-36Zm44 0c24-2 33 22 29 48-16-3-28-16-31-36Z" fill="#8ba066" />
      <path d="M60 22c-3-8 0-15 9-18 1 9-2 15-9 18Zm0 0c-1-6-5-10-12-11 0 7 4 11 12 11Z" fill="#8ba066" />
      <path d="M60 20c18 0 27 12 27 29 0 10 13 24 13 49 0 27-16 41-40 41s-40-14-40-41c0-25 13-39 13-49 0-17 9-29 27-29Z" fill="#6b8049" />
      <path d="M60 56c10 0 14 8 15 14 6 8 10 17 10 29 0 20-10 31-25 31s-25-11-25-31c0-12 4-21 10-29 1-6 5-14 15-14Z" fill="#f8efdc" />
      <path d="m82 62 6 6-44 40-7-6Z" fill="#b05a3e" />
      <rect x="20" y="98" width="29" height="26" rx="8" fill="#b05a3e" />
      <rect x="23" y="101" width="23" height="20" rx="6" fill="none" stroke="#f8efdc" strokeDasharray="3 2.4" opacity=".6" />
      <circle cx="49" cy="47" r="4" fill="#222b1c" />
      <circle cx="71" cy="47" r="4" fill="#222b1c" />
      <path d="M55 61c3 3 7 3 10 0" fill="none" stroke="#222b1c" strokeWidth="2.4" strokeLinecap="round" />
    </svg>
  )
}
