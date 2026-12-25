import { expect, it } from 'vitest'
import { answersFor } from './approach'

it.each([
  ['how monogamous are you?', ['Very', 'Somewhat', 'Not at all']],
  ['How important is religion to you?', ['Very', 'Somewhat', 'Not at all']],
  ['How often do you drink?', ['Often', 'Sometimes', 'Rarely', 'Never']],
  ['Have you launched an app before?', ['Yes', 'No']],
  ['do you smoke or drink', ['Yes', 'No']],
  ['Are you free on weekends or not?', ['Yes', 'No']],
  ['Do you prefer to stay in or go out?', ['Stay in', 'Go out']],
  ['Would you rather have tea, coffee or water?', ['Have tea', 'Coffee', 'Water']],
  ['Are you a morning person or a night owl?', ['A morning person', 'A night owl']],
  ['Are you vegan, vegetarian, or neither?', ['Vegan', 'Vegetarian', 'Neither']],
  // One of our own questions keeps its own answers, however it is typed.
  ['what pace of play do you enjoy?', ['Casual', 'Competitive', 'Both']],
])('offers answers to tap for “%s”', (question, answers) => {
  expect(answersFor(question)).toEqual(answers)
})

it.each(['What do you play on?', 'How are you?', 'How old are you?', 'How many children do you have?', 'Where are you from?', 'Tell me about you', 'Do', ''])('leaves “%s” to be answered in words', question => {
  expect(answersFor(question)).toEqual([])
})
