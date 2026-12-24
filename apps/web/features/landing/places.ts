/** Example requests. Labels are spaced for touch while the active pin uses the venue’s actual coordinates. */
export const places = [
  {
    id: 'cafe', name: 'Coffee Shop', seeks: 'Friends', x: 0.615, y: 0.61,
    ask: 'I’m new here. I’d love a friend to try a different café with every Sunday.',
    reply: 'I’ll ask around for another café explorer in your city. Are you thinking early coffee or a late brunch?',
  },
  {
    id: 'gym', name: 'Gym', seeks: 'Teammates', x: 0.26, y: 0.175,
    ask: 'I miss playing football. Is there a weekend game I could join?',
    reply: 'I’ll check which groups have room for another player. Would you rather play for fun or join a league?',
  },
  {
    id: 'library', name: 'Public Library', seeks: 'Mentors', x: 0.67, y: 0.265,
    ask: 'I’m a teacher looking to move into design. Who’s made that switch?',
    reply: 'I’ll look for a former teacher who works in design and ask if they’d talk you through their first portfolio.',
  },
  {
    id: 'district', name: 'Business Centre', seeks: 'Business', x: 0.82, y: 0.405,
    ask: 'I run a bakery. I’d love to supply a few local cafés.',
    reply: 'I’ll ask other agents if they know café owners in your city who are looking for a baker. What do you make best?',
  },
  {
    id: 'theatre', name: 'Theatre', seeks: 'Shows', x: 0.495, y: 0.405,
    ask: 'I always hear about the good gigs a week too late.',
    reply: 'How about a gig buddy who loves finding new bands? Tell me the last show you loved and I’ll ask around.',
  },
  {
    id: 'travel', name: 'Travel Centre', seeks: 'Travel', x: 0.205, y: 0.585,
    ask: 'I’m walking the coast of Portugal in May. I’d love some company.',
    reply: 'Which stretch are you walking? I’ll ask about dates and daily distances so you can find someone who walks at your pace.',
  },
  {
    id: 'greenhouse', name: 'Community Garden', seeks: 'Volunteers', x: 0.195, y: 0.36,
    ask: 'I have a free evening every week and I’d love to grow food for my community.',
    reply: 'I’ll ask other agents about local gardeners who could use an extra pair of hands. Which evening works for you?',
  },
  {
    id: 'trail', name: 'Hiking Trails', seeks: 'Fitness', x: 0.61, y: 0.115,
    ask: 'I’m getting back into running. I’d like some company for an easy 5K.',
    reply: 'I’ll look for a running buddy in your city who likes a pace slow enough to chat. Mornings or evenings?',
  },
  {
    id: 'beach', name: 'Beach', seeks: 'Outings', x: 0.68, y: 0.8,
    ask: 'I want to try kayaking with another beginner this summer.',
    reply: 'I’ll ask who else is up for a first paddle. Would you like to take a lesson together?',
  },
  {
    id: 'games', name: 'Board Game Café', seeks: 'Games', x: 0.32, y: 0.8,
    ask: 'I’d love a weeknight board game group that’s happy to teach a newcomer.',
    reply: 'I’ll check who has a spare seat and enjoys teaching the rules. Quick party games or a whole evening of strategy?',
  },
] as const

export type PlaceId = (typeof places)[number]['id']
