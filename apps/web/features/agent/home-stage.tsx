'use client'

import { useEffect, useRef, useState, type ReactNode } from 'react'
import { at, cx, Scene } from '@/components'
import type { AvatarMotion } from '@/lib/art'
import { Puppet } from './puppet'

type Props = {
  avatar: string
  accent?: string | null
  motion?: AvatarMotion
  /** Read out in place of the picture. */
  alt: string
  /** Share of the stage's height the agent fills. */
  scale?: number
  /** The side it stands on when the stage is wide and low, to leave room for what it says. */
  aside?: 'left' | 'right'
  className?: string
  /** Laid over the room, for example what the agent is saying. */
  children?: ReactNode
}

/** The agent at home, standing on its rug. Fills its parent, which must be positioned. */
export function HomeStage({ avatar, accent, motion, alt, scale = 0.62, aside, className, children }: Props) {
  const box = useRef<HTMLDivElement>(null)
  const [size, setSize] = useState({ width: 0, height: 0 })
  useEffect(() => {
    const element = box.current
    if (!element || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(([entry]) => setSize({ width: Math.round(entry!.contentRect.width), height: Math.round(entry!.contentRect.height) }))
    observer.observe(element)
    return () => observer.disconnect()
  }, [])
  const tall = size.height > size.width * 1.15
  const figure = Math.round(Math.min(size.height * scale, size.width * (aside && !tall ? 0.4 : 0.62), 520))
  return (
    <div ref={box} className={cx('absolute inset-0 overflow-hidden bg-[#e9c9a0]', className)}>
      {figure > 0 && (
        <Scene scene={tall ? 'homePortrait' : 'home'} focus={{ x: 0.52, y: tall ? 0.66 : 0.72 }} sizes="(min-width: 1024px) 50vw, 100vw" priority className="bg-transparent">
          <div style={at(aside && !tall ? { left: 0.23, right: 0.81 }[aside] : 0.52, tall ? 0.79 : 0.84)} className="-translate-x-1/2 -translate-y-full">
            <Puppet avatar={avatar} accent={accent} motion={motion} size={figure} alt={alt} />
          </div>
        </Scene>
      )}
      {children}
    </div>
  )
}
