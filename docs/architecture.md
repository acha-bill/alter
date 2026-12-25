# Architecture and conventions

[Product overview](PRODUCT.md) · [Tasks](tasks.md) · [API contract](../contracts/openapi.yaml)

One command runs the complete product: `docker compose up --build`, then open http://localhost:8088.

## Administration

The [console](administration.md) has its own web build, Go entry point and [private contract](../contracts/admin.md). Cloudflare Access and the tunnel protect its hostname. A restricted PostgreSQL role checks the verified profile grant on every request. Member sessions and moderation privileges cannot enter the console. Operator mutations and their audit records commit together. Only the offline setup job receives migration credentials.

The member World receives a projection of active scenery through the existing read endpoint. It omits administrative names and notes. The renderer uses deterministic public routes and UTC timing. Scenery never joins a social table, conversation, introduction, presence count, notification or inference job.

## Services

| Service | Role | Local host port |
|---|---|---|
| `gateway` | Caddy. `/auth/v1/*` to auth (prefix stripped), `/v1/*` and WebSockets to api, `/files/*` to storage, everything else to web | 8088 |
| `web` | Next.js, TypeScript, Tailwind and PixiJS | internal |
| `api` | Go REST and WebSocket server | internal |
| `worker` | Same Go image, `alter worker`. Runs River jobs | internal |
| `migrate` | Same Go image, `alter migrate`. Runs once before api, worker and auth | — |
| `db` | Official PostgreSQL 17 with PostGIS added, because the PostGIS image has no Apple silicon build | 127.0.0.1:55432 |
| `auth` | `supabase/gotrue`, the same server Supabase Auth hosts. Stores only credentials, in schema `auth` | internal |
| `storage` | MinIO built from its last release, standing in for Railway Buckets. Local use only | internal |
| `auth-templates` | Serves the local account email templates to GoTrue on a private network. | internal |
| `mail` | Mailpit. Catches every local email | 127.0.0.1:8026 |

Ports 3000, 3127, 3306, 3307, 5000 and 7000 are in use on the development machine. Do not bind them. Do not touch containers outside the `alter` compose project.

In production, Cloudflare proxies `sayhiforme.com` and `www.sayhiforme.com` to a private Railway gateway through an outbound Cloudflare Tunnel. The gateway redirects www to the canonical host. It routes browser Auth calls, signed uploads and downloads, REST, WebSockets and web pages. Railway services have no public domains. See [operations](operations.md) for routing and deployment.

Supabase manages credentials. Railway runs PostGIS, the private file bucket, API, worker, web, gateway and tunnel connector. Notifications stay in the inbox. The worker tries registered devices first and falls back to email when none accepts the alert. The first completed onboarding transaction also queues a single welcome email for eligible members. The Google callback removes the one-use code from browser history before loading Turnstile. The API validates the signed Supabase JWT and the Turnstile response before recording a session ID. Both REST and WebSocket access check that ID before creating or loading a member. A refreshed token with the same session ID retains access.

In Compose, `PUBLIC_AUTH_URL` selects a hosted Auth origin for the browser, API and worker together. The browser uses a publishable key and scopes sessions to the project host. The API derives the issuer, signing key URL and admin endpoint from the origin. A hosted project cannot use the local signing secret. Google sign-in uses a tab-scoped PKCE verifier and the same Supabase session as password sign-in. The Google client secret stays in Supabase. The project owns credentials. Profiles, messages and agent data stay in Say Hi For Me’s own PostgreSQL database.

## Repository layout and ownership

```
contracts/openapi.yaml        orchestrator
apps/api/migrations/          orchestrator
apps/api/catalog/*.json       catalog task: question bank, archetypes, personalities, avatars, categories, districts
apps/api/cmd/alter/           platform task: subcommands api, worker, migrate, seed, healthcheck
apps/api/internal/platform/   platform task: config, db, httpx, auth, realtime, storage, jobs, testkit
apps/api/internal/<domain>/   one package per domain, owned by its task
apps/web/app/                 Next.js routes, thin
apps/web/features/<domain>/   screens and hooks for one domain, owned by its task
apps/web/components/          shared UI kit, web foundation task
apps/web/lib/                 API client, auth, realtime, web foundation task
apps/web/world/               PixiJS World renderer, World task
apps/web/public/art/          shipped art, asset task
art/                          prompts, manifest, source images and build scripts, asset task
e2e/                          Playwright against the running compose stack
```

