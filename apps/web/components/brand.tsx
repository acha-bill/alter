import Link from 'next/link'
import { cx } from './cx'

/** Two leaves from one stem: you, and your agent. */
export function Mark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={className} aria-hidden="true">
      <path d="M15.500 29C6 26 2.500 17 5 5.500 14.500 8.500 18.500 17 15.500 29Z" fill="currentColor" />
      <path d="M18.500 28.500c-1.500-9 1.500-15.500 9.500-18.500 2 9-1.500 16-9.500 18.500Z" fill="#cf7a5b" />
    </svg>
  )
}

export function Brand({ href = '/', className }: { href?: string; className?: string }) {
  return (
    <Link href={href} className={cx('inline-flex min-h-11 items-center gap-1.5 rounded-full sm:gap-2', className)}>
      <Mark className="size-6 shrink-0 sm:size-7" />
      <span className="display text-[clamp(1rem,5vw,1.625rem)] leading-none text-balance">Say Hi For Me</span>
    </Link>
  )
}
