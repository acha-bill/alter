'use client'

import { createContext, useCallback, useContext, useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { Avatar } from './avatar'
import { Button } from './button'
import { cx } from './cx'
import { Icon, type IconName } from './icons'
import { useSpot } from './scene'

type ToastInput = { message: ReactNode; tone?: 'done' | 'problem'; action?: { label: string; onClick: () => void } }
type ToastItem = ToastInput & { id: number }

const ToastContext = createContext<((toast: ToastInput) => void) | null>(null)

/** Confirms something that already happened. Never the only place an error or a decision appears. */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([])
  const count = useRef(0)
  const dismiss = useCallback((id: number) => setToasts((all) => all.filter((toast) => toast.id !== id)), [])
  const show = useCallback((toast: ToastInput) => {
    const id = ++count.current
    setToasts((all) => [...all.slice(-2), { ...toast, id }])
  }, [])
  return (
    <ToastContext.Provider value={show}>
      {children}
      {/* Main actions sit at the bottom of most screens, so a confirmation there would cover them. */}
      <div role="status" className="pointer-events-none fixed inset-x-0 top-[max(0.75rem,env(safe-area-inset-top))] z-50 flex flex-col items-center gap-2 px-4 lg:top-5">
        {toasts.map((toast) => <ToastCard key={toast.id} toast={toast} onDismiss={dismiss} />)}
      </div>
    </ToastContext.Provider>
  )
}

function ToastCard({ toast, onDismiss }: { toast: ToastItem; onDismiss: (id: number) => void }) {
  const [held, setHeld] = useState(false)
  useEffect(() => {
    if (held) return
    const timer = setTimeout(() => onDismiss(toast.id), toast.action ? 9000 : 5500)
    return () => clearTimeout(timer)
  }, [held, onDismiss, toast])
  return (
    <div
      onPointerEnter={() => setHeld(true)}
      onPointerLeave={() => setHeld(false)}
      onFocus={() => setHeld(true)}
      onBlur={() => setHeld(false)}
      className="on-dark pointer-events-auto flex max-w-md animate-pop items-center gap-2 rounded-lg bg-moss-900 py-1 pr-1 pl-4 text-[0.9375rem] text-paper shadow-lift sm:gap-3 sm:py-2 sm:pr-2 sm:text-base"
    >
      <Icon name={toast.tone === 'problem' ? 'alert' : 'check'} size={20} className={cx('shrink-0', toast.tone === 'problem' ? 'text-clay-200' : 'text-moss-200')} />
      <span className="min-w-0 py-1.5 leading-snug">{toast.message}</span>
      {toast.action && (
        <button type="button" className="min-h-11 shrink-0 rounded-full px-3 font-bold text-ochre-400 hover:bg-white/10" onClick={() => { toast.action?.onClick(); onDismiss(toast.id) }}>
          {toast.action.label}
        </button>
      )}
      <button type="button" aria-label="Dismiss" className="grid size-11 shrink-0 place-items-center rounded-full hover:bg-white/10" onClick={() => onDismiss(toast.id)}>
        <Icon name="close" size={18} />
      </button>
    </div>
  )
}

export function useToast() {
  const show = useContext(ToastContext)
  if (!show) throw new Error('useToast needs ToastProvider')
  return show
}

const banners = {
  info: { icon: 'info', look: 'bg-sea-100 text-sea-900' },
  success: { icon: 'check', look: 'bg-moss-100 text-moss-800' },
  warning: { icon: 'alert', look: 'bg-ochre-100 text-[#573a05]' },
  problem: { icon: 'alert', look: 'bg-clay-100 text-clay-700' },
} as const

/** Stays on the page. `problem` is announced at once. */
export function Banner({ tone = 'info', title, children, action, className }: { tone?: keyof typeof banners; title?: ReactNode; children?: ReactNode; action?: ReactNode; className?: string }) {
  const { icon, look } = banners[tone]
  return (
    <div role={tone === 'problem' ? 'alert' : 'status'} className={cx('flex gap-3 rounded-lg px-4 py-3.5', look, className)}>
      <Icon name={icon as IconName} size={22} className="mt-0.5 shrink-0" />
      <div className="min-w-0 flex-1 leading-snug">
        {title && <p className="font-bold">{title}</p>}
        {children && <div className={cx(title && 'mt-0.5')}>{children}</div>}
        {action && <div className="mt-3">{action}</div>}
      </div>
    </div>
  )
}

