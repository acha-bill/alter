# Alter implementation tasks

[Product overview](PRODUCT.md) · [Architecture](architecture.md) · [API contract](../contracts/openapi.yaml) · [Decisions](decisions.md)

Goal: the complete product, running end to end with `docker compose up --build`. There are no approval gates. A task is done when its **Verify** column passes on the combined tree. See [AGENTS.md](../AGENTS.md) for how work is assigned and committed.

## 1. Foundation

| ID | Needs | Deliverable | Verify |
|---|---|---|---|
| [x] C01 | — | Database schema for the whole product | Applies to an empty PostGIS database |
| [x] C02 | C01 | API contract for every screen | Generates TypeScript types |
| [x] F01 | C01 | Docker stack, Go core, sign-in tokens, realtime, files, jobs, test kit and CI | Clean start, email sign-up through the gateway, forged and expired tokens rejected |
| [x] F02 | — | Better personality check, 12 results, 12 companion personalities, 12 avatars, 15 categories and 10 districts | Every result reachable, skipping never invents a trait, no dating-like copy |
| [x] F03 | C02 | Web design system, landing, sign-up, recovery, app shell, typed client and offline support | 320 to 1440 px, keyboard, accessibility scan, sign-up in a browser |
| [x] F04 | F02 | Higgsfield art: 12 animated characters, the World, scenes and icons | Every accepted image and loop inspected, spend within the credit limit |

## 2. Member and agent

| ID | Needs | Deliverable | Verify |
|---|---|---|---|
| [x] M01 | F01, F02 | Profile, verified email and first name, onboarding steps, personality, agent and photo endpoints | Two members cannot read or change each other. No birth date is requested |
| [x] M02 | F01 | Memories, disclosure rules by category, preview and ask-first approvals | Matrix of every visibility, category, recipient, revocation and expiry |
| [x] M03 | F01 | Language model layer: OpenAI and the no-key rules engine, with budgets and redaction | Malformed output, timeout and exhausted budget cause no side effects |
| [x] M04 | M02, M03 | Private agent conversation that remembers, corrects, drafts intentions and takes instructions | Another member cannot read it. "Do not remember" is honoured |
| [x] M05 | M03 | Intentions in all 15 categories, natural-language drafting, lifecycle, discovery controls | Ambiguity never starts a search. Invalid transitions fail. Dating needs opt-in |
| [x] M06 | F01 | Account export and deletion across Auth, data, files and jobs | Delete twice safely. Access ends at once. Reports are kept as the policy says |

## 3. Discovery network

| ID | Needs | Deliverable | Verify |
|---|---|---|---|
| [x] D01 | M05 | Candidate search with reciprocal ranking, distance, availability, blocks and duplicate prevention | One-sided matches fail. Plan never changes rank |
| [x] D02 | D01, M02 | Agent-to-agent investigation limited to approved facts, ongoing exploration and serendipity | Secrets never leave. Paused, expired or blocked work stops |
| [x] D03 | D02 | Discoveries with reasons, unknowns, save, pass, follow-up and feedback | Empty results stay empty. Pass reveals nothing |
| [x] D04 | D03 | Mutual consent and connections | Concurrent accepts create one connection. One yes never opens chat |
| [x] D05 | D02 | World state and real activity events with catch-up | Nothing is shown that did not happen. Dating activity cannot be inferred |
| [x] D06 | D04 | Labelled test members with autopilot for local use | Refused in production |

## 4. People, safety and business

| ID | Needs | Deliverable | Verify |
|---|---|---|---|
| [x] P01 | F01 | Direct and group messages, realtime delivery and reconnect | Outsiders, duplicates and post-block messages rejected on open sockets |
| [x] P02 | P01 | Groups: propose, invite, join, decline, leave | Declines stay private. Leaving removes history access |
| [x] P03 | P01 | Activities, check-ins, reminders and private agent suggestions | The agent reads chat only with that member's permission |
| [x] P04 | F01 | Block, report and moderation queue with history | A block stops contact on every surface at once |
| [x] P05 | F01 | Notification inbox, preferences, quiet hours, email and unsubscribe | One alert per event. Opt-out honoured. Local mail only |
| [x] P06 | M05 | Free and Premium limits with atomic counters, Stripe test billing and downgrade | Race for the last slot. Replayed and reordered webhooks. Chat survives downgrade |
| [x] P07 | F01 | Privacy-filtered analytics, inference costs and success report | Message text, memories and precise places are rejected |

