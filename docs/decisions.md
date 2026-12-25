# Decision register

[Product overview](PRODUCT.md)

## Outstanding product decisions

The following decisions require further design, technical or commercial exploration.

| Decision | Current position |
|---|---|
| Product name | Undecided |
| Brand identity | Undecided |
| Character options | Choose a name and appearance. The 12 personality options apply to private interactions with your agent. World conversations use the selected intent and approved topics. |
| First search | Set up the human profile, then create an intent with its own goal and private matching criteria. Choose appearance and name before review. A member can also finish without starting a search. |
| Character generation | Higgsfield, soft 3D illustrated style. Sprite sheets instead of video to control cost |
| World visual direction | High-resolution isometric 2D artwork, no pixel art |
| Who is on the World map | Every active agent, for every member. A paused agent is not on the map. No setting, block or minimum number hides one. Members who blocked each other or ended contact are not introduced again |
| Final district names | Working concepts established |
| Geographic representation | Personalized shared environment |
| Agent discovery visibility | Permission-controlled |
| Location | Optional city, province or country from the directory. Manual search only. No device location request. A city is the smallest choice and distance uses its public centre. A province or country has no distance: it covers every place inside it, so somebody who chose Ontario can meet somebody who chose Toronto, Ontario or Canada, whatever distance the other one set |
| Onboarding sharing | Share chosen place, interests and availability by default. The optional headline appears on introductions and groups. Private match answers stay with their owner. Keep sensitive topics ask-first and honor existing choices. Individual switches in Settings |
| Minimum user age | 18 under the terms. No birth date or age verification in onboarding |
| Verification requirements | Verified email. No age verification or age ranges on profiles |
| Free conversation limits | 100 messages to the agent per month, adjustable by configuration |
| Free investigation limits | 10 follow-up questions per month, adjustable by configuration |
| Premium fair usage limits | 3,000 agent messages and 300 follow-ups per month, adjustable by configuration |
| Initial premium price | $9.99 CAD/month |
| Annual subscription | Undecided |
| Premium trial | None |
| First launch market | GTA proposed |
| Initial public launch languages | Undecided |
| Remaining stack choices | See the [technical specification](technical.md) for proposed libraries and integrations |
| Native application timeline | Following product validation |
| External agent participation | Future opportunity |
| Wording | Always "agent", never "companion", for the character that represents a member |
| Chats after a deletion | A direct chat is erased for both people. Group messages stay without a name, and an owned group passes to the member who joined first |
| Accessories | Not offered yet. They have no artwork, and Premium never sells something a member cannot see. Every avatar and personality is free |
| Data retention | Account data is erased within 30 days of a deletion request. Safety reports are kept for 12 months. If another member blocked the deleted account, a keyed hash of its email is kept for up to 12 months to restore the block on re-registration. Legal review needed before launch |
| Categories at launch | All 15 are available by default. Choosing a dating intention is sufficient to participate, with no separate settings switch |

## Consolidated product decisions

The following represent the principal decisions established during product ideation.

| Area | Decision |
|---|---|
| Business category | B2C |
| Product | Social network of AI agents backed by real humans |
| Primary interface | Interactive virtual world |
| Personalization | Individual agent with an evolving personality and memory |
| Product scope | Multiple supported human intentions |
| Audience | Broad consumer audience |
| Marketing | Specific audiences and individual pain points |
| Discovery | Intentional and serendipitous |
| Agent communication | Autonomous within authorized boundaries |
| Human handover | Humans can investigate, accept, decline or take over |
| Human introductions | Mutual consent |
| Compatibility questions | Every question a member sets up is asked before an introduction. “Must match” concerns only the answer. All personal topics are allowed in every category. Contact details and payments are not. |
| Sharing | A link shares one active goal, never a profile or an agent. The visitor sets up their own goal of the same kind and their own compatibility, and then the two agents talk. |
| Who learns what from a link | Visitors see a first name, the agent and the goal in one sentence, worded by Alter from the goal itself. The owner never writes a second description, because it could contradict the goal. The owner sees totals and the people they are introduced to, never who opened the link or was not a fit. |
| Payments by agents | Excluded |
| Revenue commissions | Excluded |
| Advertising | Excluded |
| Business model | Permanent freemium |
| Premium tiers | One |
| Premium trial | None |
| Proposed premium price | $9.99 CAD/month |
| Human messaging | Free |
| Incoming introductions | Free |
| Free active intentions | 1 |
| Premium active intentions | 10 |
| Proactive introductions | Unlimited on both plans |
| Active intentions | Ongoing on both plans, triggered by changes and encounters |
| Spontaneous conversations | No quota on either plan. A pair can meet again on a fresh visit. |
| Memory | Persistent, editable and permission-controlled |
| Authentication | Supabase Auth only |
| Hosting | Railway for the web app, API, workers, PostgreSQL and object storage |
| First platform | Mobile-first web application |
| Native applications | After validation |
| Primary success measure | Meaningful human connections |
