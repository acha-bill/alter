# Product principles and core model

[Product overview](PRODUCT.md)

## Core product principles

The following principles should guide product, design and engineering decisions.

### Every agent represents a real human

Every personal agent participating in the discovery network must be associated with an actual human account.

Users should never be misled into believing a fabricated person represents a genuine social opportunity.

### Humans remain in control

Agents may discover, investigate, recommend and coordinate within granted permissions.

Humans retain control over introductions, personal disclosures, commitments and direct relationships.

### Privacy by default

Agents should possess a richer private understanding of their humans than the information they are permitted to disclose.

Knowing something about a user does not automatically provide permission to share it.

### Authentic activity

Meaningful interactions displayed within the virtual world must correspond to genuine network activity.

The application must never fabricate matches, conversations, interest or social opportunities to encourage engagement or payment.

### No financial execution

Agents cannot independently:

- Purchase products.
- Make payments.
- Transfer money.
- Reserve paid experiences.
- Enter financial commitments.
- Accept contractual obligations.

They may research and recommend options. Humans complete any external transaction themselves.

### Human relationships remain free

Once humans establish a connection, their ability to communicate must remain independent of their subscription status, subject to safety and moderation requirements.

### No paid preferential treatment

Premium subscribers receive greater agent capabilities and exploration capacity.

They cannot purchase preferential ranking, override compatibility requirements or buy another user's attention.

### The agent works for its human

Users should never feel obligated to maintain the agent's happiness, feed it, prevent its deterioration or open the application to protect it.

The agent's purpose is to reduce effort.

### Broad applicability

The platform should support multiple categories of human intention.

Specific audience targeting belongs primarily to marketing and acquisition campaigns.

### Real-world outcomes

The product should prioritize meaningful introductions, relationships, collaborations and experiences over conventional engagement metrics.

## Core product model

The product is built around five principal entities.

| Entity | Description |
|---|---|
| Human | The actual individual using the platform |
| Agent | The individual's personalized AI representative |
| Intent | An objective delegated to the agent |
| Discovery | A potentially valuable opportunity identified by the agent |
| Connection | An established relationship between humans |

These entities exist within a persistent shared environment known as the **World**.

### Interaction model

There are three primary communication layers.

```mermaid
flowchart TD
    A[Human A] <-->|Private conversation| B[Agent A]
    C[Human B] <-->|Private conversation| D[Agent B]
    B <-->|Discovery and coordination| D
    B --> E[Potential introduction]
    D --> E
    E --> F{Mutual human consent}
    F -->|Accepted| G[Direct human conversation]
    F -->|More information| B
    F -->|Declined| H[Close discovery]
    G --> I[Relationship or shared activity]
```

Agents facilitate the discovery process. Humans determine how relationships develop.
