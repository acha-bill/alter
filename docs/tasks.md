# Alter implementation tasks

[Product overview](PRODUCT.md) · [MVP scope](mvp.md) · [Technical specification](technical.md) · [Decisions](decisions.md)

**Start here.** The main agent orchestrates. Start F01, F02, F03 and F04 in parallel. The first deliverable is a local, clearly labelled demo. No accounts, paid services or infrastructure are required to begin.

## Dispatch rules

1. The orchestrator owns this checklist, shared contracts, integration and human approvals. Each row is one assignment for one worker. Give the worker the ID, relevant spec, approved inputs, file ownership, prerequisites and verification column. Split the row before dispatch if it needs more than one independently reviewable change.
2. Each phase requires the latest preceding human gate to pass. Phases 4 and 5 share G3. Within a phase, dispatch any rows whose listed dependencies are integrated and verified. A dash means no extra dependency. Parallelize only disjoint edits. Assign migration numbers centrally and serialize shared manifests, route registration and schema edits.
3. Record active assignments in the run log below. Use separate branches or worktrees when available. Workers return changed paths, revision, exact checks and results, screenshots for UI, and blockers. Use synthetic data in development. Never include credentials or private messages in evidence.
4. The orchestrator reviews the diff, merges in dependency order, reruns the affected checks on the integrated revision and ticks the box only on success. A failed check blocks descendants. Return it to its owner, then rerun it and affected downstream checks. Continue independent work.
5. At each gate, finish every row in the phase, present the listed evidence and ask the human for an explicit decision. Record approver, date, revision, scope and conditions. Silence is pending. On rejection, reopen affected rows and repeat the gate. Reconfirm if the approved scope changes. Workers cannot approve gates or authorize spending, external invitations or live charges.

**Run log** — Append one line per assignment or gate decision. Keep detailed test output in linked artifacts.

| ID | Owner or approver | State | Revision and evidence | Date, blockers or conditions |
|---|---|---|---|---|
| F01 | web | Verified | Local · clean npm ci, lint, typecheck and build passed · web/ | 2026-12-23 |
| F02 | fixtures | Verified | Local · node --test fixtures/tennis.test.mjs (4 passed) · fixtures/ | 2026-12-23 |
| F03 | design | Verified | Local · [revised G1 journey](evidence/g1/README.md), 320/390/1280 passed · docs/wireframes/ | 2026-12-23 |
| F04 | fixtures | Verified | Local · go test ./..., go vet ./..., HTTP health OK and unknown 404 · api/ | 2026-12-23 |
| F05 | web | Verified | Local · clean snapshot npm ci, build and test:smoke (2 passed) · web/ browser tests | 2026-12-23 |
| F06 | fixtures | Verified | Local · [local CI evidence](evidence/g1/README.md), failure and recovery verified · CI workflow | 2026-12-23 |
| G1 | User | Approved | [G1 review](evidence/g1/README.md) | 2026-12-23 · Current journey, all three looks, ten districts, local placeholders only |
| P01 | web | Verified | Local · Chromium all five tabs, Back and keyboard focus passed 320/390/1280 · navigation | 2026-12-23 |
| P02 | fixtures | Verified | Local · node scripts/frames.mjs checked 96 transparent frames, [loops](../web/art/preview.html), $0 · frame sources | 2026-12-23 |
| P03 | fixtures | Verified | Local · frames.mjs and atlas.mjs rebuild byte-identical atlas, all 12 loops in [preview](../web/public/preview.html), world.spec.ts passed | 2026-12-23 |
| P04 | web | Verified | Local · personality.spec.ts passed on phone and desktop: skip, revise, saved summary | 2026-12-23 |
| P07 | design | Verified | Local · world.spec.ts passed on phone and desktop: ten districts by drag and tap, pinch, navigation clear | 2026-12-23 |
| P09 | chat worker | Verified | Local · chat.spec.ts passed on phone and desktop: availability, unknown and unclear answers | 2026-12-23 |
| P10 | discovery worker | Verified | Local · discovery.spec.ts passed on phone and desktop: same facts in six voices, save, pass, follow-up, nobody contacted | 2026-12-23 |
| P05 | companion worker | Verified | Local · companion.spec.ts passed on phone and desktop: blank names, 18 look and personality pairs, reload, malformed data | 2026-12-23 |
| P08 | world worker | Verified | Local · events.spec.ts passed on phone and desktop: ordered replay, pause, duplicates ignored, call home | 2026-12-23 |
| P06 | privacy worker | Verified | Local · privacy.spec.ts passed on phone and desktop: private defaults, editable tennis plan, unclear and unsupported requests | 2026-12-23 |
| P11 | journey worker | Verified | Local · clean copy, production build, 108 browser tests passed · [G2 review](evidence/g2/README.md) | 2026-12-23 |
| G2 | User | Partly approved | [G2 review](evidence/g2/README.md) | 2026-12-23 · Prototype experience approved. Decisions 2 to 10 open. No staging, paid services or invitations |