## Shared Go interfaces

Owners implement these first, with exactly these names, so other domains can compile against them. Every function that takes a `tx` joins the caller's transaction.

| Package | Function | Owner |
|---|---|---|
| `profile` | `Person(ctx, q db.Querier, viewer, other uuid.UUID) (Person, error)` builds the contract's `Person` with only what the viewer may see | Member |
| `memory` | `Cleared(ctx, q, owner, recipient uuid.UUID, investigation uuid.UUID, category string) (Facts, error)` returns facts split into shareable, matching-only, ask-first and withheld. The only way to read another member's facts | Member |
| `memory` | `Remember(ctx, tx, profile uuid.UUID, f NewFact) (uuid.UUID, error)` | Member |
| `entitlement` | `Consume(ctx, tx, profile uuid.UUID, kind, ref string) error` counts once per ref, or returns the contract's 402 | Business |
| `entitlement` | `Allowance(ctx, q, profile uuid.UUID, kind string) (Allowance, error)` and `Plan(ctx, q, profile uuid.UUID) (string, error)` | Business |
| `analytics` | `Track(ctx, tx, profile uuid.UUID, name string, props map[string]any) error` rejects anything not on its allowlist | Business |
| `notify` | `Send(ctx, tx, profile uuid.UUID, n Notice) error` with a dedupe key | People |
| `chat` | `OpenDirect(ctx, tx, connection, a, b uuid.UUID, context string) (uuid.UUID, error)` and `CloseBetween(ctx, tx, a, b uuid.UUID) error` | People |
| `world` | `Record(ctx, tx, profile uuid.UUID, e Event) error` | Network |
| `network` | `EndContact(ctx, tx, a, b uuid.UUID) error` closes investigations, discoveries and introductions between two members | Network |

`is_blocked(x, y)` in SQL remains the source of truth for existing blocks. Every query that crosses two members uses it, except the island map, where every active agent appears. Members can list and remove previous blocks. There is no block creation endpoint. Reporting never changes contact permissions or group membership.

## Go conventions

- Go 1.26 or later, module `alter`. Standard `net/http` mux, `pgx/v5`, `riverqueue/river`, `coder/websocket`, `log/slog`. Ask before adding other large dependencies.
- Each domain package exposes `type Service struct`, `New(deps platform.Deps) *Service`, `Routes(mux httpx.Router)` and, if needed, `Workers(w *river.Workers)`. It owns its SQL. Cross-domain calls go through a small interface declared by the consumer.
- `platform.Deps` carries `DB *pgxpool.Pool`, `Jobs`, `Realtime`, `Files`, `Config`, `Log` and `Clock func() time.Time`. Never call `time.Now` in domain code.
- Handlers use `httpx.Handle(func(ctx, r) (any, error))`. Errors are `httpx.Error{Status, Code, Message}` and render as `{"error":{"code":"...","message":"..."}}`. Messages are plain sentences a member can act on. Someone else's resource is a 404, never a 403.
- `auth.Profile(ctx)` gives the verified caller. Profile ids never come from the client to identify the caller.
- Lists use `?cursor=&limit=` and return `{"items":[],"next_cursor":null}`. JSON is snake_case. Times are RFC 3339 UTC. Ids are UUIDs.
- Writes that enqueue work insert the River job in the same transaction. Jobs are idempotent and recheck permissions, blocks, pauses and expiry when they run.
- `realtime.Publish(ctx, tx, profileID, type, payload)` delivers through PostgreSQL `NOTIFY` on commit. Clients reconnect with the last sequence and fetch what they missed over REST.
- Tests run against a real PostgreSQL through `testkit.DB(t)`, which gives each test its own schema-migrated database. Do not mock SQL.
- Never log bodies of messages, memories, prompts or tokens.

## Language model

