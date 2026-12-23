'use client'

import { useEffect, useRef, useState, type ReactNode } from 'react'
import { cx, Scene } from '@/components'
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

/** The room can crop to fill. Reserve a separate slot for the whole sprite,
 * beside the status card on phones and above it on larger screens. */
export function HomeStage({ avatar, accent, motion, alt, scale = 0.62, aside, className, children }: Props) {
  const slot = useRef<HTMLDivElement>(null)
  const [figure, setFigure] = useState(0)
  const [portrait, setPortrait] = useState(false)
  useEffect(() => {
    const element = slot.current
    if (!element) return
    const observer = new ResizeObserver(([entry]) => {
      const { width, height } = entry!.contentRect
      const stage = element.parentElement
      setPortrait(Boolean(stage && stage.clientHeight > stage.clientWidth * 1.15))
      // Leave the 16% margin the atlas reserves for movement.
      setFigure(Math.floor(Math.min(height * scale, width * 0.84, height * 0.84, 520)))
    })
    observer.observe(element)
    return () => observer.disconnect()
  }, [scale])
  return (
    <div className={cx('absolute inset-0 flex flex-col overflow-hidden bg-[#e9c9a0]', className)}>
      {figure > 0 && <Scene scene={portrait ? 'homePortrait' : 'home'} focus={{ x: 0.52, y: portrait ? 0.66 : 0.72 }} sizes="(min-width: 1024px) 50vw, 100vw" priority className="bg-transparent" />}
      <div ref={slot} className={cx('relative flex min-h-0 flex-1 items-end justify-center pb-3 lg:pb-5', aside && 'max-lg:w-[36%]', aside === 'right' && 'max-lg:ml-auto')}>
        {figure > 0 && <Puppet avatar={avatar} accent={accent} motion={motion} size={figure} alt={alt} />}
      </div>
      {children}
    </div>
  )
}
