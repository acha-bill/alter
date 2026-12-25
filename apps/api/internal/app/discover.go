package app

import (
	"alter/internal/agentchat"
	"alter/internal/analytics"
	"alter/internal/catalog"
	"alter/internal/chat"
	"alter/internal/discovery"
	"alter/internal/entitlement"
	"alter/internal/goallink"
	"alter/internal/intention"
	"alter/internal/llm"
	"alter/internal/memory"
	"alter/internal/network"
	"alter/internal/notify"
	"alter/internal/plan"
	"alter/internal/platform"
	"alter/internal/profile"
	"alter/internal/seed"
	"alter/internal/world"
)

// discover builds the packages that search, investigate and introduce.
func discover(d platform.Deps, cat *catalog.Catalog, engine llm.Engine, people *profile.Service, memories *memory.Service, plans *entitlement.Service,
	notices *notify.Service, events *analytics.Service, chats *chat.Service, activities *plan.Service) []platform.Module {
	words, err := llm.FromCatalog(cat)
	if err != nil {
		panic(err) // the catalog is part of the binary
	}
	rules := llm.NewRules(words)
	search := network.New(d, cat, engine, rules, memories, plans, notices, events)
	// A member's answer to an ask-first request resumes the investigation.
	memories.Decided = search.Queue
	found := discovery.New(d, cat, search, people, chats, plans, memories, notices, events)
	wants := intention.New(d, cat, engine, rules, search, found, plans, events)
	island := world.New(d, cat, people)
	search.Island = island
	links := goallink.New(d, cat, rules, wants, search, plans, events)
	return []platform.Module{search, found, wants, links, island,
		agentchat.New(d, engine, memories, wants, found, activities, plans, events, island)}
}

// withTestMembers adds the development-only members, which act through the routes
// of every other module.
func withTestMembers(d platform.Deps, modules []platform.Module) []platform.Module {
	return append(modules, seed.New(d, modules))
}
