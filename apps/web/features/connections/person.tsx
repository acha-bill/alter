'use client'

import { useState } from 'react'
import { Avatar, cx, TestMemberBadge } from '@/components'
import type { Schemas } from '@/lib/api/client'

export type Person = Schemas['Person']

/** Shown by the API once an account is closed or suspended. */
export const FORMER_MEMBER = 'Former member'

/**
 * Someone's photo with their agent at its shoulder, or just the agent when there is no
 * photo. Decorative: always write the name next to it.
 */
export function PersonPicture({ person, size = 52, className }: { person: Person; size?: number; className?: string }) {
  const [failed, setFailed] = useState<string>()
  const { agent, photo_url: photo } = person
  if (!photo || photo === failed) return <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={size} className={className} />
  return (
    <span className={cx('relative inline-block shrink-0', className)} style={{ width: size, height: size }}>
      <img src={photo} alt="" width={size} height={size} onError={() => setFailed(photo)} className="size-full rounded-full bg-oat object-cover ring-2 ring-paper" />
      <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={Math.round(size * 0.46)} className="absolute -right-1 -bottom-1" />
    </span>
  )
}

/** Up to three people, overlapping. For groups. */
export function PeoplePicture({ people, size = 52 }: { people: readonly Person[]; size?: number }) {
  if (people.length <= 1) return people[0] ? <PersonPicture person={people[0]} size={size} /> : <Avatar crop="portrait" size={size} />
  const small = Math.round(size * 0.64)
  return (
    <span aria-hidden="true" className="relative inline-block shrink-0" style={{ width: size, height: size }}>
      {people.slice(0, people.length === 2 ? 2 : 3).map((person, i) => (
        <span key={person.id} className="absolute" style={[{ top: 0, left: 0 }, { right: 0, bottom: 0 }, { left: 0, bottom: 0 }][i]}>
          <Face person={person} size={i === 2 ? Math.round(small * 0.72) : small} />
        </span>
      ))}
    </span>
  )
}

/** One round picture without the agent beside it, for small sizes. */
export function Face({ person, size }: { person: Person; size: number }) {
  const [failed, setFailed] = useState<string>()
  if (!person.photo_url || person.photo_url === failed) return <Avatar avatar={person.agent.avatar_id} accent={person.agent.accent} crop="portrait" size={size} />
  return <img src={person.photo_url} alt="" width={size} height={size} onError={() => setFailed(person.photo_url!)} className="rounded-full bg-oat object-cover ring-2 ring-paper" style={{ width: size, height: size }} />
}

export function PersonName({ person, className }: { person: Person; className?: string }) {
  return (
    <span className={cx('inline-flex max-w-full flex-wrap items-center gap-x-2 gap-y-1', className)}>
      <span className="min-w-0 font-bold">{person.first_name}</span>
      {person.test_member && <TestMemberBadge />}
    </span>
  )
}

/** The facts a member has chosen to show: headline, area, rough distance and age range. */
export function personFacts(person: Person): string[] {
  return [person.area_label, person.distance_band, person.age_range && `Aged ${person.age_range}`].filter((fact): fact is string => Boolean(fact))
}
