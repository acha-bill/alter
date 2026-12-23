'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { Banner, Button, ConfirmAction, Icon, TextField } from '@/components'
import { uploadPhoto } from '@/features/onboarding/photo'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import type { Me } from '@/lib/me'
import { Saved } from './saved'
import { Part } from './sections'
import { useUpdateMe } from './use-settings'

export function Profile({ me }: { me: Me }) {
  const save = useUpdateMe()
  const [name, setName] = useState(me.first_name)
  const [headline, setHeadline] = useState(me.headline)
  const [tried, setTried] = useState(false)
  const same = name.trim() === me.first_name && headline.trim() === me.headline
  const edit = (set: (text: string) => void) => (text: string) => { set(text); save.reset() }
  return (
    <>
      <Photo me={me} />
      <form
        noValidate
        className="space-y-6"
        onSubmit={(event) => {
          event.preventDefault()
          setTried(true)
          if (name.trim()) save.mutate({ first_name: name.trim(), headline: headline.trim() })
        }}
      >
        <TextField label="First name" hint="People your agent introduces you to see this. We never ask for a last name." maxLength={40} autoComplete="given-name" value={name} onChange={(event) => edit(setName)(event.target.value)} error={tried && !name.trim() && 'Write your first name.'} />
        <TextField label="One line about you" optional hint="Shown under your name in introductions and groups. Leave out contact details and addresses." placeholder="Learning to climb, badly" maxLength={120} value={headline} onChange={(event) => edit(setHeadline)(event.target.value)} />
        <div className="space-y-3">
          <Button type="submit" busy={save.isPending} busyLabel="Saving" disabled={same}>Save name and line</Button>
          <Saved save={save}>Saved. People see the change from now on.</Saved>
        </div>
      </form>
      <p className="flex gap-2.5 text-[0.9375rem] text-bark"><Icon name="lock" size={20} className="shrink-0" />Your birth date and email address cannot be changed here. Nobody else sees them, only an age range where you allow it.</p>
    </>
  )
}

function Photo({ me }: { me: Me }) {
  const client = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const [share, setShare] = useState(0)
  const [failed, setFailed] = useState<string>()
  const upload = useMutation({
    mutationFn: (file: File) => uploadPhoto(file, setShare),
    onSuccess: (next) => client.setQueryData(keys.me, next),
  })
  const remove = useMutation({
    mutationFn: () => call(api.DELETE('/v1/me/photo')),
    onSuccess: () => {
      client.setQueryData<Me>(keys.me, (now) => now && { ...now, photo_url: null })
      upload.reset()
    },
  })
  const shown = me.photo_url && me.photo_url !== failed ? me.photo_url : null
  return (
    <Part title="Photo">
      <div className="flex flex-wrap items-center gap-5">
        {shown
          ? <img src={shown} alt="Your photo" width={112} height={112} onError={() => setFailed(shown)} className="size-28 rounded-full bg-oat object-cover shadow-clay ring-3 ring-paper" />
          : <span className="grid size-28 place-items-center rounded-full border-3 border-dashed border-ink/25 bg-oat/60 text-center text-[0.9375rem] leading-tight text-bark">{me.photo_url ? 'Photo not shown' : 'No photo'}</span>}
        <div className="flex flex-wrap gap-3">
          <Button variant="secondary" busy={upload.isPending} busyLabel={share < 1 ? `Uploading, ${Math.round(share * 100)}%` : 'Nearly done'} onClick={() => input.current?.click()}>{me.photo_url ? 'Choose another photo' : 'Add a photo'}</Button>
          {me.photo_url && (
            <ConfirmAction
              trigger={(open) => <Button variant="quiet" disabled={upload.isPending} onClick={open}>Remove photo</Button>}
              title="Remove your photo?"
              consequence="The file is deleted. People you are connected to see only your agent, as everybody else already does."
              confirmLabel="Remove photo"
              cancelLabel="Keep it"
              danger
              errorMessage={errorMessage}
              onConfirm={() => remove.mutateAsync()}
            />
          )}
        </div>
      </div>
      <input
        ref={input}
        type="file"
        accept="image/jpeg,image/png,image/webp"
        aria-label="Photo file"
        className="sr-only"
        tabIndex={-1}
        onChange={(event) => {
          const file = event.target.files?.[0]
          event.target.value = ''
          if (!file) return
          setShare(0)
          setFailed(undefined)
          upload.mutate(file)
        }}
      />
      <p className="text-[0.9375rem] text-bark">Only people you are connected to can see it. Until then they see your agent. We remove hidden details, such as where the photo was taken.</p>
      <p role="status" className="text-[0.9375rem] font-bold text-moss-700">{upload.isSuccess ? 'Your photo is saved.' : remove.isSuccess && !me.photo_url ? 'Your photo is removed.' : ''}</p>
      {upload.isError && <Banner tone="problem">{errorMessage(upload.error)}</Banner>}
    </Part>
  )
}
