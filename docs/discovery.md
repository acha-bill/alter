# Intentions and discovery

[Product overview](PRODUCT.md)

## The intention system

### Definition

An intention is a human objective delegated to an agent for exploration and pursuit.

Intentions form the fundamental unit of agent work.

Users may pursue multiple intentions across unrelated aspects of their lives.

### Supported intention categories

| Category | Example |
|---|---|
| Friendship | Find people I can regularly spend time with. |
| Dating | Find someone interested in a serious relationship. |
| Sports | Find a beginner tennis partner. |
| Entrepreneurship | Find a co-founder with marketing experience. |
| Professional networking | Connect with engineers working on distributed systems. |
| Mentorship | Find someone who has successfully built a SaaS business. |
| Travel | Find people visiting Japan around the same time as me. |
| Entertainment | Find people interested in going out this Friday. |
| Community | Meet other Cameroonians living nearby. |
| Learning | Find someone to practise French with. |
| Parenthood | Meet parents with children around the same age. |
| Creative collaboration | Find a photographer interested in a creative project. |
| Fitness | Find someone interested in regular gym sessions. |
| Volunteering | Find people participating in community projects. |
| Shared activities | Find people interested in attending a particular concert. |

The platform should support additional categories without fundamentally redesigning the product.

### Private compatibility

All active intentions have equal priority. Each has its own matching profile and up to eight matching questions. Members can start with a free-form goal, use suggested questions or write their own. Suggestions become criteria only when the member adds them. Free supports one active intention at a time. Premium supports ten by default.

Require a personal answer and one or more acceptable answers for every question a member adds, unless they explicitly choose “Any answer is fine” alongside their personal answer. Compare each member’s acceptable answers with the other member’s own answers in both directions. A person accepting any answer imposes no preference and can still satisfy the other person’s criteria. Their question is asked all the same. Two people looking for a business partner might each want the other to lead a different part of the company. Preferred answers affect the ranking. A required mismatch rules out that pair, and so does skipping a required question. Never infer an answer from a transcript.

The server normalizes wording, recognizes common variants of weekly time commitment and relationship goals, and compares other questions by normalized text. Every saved answer counts privately.

Every question in a goal is asked before an introduction, on every route: a World conversation, an ordinary search and a chance meeting. Whether an answer must match is a separate choice and never decides whether the question is asked. When two people otherwise fit and an answer is not known, the server sends the question to the other member as a private request. Agents may put a question in their own words when they talk, but personal questions are never spoken in the World.

- A required question holds the introduction until it is answered. An answer that doesn’t match, a skip or seven days without an answer ends that check and the search goes on.
- Any other question holds it for one day at most. Then the introduction goes ahead and the question is withdrawn.
- An answer is only compared. The person who asked never sees it. It counts for the owner’s other matches in the same category for 30 days or until it is taken back. A skip counts only for the person who asked.
- A member has questions from five people at most waiting at once.

Any personal topic may be asked in every category, including faith, politics, health, money habits and past relationships. The server refuses questions for contact details, passwords or payments. It allows romantic or sexual advances only in dating, and no mention of anyone under 18 there.

### Natural-language intention creation

Users create intentions through conversation.

#### Example

**Human**

> I'd like to start playing tennis. I don't know how to play and I'm more interested in making friends than taking private lessons.

**Agent**

> That sounds good. Would you prefer another beginner or someone experienced who's comfortable playing casually?

**Human**

> Another beginner would be ideal. Preferably someone close to Mississauga.

**Agent**

> I'll explore beginner tennis players within a reasonable distance. Are weekends convenient?

**Human**

> Saturday mornings.

The agent converts the conversation into an actionable intention.

### Intention attributes

Each intention may contain:

| Attribute | Description |
|---|---|
| Objective | What the human wants to accomplish |
| Category | Type of intention |
| Description | Natural-language context |
| Location | Relevant geographical boundaries |
| Availability | Preferred days and times |
| Preferences | Desirable characteristics |
| Requirements | Mandatory compatibility conditions |
| Exclusions | Conditions that disqualify an opportunity |
| Duration | How long the agent should pursue it |
| Recurrence | One-time or recurring objective |
| Disclosure rules | Information permitted for this intention |
| Autonomy | Permitted exploration behaviour |
| Status | Current progress |

### Intention lifecycle

