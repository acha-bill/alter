'use client'

import { useQuery } from '@tanstack/react-query'

export type Picture = { src: string; width: number; height: number }
export type Scenery = Partial<Picture> & { width: number; height: number; sizes?: Picture[] }
export type Point = { x: number; y: number }

/** One look of an avatar: the default one, or one of its accents. */
export type AvatarLook = {
  /** Head crop. */
  portrait?: Picture
  /** Full figure for static screens. */
  still?: Picture
  atlas?: Atlas
  /** For phones and distant characters. */
  atlasSmall?: Atlas
}
type Atlas = { image: string; data: string }
export type AvatarMotion = 'idle' | 'walk' | 'talk' | 'greet' | 'celebrate' | 'rest'

export type AvatarArt = AvatarLook & {
  animations?: Partial<Record<AvatarMotion, { frames: string[]; fps: number; loop: boolean }>>
  anchor?: Point
  accents?: Record<string, AvatarLook | undefined>
}

/** /art/manifest.json. Every key is optional, so screens must work before the art exists. */
export type ArtManifest = {
  version: number
  avatars?: Record<string, AvatarArt | undefined>
  world?: Scenery & {
    tiles?: unknown
    /** Positions are fractions of the picture, from 0 to 1. */
    districts?: Record<string, (Point & { label?: Point; entry?: string }) | undefined>
    nodes?: Record<string, Point | undefined>
    paths?: [string, string][]
  }
  scenes?: Record<string, Scenery | undefined>
  spots?: Record<string, Picture | undefined>
  icons?: Partial<Record<'192' | '512' | 'maskable' | 'apple', string>>
}

export function useArt() {
  return useQuery({
    queryKey: ['art'],
    staleTime: Infinity,
    queryFn: async ({ signal }): Promise<ArtManifest> => {
      const response = await fetch('/art/manifest.json', { signal })
      if (!response.ok) throw new Error(`art manifest returned ${response.status}`)
      return (await response.json()) as ArtManifest
    },
  })
}

/** Files for an avatar in the chosen accent. Anything the accent lacks comes from the default look. */
export function lookOf(art: ArtManifest | undefined, avatar: string, accent?: string | null): AvatarLook {
  const base = art?.avatars?.[avatar]
  return { ...base, ...(accent ? base?.accents?.[accent] : undefined) }
}

/** `src` and `srcSet` for a scene that comes in several sizes. */
export function sourcesOf(scenery: Scenery | undefined): { src: string; srcSet?: string; width: number; height: number } | null {
  if (!scenery) return null
  const sizes = [...(scenery.sizes ?? [])].sort((a, b) => a.width - b.width)
  const src = scenery.src ?? sizes.at(-1)?.src
  if (!src) return null
  return { src, srcSet: sizes.length > 1 ? sizes.map((size) => `${size.src} ${size.width}w`).join(', ') : undefined, width: scenery.width, height: scenery.height }
}