`internal/llm` defines a general `Engine` and a separate `TurnWriter` for live speech. Only the OpenAI provider implements live speech in the application. `openai` is used when `OPENAI_API_KEY` is set. `rules` is deterministic, needs no key and is the default for local use and tests. Go validates every structured result and enforces permissions, limits and disclosure regardless of implementation. A model never chooses recipients, reads undisclosed memories or triggers a side effect directly.

## Onboarding and private matching

Members see four screens: You, Who to meet, Compatibility and Your plan. The API still advances through eligibility, about, criteria, agent, privacy, intention and done. Each checkpoint is idempotent. Saving the goal completes the ones that have a default, including an agent named Pip, and leaves the member at the privacy checkpoint, which is Compatibility. Finishing or skipping its questions opens the plan. About, look and sharing open from the plan and return to it. Every intention carries the `district` its owner’s agent goes to, so the plan names the real place. Members can decide later and confirm `skip_intention` at the final checkpoint. Migration 0019 moves unfinished voice checkpoints to criteria. A link to a step that is not open yet leads to the current screen.

The goal and matching questions belong to one private intention draft. Its ID survives edits. A finished question is saved to the draft at once. Incomplete work stays in session storage scoped to the member. Only the goal goes to the parser for suggestions. Every saved check contributes to reciprocal matching and is asked. `talk()` in `internal/network` is the only way to an introduction. It puts each unanswered question to the other member as a `disclosure_requests` row with `kind = 'match'` and waits. `required` sets how long and what a mismatch means. An answer of that kind is read only by the comparison and never becomes a fact an agent can share. An agent whose open check only waits for such an answer keeps walking and meeting others. The final confirmation activates the search under the normal plan limit.

For an authored question the API requires an answer the matcher can compare, plus either a list of acceptable answers or explicit `accept_any`. A private response from Agent updates is stored with `answer_only` when it adds a new question. Only the API may create that marker. A member may keep the response unchanged, remove it, or set their own preferences to turn it into an authored question. `accept_any` imposes no preference and is still asked. `answer_only` imposes none and is not asked. Old incomplete values never imply consent to accept any answer. The API validates new criteria, changed lists and draft activation without stopping older active searches.

A legacy intention personality ID has no effect on agent conversations or matching. Private chat uses the member’s agent preference.

## Shared goals

`internal/goallink` owns the `goal_links` and `goal_invites` tables (migration 0025). A link belongs to one intention and holds a random code and a copy of the goal’s words, taken when the link is made and again whenever its owner saves the goal (migration 0026). `sentence` words that copy to follow the first name each time it is read. A goal it can’t word is quoted. `GET /v1/links/{code}` is public. Everything else needs a member.

An invitation is what a member said yes to. `PUT /v1/me/invite` saves it, `PATCH` attaches the draft made for it, `POST /v1/me/invite/send` starts the search and `DELETE` drops it. Sending can pause goals the member names, in the same transaction, so a full plan is never half changed. It queues `network.invite`, which opens the ordinary check between the two intentions through `match.Invited`. That applies the usual rules for the pair and skips only the waiting limits between searches. `talk()` stays the only way to an introduction.

An ordinary search may open the same pair at the same moment. The job looks for an existing check or introduction before and after it opens one, and counts it as the result.

The web app keeps a yes from someone who is signed out in `localStorage` for up to 24 hours and saves it to the account after sign-in. Google keeps the member in the same tab. Emailed links open `/world`, and the member guard sends unfinished members to setup.

## Agent runtime and statistics

River runs the worker independently of HTTP requests, owner sockets and browser activity. The `agent.tick` job renews `agent_runtime` every 20 seconds for each onboarded, unpaused agent with an active account. Every agent with a heartbeat is on the map for every member. The World never returns a population count. A pause transaction retires the lease and any island chat underway. Two workers cannot credit the same observed time twice. Intervals of 75 seconds or longer start a new session without credit for the gap. No API call to the model is needed to keep an agent running.

`GET /v1/agent/stats?days=30` accepts 1–365 days and returns the authenticated member’s agent only. The response includes running status, most recent heartbeat, start of the current session, current counts, totals across retained history and a zero-filled UTC calendar through today. Missing metric keys are zero. The member endpoint excludes model requests, token usage and cost. Account export includes the daily series. The agent’s stored counters and lease cascade on deletion.

