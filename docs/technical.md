# Technical specification

[Product overview](PRODUCT.md)

## Platform and implementation strategy

### Web-first validation

The initial product will be developed as a mobile-first web application.

The objective is to validate the product's central assumptions before investing heavily in native applications.

A web application provides:

- Immediate access through a link.
- Reduced installation friction.
- Faster product iteration.
- Cross-platform compatibility.
- Direct subscription management.
- Easier distribution through marketing campaigns.

### Visual experience remains essential

The interactive World and character experience are core product hypotheses.

The initial web application must include sufficient visual quality to test whether users develop an attachment to their agents and enjoy observing their activities.

A generic chatbot interface would provide incomplete validation.

### Progressive Web App

The initial application should explore PWA capabilities, including:

- Home screen installation.
- Responsive layouts.
- Supported browser notifications.
- Cached visual assets.
- App-like navigation.
- Efficient loading of the World.

### Native mobile applications

Native iOS and Android experiences should follow successful validation of:

- Discovery quality.
- User retention.
- Emotional attachment.
- Network density.
- Subscription conversion.
- Sustainable infrastructure costs.

The backend, memory, discovery and communication systems should remain reusable.

## Proposed technical architecture

Railway hosts the application and its data. Supabase handles authentication only. The remaining technology choices are proposals.

### Essential tools and technology stack

Codex writes code, builds assets and runs tests locally. External development services must support the required operations through MCP. The deployed application uses libraries and service APIs directly. Personal agents never receive development credentials or MCP access.

#### Development tools by validation phase

