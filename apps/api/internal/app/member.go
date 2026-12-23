package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/account"
	"alter/internal/agent"
	"alter/internal/analytics"
	"alter/internal/billing"
	"alter/internal/catalog"
	"alter/internal/entitlement"
	"alter/internal/memory"
	"alter/internal/platform"
	"alter/internal/profile"
	"alter/internal/world"
)

// member builds the packages that hold a member's own data and connects them.
func member(d platform.Deps, content *catalog.Catalog, plans *entitlement.Service, bills *billing.Service, events *analytics.Service) (*profile.Service, *memory.Service, *agent.Service, *account.Service) {
	people := profile.New(d)
	memories := memory.New(d, people)
	people.Plan, people.Note, people.Seen = plans.Plan, memories.Note, events.Seen

	agents := agent.New(d, content, memories)
	agents.Plan = plans.Plan
	agents.Record = func(ctx context.Context, tx pgx.Tx, id uuid.UUID, kind, text, dedupe string) error {
		return world.Record(ctx, tx, id, world.Event{Kind: kind, District: catalog.HomeDistrict, Text: text, Dedupe: dedupe})
	}

	accounts := account.New(d)
	accounts.CloseBilling = bills.CloseAccount
	return people, memories, agents, accounts
}