## 1. Foundation

Read [design](design.md), [World](world.md) and [principles](principles.md). Keep demo fixtures isolated from network data.

| ID | Needs | One worker delivers | Verify |
|---|---|---|---|
| [x] F01 | — | Next.js, TypeScript and Tailwind shell with local setup instructions | Clean install, lint, typecheck and production build pass |
| [x] F02 | — | Versioned example payloads for onboarding, intentions, discoveries and World events | Validate the tennis journey and reject missing IDs or unknown states |
| [x] F03 | — | Phone wireframes for onboarding, World and discovery plus original character directions | Show navigation, empty states and demo labels at phone width |
| [x] F04 | — | Go API skeleton with health endpoint and service-local run instructions | Start locally and test healthy and unknown routes |
| [x] F05 | F01 | Playwright smoke test and repeatable browser setup | Run at phone and desktop widths from a fresh checkout |
| [x] F06 | F04, F05, F02 | CI workflow for web, Go, fixtures and browser smoke tests | Demonstrate a failing assertion blocks CI, then restore green |

**G1 · Human pause — prototype direction.** Review wireframes, example payloads and CI results. Choose a character direction and initial districts. Approve a provider and credit ceiling for the animation trial or select local placeholder art. Record the choice before generating assets.

## 2. Experience prototype

Read [World](world.md), [design](design.md) and [agent](agent.md). Use local fixtures throughout.

| ID | Needs | One worker delivers | Verify |
|---|---|---|---|
| [x] P01 | — | Mobile navigation shell for the five primary destinations | Each tab opens, back works and focus stays visible |
| [x] P02 | — | One character trial with idle, walk, talk and greet frames | Show phone-size loops, transparent edges, alignment and actual cost or placeholder status |
| [x] P03 | P02 | Repeatable frame-to-atlas script and PixiJS preview | Rebuild from source and play all four sequences without frame jitter |
| [x] P04 | P01 | Explain the three-question companion match before starting. Use skippable tap choices and an editable personality reveal | Skip a question, revise an answer and confirm the saved summary |
| [x] P05 | P04, P03 | Agent introduction, naming and basic appearance picker | Reject a blank name, preview six personalities across three looks and reload the user’s choices |
| [x] P06 | P05 | Privacy review with disclosure levels and first-intention entry | Private defaults hold and a tennis request produces an editable plan |
| [x] P07 | P01 | Continuous illustrated PixiJS island with drag, pinch, landmark taps and agent following | Reach all ten districts on touch and desktop without obscuring navigation |
| [x] P08 | P03, P07 | Map fixture events to movement, interaction, inspection and return home | Replay search, investigation and pause in order. Ignore duplicate events |
| [x] P09 | P01 | Local agent chat with scripted clarification | Tennis prompt collects availability and handles an unknown answer |
| [x] P10 | P01 | Named agent’s first-person demo update with fit, unknowns, save, pass and follow-up | Changing voice preserves facts. Reflect the user’s preference, label the simulation and never contact anyone |
| [x] P11 | P06, P08, P09, P10 | Connect the demo journey and automate it in Playwright | Fresh session reaches a demo discovery on phone and desktop without external services |

