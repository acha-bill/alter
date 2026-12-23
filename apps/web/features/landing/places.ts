/** Example requests for the landing map. Ids match the districts in the art manifest. */
export const places = [
  { id: 'cafe', name: 'The Café', seeks: 'Friends', x: 0.448, y: 0.335, ask: 'I moved here in spring and would like a friend or two who enjoy long walks.', reply: 'I will ask around for people nearby who like walking and also want new friends.' },
  { id: 'arena', name: 'The Arena', seeks: 'Teammates', x: 0.19, y: 0.207, ask: 'I’d like to join a casual weekend football game. I’m a beginner.', reply: 'I’ll look for nearby teams that welcome beginners and play at weekends.' },
  { id: 'library', name: 'The Library', seeks: 'Mentors', x: 0.17, y: 0.061, ask: 'I want to move into data work and talk to someone who has done it.', reply: 'I will look for people who made that change and are happy to answer questions.' },
  { id: 'district', name: 'The District', seeks: 'Business', x: 0.499, y: 0.057, ask: 'I run a small bakery and need someone who understands wholesale.', reply: 'I will look for people with wholesale experience who are open to a conversation.' },
  { id: 'studio', name: 'The Studio', seeks: 'Makers', x: 0.83, y: 0.065, ask: 'I write songs and I am looking for someone who sings.', reply: 'I will look for singers who want to make something with another person.' },
  { id: 'pavilion', name: 'The Pavilion', seeks: 'Shows', x: 0.57, y: 0.18, ask: 'I’d love to catch an outdoor concert with someone this summer.', reply: 'I’ll look for people nearby who want to go to a show together.' },
  { id: 'harbour', name: 'The Harbour', seeks: 'Travel', x: 0.857, y: 0.264, ask: 'I am walking in Portugal in May. I would rather not go alone.', reply: 'I will look for walkers who are free in May and travel at your pace.' },
  { id: 'market', name: 'The Market', seeks: 'Community', x: 0.24, y: 0.58, ask: 'I’m new to town. Is there a small group that meets for Sunday brunch?', reply: 'I’ll ask around for a local group with room for one more on Sundays.' },
  { id: 'greenhouse', name: 'The Greenhouse', seeks: 'Volunteers', x: 0.698, y: 0.58, ask: 'I’d love to help out at a community garden after work.', reply: 'I’ll look for a garden crew that welcomes volunteers in the evening.' },
  { id: 'trail', name: 'The Trail', seeks: 'Fitness', x: 0.255, y: 0.78, ask: 'I’m getting back into running and would love some company for easy morning runs.', reply: 'I’ll look for someone who likes a gentle pace and has mornings free.' },
  { id: 'beach', name: 'The Beach', seeks: 'Outings', x: 0.695, y: 0.795, ask: 'I want to try kayaking with a few other beginners.', reply: 'I’ll see who else wants to get out on the water for the first time.' },
] as const

export type PlaceId = (typeof places)[number]['id']
