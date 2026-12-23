'use client'

import { useEffect, useEffectEvent, useId, useRef, useState, type ReactNode } from 'react'
import { Button, IconButton } from './button'
import { cx } from './cx'
import { TextField } from './fields'

type DialogProps = {
  open: boolean
  /** Called for the close button, Escape, a tap outside and the browser's Back button. */
  onClose: () => void
  title: ReactNode
  /** Keeps the title for screen readers only. */
  hideTitle?: boolean
  children: ReactNode
  /** Stays visible while the content scrolls. */
  footer?: ReactNode
  /** `sheet` rises from the bottom on a phone. `dialog` is centred everywhere, for short decisions. */
  kind?: 'sheet' | 'dialog'
}

/** Mounts its content only while open, so state inside starts fresh every time. */
export function Dialog({ open, ...props }: DialogProps) {
  return open ? <OpenDialog {...props} /> : null
}

export function Sheet(props: Omit<DialogProps, 'kind'>) {
  return <Dialog kind="sheet" {...props} />
}

function OpenDialog({ onClose, title, hideTitle, children, footer, kind = 'dialog' }: Omit<DialogProps, 'open'>) {
  const id = useId()
  const element = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    const dialog = element.current!
    const before = document.activeElement
    // showModal traps focus, makes the page behind inert and handles stacking.
    if (!dialog.open) dialog.showModal()
    const overflow = document.documentElement.style.overflow
    document.documentElement.style.overflow = 'hidden'
    return () => {
      document.documentElement.style.overflow = overflow
      dialog.close()
      if (before instanceof HTMLElement && before.isConnected) before.focus({ preventScroll: true })
    }
  }, [])

  useBackButton(id, onClose)

  return (
    <dialog
      ref={element}
      aria-labelledby={`${id}-title`}
      onCancel={(event) => {
        event.preventDefault()
        onClose()
      }}
      onPointerDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
      className={cx(
        'fixed m-auto w-full bg-transparent p-0 backdrop:backdrop-blur-[2px]',
        kind === 'sheet' ? 'inset-x-0 top-auto bottom-0 animate-sheet sm:inset-0 sm:max-w-xl sm:p-5' : 'inset-0 max-w-lg animate-pop p-4',
      )}
    >
      <div className={cx('flex max-h-[88dvh] flex-col overflow-hidden bg-cream text-ink shadow-lift', kind === 'sheet' ? 'rounded-t-xl sm:rounded-xl' : 'rounded-xl')}>
        <header className={cx('flex items-start gap-4 px-5 pt-5 sm:px-7 sm:pt-6', hideTitle ? 'justify-end' : 'justify-between')}>
          <h2 id={`${id}-title`} className={hideTitle ? 'sr-only' : 'display min-w-0 pt-1.5 text-[1.75rem]'}>{title}</h2>
          <IconButton icon="close" label="Close" onClick={onClose} />
        </header>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 pt-3 pb-6 sm:px-7">{children}</div>
        {footer && <footer className="safe-bottom border-t border-ink/10 bg-paper px-5 pt-4 sm:px-7">{footer}</footer>}
      </div>
    </dialog>
  )
}

/**
 * Adds one history entry while something is open so Back closes it instead of leaving
 * the page, and removes the entry again when it closes another way. Inside a dialog,
 * navigate with `replace` so that entry becomes the new page.
 */
function useBackButton(id: string, onBack: () => void) {
  const back = useEffectEvent(onBack)
  useEffect(() => {
    let popped = false
    const own = () => (window.history.state as { alterDialog?: string } | null)?.alterDialog === id
    if (!own()) window.history.pushState({ ...window.history.state, alterDialog: id }, '')
    const onPop = () => {
      // Closing a dialog stacked on this one also pops; ours is still current then.
      if (own()) return
      popped = true
      back()
    }
    window.addEventListener('popstate', onPop)
    return () => {
      window.removeEventListener('popstate', onPop)
      // Deferred because React's development double-mount runs this straight before mounting again.
      const url = window.location.href
      setTimeout(() => {
        if (!popped && own() && window.location.href === url && !document.getElementById(`${id}-title`)) window.history.back()
      })
    }
  }, [id])
}

type ConfirmActionProps = {
  /** The control that asks the question. Receives the function that opens it. */
  trigger: (open: () => void) => ReactNode
  title: string
  /** What will happen, to whom, and whether it can be undone. */
  consequence: ReactNode
  /** Says the action itself, such as "Delete this memory". Never "OK" or "Yes". */
  confirmLabel: string
  cancelLabel?: string
  danger?: boolean
  /** Asks the member to type this word first. For irreversible actions only. */
  typeToConfirm?: string
  /** Closes when it resolves. When it rejects, the dialog stays open and shows the message. */
  onConfirm: () => Promise<unknown> | void
  errorMessage?: (error: unknown) => string
}

export function ConfirmAction({ trigger, title, consequence, confirmLabel, cancelLabel = 'Go back', danger, typeToConfirm, onConfirm, errorMessage }: ConfirmActionProps) {
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [typed, setTyped] = useState('')
  const [error, setError] = useState('')

  function show() {
    setTyped('')
    setError('')
    setOpen(true)
  }

  async function confirm() {
    setBusy(true)
    setError('')
    try {
      await onConfirm()
      setOpen(false)
    } catch (reason) {
      setError(errorMessage?.(reason) ?? (reason instanceof Error ? reason.message : 'That did not work. Nothing was changed. Please try again.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      {trigger(show)}
      <Dialog open={open} onClose={() => !busy && setOpen(false)} title={title}>
        <div className="space-y-5">
          <div>{consequence}</div>
          {typeToConfirm && (
            <TextField label={`Type ${typeToConfirm} to confirm`} value={typed} onChange={(event) => setTyped(event.target.value)} autoComplete="off" autoCapitalize="characters" />
          )}
          {error && <p role="alert" className="font-bold text-clay-600">{error}</p>}
          <div className="flex flex-col gap-3 sm:flex-row-reverse">
            <Button block variant={danger ? 'danger' : 'primary'} busy={busy} disabled={Boolean(typeToConfirm) && typed.trim() !== typeToConfirm} onClick={() => void confirm()}>
              {confirmLabel}
            </Button>
            <Button block variant="secondary" disabled={busy} onClick={() => setOpen(false)}>{cancelLabel}</Button>
          </div>
        </div>
      </Dialog>
    </>
  )
}