**G2 · Human pause — approve the network pilot build.** Present the demo, animation results, estimated staging costs and known gaps. Confirm final pilot art or request a replacement trial. Agree on pilot categories, age and verification rules, retention, moderation owner, target cohort and success criteria. Approve staging resources and provider budgets. Keep sensitive categories disabled unless explicitly covered. This gate does not authorize invitations.

## 3. Identity, privacy and staging

Read [safety](safety.md) and [technical specification](technical.md). Use isolated staging accounts. Supabase provides Auth only. Railway hosts the app, workers, database and files.

| ID | Needs | One worker delivers | Verify |
|---|---|---|---|
| [ ] I01 | — | Railway staging web and API configuration with secret references | Health checks pass and browser bundles contain no server credentials |
| [ ] I02 | — | Railway PostgreSQL migrations for profiles keyed by unique Auth subject and PostGIS setup | Apply to an empty database, reject duplicate subjects and run a distance query |
| [ ] I03 | — | Supabase Auth registration, sign-in, recovery and sign-out UI | Test a new account, expired recovery link and signed-out session |
| [ ] I04 | I02 | Go token validation and profile lookup for HTTP and WebSocket entry points | Reject expired, wrong-issuer and wrong-audience tokens and spoofed profile IDs |
| [ ] I05 | I04, I03 | Approved human verification and age eligibility state | A signed-in but ineligible account cannot join discovery |
| [ ] I06 | I04 | Railway Bucket adapter for private assets and scoped downloads | A second user cannot fetch another user's private object. Expired URLs fail |
| [ ] I07 | I04 | Owner-only profile and character settings API connected to onboarding | Two users save distinct settings and cannot edit each other |
| [ ] I08 | I04 | Go disclosure policy for private, matching-only, shareable, ask-first and prohibited fields | Table tests cover each recipient, purpose, revocation and coarse location |
| [ ] I09 | I04 | Block, withdraw, hide and pause policy primitives | Test both directions of a block and denied work after pause |
| [ ] I10 | I02, I01 | River worker with retry, deduplication and staging health checks | Restart during a synthetic job and observe one durable effect |
| [ ] I11 | I01, I02 | Staging backup and recovery runbook | Restore into an isolated database and compare seeded row counts |

**G3 · Human pause — approve data boundaries.** Present the two-account isolation tests, disclosure matrix, verification flow, data inventory and restore evidence. Confirm which fields may reach OpenAI, other agents, analytics and logs. Keep all network tests synthetic until G4.

## 4. Agent and discovery

Read [agent](agent.md) and [discovery](discovery.md). Enforce permissions in Go on every action, including queued work.

