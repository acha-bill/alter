import type { ReactNode } from 'react'
import { timesText } from '@/features/memories/copy'
import type { Schemas } from '@/lib/api/client'

export type IntentionInput = Schemas['IntentionInput']

const levels = { beginner: 'Beginner', intermediate: 'Intermediate', advanced: 'Advanced', any: 'Any level' }

export function whereText({ remote_ok: online, max_distance_km: km }: IntentionInput): string {
  // The API searches within 25 km when nothing was said.
  if (online && km === undefined) return 'Online, from anywhere'
  return `Within ${(km ?? 25).toLocaleString('en')} km of your city centre${online ? ', or online' : ''}`
}

/** Every detail the search will use, including the ones nobody mentioned. */
export function draftRows(draft: IntentionInput, category?: string): [string, string][] {
  const rows: [string, string | undefined][] = [
    ['Kind', category],
    ['Who with', draft.mode === 'group' ? `A group${draft.group_size ? ` of ${draft.group_size}, counting you` : ''}` : 'One person'],
    ['Where', whereText(draft)],
    ['When', timesText(draft.availability ?? [])],
    ['Level', draft.level ? levels[draft.level] : undefined],
    ['Must have', draft.requirements?.length ? draft.requirements.map(({ label }) => label).join(', ') : undefined],
    ['Nice to have', draft.preferences?.length ? draft.preferences.map(({ label }) => label).join(', ') : undefined],
    ['Leave out', draft.exclusions?.length ? draft.exclusions.map(({ label }) => label).join(', ') : undefined],
    ['How often', draft.recurrence === 'recurring' ? 'Regularly' : 'Once'],
    ['Stops looking', draft.expires_at ? new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(draft.expires_at)) : undefined],
  ]
  return rows.filter((row): row is [string, string] => Boolean(row[1]))
}

/** The search card: what the agent understood, before anything starts. */
export function DraftSummary({ draft, category, where, children }: { draft: IntentionInput; category?: string; where?: string; children?: ReactNode }) {
  return (
    <div className="rounded-lg bg-paper px-5 py-5 shadow-clay ring-1 ring-ink/10">
      <p className="display text-[1.5rem]">{draft.objective || 'Not described yet'}</p>
      <dl className="mt-3">
        {draftRows(draft, category).map(([term, value]) => (
          <div key={term} className="grid grid-cols-[6.25rem_1fr] gap-3 border-t border-dashed border-ink/20 py-2 leading-snug">
            <dt className="text-bark">{term}</dt>
            <dd className="font-bold">{term === 'Where' && where ? where : value}</dd>
          </div>
        ))}
      </dl>
      {children}
    </div>
  )
}
