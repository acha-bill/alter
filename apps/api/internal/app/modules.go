package app

import (
	"os"

	"alter/internal/agentstats"
	"alter/internal/analytics"
	"alter/internal/billing"
	"alter/internal/catalog"
	"alter/internal/chat"
	"alter/internal/connection"
	"alter/internal/entitlement"
	"alter/internal/group"
	"alter/internal/llm"
	"alter/internal/network"
	"alter/internal/notify"
	"alter/internal/plan"
	"alter/internal/platform"
	"alter/internal/safety"
)

// Modules lists every domain package. This is the only shared file a domain task
// edits: add one import and one line, in dependency order for seeding. Create a
// service that another one needs above the return.
func Modules(d platform.Deps) []platform.Module {
	plans := entitlement.New(d)
	events := analytics.New(d)
	cat, err := catalog.Load()
	if err != nil {
		panic(err) // the catalog is part of the binary
	}
	engine, err := llm.New(d, cat, os.Getenv)
	if err != nil {
		panic(err)
	}
	notices := notify.New(d)
	bills := billing.New(d, plans, events, notices)
	people, memories, agents, accounts := member(d, cat, plans, bills, events)
	people.Welcome = notices.QueueWelcome
	chats := chat.New(d, people, events)
	groups := group.New(d, cat, people, chats, notices, events)
	activities := plan.New(d, cat, chats, notices, memories, engine, events)
	return withTestMembers(d, append([]platform.Module{
		agentstats.New(d),
		plans,
		events,
		bills,
		notices,
		chats,
		groups,
		connection.New(d, people, chats, network.EndContact),
		activities,
		safety.New(d, chats, notices, events),
		people, memories, agents, accounts,
	}, discover(d, cat, engine, people, memories, plans, notices, events, chats, activities)...))
}