| ID | Needs | One worker delivers | Verify |
|---|---|---|---|
| [ ] A01 | — | Private memory store with provenance, visibility and owner-only edits | Correct and delete a memory, then prove it leaves retrieval results |
| [ ] A02 | A01 | Memory and permission editor connected to onboarding | Reload edits and revoke a previously allowed disclosure |
| [ ] A03 | — | OpenAI adapter with structured responses, budget limits and redacted diagnostics | Stub malformed output, timeout and exhausted budget. No side effects occur |
| [ ] A04 | A01, A03 | Private agent conversation endpoint and chat UI binding | Reopen a conversation and confirm another account cannot read it |
| [ ] A05 | A03 | Natural-language intention parser with clarification and confirmation | Test tennis and a second approved category. Ambiguity never activates a search |
| [ ] A06 | — | Intention persistence and lifecycle transitions | Cover pause, resume, completion, cancellation, expiry and invalid transitions |
| [ ] A07 | A04, A05, A06 | Connect chat drafts to intention management and autonomy settings | Confirm, edit and pause a plan. Reload and check stored state |
| [ ] A08 | A06 | Eligible candidate query with blocks, opt-ins, distance and availability | Exclude self, unverified, incompatible, hidden and blocked profiles |
| [ ] A09 | A08 | Reciprocal ranking with mandatory constraints and duplicate suppression | One-sided matches fail and changing subscription alone never improves rank |
| [ ] A10 | A09, A07 | River search triggers for activation, scheduled exploration and new candidates | Replayed jobs deduplicate. Paused or expired intentions stop before processing |
| [ ] A11 | A10, A02, A03 | Structured agent investigation with approved facts and bounded exchanges | Reject requests for secrets, unsupported claims and repeated outreach |
| [ ] A12 | A11, A04 | Ask-first approval inbox scoped to recipient, fact and purpose | Denial, expiry and revocation prevent release. Approval cannot be reused elsewhere |
| [ ] A13 | A12 | Persist a discovery with evidence, uncertainties and visibility-safe reasons | A compatible pair produces one card. Empty results never fabricate interest |
| [ ] A14 | A13 | Replace demo cards with real save, pass and follow-up actions | Reload saved cards, suppress passed pairs and recheck permissions on follow-up |
| [ ] A15 | A10, A13 | Publish owner-scoped activity events and reconnect cursor | Replay gaps once and reject access to another user's event stream |
| [ ] A16 | A15 | Connect World rendering to real events and disable demo data in staging | Inspect an investigation, pause and reconnect. An idle network shows no invented matches |
| [ ] A17 | A10, A13 | Wire related-opportunity search into the scheduler within approved categories and autonomy settings | Selective mode suppresses unsolicited suggestions. Related searches respect exclusions and blocks |

## 5. Connections and pilot readiness

This phase shares G3 with phase 4. Run independent rows alongside agent work. **G4 requires both phases.** Read [relationships](relationships.md), [safety](safety.md) and [metrics](metrics.md).

| ID | Needs | One worker delivers | Verify |
|---|---|---|---|
| [ ] N01 | A13 | Atomic introduction consent and withdrawal endpoint | Concurrent accepts create one connection. A single yes, withdrawal or block cannot open chat |
| [ ] N02 | N01, A14 | Accept, decline, pending and withdraw controls | Two browsers see consistent outcomes without revealing private rejection reasons |
| [ ] N03 | N01 | Member-only message storage, delivery and reconnect history | Reject outsiders, duplicate sends and post-block messages on open sockets |
| [ ] N04 | N03, N02 | Direct chat list and conversation screen | Both humans exchange and recover messages. Agent context excludes private chat |
| [ ] N05 | A09 | Basic group proposal and per-person invitation states | Compatible invitees can opt in or decline without exposing nonparticipants |
| [ ] N06 | N05, N03 | Group membership checks and group conversation endpoint | Only accepted members participate. Leaving revokes live and history access |
| [ ] N07 | N06, N04 | Group invite, join, group chat and leave screens | Three test users complete the flow with one decline and a later exit |
| [ ] N08 | — | Report intake and restricted moderation queue with action history | Submit a report, deny ordinary users queue access and audit a moderator action |
| [ ] N09 | N08, N07, A14 | Block and report controls across discoveries, groups and conversations | Block during an investigation and confirm contact stops across all surfaces |
| [ ] N10 | A13 | In-app notification inbox and frequency preferences | Deliver one alert per event and suppress muted or stale updates |
| [ ] N11 | N10 | Resend delivery worker with opt-out and deduplication | Test controlled inboxes only. Retry once, unsubscribe and verify suppression |
| [ ] N12 | — | Minimal analytics event schema and privacy filter | Reject raw messages, memory contents and precise locations in event payloads |
| [ ] N13 | N12, N04, A14 | Instrument activation, discovery, reciprocal chat and inference costs | Compare a seeded funnel and cost report with hand-counted outcomes |
| [ ] N14 | N09, N11, N13, A16 | Account deletion workflow across Auth, application data, files and queued work | Delete a seeded account twice. Verify access ends and retained records match policy |
| [ ] N15 | N14, A17 | Staging release rehearsal and regression suite | Run two-user introduction plus group, blocked, offline and deletion paths. Smoke-test rollback |

