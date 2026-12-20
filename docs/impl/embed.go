// Package impldoc supplies the probed lane profiles to the sandbox runner.
package impldoc

import _ "embed"

// Profile is the checked-in Dir 1.1 probe result.
//
//go:embed profile.json
var Profile []byte