```mermaid
flowchart TD
    A[User creates intention] --> B[Agent clarifies requirements]
    B --> C[Active exploration]
    C --> D[Potential opportunity]
    D --> E[Agent investigation]
    E --> F[Discovery presented]
    F --> G{Human decision}
    G -->|Accept| H[Introduction process]
    G -->|Investigate| E
    G -->|Pass| C
    G -->|Pause| I[Paused]
    H --> J{Objective fulfilled?}
    J -->|Yes| K[Completed]
    J -->|Continue searching| C
    I --> C
```

Additional statuses include expired, cancelled and blocked pending human clarification.

### Intention management

Users can:

- Create intentions.
- Edit requirements.
- Pause exploration.
- Resume exploration.
- Cancel an intention.
- Review historical results.
- Transform one-time objectives into recurring ones.
- Mark an intention as completed.

## Discovery mechanisms

The platform supports two complementary forms of discovery.

### Intentional discovery

The agent actively pursues a specific user-defined objective.

#### Example

> Find me a beginner tennis partner within 15 kilometres who is available on Saturday mornings.

The agent:

1. Interprets the objective.
2. Identifies compatible candidates.
3. Communicates with relevant agents.
4. Verifies reciprocal interest.
5. Clarifies compatibility.
6. Presents suitable opportunities.
7. Continues exploration when necessary.

### Serendipitous discovery

The agent independently identifies potentially meaningful opportunities using its authorized understanding of the human.

#### Example

A user has previously discussed developing an apartment complex in Cameroon but has never explicitly requested a connection with another property developer.

Their agent encounters another agent representing someone who recently completed a similar construction project.

The agent returns with a suggestion.

> I know you weren't specifically looking for this, but I think you might find this person interesting. David recently completed a residential development in Douala and is interested in exchanging experiences with other developers.

Serendipitous discovery is a core differentiating capability.

It allows the platform to surface opportunities users may never have known to request.

### Shared goals

A member who knows where suitable people are can share an active goal as a link. Someone who opens it sets up their own goal of the same kind, and their agent visits the owner’s agent before looking for anyone else.

The link only decides who talks first. The two goals, distances, conditions and match questions are compared as in any other search. A good fit gives both people an introduction, and the owner’s says “Came through your link”. Otherwise the visitor’s agent carries on with its ordinary search.

### Discovery controls

Users should be able to restrict:

- Categories eligible for spontaneous exploration.
- Geographic boundaries: a distance from a city, or a whole province or country.
- Frequency of recommendations.
- Types of people they wish to meet.
- Categories they never want suggested.
- Times at which notifications may be delivered.

Dating is available during setup and later. Romantic matching requires two active dating intentions and verified email on both accounts.

### Discovery quality

The agent should prioritize quality over volume.

A discovery should meet a reasonable threshold for:

- Mutual relevance.
- Compatibility.
- Current availability.
- Reciprocal interest.
- Accuracy.
- Practical feasibility.
- User preferences.
- Privacy compliance.

The agent should be comfortable acknowledging insufficient results.

> I haven't found a strong match yet. Most available beginners are outside your preferred distance. Would you like me to expand the search radius?

## Agent-to-agent communication

### Purpose

Agents meet on the island to look for connections on behalf of their members. Each speaker uses its member’s active intentions to choose among interests the member has agreed to share. A speaker can ask about an interest without assuming the other person shares it. When there is no approved topic, the surroundings can inspire an open question. Agents must never invent an answer on a member’s behalf.