**G4 · Human pause — authorize a limited pilot.** Show G3–G4 test evidence, actual phone recordings, approved art, moderation coverage, privacy review, incident plan and rollback procedure. Confirm pilot size, geography, duration, spend cap, free access and stop criteria. Record who may send invitations and through which channel. No billing or public launch.

## 6. Pilot and commercial decision

| ID | Needs | One worker delivers | Verify |
|---|---|---|---|
| [ ] V01 | — | Deploy the approved pilot revision behind a cohort allowlist | Approved test account enters, outsider fails and disabling enrollment works |
| [ ] V02 | V01 | Pilot handoff with invitation copy, support route and incident checklist | Human launch owner confirms distribution and first successful onboarding |
| [ ] V03 | V02 | Pilot outcome report after the agreed observation window | Compare cost, connection quality, safety and retention with G2 targets. Flag insufficient data |
| [ ] V04 | V03 | Proposed entitlement matrix and launch offer from pilot results | Reconcile every advertised benefit with shipped features and list gaps |

**G5 · Human pause — commercial go/no-go.** Review the pilot report. Decide whether to iterate, stop or build billing. Confirm price, currency, limits, reset rules, fair use, downgrade behavior and the exact benefits to advertise. Defer unbuilt advanced features or add separately verified tasks before selling them. Authorize Stripe test mode only.

## 7. Commercial validation and release

Read [business model](business.md) and [MVP exclusions](mvp.md). Keep live checkout disabled through G6.

| ID | Needs | One worker delivers | Verify |
|---|---|---|---|
| [ ] B01 | — | Server entitlement policy for free and Premium accounts | Check 1 versus 10 active intentions, 3 monthly free proactive discoveries and approved fair-use rules |
| [ ] B02 | B01 | Atomic usage counters for exploration, chat and investigations | Race the last free slot. Retries count once and incoming introductions cost nothing |
| [ ] B03 | B02 | Apply limits to agent actions and scheduling | Check weekly versus continuous work, autonomy opt-outs and unchanged reciprocal ranking |
| [ ] B04 | — | Stripe test Checkout and Customer Portal sessions for one monthly plan | Reject price tampering and cross-account portal access. No trial or mandatory card at signup |
| [ ] B05 | B04, B01 | Signed webhook handling and subscription reconciliation | Reject invalid signatures and replay duplicate, out-of-order and failed renewal events |
| [ ] B06 | B05, B03 | Downgrade handling for excess intentions and existing connections | Cancel Premium and confirm the free allowance, saved data and uninterrupted human chat |
| [ ] B07 | B04, B02 | Plan, usage, contextual upgrade and cancellation UI | Users may decline an upgrade. Display only approved, available benefits |
| [ ] B08 | B06, B07 | End-to-end commercial rehearsal and billing rollback checklist | Test purchase, renewal failure, cancellation and disabled checkout. Reconcile test transactions with entitlements |

**G6 · Human pause — live release.** Present the tested revision, final pricing page, privacy and consumer review, support owner, monitoring thresholds and rollback evidence. Obtain explicit authorization for the release audience, live Stripe activation, spending and rollout window. If declined, remain in test mode.

| ID | Needs | One worker delivers | Verify |
|---|---|---|---|
| [ ] R01 | G6 | Release the approved revision to the approved audience with checkout initially disabled | Confirm service health, free onboarding, consent and chat before enabling billing |
| [ ] R02 | R01 | Enable the approved offer and monitor the agreed rollout window | Verify live configuration and webhook health without synthetic charges. Disable checkout on stop criteria |
| [ ] R03 | R02 | Release report and follow-up backlog | Compare observed errors, costs, safety and conversion with agreed thresholds. Record incidents and unresolved risks |

**Closeout.** The orchestrator submits the release report for human acceptance. Expansion beyond the approved cohort requires a separate decision. Native apps, voice, calendar sync and other [later enhancements](mvp.md) remain outside this plan.
