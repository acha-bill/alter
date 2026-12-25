import { useSyncExternalStore } from 'react'

export const linkUrl = (code: string) => `${window.location.origin}/meet/${code}`

const phone = () => typeof navigator.share === 'function' && window.matchMedia('(pointer: coarse)').matches
const never = () => () => {}

/** Phones have a share menu. Everywhere else the link is copied. */
export const useShareMenu = () => useSyncExternalStore(never, phone, () => false)

/** `shown` means neither worked, so the member copies the link from the page. */
export async function handOver(code: string): Promise<'shared' | 'copied' | 'cancelled' | 'shown'> {
  const url = linkUrl(code)
  if (phone()) {
    try {
      await navigator.share({ title: 'Say Hi For Me', text: 'Let your agent talk to mine on Say Hi For Me.', url })
      return 'shared'
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') return 'cancelled'
    }
  }
  try {
    await navigator.clipboard.writeText(url)
    return 'copied'
  } catch {
    return 'shown'
  }
}

const APPS = /FBAN|FBAV|FB_IAB|Instagram|Line\/|MicroMessenger|Snapchat|TikTok|musical_ly|Bytedance|LinkedInApp|Pinterest|Twitter|; wv\)/i
export const isInsideApp = (agent: string) => APPS.test(agent)

/** Google refuses to sign anyone in from the small browser inside another app. */
export const useInsideApp = () => useSyncExternalStore(never, () => isInsideApp(navigator.userAgent), () => false)
