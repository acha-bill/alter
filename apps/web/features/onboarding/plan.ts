import type { IntentionInput } from '@/features/agent/draft-summary'
import { sentence, timesText } from '@/features/memories/copy'
import { inSentence } from '@/features/world/copy'
import type { Place } from '@/lib/place'

export function districtName(name?: string) {
  return name ? inSentence({ id: '', name }) : 'the island'
}

const toYou = (text: string) => text.replace(/\bmy\b/gi, 'your').replace(/\bme\b/gi, 'you')
const phrase = (text: string) => text.trim().replace(/[.!?]+$/, '')

// Keep unusual goals in the member’s own words instead of guessing at their meaning.
function goalText(objective: string) {
  const goal = phrase(objective)
  const match = /^(?:(?:I(?:’d|'d| would) (?:like|love) to|I want to) )?(?:find|meet|connect with|look for) (.+)$/i.exec(goal)
  if (!match || /\b(?:I|we|our|us)\b/i.test(match[1]!)) return `I’ll start with what you said about “${goal}”.`
  return `I’ll look for ${toYou(match[1]!.replace(/^me /i, ''))}.`
}

export function describePlan(draft: IntentionInput, place: Place | null) {
  const goal = goalText(draft.objective ?? '')
  const parts = [goal]
  const times = timesText(draft.availability ?? [])
  const when = times === 'Any time' ? '' : ` on ${times.replace(/^Week/, 'week')}`
  // With a place the search always covers it. Online comes on top.
  const where = !place ? '' : place.wide ? ` anywhere in ${place.name}` : ` within ${draft.max_distance_km ?? 25} km of central ${place.name}`
  const online = draft.remote_ok ? (where ? ' or online' : ' online') : ''
  const group = draft.mode === 'group'
  if (group) parts.push(draft.group_size ? `I’ll aim for a group of ${draft.group_size}, including you.` : 'I’ll look for a group you can join.')
  if (where || online || when || draft.recurrence === 'recurring') {
    parts.push(`I’ll ask around to see who can meet${draft.recurrence === 'recurring' ? ' regularly' : ''}${when}${where}${online}.`)
  }
  if (draft.level && draft.level !== 'any' && !goal.toLowerCase().includes(draft.level)) parts.push(`I’ll focus on people at ${draft.level} level.`)

  // A parser can also extract a requirement already present in the opening sentence.
  const seen = goal.toLowerCase()
  const details = (items: typeof draft.requirements) => sentence((items ?? [])
    .map(item => toYou(phrase(item.label)).replace(/^(Can|Must|Willing|Enjoys|Has|Is)\b/, word => word.toLowerCase()))
    .filter(label => !seen.includes(label.toLowerCase()) && !(label === 'willing to mentor' && /\bmentor\b/.test(seen))))
  const required = details(draft.requirements)
  const preferred = details(draft.preferences)
  if (required) parts.push(`I’ll check that they ${/^(can|have|are|enjoy|like|speak|live)\b/i.test(required) ? required : 'meet your condition of “' + required + '”'}.`)
  if (preferred) parts.push(`I’ll give priority to people who ${preferred.replace(/^willing to /i, 'are willing to ')}.`)
  if (draft.exclusions?.length) parts.push(`I’ll rule out ${sentence(draft.exclusions.map(item => toYou(phrase(item.label))))}.`)
  if (draft.expires_at) parts.push(`I’ll stop looking on ${new Date(draft.expires_at).toLocaleDateString('en-GB', { dateStyle: 'long' })}.`)
  return parts.join(' ')
}