type Figure = {
  avatar?: string
  accent?: string | null
  /** A painting from `spots` in the art manifest, shown instead of the avatar. */
  spot?: 'no-discoveries' | 'no-chats' | 'offline'
}

function State({ avatar, accent, spot, title, children, action, className }: Figure & { title: ReactNode; children?: ReactNode; action?: ReactNode; className?: string }) {
  const painting = useSpot(spot)
  return (
    <div className={cx('mx-auto flex max-w-md flex-col items-center px-4 py-10 text-center', className)}>
      {painting ? <img {...painting} alt="" className="size-52 object-contain" /> : <Avatar avatar={avatar} accent={accent} size={148} />}
      <h2 className="display mt-5 text-[1.75rem]">{title}</h2>
      {children && <div className="mt-3 text-bark">{children}</div>}
      {action && <div className="mt-6">{action}</div>}
    </div>
  )
}

/** Nothing here yet: say why it is empty, and what will fill it. Pass the member's own avatar where it is known. */
export function EmptyState(props: Figure & { title: ReactNode; children?: ReactNode; action?: ReactNode; className?: string }) {
  return <State {...props} />
}

/** Something failed to load. Pass the thrown error and a retry. */
export function ErrorState({ error, onRetry, title, className }: { error?: unknown; onRetry?: () => void; title?: ReactNode; className?: string }) {
  const offline = isApiError(error) && error.offline
  return (
    <div role="alert">
      <State
        spot={offline ? 'offline' : undefined}
        className={className}
        title={title ?? (offline ? 'You seem to be offline' : 'This did not load')}
        action={onRetry && <Button variant="secondary" onClick={onRetry}>Try again</Button>}
      >
        {errorMessage(error)}
      </State>
    </div>
  )
}

/** Match the shape of what is loading. Wrap a group in `Loading` so it is announced once. */
export function Skeleton({ className }: { className?: string }) {
  return <span aria-hidden="true" className={cx('block animate-shimmer rounded-md bg-sand/55', className)} />
}

export function Loading({ label = 'Loading', children, className }: { label?: string; children?: ReactNode; className?: string }) {
  return (
    <div role="status" className={className}>
      <span className="sr-only">{label}</span>
      {children ?? <span aria-hidden="true" className="mx-auto block size-8 animate-spin rounded-full border-3 border-moss-600 border-r-transparent" />}
    </div>
  )
}

function subscribeOnline(notify: () => void) {
  window.addEventListener('online', notify)
  window.addEventListener('offline', notify)
  return () => {
    window.removeEventListener('online', notify)
    window.removeEventListener('offline', notify)
  }
}

export const useOnline = () => useSyncExternalStore(subscribeOnline, () => navigator.onLine, () => true)

export function OfflineBar() {
  const online = useOnline()
  return (
    <div role="status">
      {!online && (
        <p className="safe-top flex items-center justify-center gap-2 bg-ink px-4 pb-2.5 text-center text-[0.9375rem] leading-snug font-bold text-paper">
          <Icon name="offline" size={19} className="shrink-0" />
          You are offline. What you see may be out of date, and changes will not save.
        </p>
      )}
    </div>
  )
}

/** Required beside the name of every synthetic member, on every surface. */
export function TestMemberBadge({ className }: { className?: string }) {
  return (
    <span className={cx('inline-flex items-center gap-1 rounded-full border-1.5 border-dashed border-ochre-700 bg-ochre-100 px-2.5 py-0.5 text-[0.8125rem] leading-tight font-bold text-ochre-700', className)}>
      Test member
      <span className="sr-only">, not a real person</span>
    </span>
  )
}

/** Unread count. Renders nothing at zero. */
export function CountBadge({ count, label, className }: { count: number; label: string; className?: string }) {
  if (!count) return null
  return (
    <span className={cx('grid h-5.5 min-w-5.5 place-items-center rounded-full bg-clay-500 px-1.5 text-[0.8125rem] leading-none font-bold text-paper tabular-nums ring-2 ring-paper', className)}>
      <span aria-hidden="true">{count > 99 ? '99+' : count}</span>
      <span className="sr-only"> {count} {label}</span>
    </span>
  )
}
