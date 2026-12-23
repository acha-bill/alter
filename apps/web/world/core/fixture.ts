import { readFileSync } from 'node:fs'
import path from 'node:path'
import type { ArtManifest } from '@/lib/art'
import { parseWorldArt } from './art'
import type { AgentLook, World, WorldEvent } from './events'

/** The shipped map, so tests fail if new art breaks a path. */
export const manifest = JSON.parse(readFileSync(path.join(import.meta.dirname, '../../public/art/manifest.json'), 'utf8')) as ArtManifest
export const art = parseWorldArt(manifest)!

export const look = (name: string, avatar_id = 'moss'): AgentLook => ({ name, avatar_id, accent: `${avatar_id}-x`, accessory: 'none' })

export function world(activity: Partial<World['activity']> = {}, rest: Partial<World> = {}): World {
  return {
    agent: { ...look('Milo'), id: 'a1', personality_id: 'p', home_theme: 'default', autonomy: 'balanced', paused: false } as unknown as World['agent'],
    activity: { state: 'home', text: 'Milo is at home.', district: null, intention_id: null, partner: null, checks: [], ...activity },
    neighbours: [],
    totals: { exploring_now: null },
    last_seq: 0,
    ...rest,
  }
}

export const event = (seq: number, kind: WorldEvent['kind'], rest: Partial<WorldEvent> = {}): WorldEvent => ({
  seq, id: `e${seq}`, kind, district: null, text: `${kind} ${seq}`, refs: {}, created_at: '2026-01-01T10:00:00Z', ...rest,
})
