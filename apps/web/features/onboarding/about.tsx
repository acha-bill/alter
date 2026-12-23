'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { Banner, Button, ChoiceGroup, ErrorState, Icon, Loading, Skeleton } from '@/components'
import { useDraft } from '@/features/agent/draft'
import { SaveProblem } from '@/features/agent/look-panels'
import { SLOTS } from '@/features/memories/copy'
import { addMemory, removeMemory, useMemories } from '@/features/memories/data'
import { api, call } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { AgentStage } from './agent-stage'
import { Chips } from './chips'
import { changesFor, chosenFrom, INTERESTS } from './facts'
import { useFinish, useFlow, useKeepMe } from './flow'
import { Frame } from './frame'
import { uploadPhoto } from './photo'
import { languageNames } from './places'

type Draft = { interests: string[]; times: string[] }

export function About() {
  const { me, go } = useFlow()
  const client = useQueryClient()
  const [photo, setPhoto] = useState(false)
  const memories = useMemories()
  const [draft, setDraft] = useDraft<Draft>(`${me.id}.about`)
  const saved = memories.data?.items ?? []
  const now = draft ?? chosenFrom(saved)

  const finish = useFinish('about', 'privacy', async () => {
    const { add, remove } = changesFor(saved, now)
    try {
      await Promise.all([...add.map(({ category, body }) => addMemory(category, body)), ...remove.map((id) => removeMemory(id).catch((error: unknown) => {
        if (!isApiError(error) || error.status !== 404) throw error // already gone
      }))])
    } finally {
      // Some may have been saved before one failed, so the next try starts from the truth.
      await client.invalidateQueries({ queryKey: keys.memories })
    }
    setDraft(null)
  })

  const stage = <AgentStage says={now.interests.length ? `You like ${now.interests.slice(0, 2).join(' and ')}.` : `What do you enjoy, ${me.first_name}?`} />
  if (memories.isError && !memories.data) return <Frame title="What could you connect over?" stage={stage}><ErrorState error={memories.error} onRetry={() => void memories.refetch()} /></Frame>
  if (!memories.data) return <Frame title="What could you connect over?" stage={stage}><Loading label="Loading what your agent knows" className="space-y-3"><Skeleton className="h-24" /><Skeleton className="h-24" /></Loading></Frame>
  const empty = !now.interests.length && !now.times.length
  const needsDetail = empty && !me.has_location && !me.area_label
  return (
    <Frame
      title="What could you connect over?"
      intro="Choose an interest, a time you’re free or your area. You’ll decide what I can share next."
      stage={stage}
      footer={
        <div className="space-y-3">
          <SaveProblem message={finish.error ? errorMessage(finish.error) : undefined} />
          <Button size="lg" block disabled={needsDetail} busy={finish.isPending} busyLabel="Saving" next={needsDetail ? 'Choose one detail above to continue.' : 'You can change these details later.'} onClick={() => finish.mutate()}>
            Review what I can share
          </Button>
        </div>
      }
    >
      <div className="space-y-6">
        <Chips legend="My interests" suggestions={INTERESTS} value={now.interests} onChange={(interests) => setDraft({ ...now, interests })} max={12} addLabel="Something else you enjoy" />
        <ChoiceGroup
          multiple layout="wrap" legend="When are you usually free?" hint="Leave this empty if it changes a lot."
          value={now.times} onChange={(times) => setDraft({ ...now, times })} options={SLOTS.map(({ label }) => ({ value: label, label }))}
        />
        <section aria-labelledby="speak">
          <h2 id="speak" className="font-bold">Languages you speak</h2>
          <p className="mt-1">{me.languages.length ? languageNames(me.languages).join(', ') : 'None yet.'}</p>
          <Button variant="secondary" className="mt-3" onClick={() => go('place')}>Change languages or area</Button>
        </section>
        <Button variant="quiet" onClick={() => setPhoto(true)} className={photo || me.photo_url ? 'hidden' : ''}>Add a photo (optional)</Button>
        {(photo || me.photo_url) && <Photo />}
      </div>
    </Frame>
  )
}

function Photo() {
  const { me } = useFlow()
  const keep = useKeepMe()
  const input = useRef<HTMLInputElement>(null)
  const [share, setShare] = useState(0)
  const upload = useMutation({ mutationFn: (file: File) => uploadPhoto(file, setShare), onMutate: () => setShare(0), onSuccess: keep })
  const remove = useMutation({ mutationFn: () => call(api.DELETE('/v1/me/photo')), onSuccess: () => keep({ ...me, photo_url: null }) })
  const problem = upload.error ?? remove.error
  const pick = () => input.current?.click()
  return (
    <section aria-labelledby="photo">
      <h2 id="photo" className="font-bold">A photo of you <span className="font-normal text-bark">(optional)</span></h2>
      <p className="mt-1 mb-4 text-[0.9375rem] leading-snug text-bark">Only people you have both agreed to meet can see it. We remove hidden details such as where it was taken.</p>
      <input
        ref={input} type="file" accept="image/jpeg,image/png,image/webp" className="sr-only" tabIndex={-1} aria-label="Photo of you"
        onChange={(event) => {
          const file = event.target.files?.[0]
          event.target.value = '' // so the same file can be chosen again
          if (file) upload.mutate(file)
        }}
      />
      <div className="flex items-center gap-4">
        {me.photo_url ? <img src={me.photo_url} alt="Your photo" className="size-24 rounded-full object-cover shadow-clay ring-2 ring-paper" /> : (
          <span className="grid size-24 shrink-0 place-items-center rounded-full border-2 border-dashed border-bark/50 text-bark"><Icon name="plus" size={28} /></span>
        )}
        <div className="min-w-0 flex-1">
          {upload.isPending ? (
            <div>
              <p role="status" className="font-bold">{share < 1 ? 'Uploading your photo' : 'Checking your photo'}</p>
              <div role="progressbar" aria-label="Photo upload" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(share * 100)} className="mt-2 h-2.5 overflow-hidden rounded-full bg-sand">
                <div className="h-full origin-left rounded-full bg-moss-600 transition-transform" style={{ transform: `scaleX(${share})` }} />
              </div>
            </div>
          ) : (
            <div className="flex flex-wrap gap-2.5">
              <Button variant="secondary" onClick={pick}>{me.photo_url ? 'Choose a different photo' : 'Choose a photo'}</Button>
              {me.photo_url && <Button variant="quiet" busy={remove.isPending} busyLabel="Removing" onClick={() => remove.mutate()}>Remove photo</Button>}
            </div>
          )}
        </div>
      </div>
      {problem && <Banner tone="problem" className="mt-4" title="Your photo was not changed">{errorMessage(problem)}</Banner>}
    </section>
  )
}

