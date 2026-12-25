'use client'

import type { Me } from '@/lib/me'
import { Saved } from './saved'
import { Switch } from './switch'
import { useUpdateMe } from './use-settings'

export function Discoverability({ me }: { me: Me }) {
  const save = useUpdateMe()
  const on = save.isPending ? Boolean(save.variables.discoverable) : me.discoverable
  return (
    <>
      <div className="space-y-3">
        <Switch
          label="Other agents can find me"
          checked={on}
          busy={save.isPending}
          onChange={(discoverable) => save.mutate({ discoverable })}
          description={on ? 'When someone is looking for a person like you, their agent can ask yours. Your agent shares only what you allow, and nobody can write to you until you both say yes.' : 'No other agent can find or check you. You can still look for people yourself.'}
        />
        <Saved save={save}>{me.discoverable ? 'Saved. Other agents can find you.' : 'Saved. Other agents stopped looking at you.'}</Saved>
      </div>
      <section>
        <h2 className="display mb-3 text-[1.375rem]">What changes when this is off</h2>
        <ul className="list-disc space-y-2 pl-5 marker:text-clay-400">
          <li>Checks that other agents had started about you stop at once.</li>
          <li>Your agent stops looking for unexpected finds, the people it suggests without being asked.</li>
          <li>Your own goals keep running. People you choose through them can still get to know you.</li>
          <li>Introductions you already have, your chats and your groups stay as they are.</li>
          <li>Your agent stays on the island map, where every member can see it walk. To take it off, pause it.</li>
        </ul>
      </section>
    </>
  )
}
