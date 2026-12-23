/** Example requests for the landing map. Ids match the districts in the art manifest. */
export const places = [
  { id: 'cafe', name: 'The Café', seeks: 'Friends', x: 0.455, y: 0.72, ask: 'I moved here in spring and would like a friend or two who enjoy long walks.', reply: 'I will ask around for people nearby who like walking and also want new friends.' },
  { id: 'arena', name: 'The Arena', seeks: 'Teammates', x: 0.17, y: 0.42, ask: 'I am new to tennis. Find me someone patient to play with at weekends.', reply: 'I will look for beginners near you who are free on Saturdays or Sundays.' },
  { id: 'library', name: 'The Library', seeks: 'Mentors', x: 0.235, y: 0.16, ask: 'I want to move into data work and talk to someone who has done it.', reply: 'I will look for people who made that change and are happy to answer questions.' },
  { id: 'district', name: 'The District', seeks: 'Business partners', short: 'Business', x: 0.5, y: 0.13, ask: 'I run a small bakery and need someone who understands wholesale.', reply: 'I will look for people with wholesale experience who are open to a conversation.' },
  { id: 'studio', name: 'The Studio', seeks: 'Collaborators', short: 'Makers', x: 0.77, y: 0.17, ask: 'I write songs and I am looking for someone who sings.', reply: 'I will look for singers who want to make something with another person.' },
  { id: 'pavilion', name: 'The Pavilion', seeks: 'Groups', x: 0.63, y: 0.32, ask: 'I would love a small book club. Six people at most.', reply: 'I will look for readers who prefer small groups, and ask each one before inviting them.' },
  { id: 'harbour', name: 'The Harbour', seeks: 'Travel companions', short: 'Travel', x: 0.87, y: 0.46, ask: 'I am walking in Portugal in May. I would rather not go alone.', reply: 'I will look for walkers who are free in May and travel at your pace.' },
] as const

export type PlaceId = (typeof places)[number]['id']
