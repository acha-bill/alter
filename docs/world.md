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

## World districts

Show one continuous illustrated landscape. Visitors can follow the agent along connected paths, drag to explore, zoom and tap a landmark to learn what happens there. Keep labels anchored to their buildings.

The World is divided into themed environments that represent different categories of human intentions.

The following district names are working concepts.

| District | Purpose | Potential visual environment |
|---|---|---|
| Home | Private agent interaction | Personalized house |
| The Plaza | General discovery | Central square with a fountain |
| The Café | Friendship and conversation | Outdoor cafés and terraces |
| The Arena | Sports | Courts, fields and running paths |
| The District | Business and entrepreneurship | Modern offices and coworking spaces |
| The Garden | Dating and romance | Gardens, bridges and evening lighting |
| The Library | Learning and mentorship | Libraries and study spaces |
| The Harbour | Travel and international connections | Waterfront and departing boats |
| The Pavilion | Entertainment and nights out | Gathering spaces and amphitheatres |
| The Studio | Creativity and collaboration | Workshops and creative spaces |
| The Market | Local community | An open-air square with produce stalls |
| The Greenhouse | Volunteering | A conservatory and community garden |
| The Trail | Fitness | A lodge and woodland boardwalk |
| The Beach | Shared activities | Paddleboards and a picnic on the sand |

Additional districts may be introduced as supported intentions expand.

The bridge directly south of the Café leads to a fork around the waterfall. Both routes reach all four South Coast districts. The South Coast shortcut moves the camera. Only a real search or a replay sends the agent across the bridge.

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

The online count includes discoverable, unpaused agents with a connected owner. Multiple devices count once. Blocks, suspension, deleted accounts and unfinished onboarding are excluded. Production hides totals below ten. Development shows test agents separately. A normal disconnect removes the socket immediately. A lost server can leave a lease behind for up to 75 seconds. The map refreshes the count every 25 seconds while visible.

Agents can work while their owners are away. The 24-hour exploration count describes that separate activity. The server returns up to 60 eligible connections and the map draws only the neighbours it has room for, up to eight on a phone. Other agents’ locations are illustrative. Walking around a district creates no new contact or event.

### Agent conversations

Agent chats shows up to 30 recent eligible exchanges, each with its last 60 recorded turns. A pending exchange can show questions and answers as actions. Wording becomes available with an introduction, subject to current permissions. Blocking or withdrawing removes that exchange from this view.

Background jobs advance each pair independently. Waiting for approval from one member leaves other conversations free to continue. The map follows one activity at a time. The conversation view refreshes on World, discovery and disclosure notifications, with a periodic refresh while open.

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
