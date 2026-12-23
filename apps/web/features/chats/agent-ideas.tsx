'use client'

import { useMutation } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Avatar, Banner, Button, Icon, Loading, Sheet } from '@/components'
import type { PlanDraft } from '@/features/plans/propose-plan'
import { useNow } from '@/features/plans/use-now'
import { capital, whenLabel } from '@/features/plans/when'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'

type Props = {
  open: boolean
  onClose: () => void
  chat: Schemas['Conversation']
  agent?: Schemas['Agent']
  onPlan: (draft: PlanDraft) => void
}

/** What the member's own agent suggests. Private, and nothing here sends anything by itself. */
export function AgentIdeas({ open, onClose, ...props }: Props) {
  return <Sheet open={open} onClose={onClose} title={`Ideas from ${props.agent?.name ?? 'your agent'}`}><Ideas {...props} /></Sheet>
}

function Ideas({ chat, agent, onPlan }: Omit<Props, 'open' | 'onClose'>) {
  const now = useNow()
  const ask = useMutation({ mutationFn: () => call(api.POST('/v1/conversations/{id}/suggestions', { params: { path: { id: chat.id } } })) })
  const { mutate } = ask
  useEffect(() => mutate(), [mutate])

  return (
    <div className="space-y-4">
      <div className="on-dark flex items-center gap-4 rounded-lg bg-moss-800 p-4 text-paper">
        <Avatar avatar={agent?.avatar_id} accent={agent?.accent} crop="portrait" size={56} />
        <div className="min-w-0 leading-snug">
          <p className="flex items-center gap-1.5 font-bold"><Icon name="lock" size={18} />Only you can see this</p>
          <p className="mt-0.5 text-[0.9375rem] text-paper/85">
            {chat.agent_access ? 'Based on the last 30 messages here and what you both already share.' : 'Based on what you both already share. It has not read this chat.'} {chat.kind === 'group' ? 'The group' : chat.title} cannot see that you asked.
          </p>
        </div>
      </div>
      {(ask.isPending || ask.isIdle) && <Loading label="Your agent is thinking" className="py-8" />}
      {ask.isError && <Banner tone="problem" action={<Button variant="secondary" onClick={() => ask.mutate()}>Ask again</Button>}>{errorMessage(ask.error)}</Banner>}
      {ask.data?.items.length === 0 && (
        <p className="py-3">I have no good idea yet, because I know too little that you both share. Write to each other a little more, or suggest something yourself.</p>
      )}
      <ul className="space-y-3">
        {ask.data?.items.map((idea, i) => (
          <li key={i} className="animate-rise rounded-lg bg-paper p-4.5 leading-snug shadow-clay ring-1 ring-ink/10" style={{ animationDelay: `${i * 70}ms` }}>
            <h3 className="text-[1.125rem] font-bold">{idea.title}</h3>
            {idea.starts_at && <p>{capital(whenLabel(new Date(idea.starts_at), now))}</p>}
            <p className="mt-1 mb-3.5 text-bark">{idea.why}</p>
            <Button variant="secondary" onClick={() => onPlan({ title: idea.title, startsAt: idea.starts_at })}>Turn this into a plan</Button>
          </li>
        ))}
      </ul>
      {Boolean(ask.data?.items.length) && <p className="text-[0.9375rem] text-bark">You can change everything before it is sent.</p>}
    </div>
  )
}
