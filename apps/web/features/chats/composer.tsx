'use client'

import { useLayoutEffect, useRef, type FormEvent, type ReactNode } from 'react'
import { Icon } from '@/components'
import { useDraft } from './use-chat'

const MAX = 4000

/** The message field. Enter sends where there is a real keyboard; on a phone it starts a new line. */
export function Composer({ conversationId, to, tools, onSend }: { conversationId: string; to: string; tools?: ReactNode; onSend: (body: string) => void }) {
  const [text, setText] = useDraft(conversationId)
  const field = useRef<HTMLTextAreaElement>(null)
  const left = MAX - text.length

  useLayoutEffect(() => {
    const element = field.current!
    element.style.height = 'auto'
    element.style.height = `${Math.min(element.scrollHeight, 168)}px`
  }, [text])

  function submit(event?: FormEvent) {
    event?.preventDefault()
    if (text.trim()) {
      onSend(text.trim())
      setText('')
    }
    field.current?.focus()
  }

  return (
    <form onSubmit={submit} className="safe-bottom border-t border-ink/10 bg-oat/60 px-3 pt-2.5 sm:px-6">
      <div className="mx-auto max-w-3xl">
        {tools}
        <div className="flex items-end gap-2">
          <label className="sr-only" htmlFor="message">Message to {to}</label>
          <textarea
            id="message"
            ref={field}
            rows={1}
            value={text}
            maxLength={MAX}
            dir="auto"
            placeholder={`Message ${to}`}
            aria-describedby="message-help"
            onChange={(event) => setText(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing || !window.matchMedia('(pointer: fine)').matches) return
              event.preventDefault()
              submit()
            }}
            className="block min-h-13 w-full min-w-0 resize-none rounded-lg bg-white px-4 py-3 leading-snug ring-1 ring-ink/45 placeholder:text-bark focus:ring-2 focus:ring-sea-700 focus:outline-none"
          />
          <button type="submit" className="flex min-h-13 shrink-0 items-center gap-2 rounded-full bg-clay-500 px-4 font-bold text-paper shadow-clay transition-[transform,background-color] duration-200 ease-settle hover:bg-clay-600 active:scale-95 sm:px-6">
            Send<Icon name="forward" size={20} className="max-[359px]:hidden" />
          </button>
        </div>
        <p id="message-help" className="hidden pt-1.5 text-[0.875rem] text-bark [@media(pointer:fine)]:block">Enter sends. Shift and Enter start a new line.</p>
        {left <= 300 && <p role="status" className="pt-1.5 text-right text-[0.875rem] text-bark">{left} characters left</p>}
      </div>
    </form>
  )
}