| Area | Counters |
|---|---|
| Current | memories, active_intentions, connections, agents_met (distinct visible peers who spoke), pending_questions |
| Activity | active_seconds between consecutive heartbeats, public_stops observed on idle walks, paused, resumed |
| Conversation | chats_started (first published turn), chats_initiated (first speaker), chats_completed, chats_interrupted, turns_sent, turns_received |
| Decisions | questions_asked, questions_approved, questions_dismissed |
| Private chat and memory | owner_messages, private_replies, memories_added, memories_from_chat, memories_revised |
| Discovery | intentions_created, search_started, search_finished, candidate_found, investigation_started, waiting, discovery_ready, discoveries_incoming, discoveries_outgoing, introduction_accepted, connections, group_forming, returned_home, intention_activated |

`agent_daily_stats` combines persisted counters with the records of actual work. It excludes pre-live scripts. Current and historical counts that use source records can change when those records are erased. The migration uses retained data with known timestamps. Uptime, stop counts and decision transitions begin when tracking starts. No old itineraries are reconstructed. Counters contain no body text or other participant identifiers.

## Places

A profile has one place from the directory. A city has a centre in `profiles.location`. A province or country has none and sets `profiles.wide_area`. Two people are near each other when their centres are within the distance limits, or when `areas_overlap` says that one chose an area containing the other's place. It compares label endings, because every label ends with the larger areas it lies in. Searches, arrivals, World meetings and the visibility of World chats all apply both rules. An old city name without its province is not an area. `alter migrate` sorts older places once.

## Island destinations

The district catalog defines the current venues and maps former IDs to their shared destination. The worker, guide, search and replay use the same destinations. Old event records keep their original IDs. After changing venue metadata, run `node art/build/streets.mjs` to refresh the server coordinates, web search terms, link redirects and art manifest. The 60 illustrated sites keep their paths and tap areas. A shared venue has one label and one meeting point.

World activity uses the same home state for the map, Agent and Talk. A recent discovery sets `has_discovery` at home even if it has no associated intent. The World response omits model information and platform totals. Its text history uses the member’s own events.

## Island conversations

`GET /v1/world` marks a group as talking only when `permitted_island_encounters` allows it. Otherwise its agents appear on their walks. A viewer-specific group handle and speaker flag position the wordless bubble. The member’s own activity uses a speaker index. The map and updates list omit dialogue. Only the full Agent updates page requests `GET /v1/world/conversations/{id}/transcript` when a closed island meeting is expanded. The API checks the caller’s seat and `visible_island_encounters` on every read. It returns 404 for ongoing, missing or inaccessible encounters. Discovery follow-ups use the caller’s question IDs and the corresponding reply IDs. The API rechecks disclosure permissions before returning an answer. The API returns up to 80 other active agents with an appearance and a public stop: `neighbours` for connected people, then `walkers` with a daily handle scoped to the viewer. Settings, private activity, ended contacts and blocks don’t remove an agent. Only a missing heartbeat does. The agents beside the caller’s own are left out, because `activity` already has them. Development prioritizes the manual test group and labels test agents.

Active intentions have no next search date. Activation and edits queue immediate work. PostgreSQL coalesces relevant profile, sharing, intention and resume events in `discovery_changes`. The worker drains up to 100 signals per transaction with row locks, queues checks for the owner and relevant peers, and skips agents in active conversations. Real arrivals at public stops trigger additional checks against up to six neighbours. Both paths revalidate eligibility in Go. Empty background checks produce no map activity.

An intention can have up to three investigations in progress at once. A delivered introduction frees a slot even if it remains unread. There is no introduction quota. Usage receipts still count each outgoing introduction once for reporting. Daily, weekly and monthly preferences only govern unsolicited suggestions outside active intentions.

The World and the network worker use the same per-agent itinerary. Every 20 seconds the worker groups eligible walkers by public stop and considers up to six nearby agents per initiator. A transaction locks the participant profiles in order, checks both members’ distance and sharing controls, and reserves two or three seats. A unique index prevents an agent from taking a second seat. Intent-led conversations have two seats. Without a current request, two or three agents may meet over a shared interest that everyone has permission to discuss. Established chats keep their participants. Eligibility is independent of subscription and daily totals. The worker records the start of each public visit in `island_walks.arrived_at`. A new stop alone cannot restart a completed conversation. The worker looks for another compatible intention, changed criteria or fresh approved interests.

