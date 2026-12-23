import { expect, it } from 'vitest'
import { redirectFor } from './onboarding-route'

it.each([
  ['/world', 'eligibility', '/onboarding'],
  ['/chats/1', 'intention', '/onboarding'],
  ['/onboarding', 'agent', null],
  ['/onboarding', 'done', '/world'],
  ['/settings', 'done', null],
] as const)('%s at step %s goes to %s', (path, step, expected) => expect(redirectFor(path, step)).toBe(expected))
