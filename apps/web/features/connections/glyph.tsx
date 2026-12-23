import { cx } from '@/components'

/** The few pictures the shared icon set does not have yet, drawn by the same rules. Decorative. */
const paths = {
  calendar: 'M5 6.5h14c.8 0 1.5.7 1.5 1.5v10c0 .8-.7 1.5-1.5 1.5H5c-.8 0-1.5-.7-1.5-1.5V8c0-.8.7-1.5 1.5-1.5ZM3.8 10.8h16.4M8 4v4M16 4v4M8.5 15l2.3 2.2 4.3-4.4',
  people: 'M8.5 11.5a3.2 3.2 0 1 0 0-6.4 3.2 3.2 0 0 0 0 6.4ZM2.8 19.2c.2-3.3 2.4-5.2 5.7-5.2s5.5 1.9 5.7 5.2M15.5 11.3a2.7 2.7 0 1 0-.6-5.3M16.7 14.2c2.7.2 4.3 1.9 4.5 4.5',
  idea: 'M12 3.5c3.5 0 6 2.5 6 5.8 0 2.3-1.1 3.7-2.3 4.9-.7.7-1 1.3-1 2.3H9.3c0-1-.3-1.6-1-2.3C7.1 13 6 11.6 6 9.3c0-3.3 2.5-5.8 6-5.8ZM9.8 19.8h4.4M12 16v-4.5l-2-1.7M12 11.5l2-1.7',
  flag: 'M6 20.5v-16M6 5.2c3-1.5 5.5 1.5 11.5 0v8.3c-6 1.5-8.5-1.5-11.5 0',
  block: 'M12 3.5a8.5 8.5 0 1 1 0 17 8.5 8.5 0 0 1 0-17ZM6.2 6.2l11.6 11.6',
  place: 'M12 20.5c4-4.3 6.2-7.6 6.2-10.5a6.2 6.2 0 0 0-12.4 0c0 2.9 2.2 6.2 6.2 10.5ZM12 7.8a2.2 2.2 0 1 1 0 4.4 2.2 2.2 0 0 1 0-4.4Z',
  down: 'M5.5 14 12 20.2 18.5 14M12 19.5V4',
  device: 'M8 3.5h8c.8 0 1.5.7 1.5 1.5v14c0 .8-.7 1.5-1.5 1.5H8c-.8 0-1.5-.7-1.5-1.5V5c0-.8.7-1.5 1.5-1.5ZM11 17.5h2',
  bin: 'M4.5 7h15M9.5 7V4.5h5V7M6.5 7l.8 12.5h9.4L17.5 7M10.2 11v5M13.8 11v5',
  heart: 'M12 19.5C7 16 3.8 13 3.8 9.5 3.8 7 5.6 5.2 8 5.2c1.7 0 3.1.9 4 2.5.9-1.6 2.3-2.5 4-2.5 2.4 0 4.2 1.8 4.2 4.3 0 3.5-3.2 6.5-8.2 10Z',
  coin: 'M12 4a8 8 0 1 1 0 16 8 8 0 0 1 0-16ZM14.5 9.2c-.6-.9-1.5-1.2-2.6-1.2-1.4 0-2.4.7-2.4 1.9 0 2.8 5.2 1.3 5.2 4.2 0 1.2-1.1 1.9-2.6 1.9-1.3 0-2.2-.4-2.8-1.4M12 6.5V8M12 16v1.5',
} as const

export type GlyphName = keyof typeof paths

export function Glyph({ name, size = 24, className }: { name: GlyphName; size?: number; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" strokeWidth={1.9} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" className={cx('shrink-0', className)}>
      <path d={paths[name]} />
    </svg>
  )
}
