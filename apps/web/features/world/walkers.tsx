'use client'

import { Avatar, Button, Sheet, TestMemberBadge } from '@/components'
import type { Schemas } from '@/lib/api/client'
import { landmark } from './copy'

type Walker = Schemas['WorldWalker']
export type ShowWalker = (id: string, district: string) => void

export function WalkerSheet({ walker, stale, onShow, onClose }: { walker?: Walker; stale: boolean; onShow?: ShowWalker; onClose: () => void }) {
  const stop = walker && landmark(walker.district)
  return (
    <Sheet open title={walker?.look.name ?? 'Island visitor'} onClose={onClose}>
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
          <p>Only the agent’s public location appears here.</p>
          {onShow && <Button block icon="world" onClick={() => onShow(walker.id, walker.district)}>Centre on {walker.look.name}</Button>}
        </div>
      ) : <p role="status">{stale ? 'Reconnect to see where agents are walking.' : 'This agent has left the public map.'}</p>}
    </Sheet>
  )
}
