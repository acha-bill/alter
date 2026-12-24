'use client'

import { useState } from 'react'
import { Button, ChoiceGroup } from '@/components'
import { useAgent, useCatalog } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import { SaveProblem } from '@/features/agent/look-panels'
import type { IntentionInput } from '@/features/intentions/api'
import { approachFor } from '@/features/intentions/approach'
import { voiceExamples } from '@/features/intentions/approach-editor'
import { AgentStage, GuideStage } from './agent-stage'
import { useFlow } from './flow'
import { Frame } from './frame'
import { recommendVoice, voiceScenario, type VoiceAnswers } from './voice-model'

type Props = {
  value: IntentionInput
  onChange: (patch: IntentionInput) => void
  onContinue: () => void
  fromReview?: boolean
  busy?: boolean
  error?: string
}

type Draft = { objective?: string; category?: string; answers: VoiceAnswers }

export function IntentVoice({ value, onChange, onContinue, busy, error, fromReview }: Props) {
  const { me } = useFlow()
  const { data: catalog } = useCatalog()
  const { data: agent } = useAgent()
  const [held, setDraft] = useDraft<Draft>(`${me.id}.voice`)
  const [choosing, setChoosing] = useState(false)
  const { category, objective } = value
  const answers = held && held.category === category && held.objective === objective ? held.answers : {}
  const { opening, followup } = voiceScenario(category)
  const suggestion = recommendVoice(answers)
  const voices = catalog?.personalities ?? []
  const current = approachFor(value).personality_id
  const selected = voices.find(item => item.id === current)
  const suggested = voices.find(item => item.id === suggestion?.id)
  const custom = suggested && suggested.id !== selected?.id

  function answer(patch: VoiceAnswers) {
    const next = { ...answers, ...patch }
    setDraft({ category, objective, answers: next })
    const choice = recommendVoice(next)
    if (choice) onChange({ personality_id: choice.id })
  }

  const says = !selected
    ? 'What would you like me to focus on when I meet someone?'
    : custom
      ? `I’ll use ${selected.name} for this search. You can keep your pick or try my suggestion.`
      : suggestion
        ? `I’d suggest ${selected.name}. ${suggestion.reason}`
        : `I’d start with ${selected.name}. Pick a few details to shape my approach.`
  const Stage = agent ? AgentStage : GuideStage

  return (
    <Frame title="How should I approach them?" stage={<Stage says={says} />} stageHeight="low" inlineFooter
      intro={<p className="[overflow-wrap:anywhere]">{objective}</p>}
      footer={<div className="space-y-2">
        <SaveProblem message={error} />
        <Button size="lg" block busy={busy} busyLabel="Saving" onClick={onContinue}>{fromReview ? 'Save and review' : 'Meet my agent'}</Button>
      </div>}>
      <fieldset className="min-w-0 space-y-5" disabled={busy}>
        <legend className="sr-only">Conversation style for this intention</legend>
        <p className="leading-snug text-bark">Both questions are optional. They shape how I approach other agents for this search. Our private chats stay the same.</p>
        <ChoiceGroup {...opening} value={answers.tone ?? null} onChange={tone => answer({ tone })} />
        <ChoiceGroup {...followup} value={answers.aim ?? null} onChange={aim => answer({ aim })} />
        <section className="rounded-lg bg-moss-100 px-4 py-3 text-moss-900">
          <div role="status" aria-atomic="true">
            <p className="text-sm font-bold">{custom ? 'Your choice' : suggestion ? 'Suggested personality' : 'Starting personality'}</p>
            <h2 className="display mt-1 text-[1.6rem]">{selected?.name}</h2>
            <p className="mt-1 leading-snug">{voiceExamples[current] ?? selected?.promise}</p>
            {suggestion && !custom && <p className="mt-2 text-[0.9375rem] leading-snug">{suggestion.reason}</p>}
          </div>
          {custom && <Button variant="secondary" className="mt-3" onClick={() => onChange({ personality_id: suggested.id })}>
            Use my suggestion · {suggested.name}
          </Button>}
          <Button variant="quiet" className="-ml-3 mt-1" aria-expanded={choosing} onClick={() => setChoosing(!choosing)}>
            {choosing ? 'Hide personalities' : 'Choose another personality'}
          </Button>
          {choosing && <ChoiceGroup layout="wrap" legend="Personality for this search" value={selected?.id ?? null}
            options={voices.map(item => ({ value: item.id, label: item.name }))}
            onChange={personality_id => onChange({ personality_id })} />}
        </section>
      </fieldset>
    </Frame>
  )
}
