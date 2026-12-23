'use client'

import Link from 'next/link'
import { ButtonLink, EmptyState, ErrorState, Icon, Loading, Skeleton } from '@/components'
import { PeoplePicture } from '@/features/connections/person'
import { cadenceLine, standing, type Group } from './group'
import { useGroups } from './use-groups'

export function GroupList() {
  const groups = useGroups()
  if (!groups.data) {
    return groups.isError
      ? <ErrorState error={groups.error} onRetry={() => void groups.refetch()} />
      : <Loading label="Loading your groups" className="space-y-3"><Skeleton className="h-24" /><Skeleton className="h-24" /></Loading>
  }
  const invited = groups.data.filter((group) => group.my_state === 'invited' && group.state !== 'closed')
  const mine = groups.data.filter((group) => group.my_state === 'joined' && group.state !== 'closed')
  const past = groups.data.filter((group) => group.my_state === 'joined' && group.state === 'closed')
  if (!invited.length && !mine.length && !past.length) {
    return (
      <EmptyState title="No groups yet" action={<ButtonLink href="/groups/new" icon="plus">Start a group</ButtonLink>}>
        A group is a shared chat for three to twelve people with one thing in common, like a Sunday run. You can invite people you are already connected to.
      </EmptyState>
    )
  }
  return (
    <div className="space-y-8">
      <Section title="Waiting for your answer" groups={invited} />
      <Section title="Your groups" groups={mine} />
      <ButtonLink href="/groups/new" variant="secondary" icon="plus">Start a group</ButtonLink>
      <Section title="Closed" groups={past} />
    </div>
  )
}

function Section({ title, groups }: { title: string; groups: Group[] }) {
  if (!groups.length) return null
  return (
    <section>
      <h2 className="display mb-3 text-[1.375rem]">{title}</h2>
      <ul className="space-y-3">
        {groups.map((group) => (
          <li key={group.id}>
            <Link href={`/groups/${group.id}`} className="flex items-center gap-4 rounded-lg bg-paper p-4 leading-snug shadow-clay ring-1 ring-ink/10 transition-[background-color,transform] duration-200 ease-settle hover:bg-white active:scale-[0.99]">
              <PeoplePicture people={group.members} size={58} />
              <span className="min-w-0 flex-1">
                <span className="block text-[1.125rem] font-bold [overflow-wrap:anywhere]">{group.name}</span>
                <span className="block text-[0.9375rem]">{standing(group)}</span>
                <span className="block text-[0.9375rem] text-bark">{cadenceLine(group.cadence)}</span>
              </span>
              <Icon name="forward" size={20} className="shrink-0 text-bark" />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  )
}
