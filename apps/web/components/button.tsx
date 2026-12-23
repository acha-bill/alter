'use client'

import Link from 'next/link'
import { useId, type ComponentProps, type ReactNode } from 'react'
import { cx } from './cx'
import { Icon, type IconName } from './icons'

type Look = {
  /** `primary` once per screen. `danger` only for something that cannot be undone. */
  variant?: 'primary' | 'secondary' | 'quiet' | 'danger'
  size?: 'md' | 'lg'
  icon?: IconName
  /** One sentence saying what happens after the tap. Shown under the button and read with it. */
  next?: ReactNode
  block?: boolean
  children: ReactNode
}

const base =
  'inline-flex items-center justify-center gap-2.5 rounded-full text-center leading-tight font-bold select-none transition-[transform,background-color,box-shadow] duration-200 ease-settle active:translate-y-px active:scale-[0.985]'
const variants = {
  primary: 'stitched bg-clay-500 text-paper shadow-clay hover:bg-clay-600 active:shadow-press',
  secondary: 'bg-paper text-ink shadow-clay ring-1 ring-ink/12 hover:bg-white active:shadow-press',
  quiet: 'text-current hover:bg-ink/7',
  danger: 'bg-clay-700 text-paper shadow-clay hover:brightness-90 active:shadow-press',
}
const sizes = { md: 'min-h-12 px-5 py-2.5', lg: 'min-h-15 px-8 py-3.5 text-[1.1875rem]' }

function look({ variant = 'primary', size = 'md', block }: Pick<Look, 'variant' | 'size' | 'block'>, className?: string) {
  return cx(base, variants[variant], sizes[size], block && 'w-full', className)
}

function WithNext({ next, id, block, children }: { next: ReactNode; id: string; block?: boolean; children: ReactNode }) {
  if (!next) return children
  return (
    <span className={cx('flex flex-col gap-2', block ? 'w-full' : 'items-start')}>
      {children}
      <span id={id} className={cx('block text-[0.9375rem] leading-snug opacity-80', block && 'text-center')}>
        {next}
      </span>
    </span>
  )
}

type ButtonProps = Look & { busy?: boolean; busyLabel?: string } & Omit<ComponentProps<'button'>, 'children'>

export function Button({ variant, size, icon, next, block, busy, busyLabel = 'One moment', className, children, onClick, type = 'button', ...rest }: ButtonProps) {
  const id = useId()
  return (
    <WithNext next={next} id={id} block={block}>
      <button
        type={type}
        // Stays focusable while busy, so focus is not lost and the label change is announced.
        aria-disabled={busy || undefined}
        aria-describedby={next ? id : undefined}
        onClick={(event) => {
          if (busy) return event.preventDefault()
          onClick?.(event)
        }}
        className={look({ variant, size, block }, cx('disabled:opacity-50 disabled:active:transform-none', busy && 'opacity-80', className))}
        {...rest}
      >
        {busy ? <span className="size-4 shrink-0 animate-spin rounded-full border-2 border-current border-r-transparent" /> : icon && <Icon name={icon} size={21} />}
        <span aria-live="polite">{busy ? busyLabel : children}</span>
      </button>
    </WithNext>
  )
}

type ButtonLinkProps = Look & Omit<ComponentProps<typeof Link>, 'children'>

/** A link that looks like a button, for moving to another page. */
export function ButtonLink({ variant, size, icon, next, block, className, children, ...rest }: ButtonLinkProps) {
  const id = useId()
  return (
    <WithNext next={next} id={id} block={block}>
      <Link aria-describedby={next ? id : undefined} className={look({ variant, size, block }, className)} {...rest}>
        {icon && <Icon name={icon} size={21} />}
        <span>{children}</span>
      </Link>
    </WithNext>
  )
}

/** Round icon control. `label` is required because the picture alone is not enough. */
export function IconButton({ icon, label, className, badge, ...rest }: { icon: IconName; label: string; badge?: ReactNode } & Omit<ComponentProps<'button'>, 'children'>) {
  return (
    <button
      type="button"
      title={label}
      className={cx('relative grid size-12 shrink-0 place-items-center rounded-full bg-paper text-ink shadow-clay ring-1 ring-ink/10 transition-transform duration-200 ease-settle hover:bg-white active:scale-95 disabled:opacity-50', className)}
      {...rest}
    >
      <Icon name={icon} />
      <span className="sr-only">{label}</span>
      {badge}
    </button>
  )
}
