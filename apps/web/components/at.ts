import type { CSSProperties } from 'react'

/** Style that puts an element's origin on a point of the painting it is inside of, from 0 to 1. */
export const at = (x: number, y: number): CSSProperties => ({ position: 'absolute', left: `${x * 100}%`, top: `${y * 100}%` })