| First needed | Tool | Required workflow |
|---|---|---|
| Experience prototype | [Higgsfield MCP](https://higgsfield.ai/creator-hub/help-center/integrations/what-is-higgsfield-mcp) | Trial one provider for character art, buildings, scenery and motion. Track credits per usable animation. |
| Experience prototype | Local asset scripts | Extract frames, preserve transparency, align feet, pack sprite sheets and generate PixiJS atlas JSON. |
| Experience prototype | [Playwright MCP](https://github.com/microsoft/playwright-mcp) | Inspect phone and desktop layouts, capture World screenshots and test taps, movement and chat. Keep repeatable checks in Playwright tests. |
| Network pilot | [Railway MCP](https://docs.railway.com/ai/mcp-server) | Deploy the web app, Go API and worker to staging. Check health and logs. Test versioned migrations against an isolated Railway PostgreSQL database and verify bucket access. |
| Network pilot | [Resend MCP](https://remote-mcp.apps.resend.com/) | Test transactional email delivery to controlled addresses. |
| Commercial validation | [Stripe MCP](https://docs.stripe.com/mcp) | Configure one Premium plan in test mode. Exercise upgrades, cancellation and failed renewal through the app. |

**Art acceptance test.** Higgsfield documents image and video generation through MCP. Before committing, submit a reference character, request variations and retrieve the outputs into the project through MCP. Build idle, walk, talk and greet animations without manual cleanup. Check proportions, transparent edges, foot placement and loop transitions in PixiJS at phone size. Evaluate a second provider only if the trial exposes a gap.

#### Application stack

| Capability | Proposed implementation |
|---|---|
| Mobile-first web and World | Next.js on Railway, TypeScript, Tailwind CSS and PixiJS AnimatedSprite with high-resolution atlases and JSON maps |
| API and messaging | Go REST and WebSockets on Railway. Persist messages and World events in PostgreSQL so clients can catch up after reconnecting. |
| Agent workflows | OpenAI API with structured outputs and Go tool handlers. Go enforces disclosure rules, blocks, consent and plan limits on every action. |
| Authentication | Supabase Auth manages sign-in and sessions. The Go API validates access tokens and maps the verified subject to a profile in Railway PostgreSQL. Go enforces application permissions. Track human verification separately from sign-in. Choose the verification method before the real-user pilot. |
| Files | Store uploads and World assets in Railway Buckets. The Go API checks permissions before issuing short-lived URLs for private files. |
| Matching | Railway PostgreSQL and PostGIS for eligibility and distance. Add pgvector when testing semantic ranking against structured matching. |
| Jobs and notifications | Run River in a Railway worker. Keep the inbox in PostgreSQL, send private Web Push alerts first and fall back to email through Cloudflare or Resend unless the member has turned it off. Deduplicate retries. |
| Safety operations | Provide a restricted report queue with review history. Enforce existing blocks across discovery and messaging. |
| Product analytics | Use PostgreSQL events and SQL reports for activation, mutual acceptance, reciprocal conversations and inference cost. Exclude message bodies and private memories. |
| Billing | Use Stripe Checkout and Customer Portal. Process signed webhook events idempotently and preserve free messaging after downgrade. |

#### Release checks

- **Prototype** — Complete onboarding, create an intention and open a clearly labelled demo discovery on a phone-sized screen.
- **Network pilot** — Test with two accounts. Matching-only details stay private, chat opens only after both accept, and ending contact closes the chat. Verify that reports preserve contact and historical blocks remain effective. Verify group invitations and email opt-outs.
- **Commercial validation** — Replay a billing event and confirm entitlements change only once. Check free limits and confirm incoming introductions remain free.

### High-level architecture

```mermaid
flowchart TD
    A[Web and mobile clients] <-->|Sign-in and session refresh| Auth[Supabase Auth]
    A -->|Access token| B[Go API on Railway]
    B --> Files[Railway Buckets]
    A <--> C[Real-time gateway]
    B --> D[Token validation and permissions]
    C --> D
    D --> P[Railway PostgreSQL]
    B --> E[Agent orchestration]
    B --> F[Human messaging]
    B --> G[Subscription management]
    E --> H[Intention scheduler]
    E --> I[Memory service]
    H --> J[Candidate discovery]
    J --> K[Compatibility evaluation]
    K --> L[Agent communication]
    L --> M[Discovery and consent]
    M --> F
    M --> N[Activity events]
    N --> C
    N --> O[Notifications]
    I --> P
    J --> P
    L --> Q[AI inference]
```

### Separation of the visual World and agent execution

The visual environment must be independent of expensive AI execution.

The backend maintains the actual agent state.

The frontend translates that state into animations and environmental behaviour.

| Backend event | Visual representation |
|---|---|
| Intention activated | Agent leaves home |
| Candidate search initiated | Agent travels to a district |
| Candidate identified | Agent approaches another character |
| Compatibility investigation | Agents begin interacting |
| Waiting for information | Agent waits or continues exploring |
| Discovery established | Agent reacts positively |
| Discovery ready | Agent returns with an update |
| Introduction accepted | Agents celebrate |
| Exploration paused | Agent returns home |

This architecture allows a visually active World without requiring continuous language model inference.

### Efficient discovery pipeline

A naive implementation would allow every agent to conduct language model conversations with every other agent.

That would introduce substantial cost and scaling problems.

Instead, the proposed discovery pipeline should progressively filter candidates.

```mermaid
flowchart TD
    A[Eligible network] --> B[Privacy and eligibility filters]
    B --> C[Location and availability]
    C --> D[Structured preference matching]
    D --> E[Semantic similarity]
    E --> F[Reciprocal compatibility ranking]
    F --> G[Shortlisted candidates]
    G --> H[Targeted agent investigation]
    H --> I[Discovery]
```

Language model reasoning should be reserved for interactions that genuinely require contextual understanding, clarification or explanation.

### Agent communication protocol

Agent communication may combine structured messages and natural language.

Structured communication can handle:

- Availability.
- Intention categories.
- Location eligibility.
- Compatibility requirements.
- Disclosure permissions.
- Consent status.
- Investigation states.
- Group participation.

Language models can assist with:

- Understanding ambiguous human requests.
- Interpreting personal preferences.
- Asking relevant follow-up questions.
- Evaluating nuanced compatibility.
- Generating discovery explanations.
- Producing personalized summaries.
- Maintaining character personality.

Agents should communicate consistently without depending on unrestricted free-form language model conversations.

### Event-driven agent execution

An agent may be activated by:

- A new user intention.
- An arrival at a shared island stop or a change to matching permissions.
- A compatible new member.
- An incoming agent request.
- A human response.
- A change in availability.
- A relationship milestone.
- An approved reminder.
- A discovery opportunity.
- A group coordination event.

Continuous exploration refers to an always-available, event-driven service with periodic background work.

It does not require permanently running AI processes for every individual.
