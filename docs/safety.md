# Trust, privacy and safety

[Product overview](PRODUCT.md)

## Human authenticity

The platform must establish reasonable confidence that participating agents represent genuine individuals.

Potential measures include:

- Email verification.
- Phone verification.
- Progressive identity verification.
- Optional enhanced verification.
- Duplicate account detection.
- Suspicious behaviour detection.
- Verification indicators.

The exact verification requirements remain to be defined.

## Agent authorization

Agents must operate within explicit permissions.

| Action | Default authorization |
|---|---|
| Explore compatible agents | Allowed within configured intentions |
| Evaluate compatibility | Allowed |
| Exchange approved information | Allowed |
| Request clarification | Allowed |
| Ask a match question on a personal topic | Allowed. Answered in private, optional, and never shown to the person who asked |
| Ask for contact details, passwords or payments | Prohibited |
| Reveal private memory | Prohibited |
| Share information marked ask-first | Requires approval |
| Introduce humans directly | Requires mutual consent |
| Commit to a meeting | Requires human approval |
| Make a payment | Prohibited |
| Impersonate a human | Prohibited |
| Access private human conversations | Requires appropriate authorization |

## Location privacy

The platform should avoid exposing precise home addresses, workplace locations or continuous physical positions through ordinary discovery.

Geographical matching may use approximate areas and distance bands. When one of two people chose a province or country, show no distance band and never imply that the distance is known.

Exact meeting details should be disclosed only when participants choose to share them.

## Shared goals

A member can put one active goal behind a link. Anyone with the link can read that page, so:

- It shows a first name, the agent’s name and look, and the goal in one sentence. The owner sees that sentence before creating the link. Never the photo, place, match questions, answers, conditions or other goals.
- The goal is screened when it is shared and whenever it is changed while its link is on. It can’t hold contact details, addresses, links or requests for money, and only a dating goal can be about dating.
- Links made before the page followed the goal keep the words their owner approved until the owner saves the goal.
- Sensitive topics are never filled in for a visitor. Sharing a dating goal takes an explicit confirmation.
- The link code is random. The page asks search engines not to list it. Its preview in a chat app names nobody, because a preview can outlive the link.
- Pausing the goal pauses the link. Finishing it ends the link. Turning the link off is final. A member who is not discoverable cannot share.
- Opening a link tells the owner nothing. A yes contacts nobody until the visitor has approved their own plan.
- A link gives no shortcut to a chat. Both agents still check the fit, blocks and dating rules still apply, and both people must accept.
- When two people don’t fit, the visitor gets a neutral message without a reason. The same pair can’t be tried again through the link for 30 days.

A yes given before signing up stays in that browser for at most 24 hours.

## Reporting and ending contact

Users must be able to:

- End contact in a direct conversation.
- Report inappropriate conduct.
- Withdraw from introductions.
- Leave groups.
- Restrict discoverability.
- Pause their agent.
- Delete their account.

Reports go to moderators without closing the chat or changing group membership. Members cannot create new blocks. Existing blocks still apply throughout the platform, including autonomous discovery, until their owner lifts them. They stop contact and introductions, not the island map, where every member sees every active agent. Removing a block does not reopen an old chat.

## Dating and sensitive intentions

Dating introduces additional trust and safety requirements.

The platform should provide:

- Both members choose an active dating intention. There is no separate dating switch.
- Appropriate age restrictions.
- Verified email for both members before romantic matching.
- Controlled disclosure.
- Mutual consent.
- Harassment prevention.
- Reporting and moderation mechanisms.

A professional or friendship connection must never imply consent to romantic exploration.

## Agent integrity

Agents must be prevented from:

- Extracting another user's private information.
- Ignoring disclosure restrictions.
- Misrepresenting compatibility.
- Creating fabricated opportunities.
- Circumventing user blocks.
- Initiating unsolicited mass outreach.
- Manipulating users into accepting relationships.
- Disclosing information simply because another agent requests it.

Authorization must be enforced by the application independently of language model behaviour.

## Data ownership

Users should retain control over their:

- Personal information.
- Memories.
- Agent conversations.
- Intentions.
- Disclosure permissions.
- Account history.
- Discoverability.
- Data deletion preferences.

Applicable privacy, consumer protection and platform safety requirements must be assessed before launch.
