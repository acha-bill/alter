'use client'

import { Banner, Button, ConfirmAction, cx, Segmented } from '@/components'
import { Glyph } from '@/features/connections/glyph'
import type { Person } from '@/features/connections/person'
import { errorMessage } from '@/lib/api/errors'
import { answerOf, stageOf, type Answer, type Feedback, type Plan, type PlanStage } from './plan'
import { useNow } from './use-now'
import { useRespond } from './use-plans'
import { capital, whenLabel } from './when'

type Props = { plan: Plan; me: string; members: readonly Person[]; group: boolean; canAnswer: boolean }

const nameOf = (members: readonly Person[], me: string, id: string) => (id === me ? 'You' : (members.find((person) => person.id === id)?.first_name ?? 'Someone who left'))

/** One line on where a plan stands, naming who still has to act. */
export function stageLine(stage: PlanStage, { plan, me, members, group }: Omit<Props, 'canAnswer'>): string {
  const mine = answerOf(plan, me)
  switch (stage) {
    case 'answer': return `${nameOf(members, me, plan.proposed_by)} suggested this. It needs your answer.`
    case 'confirmed': return group ? 'It is on. More than half of the group said yes.' : 'It is on. You both said yes.'
    case 'waiting':
      if (mine === 'no') return 'You said no.'
      if (mine === 'maybe') return 'You said maybe.'
      return group ? 'It is on once more than half of the group say yes.' : `Waiting for ${members[0]?.first_name ?? 'the other person'} to say yes.`
    case 'review': return 'How did it go?'
    case 'cancelled': return 'Cancelled. Nobody needs to do anything.'
    case 'over': return plan.state === 'proposed' ? 'The time passed before it was agreed.' : 'This is over.'
  }
}

/** The calendar leaf at the start of every plan. Decorative: the date is written out beside it. */
export function DateLeaf({ date, className }: { date: Date; className?: string }) {
  return (
    <span aria-hidden="true" className={cx('flex w-14 shrink-0 flex-col self-start overflow-hidden rounded-sm bg-white text-center leading-none shadow-clay ring-1 ring-ink/12', className)}>
      <span className="bg-clay-500 py-1 text-[0.75rem] font-bold text-paper uppercase">{new Intl.DateTimeFormat('en-GB', { month: 'short' }).format(date)}</span>
      <span className="display py-1.5 text-[1.5rem]">{date.getDate()}</span>
    </span>
  )
}

