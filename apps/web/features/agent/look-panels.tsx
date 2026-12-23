'use client'

import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Avatar, Banner, Button, ChoiceGroup, cx, SpeechBubble, TextField, type Choice } from '@/components'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import type { Catalog, Personality } from './data'
import { NAME_LENGTH, splitVoice, tidyName, wearing, type Look } from './look'

type PanelProps = { look: Look; onChange: (look: Look) => void; catalog: Catalog }

/** Three suggestions with their reasons, then the rest on request. */
export function PersonalityPanel({ look, onChange, catalog, recommendations = [], keepLook }: PanelProps & {
  recommendations?: Personality['recommendations']
  /** Set once the member has picked a look themselves: a new personality then leaves it alone. */
  keepLook?: (personality: string) => Look
}) {
  const suggested = recommendations.filter(({ personality_id }) => catalog.personalities.some(({ id }) => id === personality_id))
  const chosenElsewhere = !suggested.some(({ personality_id }) => personality_id === look.personality_id)
  const [all, setAll] = useState(chosenElsewhere)
  const named = (id: string) => catalog.personalities.find((item) => item.id === id)!
  const choose = (personality_id: string) => onChange(keepLook ? keepLook(personality_id) : { ...look, personality_id })
  const others = catalog.personalities.filter(({ id }) => !suggested.some(({ personality_id }) => personality_id === id))
  return (
    <div className="space-y-7">
      {suggested.length > 0 && (
        <ChoiceGroup
          legend="Suggested for you"
          hint="Tap one to hear how it talks."
          value={look.personality_id}
          onChange={choose}
          options={suggested.map(({ personality_id, reason }): Choice<string> => ({ value: personality_id, label: named(personality_id).name, description: reason }))}
        />
      )}
      {all || !suggested.length ? (
        <ChoiceGroup
          legend={suggested.length ? 'All the others' : 'All 12 personalities'}
          value={look.personality_id}
          onChange={choose}
          options={others.map(({ id, name, promise }) => ({ value: id, label: name, description: promise }))}
        />
      ) : (
        <Button variant="secondary" block onClick={() => setAll(true)}>Show the other {others.length} personalities</Button>
      )}
    </div>
  )
}

export function LookPanel({ look, onChange, catalog }: PanelProps) {
  const avatar = catalog.avatars.find(({ id }) => id === look.avatar_id) ?? catalog.avatars[0]!
  return (
    <div className="space-y-7">
      <ChoiceGroup
        legend="Who is it?"
        hint="Every look works with every personality."
        layout="tiles"
        className="[&>div]:grid-cols-3 sm:[&>div]:grid-cols-4"
        value={look.avatar_id}
        onChange={(id) => onChange({ ...look, ...wearing(id, catalog) })}
        options={catalog.avatars.map(({ id, name }) => ({ value: id, label: name, media: <Avatar avatar={id} crop="portrait" size={64} /> }))}
      />
      <p aria-live="polite" className="text-bark"><strong className="text-ink">{avatar.name}.</strong> {avatar.description}</p>
      <ChoiceGroup
        legend="Colour"
        layout="wrap"
        value={look.accent}
        onChange={(accent) => onChange({ ...look, accent })}
        options={avatar.accents.map(({ id, name, colour }) => ({
          value: id, label: name, media: <span aria-hidden="true" className="size-6 shrink-0 rounded-full shadow-clay ring-2 ring-paper" style={{ background: colour }} />,
        }))}
      />
    </div>
  )
}

export function NamePanel({ look, onChange, error, hint }: { look: Look; onChange: (look: Look) => void; error?: string; hint?: string }) {
  return (
    <TextField
      label="Your agent’s name"
      hint={hint ?? 'Other members see this name next to yours. You can change it later.'}
      value={look.name}
      maxLength={NAME_LENGTH}
      autoComplete="off"
      autoCapitalize="words"
      enterKeyHint="done"
      error={error}
      onChange={(event) => onChange({ ...look, name: event.target.value })}
    />
  )
}

/** What the agent would say, in the chosen personality and with the name so far. */
export function useVoice(look: Look, catalog: Catalog | undefined) {
  const wanted = tidyName(look.name)
  const [name, setName] = useState(wanted)
  useEffect(() => {
    const timer = setTimeout(() => setName(wanted), 450)
    return () => clearTimeout(timer)
  }, [wanted])
  const { data } = useQuery({
    queryKey: [...keys.catalog, 'voice', look.personality_id, name],
    enabled: Boolean(look.personality_id),
    staleTime: Infinity,
    placeholderData: keepPreviousData,
    queryFn: async ({ signal }) => ({
      id: look.personality_id,
      ...splitVoice((await call(api.POST('/v1/agent/preview', { body: { personality_id: look.personality_id, ...(name && { name }) }, signal }))).text),
    }),
  })
  // The catalog holds the same example, so there is always something to read.
  const sample = catalog?.personalities.find(({ id }) => id === look.personality_id)?.sample ?? ''
  return data?.id === look.personality_id ? data : { id: look.personality_id, hello: '', example: sample }
}

/** The first sentence or two: enough to hear the voice where there is little room. */
export function opening(text: string, enough = 45): string {
  let said = ''
  for (const part of text.match(/[^.?!]+[.?!]+["”’]?\s*/g) ?? [text]) {
    said += part
    if (said.trim().length >= enough) break
  }
  return said.trim()
}

/** `hello` greets the member by name. Otherwise it shows a made-up update, labelled as one. */
export function VoiceBubble({ voice, tail, mode, className }: { voice: { id: string; hello: string; example: string }; tail: 'top' | 'bottom' | 'left' | 'none'; mode: 'hello' | 'example'; className?: string }) {
  const greeting = mode === 'hello' && voice.hello
  return (
    <div aria-live="polite">
      <div key={`${voice.id}/${greeting ? voice.hello : ''}`} className="animate-pop">
        <SpeechBubble tail={tail} className={cx('max-lg:px-4 max-lg:py-3 text-[0.9375rem] lg:text-[1.0625rem]', className)}>
          {greeting ? voice.hello : (
            <>
              <span className="mb-1 block text-[0.875rem] font-bold text-clay-600"><span className="lg:hidden">Made-up example</span><span className="max-lg:hidden">How it would tell you about a match. This one is made up.</span></span>
              <span className="lg:hidden">{opening(voice.example)}</span>
              <span className="max-lg:hidden">{voice.example}</span>
            </>
          )}
        </SpeechBubble>
      </div>
    </div>
  )
}

export function SaveProblem({ message, className }: { message?: string; className?: string }) {
  return message ? <Banner tone="problem" className={className}>{message}</Banner> : null
}
