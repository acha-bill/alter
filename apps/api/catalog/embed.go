// Package catalogdata embeds the versioned product catalog. Read it through
// alter/internal/catalog, which validates it and exposes typed accessors.
package catalogdata

import "embed"

//go:embed *.json
var Files embed.FS
