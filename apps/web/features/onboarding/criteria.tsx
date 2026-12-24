'use client'

import { Button, Icon } from '@/components'
import { SaveProblem } from '@/features/agent/look-panels'
import type { IntentionInput } from '@/features/intentions/api'
import { needsReview } from '@/features/intentions/approach'
import { MatchQuestionsEditor } from '@/features/intentions/approach-editor'
import { GuideStage } from './agent-stage'
import { Frame } from './frame'

const guidance: Record<string, string> = {
  dating: 'Would you want a date who’s looking for the same kind of relationship?',
  entrepreneurship: 'You might want a co-founder whose strengths complement yours.',
  professional_networking: 'What could you and a new contact offer each other?',
  mentorship: 'What would make a mentoring session worth your time?',
  friendship: 'Would you rather meet a friend one on one or in a group?',
  sports: 'Would you enjoy playing with someone more competitive?',
  travel: 'A travel partner can love the same city and want a different pace.',
  entertainment: 'What would you both look forward to doing on a night out?',
  community: 'What kind of gathering would help you feel at home?',
  learning: 'How would you like to practise together?',
  parenthood: 'What would make it easy to meet another parent?',
  creative_collaboration: 'What kind of project would you want to take on together?',
  fitness: 'How often would you want to train with a partner?',
  volunteering: 'Is this a one-off event or a regular commitment?',
  shared_activities: 'What would make an outing work for both of you?',
}

type Props = {
  value: IntentionInput
  onChange: (patch: IntentionInput) => void
  onContinue: () => void
  fromReview?: boolean
  busy?: boolean
  error?: string
}

export function IntentCriteria({ value, onChange, onContinue, busy, error, fromReview }: Props) {
  const incomplete = needsReview(value)
  const empty = !value.match_questions?.length
  const prompt = guidance[value.category ?? ''] ?? 'What would make a first meeting worthwhile for you?'
  return (
    <Frame
      title="Who would be a good match?"
      stage={<GuideStage says={prompt} />}
      intro={<p className="[overflow-wrap:anywhere]">{value.objective}</p>}
      inlineFooter
      footer={<div className="space-y-2">
        {incomplete && <p className="text-sm font-bold text-clay-700">Finish or remove incomplete questions to continue.</p>}
        {empty && <p className="text-sm text-bark">Questions are optional. You can add them later.</p>}
        <SaveProblem message={error} />
        <Button size="lg" block busy={busy} busyLabel="Saving" disabled={incomplete} onClick={onContinue}>{fromReview ? 'Save and review' : 'Choose a personality'}</Button>
      </div>}
    >
      <div className="space-y-5">
        <p className="flex items-start gap-2.5 rounded-lg bg-moss-100 p-3 text-[0.9375rem] leading-snug text-moss-900">
          <Icon name="lock" size={18} className="mt-0.5 shrink-0" />
          <span><strong>Your answers stay private.</strong> I’ll check each person’s answers against what the other would accept.</span>
        </p>
        <fieldset className="min-w-0" disabled={busy}>
          <legend className="sr-only">Private match questions</legend>
          <MatchQuestionsEditor value={value} guided onChange={match_questions => onChange({ match_questions })} />
        </fieldset>
      </div>
    </Frame>
  )
}
