'use client'

import { useId, type ReactNode } from 'react'
import { cx } from '@/components'

/** One setting that takes effect at once. `description` states what is true now, in the state shown. */
export function Switch({ label, description, checked, onChange, busy, disabled, className }: {
  label: ReactNode
  description?: ReactNode
  checked: boolean
  onChange: (checked: boolean) => void
  busy?: boolean
  disabled?: boolean
  className?: string
}) {
  const id = useId()
  return (
    <label data-choice="" className={cx('flex items-start gap-4 rounded-lg bg-paper p-4.5 shadow-clay ring-1 ring-ink/10 has-focus-visible:outline-3 has-focus-visible:outline-offset-3 has-focus-visible:outline-sea-700', disabled && 'opacity-60', className)}>
      <span className="min-w-0 flex-1 leading-snug">
        <span id={`${id}-label`} className="block font-bold">{label}</span>
        {description && <span id={`${id}-text`} className="mt-1 block text-[0.9375rem] text-bark">{description}</span>}
      </span>
      <span className="flex shrink-0 flex-col items-center gap-1">
        <span className={cx('relative h-8 w-14 rounded-full shadow-[inset_0_2px_4px_#22301b33] transition-colors duration-200', checked ? 'bg-moss-600' : 'bg-bark', busy && 'opacity-70')}>
          <input
            type="checkbox"
            role="switch"
            aria-labelledby={`${id}-label`}
            aria-describedby={description ? `${id}-text` : undefined}
            checked={checked}
            disabled={disabled}
            aria-busy={busy || undefined}
            onChange={(event) => !busy && onChange(event.target.checked)}
            className="absolute inset-0 size-full cursor-[inherit] appearance-none rounded-full outline-none"
          />
          <span aria-hidden="true" className={cx('pointer-events-none absolute top-1 left-1 size-6 rounded-full bg-paper shadow-clay transition-transform duration-300 ease-settle', checked && 'translate-x-6')} />
        </span>
        <span aria-hidden="true" className="text-[0.875rem] font-bold">{checked ? 'On' : 'Off'}</span>
      </span>
    </label>
  )
}
