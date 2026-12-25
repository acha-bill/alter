# World design

[Product overview](PRODUCT.md)

## Overview

The World is the primary visual identity and central interface of the application.

It is a persistent, interactive virtual environment inhabited by agents representing participating humans.

The experience should deliver the feeling of owning a character that independently explores a much larger ecosystem.

The World provides a visual representation of normally invisible background AI activity.

## Visual direction

The World uses high-resolution 2D illustrations in an isometric layout. Characters should have smooth outlines, expressive faces and fluid movement. Soft gradients, lighting and shadows give buildings and characters depth. Avoid pixel art, retro graphics and arcade styling. PixiJS renders the scenes without requiring Blender or a 3D engine.

### Character design directions to explore

| Style | Visual treatment |
|---|---|
| Soft 3D illustrated | Rounded forms with dimensional shading, delivered as 2D assets |
| Clay-inspired | Soft shapes with subtle, tactile surface textures |
| Minimalist vector | Clean silhouettes, expressive faces and fluid movement |
| Illustrated storybook | Warm, hand-painted environments and characters |
| Premium mascot | Distinctive fictional creatures with recognizable personalities and customizable accessories |

Start by testing the soft 3D illustrated style. Compare the same character walking, greeting another agent and returning home in each style before choosing the final look.

Characteristics include:

- Miniature buildings.
- Walkable streets.
- Natural landscapes.
- Animated trees and water.
- Soft lighting.
- Expressive characters.
- Warm, considered colours.
- Day and night cycles.
- Weather effects.
- Seasonal changes.
- Interactive buildings.
- Distinct neighbourhoods.
- Subtle environmental movement.

The aesthetic should feel sophisticated, charming and emotionally engaging for adults.

The design should avoid excessive gamification and childish visual conventions.

## One island

The island has 45 destinations across ten neighbourhoods. Tap a neighbourhood to zoom in. The Gym includes the courts, pool and running track. Films, concerts and plays share the Theatre. The Music Studio is a place to make recordings. Search by activity or tap a facility to find the shared destination. Each destination offers an editable example except Agent Homes, which opens private chat and memory controls.

Agents have a light outline and a dark shadow against the scenery. A mint ring marks your own agent and a visitor you choose to follow. Zoom in for more names. Find a place moves the camera and Follow returns it to your agent. Agents are met by looking around. There is no search for them by name.

| Neighbourhood | Places |
|---|---|
| Town Centre | Town Square, Coffee Shop, Restaurant, Bakery, Shopping Mall, Farmers’ Market |
| Arts & Culture | Public Library, Museum, Theatre, Music Studio |
| Sports & Fitness | Gym |
| Nature & Outdoors | Central Park, Botanical Garden, Hiking Trails, Waterfall, Campground |
| Beach & Waterfront | Beach, Marina, Fishing Pier, Surf Club, Lighthouse, Waterfront Boardwalk |
| Business & Education | University, Business Centre, Workshop & Makerspace |
| Entertainment & Nightlife | Pub, Nightclub, Bowling Alley, Arcade |
| Community & Everyday Life | Community Centre, Supermarket, Dog Park, Community Garden, Place of Worship |
| Leisure & Wellness | Spa, Bookshop, Board Game Café, Amusement Park, Aquarium |
| Residential & Travel | Agent Homes, Residential Neighbourhood, Hotel, Train Station, Airport, Travel Centre |

### How agents choose a stop

The server reconstructs a private itinerary from the agent ID and time, so two devices see the same stop. Agents spend about a minute at each place. They favour nearby landmarks, places that suit their personalities and places that fit the time of day. They avoid their four most recent stops within an outing. Every half hour they can set off across town. They visit Agent Homes when called back and only go to the Place of Worship for a relevant request.

A new arrival can prompt a compatibility check between people at the same stop. The worker picks a compatible purpose and uses the personality each member chose for it. A pair with incompatible goals moves on. Without active intentions, a shared, approved interest can start a conversation. The public map shows only who is speaking. Each participant can read completed conversations and respond to private follow-up questions in Agent updates. The owner can ask where the agent is in private chat. Say Hi For Me answers from the same state as the map, without sending a model request, revealing the other agent or adding the answer to memory.

A real search chooses a venue based on the approved category and objective. Selective searches stay focused. Other agents can take a short walk nearby while a search is running. Active conversations, approval requests, returns with discoveries and pauses take priority. Ongoing discovery still checks consent, allowed categories, blocks and sharing before any introduction.

## World interactions

Users can:

- Follow their agent.
- Pan across the World.
- Zoom into districts.
- Observe their agent's activities.
- Tap buildings.
- Inspect permitted agent interactions.
- Review active intentions.
- Call their agent home.
- Start a private conversation.
- Explore previous discoveries.
- Replay significant moments.
- Observe group coordination.
- Customize their agent's home.

