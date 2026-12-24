// The first choice sets the tone, the second sets the direction of the
// follow-up. These are instructions for the agent, never profile traits.
const tones = ['gentle', 'playful', 'direct'] as const
const aims = ['listen', 'check', 'plan'] as const
type Tone = typeof tones[number]
type Aim = typeof aims[number]
export type VoiceAnswers = { tone?: Tone; aim?: Aim }

type Scene = {
  opening: [question: string, gentle: string, playful: string, direct: string]
  followup: [question: string, listen: string, check: string, plan: string]
}

const scenes: Record<string, Scene> = {
  dating: {
    opening: ['How should I break the ice?', 'Ask gently about a perfect Sunday', 'Try a playful first-date question', 'Ask what kind of relationship they want'],
    followup: ['If there’s a spark, what matters next?', 'Ask what makes them feel at ease', 'Check whether you want the same pace', 'Explore an idea for a first date'],
  },
  entrepreneurship: {
    opening: ['How should I open a co-founder conversation?', 'Ask what drew them to the idea', 'Try a “what if we built this?” pitch', 'Get straight to the business problem'],
    followup: ['If the idea sounds promising, what comes next?', 'Hear how they’ve worked with a partner', 'Check what each person could commit', 'Explore a small project to try together'],
  },
  professional_networking: {
    opening: ['How should I start a professional conversation?', 'Ask about work they’re proud of', 'Ask which industry rule they’d rewrite', 'Get straight to what you could exchange'],
    followup: ['If your work overlaps, where should I take it?', 'Hear about a recent challenge', 'Check how your experience fits together', 'Explore a topic for a short call'],
  },
  friendship: {
    opening: ['How should I make a new friend feel welcome?', 'Ease in with a familiar hobby', 'Ask for a funny local recommendation', 'Ask what they’d like to do together'],
    followup: ['If you have something in common, what’s next?', 'Hear how they got into it', 'Check how often they like to meet', 'Find a low-key first outing'],
  },
  sports: {
    opening: ['How should I approach a potential teammate?', 'Ask what they enjoy about playing', 'Ask which move they wish they’d mastered', 'Ask about their level of play'],
    followup: ['If you play the same sport, what should I explore?', 'Hear about their favourite game', 'Check your pace and skill levels', 'Find a time for a practice session'],
  },
  mentorship: {
    opening: ['How should I start a mentoring conversation?', 'Ask who helped them get started', 'Ask what they’d tell their younger self', 'Describe the skill you want to work on'],
    followup: ['If there’s a good fit, what should I explore?', 'Hear about a lesson that stuck', 'Check how they prefer to give feedback', 'Find a focus for a first session'],
  },
  travel: {
    opening: ['How should I approach a travel companion?', 'Ask about a place they love', 'Ask where they’d go with a free ticket', 'Compare destinations and travel dates'],
    followup: ['If your routes overlap, what’s next?', 'Hear their best travel story', 'Check how tightly they plan their days', 'Explore an outing you could share'],
  },
  entertainment: {
    opening: ['How should I start talking about a night out?', 'Ask about a show they enjoyed', 'Invite a guilty-pleasure recommendation', 'Ask what they want to see next'],
    followup: ['If your tastes overlap, where should I take it?', 'Hear what made a show memorable', 'Check what kind of venue they prefer', 'Explore a specific event together'],
  },
  community: {
    opening: ['How should I start a community conversation?', 'Ask where they’ve felt welcome', 'Ask which local tradition they’d invent', 'Ask what they want to get involved in'],
    followup: ['If you care about the same cause, what’s next?', 'Hear what brought them to it', 'Check how they want to contribute', 'Look for a gathering you could join'],
  },
  learning: {
    opening: ['How should I start with a study partner?', 'Ask what sparked their interest', 'Try a lighthearted quiz question', 'Ask what they want to master'],
    followup: ['If you share a learning goal, what’s next?', 'Hear what helps them learn', 'Check your experience and pace', 'Explore a first practice exercise'],
  },
  parenthood: {
    opening: ['How should I approach another parent?', 'Ask what support feels helpful', 'Ask about a small win this week', 'Ask what kind of meetup they want'],
    followup: ['If you’re looking for similar support, what’s next?', 'Hear what makes a group welcoming', 'Check what times generally work', 'Explore a low-key public meetup'],
  },
  creative_collaboration: {
    opening: ['How should I approach a creative collaborator?', 'Ask about a project they love', 'Try an unexpected creative prompt', 'Ask what they want to make'],
    followup: ['If the idea clicks, what should I explore?', 'Hear what inspires their work', 'Check how you’d divide the work', 'Find a small experiment to try'],
  },
  fitness: {
    opening: ['How should I approach a workout partner?', 'Ask what keeps them motivated', 'Ask which exercise they’d happily skip', 'Compare training goals'],
    followup: ['If your goals line up, what comes next?', 'Hear what makes a workout enjoyable', 'Check training pace and intensity', 'Explore a first workout together'],
  },
  volunteering: {
    opening: ['How should I start talking about volunteering?', 'Ask what cause matters to them', 'Ask how they’d spend a bonus day off', 'Ask where they’d like to help'],
    followup: ['If you care about the same project, what’s next?', 'Hear about a rewarding experience', 'Check what time they can give', 'Look for a shift you could share'],
  },
  shared_activities: {
    opening: ['How should I approach an activity partner?', 'Ask what they enjoy doing', 'Ask what they’d try just once', 'Ask if they’re up for the activity'],
    followup: ['If they’re interested, what should I explore?', 'Hear about the last time they tried it', 'Check how often they’d like to go', 'Find a first activity to try together'],
  },
  general: {
    opening: ['How should I start the conversation?', 'Ease in with a shared interest', 'Try a lighthearted question', 'Get straight to what you’re looking for'],
    followup: ['If there’s common ground, where should I take it?', 'Ask about their experience', 'Check the details that matter', 'Explore a possible next step'],
  },
}

export function voiceScenario(category?: string) {
  const scene = scenes[category ?? ''] ?? scenes.general!
  const [first, ...openings] = scene.opening
  const [next, ...followups] = scene.followup
  return {
    opening: { legend: first, options: tones.map((value, i) => ({ value, label: openings[i]! })) },
    followup: { legend: next, options: aims.map((value, i) => ({ value, label: followups[i]! })) },
  }
}

const combinations = {
  gentle: { listen: 'warm_encourager', check: 'quiet_observer', plan: 'gracious_host' },
  playful: { listen: 'storyteller', check: 'dry_wit', plan: 'bold_starter' },
  direct: { listen: 'curious_explorer', check: 'careful_researcher', plan: 'practical_planner' },
}

const openingOnly = { gentle: 'calm_agent', playful: 'playful_sidekick', direct: 'straight_shooter' }
const openingReason = { gentle: 'a gentle opening', playful: 'a playful start', direct: 'a direct opening' }
const followupReason = { listen: 'room for their story', check: 'a closer look at the details', plan: 'a concrete next step' }

export function recommendVoice({ tone, aim }: VoiceAnswers) {
  const id = tone && aim ? combinations[tone][aim] : tone ? openingOnly[tone] : aim ? combinations.direct[aim] : undefined
  if (!id) return
  const reasons = [tone && openingReason[tone], aim && followupReason[aim]].filter(Boolean)
  return { id, reason: `You chose ${reasons.join(' and ')}.` }
}
