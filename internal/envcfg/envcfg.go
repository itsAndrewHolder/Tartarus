// Package envcfg holds environment overrides shared by the host CLI and the
// in-container runner.
package envcfg

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// FormalTimeoutEnv raises the per-run CBMC timeout (seconds). Slow CI
	// runners set it; it can never go below the default.
	FormalTimeoutEnv = "TARTARUS_FORMAL_TIMEOUT"
	// DefaultFormalTimeout is the CBMC timeout when no override is set.
	DefaultFormalTimeout = 30 * time.Second
	// MaxFormalTimeout bounds the override so a typo cannot hang a run.
	MaxFormalTimeout = 600 * time.Second
)

// FormalTimeout returns the CBMC timeout: $TARTARUS_FORMAL_TIMEOUT seconds,
// clamped to [DefaultFormalTimeout, MaxFormalTimeout]; anything unparsable
// gives the default.
func FormalTimeout() time.Duration {
	v := strings.TrimSpace(os.Getenv(FormalTimeoutEnv))
	if v == "" {
		return DefaultFormalTimeout
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return DefaultFormalTimeout
	}
	d := time.Duration(n) * time.Second
	if d < DefaultFormalTimeout {
		return DefaultFormalTimeout
	}
	if d > MaxFormalTimeout {
		return MaxFormalTimeout
	}
	return d
}

// FormalTimeoutExtra is how much longer than the default the CBMC timeout is,
// so callers that bound a whole run (the sandbox) can grow by the same amount.
func FormalTimeoutExtra() time.Duration {
	return FormalTimeout() - DefaultFormalTimeout
}
