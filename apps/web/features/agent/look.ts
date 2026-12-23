import type { Agent, Catalog } from './data'

export type Look = { avatar_id: string; accent: string; accessory: string; personality_id: string; name: string }
export const NAME_LENGTH = 24

/**
 * The look we show first beside each personality. It is only a starting point: looks and
 * personalities are independent, and the screen says so.
 */
const pairs: Record<string, string> = {
  warm_encourager: 'moss',
  quiet_observer: 'dusk',
  playful_sidekick: 'sprig',
  straight_shooter: 'quill',
  curious_explorer: 'fold',
  practical_planner: 'reed',
  gracious_host: 'ember',
  careful_researcher: 'coil',
  bold_starter: 'orbit',
  dry_wit: 'umber',
  calm_agent: 'cairn',
  storyteller: 'skein',
}

export function avatarFor(personality: string, catalog: Catalog): string {
  const id = pairs[personality]
  return catalog.avatars.some((avatar) => avatar.id === id) ? id! : catalog.avatars[0]!.id
}

/** Each avatar has its own colours and accessories, so a new one starts with its first of each. */
export function wearing(avatar: string, catalog: Catalog): Pick<Look, 'avatar_id' | 'accent' | 'accessory'> {
  const found = catalog.avatars.find(({ id }) => id === avatar) ?? catalog.avatars[0]!
  return { avatar_id: found.id, accent: found.accents[0]?.id ?? 'default', accessory: found.accessories.find((item) => !item.premium)?.id ?? 'none' }
}

export function startingLook(personality: string, catalog: Catalog): Look {
  return { ...wearing(avatarFor(personality, catalog), catalog), personality_id: personality, name: '' }
}

/** The saved look, with "default" replaced by the item it stands for. */
export function lookFrom(agent: Agent, catalog: Catalog): Look {
  const first = catalog.avatars.find(({ id }) => id === agent.avatar_id)?.accents[0]?.id
  const accent = agent.accent ?? 'default'
  return { avatar_id: agent.avatar_id, accent: accent === 'default' && first ? first : accent, accessory: agent.accessory ?? 'none', personality_id: agent.personality_id, name: agent.name }
}

export const tidyName = (name: string) => name.trim().replace(/\s+/g, ' ')
export const nameProblem = (name: string) => (tidyName(name) ? undefined : 'Give your agent a name first. Any word you like will do.')

/** The API marks the made-up update as an example. The screen shows that as a label instead of part of the speech. */
export function splitVoice(text: string): { hello: string; example: string } {
  const mark = 'Example: '
  const at = text.indexOf(mark)
  if (at < 0) return { hello: text.trim(), example: '' }
  return { hello: text.slice(0, at).trim(), example: text.slice(at + mark.length).trim() }
}