Each job carries the encounter ID and next turn number. The worker leases that turn for 40 seconds, reads the published exchange and asks OpenAI for one reply from the current speaker. The database connection is released during inference. A second transaction verifies the lease, participants, sharing permissions, goals and context before publishing the reply. No future lines are stored. Claims, retries and recovery use the same turn number. A rejected reply gets one retry. If the provider or budget is unavailable, seats are released and any published lines are marked interrupted. A failed opening has a five-minute cooldown and creates no visible chat.

The worker records up to four distinct public stops observed during an agent’s local day. The agent can refer to its own three previous stops. The worker supplies the current scene, an optional confirmed shared interest, and the most recent eligible completed transcript with exactly these participants. Speaker positions are remapped to the current seats. Interest-based recall requires the same cleared topic and supporting memory records. Private stops, raw requests, unapproved questions, private answers and other agents’ goals are excluded. Only the speaker’s approved questions can enter the turn prompt. Recall requires the same selected intentions and revisions.

The worker reads `INTRODUCTION_PRIORITY` at startup. The default is 60. Each turn receives the same app-wide priority and the current speaker’s approved catalog interests. A non-sensitive catalog topic selected on both requests may guide a conversation. Selecting a topic alone never authorizes claims about the other member. The worker checks permission for each recipient before using an interest and rechecks it before publishing. Each seat retains the IDs of the memories that informed its dialogue in `island_seats.interest_ids`. An edit, expiry, deletion or restriction invalidates the conversation for recall, including paraphrases. Existing encounters without individual interests retain their original shared-topic checks.

Pairs may flag an introduction or ask their own member to decide whether to investigate. The worker ranks eligible pairs by reciprocal fit and compatibility. All intentions have equal weight. The legacy priority column is ignored. If a plan change reduces the number of active intentions, the most recently updated or activated ones stay active. Each seat keeps its selected intention and revision. The worker repeats the permission checks before publishing a turn or opening an investigation. A proposal must cite a relevant line by the other speaker. Only the proposing agent’s member can answer an introduction decision. If a required answer is missing and the question is approved for conversation, the other member can answer privately or skip it in Agent updates. An answer updates that member’s intention and triggers a fresh comparison. Go checks current permissions and compatibility before opening an investigation. Both people still decide whether to connect. Separate automatic search checks are labelled in history.

A five-second scan schedules due turns independently. Each participant receives a `world.event` with the encounter ID after publication. The map and meeting status read from `visible_island_encounters`. Agent updates uses cursor pagination over visible meetings and search checks. Unanswered decisions take priority over active chats, then updates are ordered by recency. Counts reflect the name search before the selected filter. On the first page a deep link can resolve a separately authorized older update without loading every page. A block cancels the entire shared chat, including in a trio. Account erasure removes the encounter. Changing an interest can hide earlier exchanges that depended on it. Pre-migration scripts are excluded from conversations and recall.

## Web conventions

- React Server Components only for static shells. Product screens are client components using the typed client generated from the OpenAPI contract.
- Runtime configuration comes from `/config.json`, so one image runs in every environment. No server secret reaches the browser.
- Mobile first at 390 px, correct from 320 px to wide desktop. Keyboard and screen-reader accessible. Respect reduced motion.
- No dropdowns. Every action says what happens next. Loading, empty, error and offline states are designed, not defaulted.
- Art comes only from `apps/web/public/art/manifest.json`, so images can be replaced without code changes.

## Test members

`alter seed` creates synthetic members only when `APP_ENV=development`. They carry `synthetic = true` and every surface labels them **Test member**. With `SEED_AUTOPILOT=true` they answer introductions and messages, so one person can try the whole product. The api refuses to start in production with either setting enabled. Separate manual test groups use labelled development accounts with a common `test_cohort` UUID. Members of the same group can interact and pursue active intentions without owner sessions. The seed autopilot does not answer for them. Credentials stay outside the repository.