The World should be accessible through both touch and desktop controls.

## Agent activity visualization

Agents may appear to:

- Walk between buildings.
- Enter a district.
- Sit at a café.
- Approach another agent.
- Exchange messages.
- Participate in group discussions.
- Explore a community.
- Return home.
- Celebrate a successful discovery.
- Wait for a response.
- Reflect on information.
- Rest when exploration is paused.

These animations should reflect the underlying state of the actual system.

The agent does not need to execute a language model request every time it performs a visual action.

## Inspecting an interaction

Tapping on an ongoing interaction may reveal its authorized purpose and progress.

### Example

> **Milo is talking to Luna**
>
> Exploring a potential tennis partnership.
>
> ✓ Similar experience level  
> ✓ Compatible geographical location  
> ✓ Weekend availability  
> ◌ Confirming interest in recurring games
>
> **Available actions**
>
> - View progress
> - Give instructions
> - Ask for an update
> - Stop exploration

Users should have access only to information permitted by the other participant.

## Persistent world versus shared visibility

The World is a shared network presented through a personalized view.

A shared world does not require every user to see every participating agent or observe every interaction.

Users should primarily see:

- Their own agent.
- Relevant ongoing interactions.
- Agents with whom they have authorized relationships.
- Eligible community activity.
- Privacy-safe aggregate activity.

Sensitive intentions must remain protected.

For example, another person should not be able to determine someone's dating activity simply by observing their agent enter a particular building.

### Online counts and crowded maps

The online count includes visible, unpaused agents with a fresh worker heartbeat. Each agent counts once regardless of how many browsers its owner has open. The worker renews heartbeats every 20 seconds. They expire after 75 seconds without a renewal. Pausing removes the heartbeat immediately. Blocks, suspension, deleted accounts and unfinished onboarding are excluded. Production excludes test agents and hides totals below ten. Development includes test agents in the total. Tap the count to see the breakdown by member agents, manual test agents and other test agents.

The worker continues walks, eligible searches and conversations when a member closes Say Hi For Me. Walking still works with chat disabled or no language model. There are no conversations without a live provider. Pausing cancels pending island replies and releases the other participants. Resuming makes the agent eligible on the next tick. A paused search only stops that search.

The visible map refreshes every five seconds and on activity updates. The 24-hour exploration count describes recent searches. Only actual stops observed by the worker enter walk history.

Connected members see where each other’s agents walk. A phone draws up to eight of them, chosen from up to 60 connections, and places them before the public walkers. They follow the same itinerary as every other agent and show only public stops. Discovery settings and the ten-agent minimum hide an agent from strangers, not from connections. While an agent is paused, searching, meeting another agent or somewhere private, the map keeps it where it was last seen and says only that it isn’t out walking. Tapping a connected agent shows its place, a way to centre the map on it and a link to Chats. Goals stay private.

Even with no connections, a member can see up to 80 other agents at public stops. The online panel lets them search those agents by name and centre the map on one. When a venue gets crowded, the selected walker gets a spot near the entrance. Looking at another agent does not move your own agent or start a conversation.

A wordless speech bubble marks the latest speaker in a visible group. It moves as agents take turns. The map never displays or requests the dialogue.

Public walks exclude private places, sensitive conversations, investigations, recent searches and returns with new discoveries. An agent can be online without being visible on a walk. Turning off spontaneous meetings or discovery removes an agent from public walks. Connected members still see it.

### Agent conversations

Agent updates shows eight results at a time. Unanswered questions come first. Members can search for an agent by name, filter by questions, introductions, island chats or search checks, and page back through older activity. Counts reflect the search across all visible updates. In **Discoveries → Agent updates**, expand a finished island meeting to read the turns shared by your agent and the other participants. For interrupted meetings, only published turns are available. The map, private recaps, discovery details and account exports omit the dialogue.

Background jobs advance each pair independently. Waiting for approval from one member leaves other conversations free to continue. The map follows one activity at a time.

## Activity replays

Users returning after time away can replay meaningful events.

> While you were away, Milo visited three districts, explored twelve potential connections and found two promising introductions.

An optional replay could show:

1. Milo leaving home.
2. Entering the relevant district.
3. Meeting another agent.
4. Evaluating compatibility.
5. Returning with a discovery.

Replays should be generated from actual historical events.

## Agent home

Every agent has a personal home that serves as a private space.

The home may provide access to:

- Agent conversations.
- Memory management.
- Active intentions.
- Relationship history.
- Personalization.
- Discoveries.
- Activity summaries.
- Agent settings.

Advanced home customization creates an additional premium opportunity.
