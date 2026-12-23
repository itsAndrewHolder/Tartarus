// Package docs supplies the documents that the gates read.
package docs

import _ "embed"

// GatesWithoutAccount lists the gates that can still say "pass" without
// showing what they looked at (CP 9.13h, internal/gates/account.go).
//
//go:embed gates-without-account.json
var GatesWithoutAccount []byte
