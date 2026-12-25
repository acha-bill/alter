'use client'

import { useEffect, useState, type RefObject } from 'react'

/** A phone keyboard hides more than this. The browser's own bars hide less. */
const KEYBOARD = 120
/** Some apps shrink the whole page for the keyboard instead. No phone page is this short without one. */
const SHORT = 480

/**
 * True while a phone keyboard is open for a field inside the element. The element is then laid
 * over exactly the part of the page that is still visible. Phone browsers slide the keyboard
 * over the page without telling the layout, and only scroll far enough to show the cursor.
 */
export function useTypingFrame(ref: RefObject<HTMLElement | null>, on: boolean): boolean {
  const [typing, setTyping] = useState(false)
  useEffect(() => {
    const element = ref.current
    const view = window.visualViewport
    if (!on || !element || !view) return
    let open = false
    let timer: number | undefined
    const fit = () => {
      // Pinch zoom also shrinks the visual viewport, but must not rearrange the page.
      const height = Math.round(view.height * view.scale)
      const writing = element.contains(document.activeElement) && document.activeElement instanceof HTMLTextAreaElement
      const covered = document.documentElement.clientHeight - height > KEYBOARD
      const phone = window.matchMedia('(pointer: coarse) and (max-width: 1023.98px)').matches
      // Tapping Send takes the focus for a moment. Nothing may move under the finger then.
      open = phone && (covered ? open || writing : height < SHORT && writing)
      element.style.top = open ? `${view.scale === 1 ? view.offsetTop : 0}px` : ''
      element.style.height = open ? `${height}px` : ''
      setTyping(open)
    }
    const left = () => {
      window.clearTimeout(timer)
      timer = window.setTimeout(fit, 300)
    }
    fit()
    view.addEventListener('resize', fit)
    view.addEventListener('scroll', fit)
    element.addEventListener('focusin', fit)
    element.addEventListener('focusout', left)
    return () => {
      window.clearTimeout(timer)
      view.removeEventListener('resize', fit)
      view.removeEventListener('scroll', fit)
      element.removeEventListener('focusin', fit)
      element.removeEventListener('focusout', left)
      element.style.top = element.style.height = ''
      setTyping(false)
    }
  }, [ref, on])
  return typing
}
