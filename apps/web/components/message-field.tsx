'use client'

import { useLayoutEffect, useRef, type ComponentProps, type Ref } from 'react'
import { cx } from './cx'

/**
 * A message box as tall as what is written in it, up to `--limit`. Then it scrolls. The height
 * comes from a hidden copy of the text, so the box is never collapsed to be measured. That would
 * move the messages above it on every key. Enter sends where there is a real keyboard. On a phone
 * it starts a new line.
 */
export function MessageField({ ref, value, onChange, onSend, className = '[--limit:10.5rem]', ...rest }: Omit<ComponentProps<'textarea'>, 'value' | 'onChange' | 'rows'> & {
  ref?: Ref<HTMLTextAreaElement>
  value: string
  onChange: (value: string) => void
  onSend: () => void
  /** Sets `--limit`, the greatest height. */
  className?: string
}) {
  const box = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    // Browsers scroll just far enough to show the last line, which leaves it cut by the edge.
    const field = box.current?.querySelector('textarea')
    if (field && document.activeElement === field && field.selectionEnd === value.length) field.scrollTop = field.scrollHeight
  }, [value])
  return (
    <div
      ref={box}
      // The space gives a new line its height before anything is written on it.
      data-copy={`${value} `}
      className={cx(
        'grid min-w-0 flex-1 *:col-start-1 *:row-start-1',
        // The copy has to break its lines in the same places as the box.
        'after:invisible after:col-start-1 after:row-start-1 after:max-h-(--limit) after:min-h-13 after:min-w-0 after:overflow-hidden after:px-4 after:py-3 after:leading-snug after:whitespace-pre-wrap after:[overflow-wrap:break-word] after:content-[attr(data-copy)]',
        className,
      )}
    >
      <textarea
        ref={ref}
        rows={1}
        dir="auto"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={(event) => {
          if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || !window.matchMedia('(pointer: fine)').matches) return
          event.preventDefault()
          onSend()
        }}
        className="block max-h-(--limit) min-h-13 w-full min-w-0 resize-none rounded-lg bg-white px-4 py-3 leading-snug [overflow-wrap:break-word] ring-1 ring-ink/45 placeholder:text-bark focus:ring-2 focus:ring-sea-700 focus:outline-none"
        {...rest}
      />
    </div>
  )
}