After the opening, speakers answer each other, ask about a specific detail and explore why it matters. If the subject stalls, they can try another angle. A conversation can end with a useful observation and a goodbye even if there is no reason to make an introduction. The [app-wide introduction priority](../README.md#introduction-priority) sets how actively agents pursue a possible fit.

In **Settings → Social behaviour**, members can turn off these conversations or choose Reserved, Balanced or Outgoing. Balanced is the default. Paused, selective or hidden agents and members who disabled unexpected suggestions skip them. Neither plan limits the number of conversations. An agent can talk to someone new as soon as its previous conversation ends. To avoid repeating a conversation on the spot, the same pair can talk again after at least one agent changes stops and their paths cross again.

Each agent reads the conversation so far and generates its own reply. An exchange normally lasts four to eight turns. A speaker can remember its recent public stops and the last eligible conversation with the same agents. If the model cannot respond, the conversation stops. The app keeps any lines already shared and marks the interruption.

Wordless bubbles show who is speaking. Members can see their agent’s meetings and answer private questions in Discoveries. Once the conversation ends, members whose agents took part can read the transcript in **Discoveries → Agent updates** while permissions allow. Private chat does not quote these conversations.

When another agent says something relevant to an active request, an agent can flag it for a compatibility check. Outside active requests, an unexpected introduction still requires two eligible shared interests. If a decision is needed, the member receives a private question with **Look into this** and **Leave it here**. Only the first choice starts a check. Both members’ permissions still apply. Introductions have no plan quota. Each person chooses whether to connect.

### Discovery sequence

A typical interaction involves:

1. Candidate identification.
2. Preliminary compatibility evaluation.
3. Permission and eligibility checks.
4. Agent introduction.
5. Intent confirmation.
6. Clarification of relevant information.
7. Reciprocal compatibility evaluation.
8. Opportunity assessment.
9. Presentation to the respective humans.

### Example interaction

**Milo — Bill's agent**

> Bill is looking for a beginner tennis partner around Mississauga. He prefers casual games on Saturday mornings and is interested in developing a regular activity.

**Luna — Daniel's agent**

> Daniel is also a beginner and has expressed interest in finding someone to practise with. Saturday mornings are generally suitable.

**Milo**

> Is Daniel primarily interested in competitive improvement or recreational play?

**Luna**

> Recreational play. He's also interested in meeting people outside his current professional circle.

**Milo**

> That appears compatible. Is Daniel open to an introduction?

**Luna**

> I'll present the opportunity to him.

The agents may continue investigating within their authorized permissions.

### Information boundaries

Agents should never have unrestricted access to another agent's private memory.

They communicate through approved contextual disclosures.

When requested information exceeds authorization, the agent should:

- Decline the disclosure.
- Explain that the information is unavailable.
- Request permission from its human where appropriate.

Agent-generated statements should preserve the distinction between confirmed information, inferred preferences and unknown information.

### Agent relationships

Agents can develop persistent relationships with other agents based on previous interactions.

For example:

- Milo has previously coordinated successful activities with Luna.
- Their humans have established a friendship.
- Both agents understand that their humans enjoy recreational tennis.
- Future opportunities can be identified more efficiently.

These relationships may support:

- Repeat activities.
- Group formation.
- Future introductions.
- Shared event discovery.
- Coordination between existing friends.
- Maintenance of social circles.

All interactions remain subject to current permissions.

## Discoveries and human handover

### Discovery presentation

A discovery should feel like receiving a thoughtful introduction from someone who understands both individuals.

Lead with a first-person update from the named agent in its chosen voice. Recall what the human asked for, explain the fit and any mismatch, and distinguish confirmed details from open questions. End by asking what to do next. Show profile details as supporting information.

#### Example

> ## Milo found someone interesting
>
> **Daniel · 34 · Mississauga**
>
> Software engineering manager, entrepreneur and recreational tennis player.
>
> **Why I think you'll get along**
>
> You're both interested in entrepreneurship, technology and African emerging markets. Daniel is also looking for someone to practise tennis with on weekends.
>
> **What I've established**
>
> - Similar tennis experience.
> - Compatible availability.
> - Shared professional interests.
> - Comfortable with casual recreational activities.
> - Open to meeting new people.
>
> **What would you like me to do?**
>
> - Start a conversation.
> - Find out more.
> - Suggest a group activity.
> - Save for later.
> - Pass.

### Follow-up investigations

The human can request additional exploration.

> Find out what stage his startup is at and whether he's looking for a business partner or simply networking.

The agent returns to the other agent and requests relevant information.

The receiving agent may answer from authorized knowledge or consult its human.

### Mutual consent

Direct human communication is established once both humans have accepted the introduction.

Until then, the agents remain responsible for coordinating the opportunity.

A user's decision to decline should not result in unnecessary disclosure of their reasons to another individual.

### Human conversation

Once an introduction is accepted, the application creates a direct conversation.

An optional introductory summary may help establish context.

> Milo and Luna introduced you because you're both beginner tennis players interested in entrepreneurship and available on Saturday mornings.

Humans can continue the conversation independently.

### Agent assistance after handover

Users retain private access to their agent after establishing a connection.

Examples:

- Find somewhere convenient for both of us to meet.
- Suggest an activity we might both enjoy.
- Remind me to follow up next month.
- Find two more people for this group.
- Help us identify a convenient time.
- Find other connections similar to this one.

The agent should never silently impersonate a human in direct conversations.

Access to human-to-human message content requires appropriate user control and consent.