## 5. Product interface

| ID | Needs | Deliverable | Verify |
|---|---|---|---|
| [x] W01 | F03, F04 | World renderer: one map, drag, pinch, walking, real events, replay and an accessible text alternative | Smooth on a phone viewport. All ten districts reachable |
| [x] W02 | F03, M01, M02 | Onboarding from the first idea to the first search | Skip, correct, go back and reload at every step |
| [x] W03 | F03, M04, M02 | Agent home, conversation, memories, privacy, look and voice | Edits persist. Every privacy level is explained |
| [x] W04 | F03, M05, D03 | Intentions and discoveries | All categories. Follow-up, save, pass, accept, withdraw |
| [x] W05 | F03, P01, P02, P03 | Chats, groups, plans and safety controls | Two browsers stay consistent through reconnect |
| [x] W06 | F03, P04, P05, P06 | Settings, notifications, plan, blocked people, export, deletion and moderation | Every setting persists and says what it changes |

## 6. Whole-product verification

| ID | Needs | Deliverable | Verify |
|---|---|---|---|
| [x] V01 | all above | End-to-end suite on the Docker stack | Two people go from sign-up to a real chat and a plan. Group, block, offline and deletion paths |
| [x] V02 | all above | Security review and fixes | Access, disclosure, injection, sessions, uploads and webhooks |
| [x] V03 | all above | Accessibility, performance and copy review | Keyboard and screen-reader names, phone performance, nothing ambiguous |
| [x] V05 | V02 | Preserve bucket URL style during backup and restore | Restore to a bucket with a different addressing style |
| [x] V04 | V01 | Backup and restore, observability and production configuration guide | Restore into an empty database and compare counts |
| [x] V06 | V01 | Mobile-first, agent-led onboarding and location privacy | Check the short and personalized paths, city-only location, mobile animation and sharing controls |
| [x] V07 | V06 | Map-led introductions and sharing from Settings | Verify manual city search, optional answers, narrated plans, phone layout and hiding each shared detail |
| [x] V08 | V07 | Explore a larger World and inspect agent conversations | Verify movement, 200-agent visibility, parallel introductions, online counts, permission changes, phone and desktop layouts, and memory controls |
| [x] V09 | M03, V08 | Connect the local app to a low-cost language model | Verify the API and worker configuration and live synthetic requests for onboarding and private chat. Keep credentials out of Git |
| [x] V10 | V09 | Extend the World across the South Coast bridge | Check all 14 districts, real search routing, day and night maps, mobile navigation, walking and the static fallback |
| [x] V11 | V10 | One continuous island, 60 places and independent walks | Verify all routes, ten neighbourhoods, mobile and desktop navigation, private check-ins, venue-specific requests, pauses and search privacy |
| [x] V12 | V11 | Spontaneous island encounters, social memory and live conversations | Check shared stops, concurrent limits, controls, disclosure, recall, mutual discovery, mobile map and Discoveries history |
| [x] V13 | V12 | Independent model turns, conversation recall and private decisions | Verify causal replies, no scripts or drafts, speech permissions, honest interruptions, owner actions and bounded live provider use |
| [x] V14 | V13 | Persistent agent activity and owner-only daily statistics | Verify browserless work, pauses and resume, worker loss, counters, privacy, export and deletion |
| [x] V15 | V13 | Learn and recall preferences in ordinary agent conversations | Check direct and contextual answers, corrections, forgetting, off-record replies and disclosure |
| [x] V16 | V15 | Local manual test with 25 independently running, labelled agents | Verify isolated test groups, sign-in for every account, paused and session state, active searches and browserless ticks |
| [x] V17 | V16 | Show online agents on the island beyond existing connections | Verify development totals, private activity exclusions, public stops, mobile and desktop visibility, navigation and labelling |
| [x] V18 | V17 | Simplify island destinations and labels and make agents easier to see | Verify aliases, public walks, replay, mobile and desktop search, visibility and crowd navigation |
| [x] V19 | V18 | Keep public conversations visible, sharpen agent contrast and clarify Discoveries | Verify group privacy and speaker changes, phone and desktop chat navigation, offline cleanup and introductions awaiting a decision |
| [x] V20 | V19 | Show how Alter creates introductions on a mobile-first homepage | Verify accessible island examples, phone and desktop layouts, plan terms, and signed-in and new-member actions |
| [x] V21 | V20 | Pursue active intentions on changes and island visits, with unlimited introductions on both plans | Verify browserless progress, quiet retries, safety, pause and resume, uncapped discoveries, plan differences and honest member screens |
| [x] V22 | V21 | Let Free and Premium agents socialize without quotas or fixed waits between successful conversations | Verify more than twelve chats on both plans, fresh arrivals, no repeat loop, consent, crowd safety and billing copy |
| [x] V23 | V22 | Remove live chat viewing and keep island transcripts private to participants after a conversation ends | Verify outsider isolation, no live dialogue or speaker markers, permitted history and owner decisions on the API and web |
| [x] V24 | V23 | Show wordless speaker bubbles and remove access to agent dialogue, including the Agent chats button | Verify speaker changes, private transcripts on all member surfaces, map controls and owner decisions |
| [x] V25 | V24 | Steer island conversations with member intentions and permitted interests, with one app-wide introduction priority | Verify curiosity, natural endings, evidence-based referrals, priority levels, privacy and revocation |
| [x] V26 | V25 | Read completed participant transcripts in Discoveries → Agent updates only | Check speaker order, outsider and live access, revoked permissions, wordless World and on-demand loading on phone and desktop |
| [x] V27 | V26 | Prioritize decisions in Agent updates, with name search, outcome filters and short pages across visible history | Verify counts, pagination, permissions, deep links, decisions, transcript isolation and phone and desktop layouts |
| [x] V28 | V27 | Give each intention an independent personality and private match questions from onboarding through World encounters. Make dating a standard intention and preserve plan limits. | Verify activation, editing, bilateral checks, private answers, repeat suppression, dating isolation and upgrades on mobile and desktop |
| [x] V29 | V28 | Replace the generic onboarding quiz with an intent-first flow through profile, private criteria, tailored personality, agent appearance and review. | Verify distinct dating and business paths, saved choices, skip, back, resume, private answers, activation and accessibility on desktop and phone |
| [x] V30 | V29 | Combine the goal and private criteria into one intent, explain how matching works and remove agent-to-agent tone choices. | Check first-run, old links, matching permissions, saved drafts, review, inside-app edits, neutral conversations and private chat on phone and desktop |
| [x] V31 | V21 | Keep an active search from missing an eligible introduction when the job queue delays acknowledging a completed search. | Hold a refill job in the running state as two slots open. Verify all five introductions arrive exactly once and consent still applies. |
| [x] V32 | V30 | Simplify Step 2 with headings for goal entry and matching, compact suggestions and a focused question editor. | Check layout on phones and desktop, keyboard access, optional settings, editing and review. |
| [x] V33 | V32 | Explain reciprocal compatibility in the main text before the matching questions in Step 2. | Check the explanation appears before suggestions in new and edited intents, confirm privacy guidance and test phone and desktop layouts. |
| [x] V34 | V33 | Remove the missing-answer setting from onboarding and let agents ask eligible built-in questions when needed. | Check private answers, saved choices, changed wording, validation, priority, review and in-app controls on phones and desktop. |
| [x] V35 | V34 | Require both sides of each selected compatibility question, with an explicit option to accept any answer. | Verify empty and conflicting inputs, neutral matching, activation, API persistence, Agent updates, draft recovery and editing on phone and desktop. |
| [x] V36 | V35 | Give all intents equal priority. Remove the controls from review and editing, and ignore historical priority values. | Check onboarding, editing, list order, search, conversation fit and plan changes. Preserve per-question importance and app-wide introduction settings. |
| [x] V37 | V36 | Show the returning agent and an example discovery below the home page island request. | Verify the Sunday café story, switching interests, optional first message, keyboard access and responsive layout. |
| [x] V38 | V37 | Keep one Messages inbox. Remove plan and reminder controls from chats. Retire new blocks while retaining reporting and previous blocks. | Verify legacy chat links, message delivery, chat details, report submission, contact closure, group invitations, privacy enforcement and old block management. |
| [x] V39 | V38 | Align home status, limit World in words to personal activity, make Talk the way to add interests and context, and share intent setup with onboarding. | Verify home after a discovery, private World responses, Talk and Interests, sharing controls, in-app goal entry and review, drafts, activation, limits and accessible mobile and desktop layouts. |