export function PlanCard(props: Props) {
  const { plan, me, members, group, canAnswer } = props
  const now = useNow()
  const respond = useRespond(plan.conversation_id)
  const stage = stageOf(plan, me, now)
  const date = new Date(plan.starts_at)
  const mine = answerOf(plan, me)
  const open = canAnswer && (stage === 'answer' || stage === 'waiting' || stage === 'confirmed')
  const sent = respond.isPending ? respond.variables.reply : undefined
  const chosen = sent && 'response' in sent ? sent.response : mine
  const other = members[0]?.first_name ?? 'The other person'
  const audience = group ? 'Everyone here' : other

  return (
    <article aria-label={plan.title} className={cx('rounded-lg p-4.5 ring-1 ring-ink/10', stage === 'cancelled' || stage === 'over' ? 'bg-oat/50' : 'bg-paper shadow-clay')}>
      <div className="flex gap-4">
        <DateLeaf date={date} />
        <div className="min-w-0 flex-1 leading-snug">
          <h3 className={cx('text-[1.125rem] font-bold', stage === 'cancelled' && 'line-through decoration-clay-500')}>{plan.title}</h3>
          <p><time dateTime={plan.starts_at}>{capital(whenLabel(date, now))}</time></p>
          <p className="mt-0.5 flex gap-1.5 text-bark"><Glyph name="place" size={19} className="mt-px" /><span className="min-w-0">{plan.place || 'Place not decided yet'}</span></p>
        </div>
      </div>
      {stage !== 'review' && <p className="mt-3 leading-snug font-bold">{stageLine(stage, props)}</p>}
      {stage !== 'cancelled' && group && plan.responses.length > 0 && (
        <p className="mt-1 text-[0.9375rem] text-bark">{plan.responses.map(({ profile_id, response }) => `${nameOf(members, me, profile_id)}: ${response}`).join(' · ')}</p>
      )}

      {open && (
        <div className="mt-4">
          <Segmented<Answer | ''>
            label={`Your answer to ${plan.title}`}
            value={chosen ?? ''}
            onChange={(response) => response && respond.mutate({ id: plan.id, reply: { response } })}
            options={[{ value: 'yes', label: 'Yes' }, { value: 'maybe', label: 'Maybe' }, { value: 'no', label: 'No' }]}
          />
          <p role="status" className="mt-2 text-[0.9375rem] leading-snug text-bark">
            {respond.isPending ? 'Saving your answer.' : mine
              ? `${audience} can see your answer. You can change it until the plan starts.`
              : `${audience} will see your answer. Saying yes does not book or pay for anything.`}
          </p>
        </div>
      )}
      {open && plan.proposed_by === me && (
        <ConfirmAction
          trigger={(show) => <button type="button" onClick={show} className="link mt-1 min-h-11 font-bold text-clay-600">Cancel this plan</button>}
          title={`Cancel “${plan.title}”?`}
          consequence={<p>{group ? 'Everyone who answered yes or maybe' : `${other}, if they answered yes or maybe,`} is told that it is cancelled. You can suggest something else at any time.</p>}
          confirmLabel="Cancel the plan"
          cancelLabel="Keep the plan"
          danger
          errorMessage={errorMessage}
          onConfirm={() => respond.mutateAsync({ id: plan.id, reply: { cancel: true } })}
        />
      )}
      {stage === 'review' && (
        <Review plan={plan} busy={respond.isPending} sending={sent && 'feedback' in sent ? sent.feedback : undefined} onChoose={(value) => respond.mutate({ id: plan.id, reply: { feedback: value } })} />
      )}
      {plan.my_feedback && <p className="mt-2 text-[0.9375rem] leading-snug text-bark">You told your agent: {feedbackLabel(plan.my_feedback)}. Only the two of you know.</p>}
      {respond.isError && <Banner tone="problem" className="mt-3">{errorMessage(respond.error)}</Banner>}
    </article>
  )
}

const feedback: { value: Feedback; label: string }[] = [
  { value: 'great', label: 'It was great' },
  { value: 'okay', label: 'It was okay' },
  { value: 'not_for_me', label: 'Not for me' },
  { value: 'did_not_happen', label: 'It did not happen' },
]
const feedbackLabel = (value: string) => (feedback.find((item) => item.value === value)?.label ?? value).toLowerCase()

/** Nobody else learns the answer, or that there is one. */
function Review({ plan, busy, sending, onChoose }: { plan: Plan; busy: boolean; sending?: Feedback; onChoose: (value: Feedback) => void }) {
  return (
    <div role="group" aria-label={`How did ${plan.title} go?`} className="on-dark mt-4 rounded-md bg-moss-800 p-4 text-paper">
      <p className="flex items-center gap-2 font-bold"><Glyph name="heart" size={22} />How did it go?</p>
      <p className="mt-1 text-[0.9375rem] leading-snug text-paper/85">Only you and your agent see your answer. It becomes a private memory, so your agent can choose better next time.</p>
      <div className="mt-3 grid gap-2 min-[360px]:grid-cols-2">
        {feedback.map(({ value, label }) => (
          <Button key={value} variant="secondary" className="px-3!" busy={sending === value} busyLabel="Saving" disabled={busy && sending !== value} onClick={() => onChoose(value)}>{label}</Button>
        ))}
      </div>
    </div>
  )
}
