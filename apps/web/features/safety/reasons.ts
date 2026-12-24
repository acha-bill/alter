import type { paths } from '@/lib/api/schema'

export type ReportReason = paths['/v1/reports']['post']['requestBody']['content']['application/json']['reason']

/** Everyday words first. Shared by the report form and the moderation queue. */
export const reasons: { value: ReportReason; label: string; description: string }[] = [
  { value: 'harassment', label: 'Harassment or threats', description: 'Insults, pressure, threats, or not taking no for an answer.' },
  { value: 'inappropriate', label: 'Sexual or offensive messages', description: 'Anything unwanted, hateful or explicit.' },
  { value: 'unsafe_meeting', label: 'I felt unsafe when we met', description: 'Something that happened in person, or was planned to.' },
  { value: 'fake_profile', label: 'Not who they say they are', description: 'A fake name, photo or story.' },
  { value: 'spam', label: 'Selling, spam or a scam', description: 'Asking for money, advertising or suspicious links.' },
  { value: 'underage', label: 'Seems to be under 18', description: 'Say Hi For Me is only for adults.' },
  { value: 'other', label: 'Something else', description: 'Tell us in your own words below.' },
]

export const reasonLabel = (reason: string) => reasons.find(({ value }) => value === reason)?.label ?? 'Something else'
