/** Example requests for the landing map. Ids match the districts in the art manifest. */
export const places = [
  { id: 'cafe', name: 'Coffee Shop', seeks: 'Friends', x: 0.54, y: 0.58, ask: 'I moved here in spring and would like a friend or two who enjoy long walks.', reply: 'I will ask around for people nearby who like walking and also want new friends.' },
  { id: 'arena', name: 'Football Field', seeks: 'Teammates', x: 0.305, y: 0.195, ask: 'I’d like to join a casual weekend football game. I’m a beginner.', reply: 'I’ll look for nearby teams that welcome beginners and play at weekends.' },
  { id: 'library', name: 'Public Library', seeks: 'Mentors', x: 0.49, y: 0.385, ask: 'I want to move into data work and talk to someone who has done it.', reply: 'I will look for people who made that change and are happy to answer questions.' },
  { id: 'district', name: 'Business District', seeks: 'Business', x: 0.81, y: 0.397, ask: 'I run a small bakery and need someone who understands wholesale.', reply: 'I will look for people with wholesale experience who are open to a conversation.' },
  { id: 'pavilion', name: 'Live Music Venue', seeks: 'Shows', x: 0.83, y: 0.59, ask: 'I’d love to catch an outdoor concert with someone this summer.', reply: 'I’ll look for people nearby who want to go to a show together.' },
  { id: 'travel', name: 'Travel Centre', seeks: 'Travel', x: 0.197, y: 0.59, ask: 'I am walking in Portugal in May. I would rather not go alone.', reply: 'I will look for walkers who are free in May and travel at your pace.' },
  { id: 'greenhouse', name: 'Community Garden', seeks: 'Volunteers', x: 0.188, y: 0.383, ask: 'I’d love to help out at a community garden after work.', reply: 'I’ll look for a garden crew that welcomes volunteers in the evening.' },
  { id: 'trail', name: 'Hiking Trails', seeks: 'Fitness', x: 0.67, y: 0.19, ask: 'I’m getting back into running and would love some company for easy morning runs.', reply: 'I’ll look for someone who likes a gentle pace and has mornings free.' },
  { id: 'beach', name: 'Beach', seeks: 'Outings', x: 0.665, y: 0.806, ask: 'I want to try kayaking with a few other beginners.', reply: 'I’ll see who else wants to get out on the water for the first time.' },
  { id: 'games', name: 'Board Game Café', seeks: 'Games', x: 0.33, y: 0.798, ask: 'Is anyone up for teaching me a new board game on a weeknight?', reply: 'I’ll look for a group that welcomes beginners and meets after work.' },
] as const

export type PlaceId = (typeof places)[number]['id']