## Needs from the user

Nothing here blocks local building. Each item is needed only before real people use the product.

| Item | Why |
|---|---|
| Production `HASH_KEY` | Generate once, store securely and share across API, worker and restores to preserve blocks |
| Production OpenAI credentials, model and budget | Local OpenAI inference was verified separately. A fresh install uses built-in rules until configured. Disclosure checks apply in both modes |
| Supabase project and Railway access for hosting | Public deployment |
| Resend account and sending domain | Real email |
| Stripe account | Payments. Test mode works without live activation |
| Person who handles safety reports | The queue needs an owner before invitations |
| Legal review of terms, privacy and retention | Drafts are marked as drafts |
| Product name and success targets | "Alter" is the working name |

## Run log

| ID | State | Evidence and notes |
|---|---|---|
| C01, C02 | Verified | Types generated from the contract. Schema application is checked again in F01 |
| F01 | Verified | Clean start healthy in 39 s. Go tests pass. Live sign-up, email link, sign-in, realtime and recovery pass through the gateway |
| M01, M02, M06 | Verified | Race tests pass, including the full disclosure matrix. 40 live calls from eligibility to deletion pass |
| M04, M05, D01 to D06 | Verified | Race tests pass. Live: sign-up, intention, ask-first approval, discovery, both accept, chat. 10,000 profiles searched in under 100 ms. OpenAI not exercised |
| P02 to P04 | Verified | Race tests pass. Two live accounts: chat, private email, unsubscribe, block and suspension |
| P01, P05 | Verified | Race tests pass. Unread-message email checked live. Real Resend needs your key and domain |
| P06, P07 | Verified | Tests pass with the race detector. Never run against real Stripe, which needs your test keys |
| W01 | Verified | 39 unit tests. All ten districts by drag and keyboard at 390 and 1440. Median 16 ms a frame on a throttled desktop, not yet a real phone |
| F02 | Verified | Catalog and personality tests pass with the race detector. 20,000 simulated runs: 8 to 10 questions, every result reachable (3.8 to 11.9%) |
| M03 | Verified | Race tests and 455,000 fuzz runs pass. Real OpenAI not called, which needs your key |
| F03 | Verified | Lint, types, 74 unit and 52 browser tests pass, phone and desktop, including accessibility |
| W02, W03 | Verified | Real browser runs: all of onboarding, agent chat, memories, an ask-first approval between two members. Accessory choice removed until it has art |
| W04 | Verified | 36 browser tests, 6 of them against the real API: search, question, introduction, chat, pass, undo, withdraw, full plan, block |
| W05, W06 | Verified | 50 browser tests, and real runs of chat, plans, groups, block, report, moderation and deletion. Reminders can be set, seen and cancelled |
| F04 | Verified | 12 animated avatars in 5 palettes, day and night World, scenes and icons. 83.5 of 130 credits used. Not yet checked on a real phone |
| V02 | Verified locally | Reviewed account erasure, retained blocks, uploads, link filtering, storage and production settings. Go vet, tests and race suite passed. The 10,000-member check exceeded 100 ms under concurrent builds and passed in isolation. Production and gateway checks passed |
| V05 | Verified locally | Backup and restore respect bucket addressing overrides. Drill matched 63 tables and 15 files, replayed deletion and checked overwrite protection |
| V01 | Verified | Three consecutive real Docker journeys and one combined run. Approval notification, consent, chat, offline catch-up, plan, group, report, block and deletion |
| V03 | Verified locally | Keyboard, axe, 320 px, 200% text and reduced motion. World replay, resume, offline and test labels. Browser frame intervals at 4× CPU slowdown were 16.7 ms median and p95. Physical phone and screen reader still untested |
| V04 | Verified locally | Production settings, gateway, status and restore drill passed. Hosted bucket and Supabase checks remain on the staging checklist in operations.md |
| Combined checks | Passed | Go formatting, vet, normal and race tests, web lint, web and browser types, 148 unit tests, 7 smoke checks and real storage test. Playwright passed 196 cases with two intentional phone skips covered by desktop |
| V06 | Verified locally | First idea to approved plan, optional questions, early finish, device suggestions and broad areas. Browser suite passed 202 cases on the first run. All four failed cases passed on focused reruns, plus two new animation checks at 320, 390, 768 and 1440 px. Two intentional phone skips ran on desktop. The final city directory passed the three phone onboarding paths and server checks for rejected districts. Go formatting, vet and all Go tests passed. Web lint and types, 149 unit tests, seven smoke checks, storage and restore passed. Physical devices remain untested |
| V07 | Verified locally | Map and guide at 320, 390, 768 and 1440 px. Manual city selection, shared interests, opt-outs persisted across reloads, optional questions, spoken plans and the three-person approval journey passed. Final onboarding and journey run passed 15 tests with one duplicate phone run skipped. All 38 Settings and accessibility cases passed. Go tests and vet, web lint and types, 149 unit tests, browser types, seven smoke checks and file storage passed. Phone checks used browser emulation |
| V08 | Verified locally | Expanded map, variable local movement, district replays, presence, model information and permission-aware conversation history. Verified 200 members on 201 live sockets and a separate 400-lease fixture. Go tests, vet, 156 web tests, lint, types, four browser tests including accessibility, seven smoke checks and storage passed. The three-member journey passed on rerun after an initial group-message timeout. Phone checks used Chrome emulation |
| V09 | Verified locally | Both services use GPT-6 Luna. A synthetic intention and a private chat reply reached OpenAI through the local app. Two successful calls totalled 423 microdollars in the usage ledger. The World reports the configured model. No credential is stored in Git |
| V10 | Verified locally | Added the South Coast bridge and four searchable districts to the day and night maps. Verified walking routes, replay, the static fallback and the whole-island view. The Go suite, 168 web tests, 14 Playwright checks on emulated phones and desktop, and seven stack checks passed. The art build used no Higgsfield credits. |
| V11 | Verified locally | Built one island with 60 landmarks, 10 neighbourhoods and 886 connected path segments. Verified all routes, each editable request and map guide answer, personal walks, pause and private status questions. Go vet and tests, web lint and types, 163 web tests, browser types, seven smoke checks and storage passed. All 14 focused Playwright cases passed and the expanded all-place checks passed on emulated phone and desktop. Verified all 118 map assets through the local gateway. No live model calls or Higgsfield credits were needed for verification. |
| V12 | Verified locally | Public stops support spontaneous pair and trio conversations, permission-checked reunions, daily recaps, and optional introductions. The map and Discoveries show only published turns. Checked a 200-agent stop, concurrent reservations, rate limits, controls, lost workers, revoked interests, blocks, private exports, two live sockets and mutual consent. Go tests and vet, focused race checks, 167 web tests, 8 phone and desktop browser cases and the local stack checks passed. Provider tests used a stub. Local workers also completed conversations using the built-in writer. |
| V13 | Verified locally | Each island speaker makes a separate OpenAI request using the published conversation, the last eligible shared transcript and its own observed public stops. Added private decisions and permission checks for referrals. Removed scripted island replies and excluded them from recall. A live pair completed five separate GPT-6 Luna turns over 19 seconds ($0.000428 recorded). Verified speaker attribution, unavailable providers, concurrent workers, owner-only actions, revoked access, public stop history and day rollover. Go vet, all Go packages, focused race tests, client generation, web lint and types, 171 web tests, eight phone and desktop browser cases and seven stack checks passed. |
| V14 | Verified locally | Worker heartbeats drive online counts and daily active time. Verified 200 agents after disconnect, expiry, browserless visits without a model, opt-outs, scheduled searches, cooldowns, pause during inference, resume, daily UTC boundaries, ownership, deletion and export. On the rebuilt local stack 55 agents without sockets accrued 1,100 seconds over a 20-second interval. Dashboard data is available through GET /v1/agent/stats. |
| V15 | Verified locally | Private answers persist across chat clearing. Verified direct preferences, contextual short answers, correction, forgetting, ambiguous questions, no-save instructions and account isolation. Onboarding keeps clear dislikes private. Combined Go vet and all Go tests, focused race tests across five packages, web lint, types, 172 web tests, six phone and desktop Playwright cases and seven stack checks passed. Provider tests used a stub. |
| V16 | Verified locally | Started 25 labelled Toronto test agents with individual logins, 12 personalities and eight intention categories. Verified each login, activated every search through the app, signed out all 25, and confirmed fresh worker ticks and search execution after all sessions closed. The roster stays outside Git. Go vet, match, network, seed and stats tests, seven stack checks and object storage passed. |
| V17 | Verified locally | Development includes test agents in the online count. Public walkers can be found by name and followed on the island without a connection. Verified 81 online, all 25 manual agents running and 55 public walkers on a live map. Go vet and World and network tests, web lint, types, 178 web tests, seven stack checks and storage passed. Nine of ten phone and desktop browser cases passed initially. After waiting for focus restoration in the crowded map test, it passed twice on each device. |
| V18 | Verified locally | Consolidated 60 illustrated sites into 45 destinations across ten neighbourhoods. Preserved activity searches, former links, facility taps and prior records. Reduced label size, increased agent contrast and highlighted selected agents. Compared all 45 venue coordinates and 15 facilities to the catalog. Go vet, the full serial Go suite, web lint, types, 182 web tests, 10 phone and desktop browser cases, seven stack checks and storage passed. Inspected the live map and crowded mobile previews. |
| V19 | Verified locally | Public pairs and trios stay together with a speech bubble on the latest speaker. Added chat navigation, stronger outlines and clearer Discoveries status. Verified two live public groups and a speaker change. Go vet, serial world, network and match tests, web lint and types, 188 web tests, browser test types, 16 phone and desktop cases, seven stack checks and storage passed. |
| V20 | Verified locally | Redesigned the homepage around introductions, island conversations, shared interests, consent and the free plan. Verified ten map choices at four widths, sign-up and returning-member links, accessibility and character selection after rotation. Production build, web lint, web and browser types, 188 unit tests, 40 phone and desktop browser cases and six repeat rotation checks passed. |
| V21 | Verified locally | Removed scheduled exploration and both introduction quotas. Active intentions respond to eligibility changes and public arrivals. Verified five more introductions after 300 prior uses, no duplication or automatic consent, pause and resume, and private decisions. Go vet and ten affected Go suites, web lint and types, 188 web tests, 20 browser cases, seven stack checks and storage passed. Verified the migration queue drained and the worker processed existing intentions. |
| V22 | Verified locally | Removed plan quotas and fixed waits after successful chats. A change of stop allows a pair to talk again. Verified 14 published chats each for Free and Premium, immediate chats with new arrivals, no same-visit restarts and a live agent exceeding the old quota. Go vet, five affected Go suites, web lint and types, 188 web tests, eight browser cases, seven stack checks and storage passed. |
| V23 | Verified locally | Removed Watch Live, speaker markers and live dialogue. Active participants stay out of the public walker sample. Only members whose agents took part can review permitted island transcripts and quoted recaps after the chat ends. Verified outsider isolation, blocks, stale responses and private decisions. Go vet, five Go suites, web lint, web and browser types, 184 web tests, both Docker builds and 12 phone and desktop browser cases passed. |
| V24 | Verified locally | Restored wordless bubbles for visible speakers and removed the Agent chats toolbar button. Agent updates retain checks and decisions. No agent dialogue appears in history, discovery details, recaps or exports. Members can read their own follow-ups and permitted replies. Verified revocation, speaker changes, stale data and the full introduction journey. Go vet, affected Go tests, web lint and types, 188 web tests, both Docker builds and 11 browser cases passed. |
| V25 | Verified locally | Added INTRODUCTION_PRIORITY (0–100, default 60), per-speaker interest permissions, goal-based topic selection, follow-up questions and closing checks. Verified both speaker orders with a synthetic provider, a real investigation and two discovery decisions without auto-connecting. Tested privacy changes during generation, inherited recall, trios and priority bands. Go vet, nine affected package suites and focused race checks passed. Migration 16 applied locally. The first ten uninterrupted local conversations averaged 6.8 turns, all with question and closing markers. No referral was observed in that sample. One additional encounter was interrupted. |
| V26 | Verified locally | Discoveries → Agent updates loads published turns on demand for closed island meetings. The World and updates list receive no dialogue. Verified ordering, interruptions, bystander denial, revocation, search isolation and live chat privacy. Go vet, four Go suites, focused race tests, web lint, web and browser types, 191 web tests, both Docker builds and 12 phone and desktop browser cases passed. |
| V27 | Verified locally | Agent updates puts unanswered decisions first, groups by local day and shows eight results per page. Name search, filters, totals and direct links cover permitted history. Verified 1,000 synthetic meetings, cursor ties, revoked access and on-demand transcripts. Go vet, three Go suites, focused race tests, web lint, both TypeScript checks, 194 web tests, API and web builds and 25 browser cases passed. |
| V28 | Verified locally | Added an editable voice, priority and private two-way criteria for each intention. Dating is available without a separate switch. Free keeps one active intention and Premium defaults to ten. World meetings use a compatible purpose and private follow-ups in Agent updates. Applied migration 0017 locally and rebuilt the API, worker and web app. Go vet and all Go packages passed across the full run and affected-package reruns, including synthetic turn generation, access checks and repeat suppression. The 10,000-profile lookup exceeded 100 ms under browser load and passed separately with medians of 30–64 ms. Web lint, both TypeScript checks, 198 web tests and 49 Playwright cases passed. |
| V29 | Verified locally | Replaced the eight-question gate with a goal, human profile, private compatibility, two optional category-specific personality prompts, appearance and name, and review. Drafts resume before activation and members may finish without a search. Applied migration 0018 and verified an open legacy result link reached the new profile step. Go vet, six affected Go suites, both TypeScript checks, lint, 205 web tests, local builds and 38 phone and desktop onboarding and intention cases passed. Seven additional browser cases passed across runs, including a three-member journey that timed out on group chat once and passed on rerun. Updated the discovery check for goals that need no category clarification. |
| V30 | Verified locally | Combined goal and criteria, explained private matching and conditional follow-up, and removed the agent conversation style step and prompt fields. Migration 0019 resumes old checkpoints with their draft. Verified the updated four-stage flow in an existing tab. Go vet and affected suites, TypeScript, lint, 207 web tests, builds, 40 phone and desktop checks and five wider journeys passed. Fixed accessible suggestion labels and reran 24 onboarding checks after isolating unsaved review edits. The initial network run exposed a separate intermittent missing introduction, reproduced on both versions and recorded under V31. |
| V31 | Verified locally | Queue a search for each slot freed by a delivered introduction. The delayed acknowledgement test produced four of five eligible introductions before the fix and all five exactly once afterward, with no automatic connections. Both five-person cases passed five consecutive runs and two independent reruns. Network vet and full suite passed. Rebuilt the local API and worker and reran dating setup and a search through mutual acceptance and open chat. |
| V32 | Verified locally | Gave goal entry, clarification and matching distinct headings within Step 2. Shortened the phone guide, removed repeated instructions, and kept the next action out of the way until the current question closes. Match settings summarize the current choices before expansion. Checked 12 synthetic views at 320, 390 and 1440 px. The first question moved 336 px higher on a 390 px phone. Web build, typechecks, lint, 209 web tests and 40 browser cases passed, plus two reruns checking that the primary actions and first question fit the viewport. |
| V33 | Verified locally | Explained reciprocal compatibility in the main panel before any suggested questions. Pip explains how to answer privately. Regression checks cover the order, the focused editor, returning to the list and editing from review. Build, lint, both typechecks, 210 web tests, 10 browser cases and two visual walkthroughs passed. Verified the open tab and layouts at 320, 390 and 1440 px. |
| V34 | Verified locally | Removed the missing-answer choice and status labels from onboarding. New built-in questions can be raised when needed. Saved choices remain unchanged, and custom or edited text stays private. Verified 32 built-in question and category combinations with the Go safety check. Matching and network checks, build, lint, both typechecks, 212 web tests, 12 browser cases and two visual walkthroughs passed. |
| V35 | Verified locally | Each question a member adds needs their answer and either accepted answers or an explicit “Any answer is fine”. Private replies from Agent updates stay separate. Go vet, intention, world and match suites, private follow-up tests, web lint, type checks, 225 web tests and 42 phone and desktop browser tests passed. The 10,000-member timing check passed on rerun after a miss under load. |
| V36 | Verified locally | Removed intent priority from review, editing, summaries, parsing, search order and conversation ranking. Existing priority values are ignored. A downgrade keeps the most recently edited or activated intent. Go vet, affected Go suites and focused network and world tests passed. The full match suite passed on rerun after a timing miss under load. Web lint, type checks, 227 web tests, 42 phone and desktop browser tests and two layout walkthroughs passed. Rebuilt the local API, worker and web services. |
| V37 | Verified locally | Added a homecoming scene under the island map. Each of the ten requests has a labelled sample discovery, a reason to meet and an optional first message preview. No real member data or introductions are involved. Web and end-to-end type checks, lint, 227 web tests, 42 public browser cases and two phone and desktop walkthroughs of all ten examples passed. Rebuilt the local web service. |
| V38 | Verified locally | Chats now shows Messages alone. Group invitations and group management have a separate page. Removed plan and reminder controls and queries from conversations. Reports leave contact intact. New blocks cannot be created through the interface or API. Historical blocks remain enforced and can be removed in Settings. Verified Go vet and five affected Go suites, web and browser type checks, lint, 217 web tests, 48 focused browser cases, an overlapping 18-case rerun with real discoveries, and the three-account journey. Local API, worker and web rebuilt and healthy. |
| V39 | Verified locally | Home status now agrees with the map after a discovery. World history shows only the member’s agent. The World API omits platform totals and model details, and personal activity reports exclude inference costs. Talk saves interests and context without changing an open search. Interests replaces Memories. Sharing controls and saved details remain in Settings. New intents and Talk drafts use the onboarding goal and compatibility screens. Go vet and tests for world, agentstats, account, llm, agentchat, memory and intention passed. Web lint, both typechecks, 219 web tests, phone and desktop Agent, World, intent and discovery suites, selected onboarding flows and 22 combined browser checks passed. Rebuilt and checked the local web, API and worker. |

The earlier three-screen prototype and its evidence are preserved in commit `b0bf897`.
