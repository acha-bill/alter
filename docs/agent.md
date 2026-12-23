# Personal agent

[Product overview](PRODUCT.md)

## The personal agent

### Overview

Every user receives a personalized animated character representing their agent.

The agent should feel recognizable, memorable and individual.

Its purpose extends beyond responding to prompts. It possesses persistent context, personality, objectives, relationships and activity history.

### Agent characteristics

Each agent has:

- A name.
- A unique visual appearance.
- A personality.
- Expressions and animations.
- A communication style.
- A personal home.
- Persistent memories.
- Active intentions.
- An activity history.
- Relationships with other agents.
- Configurable autonomy.
- A continuously evolving understanding of its human.

Voice capabilities may be introduced after initial product validation.

### Complementary personalities

The agent's personality may complement its human's personality.

| Human characteristics | Potential agent characteristics |
|---|---|
| Introverted | Outgoing and socially proactive |
| Analytical | Curious and exploratory |
| Spontaneous | Organized and dependable |
| Reserved | Warm and encouraging |
| Highly selective | Patient and investigative |
| Busy | Concise and efficient |
| Adventurous | Energetic and imaginative |

Users should remain able to influence their agent's communication style and behaviour.

Offer 12 communication styles for every appearance, including these six. Let users preview the same discovery in each voice and change their choice later.

- Warm encourager offers reassurance.
- Quiet observer highlights one telling detail.
- Playful sidekick uses gentle humour.
- Straight shooter leads with the match and its limits.
- Curious explorer invites the human to consider a possibility.
- Practical planner highlights timing and the next step.

Changing style never changes evidence, permissions or autonomy.

### Agent personality versus user representation

An agent may have a distinct personality while remaining faithful to its human's preferences.

For example, an outgoing agent representing an introverted human can proactively investigate opportunities. It must still respect the human's preference for smaller gatherings.

The agent must never invent qualifications, interests, experiences or characteristics belonging to its human.

### Agent autonomy

Users should be able to determine how proactive their agents are.

| Mode | Behaviour |
|---|---|
| Selective | Primarily pursues explicit instructions with strong compatibility |
| Balanced | Pursues instructions and occasionally explores related opportunities |
| Exploratory | Actively investigates unexpected but potentially relevant opportunities |

These controls operate within subscription limits and privacy permissions.

Users can also pause their agent at any time.

### Agent evolution

The agent learns from:

- Private conversations.
- Explicit user instructions.
- Accepted introductions.
- Declined discoveries.
- Feedback after interactions.
- Changes in availability.
- Newly developed interests.
- Relationship outcomes.
- Changes in personal circumstances.

A user should be able to progressively shape their agent through natural conversations.

> You're being too conservative. Introduce me to people outside the technology industry.

> I prefer smaller gatherings.

> Stop suggesting cryptocurrency networking events.

> I enjoyed meeting Daniel. Find more people with a similar personality.

## Memory and personalization

### Overview

Memory is a first-class product capability.

The agent's ability to accurately understand and remember its human is central to trust, discovery quality and long-term retention.

### Memory categories

| Category | Examples |
|---|---|
| Identity | Name and chosen city, province or country |
| Background | Education, profession, languages |
| Interests | Tennis, entrepreneurship, technology |
| Personality | Communication preferences, social tendencies |
| Objectives | Current ambitions and intentions |
| Availability | Preferred activity days and times |
| Relationships | Existing friends and collaborators |
| Experiences | Previous successful activities |
| Preferences | Group size, environments, activity types |
| Boundaries | Exclusions and disclosure restrictions |
| Feedback | Reasons previous suggestions succeeded or failed |

### Memory visibility

Each memory should have an explicit disclosure classification.

| Visibility | Behaviour |
|---|---|
| Private | Available only within the human's private agent context |
| Matching only | Used internally to assess compatibility without disclosure |
| Shareable | May be disclosed within approved contexts |
| Ask first | Requires specific permission before disclosure |
| Restricted | Excluded from relevant agent activity |

#### Example memory notebook

| Memory | Visibility |
|---|---|
| Lives in Mississauga | Shareable |
| Software engineer | Shareable |
| Interested in entrepreneurship | Shareable |
| Beginner tennis player | Shareable |
| Prefers intellectual conversations | Matching only |
| Finds initiating friendships difficult | Private |
| Recently moved to Canada | Ask first |
| Financial circumstances | Private |

### Contextual disclosure

The same information may have different disclosure permissions depending on the active intention.

| Information | Friendship | Professional | Dating |
|---|---|---|---|
| Profession | Optional | Shareable | Optional |
| Technical expertise | Private | Shareable | Private |
| Relationship status | Optional | Private | Relevant when authorized |
| Hobbies | Shareable | Optional | Shareable |
| Business ambitions | Optional | Shareable | Optional |
| Personal values | Shareable | Optional | Shareable |

Users must be able to establish these boundaries independently.

### Learning from a conversation

A direct answer in private agent chat can create a memory without a trip to Settings. If the agent asks “Do you like hot chocolate?” then “Not really” is enough. A short answer requires one clear preference question immediately before it. An offer, an ambiguous question or an off-record exchange does not establish a preference. Clear dislikes start private, even if they replace a shared interest. The agent can update the same subject when a member changes their mind.

PostgreSQL stores the notebook separately from the conversation. Each note carries its source, certainty, visibility and review date where applicable. Clearing the transcript leaves the notebook intact. Asking “Do I like hot chocolate?” checks current notes. Removing the note stops future recall from that note. The original words may still be in the private transcript until the member clears it. A request to keep something off the record excludes it from future model context and the notebook.

The private agent can look up its member’s permitted notes. A public conversation has separate context and never receives the private notebook. Approving an introduction or pausing a search is a decision about that action and does not imply a general preference.

### Memory management

Users can:

- Inspect their agent's memories.
- Correct inaccurate information.
- Delete memories.
- Add new information.
- Restrict memory usage.
- Adjust disclosure permissions.
- Identify the context from which a memory originated.
- Distinguish confirmed facts from inferred preferences.
- Prevent certain conversations from being remembered.

Corrections should persist across future interactions.

### Memory decay

Preferences and circumstances change.

The agent should periodically confirm information that may have become outdated.

> You previously preferred Saturday mornings. Is that still your preferred time for tennis?

Time-sensitive facts should expire or be reconfirmed where necessary.

## Proactive engagement and notifications

### Philosophy

The agent should initiate interactions when it has something meaningful to communicate.

Users should not need to repeatedly open the application to discover whether anything has happened.

### Notification categories

- New discovery.
- Introduction request.
- Investigation completed.
- Agent clarification required.
- Group invitation.
- Upcoming activity.
- Relationship follow-up.
- Intention progress.
- Unexpected opportunity.
- Weekly activity summary.

### Example notifications

> **Milo:** I met someone interesting today. Well, technically, I met his agent. 👀

> **Milo:** I found two beginner tennis players available this Saturday.

> **Milo:** Remember that business idea you mentioned? I think I've found someone worth speaking to.

> **Milo:** Three people from your circle are available this weekend. Should I explore something?

### Notification controls

Users can control:

- Frequency.
- Quiet hours.
- Notification channels.
- Categories.
- Immediate versus summarized delivery.
- Notification content visibility.
- Agent communication style.

Potential delivery channels include in-app notifications, email, supported browser push and future native mobile notifications.

The agent must avoid artificial urgency and emotionally manipulative notifications.
