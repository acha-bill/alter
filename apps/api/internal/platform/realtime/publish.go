// Package realtime tells connected members that something changed. An event says
// what to fetch; the content itself always comes from REST.
package realtime

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"alter/internal/platform/db"
)

const (
	channel = "alter_realtime"
	// PostgreSQL refuses a NOTIFY payload of 8000 bytes or more.
	maxNotify = 7999
)

// Event types from the RealtimeEvent schema in contracts/openapi.yaml.
const (
	WorldEvent          = "world.event"
	DiscoveryUpdated    = "discovery.updated"
	ConversationUpdated = "conversation.updated"
	MessageCreated      = "message.created"
	GroupUpdated        = "group.updated"
	NotificationCreated = "notification.created"
	DisclosureRequested = "disclosure.requested"
	IntentionUpdated    = "intention.updated"
	AgentMessage        = "agent.message"
	MeUpdated           = "me.updated"

	ready      = "ready"
	disconnect = "disconnect" // internal: never sent to a client
)

var publishable = map[string]bool{
	WorldEvent: true, DiscoveryUpdated: true, ConversationUpdated: true, MessageCreated: true,
	GroupUpdated: true, NotificationCreated: true, DisclosureRequested: true, IntentionUpdated: true,
	AgentMessage: true, MeUpdated: true,
}

// Payload holds ids and sequence numbers only. Never put message text, memories
// or names in it.
type Payload map[string]any

// Publisher sends events. The zero value is ready to use.
type Publisher struct{}

// Publish delivers an event to every open connection of one member when tx
// commits. A rollback sends nothing.
func (Publisher) Publish(ctx context.Context, tx db.Querier, profileID uuid.UUID, eventType string, payload Payload) error {
	if !publishable[eventType] {
		return fmt.Errorf("realtime: %q is not an event type in the API contract", eventType)
	}
	return notify(ctx, tx, profileID, eventType, payload)
}

// Disconnect closes every open connection of a member when tx commits. Call it
// when an account is suspended or deleted.
func (Publisher) Disconnect(ctx context.Context, tx db.Querier, profileID uuid.UUID) error {
	return notify(ctx, tx, profileID, disconnect, nil)
}

type envelope struct {
	Profile uuid.UUID `json:"to"`
	Type    string    `json:"type"`
	Payload Payload   `json:"payload"`
}

func notify(ctx context.Context, tx db.Querier, to uuid.UUID, eventType string, payload Payload) error {
	if payload == nil {
		payload = Payload{}
	}
	raw, err := json.Marshal(envelope{to, eventType, payload})
	if err != nil {
		return fmt.Errorf("realtime: %w", err)
	}
	if len(raw) > maxNotify {
		return fmt.Errorf("realtime: %s payload is %d bytes; send ids and let the client fetch the rest", eventType, len(raw))
	}
	_, err = tx.Exec(ctx, `SELECT pg_notify($1, $2)`, channel, string(raw))
	return err
}
