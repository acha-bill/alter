'use client'

import { useEffect, useState, type RefObject } from 'react'

/** Below this the phone keyboard is open, and anything optional makes room for the messages. */
const SHORT = 520

/**
 * Fits an element between its top edge and the bottom of what is really visible. Phone
 * browsers slide the keyboard over the page without telling the layout, so CSS units
 * alone would leave the message field underneath it.
 */
export function useFrame(ref: RefObject<HTMLElement | null>): { short: boolean } {
  const [short, setShort] = useState(false)
  useEffect(() => {
    const element = ref.current
    const view = window.visualViewport
    if (!element || !view) return
    const fit = () => {
      // Pinch zoom also shrinks the visual viewport, but must not rearrange the page.
      const height = Math.round(view.height * view.scale) - element.offsetTop
      element.style.height = `${height}px`
      element.style.transform = view.offsetTop > 0 && view.scale === 1 ? `translateY(${view.offsetTop}px)` : ''
      setShort(height < SHORT)
    }
    fit()
    view.addEventListener('resize', fit)
    view.addEventListener('scroll', fit)
    // The offline bar above moves the top edge.
    const above = new ResizeObserver(fit)
    const bar = document.getElementById('content')?.previousElementSibling
    if (bar) above.observe(bar)
    return () => {
      view.removeEventListener('resize', fit)
      view.removeEventListener('scroll', fit)
      above.disconnect()
    }
  }, [ref])
  return { short }
}
