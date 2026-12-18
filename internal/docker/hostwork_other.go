//go:build !linux

package docker

import "context"

// registerHostWork: quiet mode (CP 8.21l) is Linux only, like the scripts
// that keep it (scripts/host-quiet.sh needs flock(1) and run-alone.sh runs on
// the Linux bench host), so elsewhere there is nothing to register with.
func registerHostWork(ctx context.Context) error { return nil }
