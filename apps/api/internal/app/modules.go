package app

import (
	"alter/internal/platform"
)

// Modules lists every domain package. This is the only shared file a domain task
// edits: add one import and one line, in dependency order for seeding. Create a
// service that another one needs above the return.
func Modules(d platform.Deps) []platform.Module {
	return []platform.Module{
		// memory.New(d),
	}
}
