// Package world records what members' agents really did and serves the World.
package world

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/realtime"
)

// Kinds of event. They match the check constraint on world_events.
const (
	IntentionActivated   = "intention_activated"
	SearchStarted        = "search_started"
	CandidateFound       = "candidate_found"
	InvestigationStarted = "investigation_started"
	Waiting              = "waiting"
	DiscoveryReady       = "discovery_ready"
	IntroductionAccepted = "introduction_accepted"
	SearchFinished       = "search_finished"
	Paused               = "paused"
	Resumed              = "resumed"
	ReturnedHome         = "returned_home"
	GroupForming         = "group_forming"
)

// Refs point at the rows an event is about.
type Refs struct {
	Intention     *uuid.UUID `json:"intention,omitempty"`
	Investigation *uuid.UUID `json:"investigation,omitempty"`
	Discovery     *uuid.UUID `json:"discovery,omitempty"`
	Group         *uuid.UUID `json:"group,omitempty"`

	// What a finished search found. Kept for the intention's progress and never
	// sent as part of the event.
	Considered *int   `json:"considered,omitempty"`
	Note       string `json:"note,omitempty"`
}

// Event is something that happened to one member's agent. Only its owner reads
// it. Text must never hold a memory or another member's undisclosed facts.
type Event struct {
	Kind     string
	District string // catalog district id; empty when the event has no place
	Refs     Refs
	Text     string
	Dedupe   string // the same key for the same member records once
}

// Record appends to the owner's activity feed and tells their open screens. It
// joins the caller's transaction. A repeated Dedupe key does nothing.
func Record(ctx context.Context, tx pgx.Tx, profile uuid.UUID, e Event) error {
	if e.Kind == "" || e.Dedupe == "" {
		return errors.New("world: an event needs a kind and a dedupe key")
	}
	refs, err := json.Marshal(e.Refs)
	if err != nil {
		return err
	}
	var seq int64
	err = tx.QueryRow(ctx, `INSERT INTO world_events (profile_id, kind, district, refs, text, dedupe_key)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6)
		ON CONFLICT (profile_id, dedupe_key) DO NOTHING RETURNING seq`,
		profile, e.Kind, e.District, refs, e.Text, e.Dedupe).Scan(&seq)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return realtime.Publisher{}.Publish(ctx, tx, profile, realtime.WorldEvent, realtime.Payload{"seq": seq})
}
