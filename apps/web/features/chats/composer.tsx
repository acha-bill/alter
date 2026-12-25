'use client'

import { useRef, type FormEvent, type ReactNode } from 'react'
import { Icon, MessageField } from '@/components'
import { useDraft } from './use-chat'

const MAX = 4000

export function Composer({ conversationId, to, tools, onSend }: { conversationId: string; to: string; tools?: ReactNode; onSend: (body: string) => void }) {
  const [text, setText] = useDraft(conversationId)
  const field = useRef<HTMLTextAreaElement>(null)
  const left = MAX - text.length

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
          <MessageField
            id="message"
            ref={field}
            value={text}
            maxLength={MAX}
            placeholder={`Message ${to}`}
            aria-describedby="message-help"
            onChange={setText}
            onSend={submit}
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
