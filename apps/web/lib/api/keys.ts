import type { QueryClient, QueryKey } from '@tanstack/react-query'
import type { Schemas } from './client'

/**
 * First segment of every query key. Realtime events refetch by these prefixes, so a
 * feature that starts its keys here stays live without any extra code:
 *
 *     useQuery({ queryKey: [...keys.chats, id, 'messages'], ... })
 */
export const keys = {
  me: ['me'],
  config: ['config'],
  catalog: ['catalog'],
  agent: ['agent'],
  personality: ['personality'],
  memories: ['memories'],
  disclosure: ['disclosure'],
  intentions: ['intentions'],
  world: ['world'],
  discoveries: ['discoveries'],
  connections: ['connections'],
  chats: ['chats'],
  groups: ['groups'],
  notifications: ['notifications'],
  billing: ['billing'],
} as const satisfies Record<string, QueryKey>

export type RealtimeType = Schemas['RealtimeEvent']['type']

/** What to read again after each event. `keys.me` carries the unread counts. */
const affected: Record<Exclude<RealtimeType, 'ready' | 'error'>, QueryKey[]> = {
  'world.event': [keys.world, keys.intentions],
  'discovery.updated': [keys.world, keys.discoveries, keys.connections, keys.me],
  'conversation.updated': [keys.chats, keys.connections, keys.me],
  'message.created': [keys.chats, keys.me],
  'group.updated': [keys.groups, keys.chats, keys.me],
  'notification.created': [keys.notifications, keys.me],
  'disclosure.requested': [keys.world, keys.disclosure, keys.me],
  'intention.updated': [keys.intentions, keys.world],
  'agent.message': [keys.agent],
  'me.updated': [keys.me, keys.world],
}

export function refreshAfter(client: QueryClient, type: RealtimeType) {
  if (type === 'ready' || type === 'error') return
  for (const queryKey of affected[type] ?? []) void client.invalidateQueries({ queryKey })
}
