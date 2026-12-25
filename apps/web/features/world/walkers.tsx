'use client'

import { Avatar, Button, ButtonLink, Sheet, TestMemberBadge } from '@/components'
import type { Visitor } from '@/world/core/events'
import { landmark } from './copy'

export type ShowWalker = (id: string, district: string) => void

/** Another member's agent. `walker` is missing once it is off the map or the connection is lost. */
export function WalkerSheet({ walker, stale, onShow, onClose }: { walker?: Visitor; stale: boolean; onShow?: ShowWalker; onClose: () => void }) {
  const stop = walker && landmark(walker.district)
  const name = walker?.look.name
  return (
    <Sheet open title={name ?? 'Island visitor'} onClose={onClose}>
      {walker && stop ? (
        <div className="space-y-5">
          <div className="flex items-center gap-4">
            <Avatar avatar={walker.look.avatar_id} accent={walker.look.accent} size={104} />
            <div className="min-w-0">
              {walker.look.test_member && <TestMemberBadge className="mb-2" />}
              <p className="font-bold">{stop.name}</p>
              <p className="text-bark">{stop.neighbourhood}</p>
            </div>
          </div>
          <p>{walker.connected && `You’re connected with ${name}’s owner. `}What {name} is looking for stays private.</p>
          <div className="grid gap-3">
            {onShow && <Button block icon="world" onClick={() => onShow(walker.id, walker.district)}>Centre on {name}</Button>}
            {walker.connected && <ButtonLink block replace variant="secondary" href="/chats">Go to your chats</ButtonLink>}
          </div>
        </div>
      ) : <p role="status">{stale ? 'Reconnect to see where agents are walking.' : 'This agent isn’t on the map any more. Its owner may have paused it.'}</p>}
    </Sheet>
  )
}
