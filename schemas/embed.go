// Package schemas embeds the Open Factory Spec v0.2.0 JSON Schema files so
// both the Go validator (internal/validation) and the Vite client
// (src/lib/factory/validate.ts, via ?raw imports) share one source of truth.
package schemas

import "embed"

//go:embed *.json
var FS embed.FS
