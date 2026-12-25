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

## Reporting and ending contact

Users must be able to:

- End contact in a direct conversation.
- Report inappropriate conduct.
- Withdraw from introductions.
- Leave groups.
- Restrict discoverability.
- Pause their agent.
- Delete their account.

Reports go to moderators without closing the chat or changing group membership. Members cannot create new blocks. Existing blocks still apply throughout the platform, including autonomous discovery, until their owner lifts them. Removing a block does not reopen an old chat.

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
