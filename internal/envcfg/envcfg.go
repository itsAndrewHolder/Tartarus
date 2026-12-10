// Package envcfg holds environment overrides shared by the host CLI and the
// in-container runner.
package envcfg

import (
	"os"
	"runtime"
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

// CP 7.12a: check-container resources and the L5 program fan-out.
const (
	// SandboxCPUsEnv sets the check container's --cpus (a whole number).
	SandboxCPUsEnv = "TARTARUS_SANDBOX_CPUS"
	// SandboxMemoryEnv sets the check container's --memory and
	// --memory-swap: bytes, or a number with a k, m or g suffix.
	SandboxMemoryEnv = "TARTARUS_SANDBOX_MEMORY"
	// L5JobsEnv bounds how many L5 programs run at once; 1 is the serial path.
	L5JobsEnv = "TARTARUS_L5_JOBS"
	// L5SkipUnreachedEnv=0 proves every harness on every backend variant,
	// even one its program never reaches (the pre-7.12a behaviour).
	L5SkipUnreachedEnv = "TARTARUS_L5_SKIP_UNREACHED"

	// MaxDefaultSandboxCPUs caps the default CPU count.
	MaxDefaultSandboxCPUs = 8
	// DefaultSandboxMemory is the memory default before the host clamp.
	DefaultSandboxMemory int64 = 8 << 30
	// L5JobMemory is the memory one CBMC program is budgeted.
	L5JobMemory int64 = 2 << 30
)

// Host is what the machine has: logical CPUs and total memory in bytes
// (0 when unknown).
type Host struct {
	CPUs        int
	MemoryBytes int64
}

// HostResources reads the host's CPU count and /proc/meminfo's MemTotal.
func HostResources() Host {
	h := Host{CPUs: runtime.NumCPU()}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			f := strings.Fields(line)
			if len(f) >= 2 && f[0] == "MemTotal:" {
				if kb, err := strconv.ParseInt(f[1], 10, 64); err == nil && kb > 0 {
					h.MemoryBytes = kb << 10
				}
			}
		}
	}
	return h
}

// Sandbox is the resolved check-container size.
type Sandbox struct {
	CPUs        int
	MemoryBytes int64
}

// SandboxResources resolves $TARTARUS_SANDBOX_CPUS and
// $TARTARUS_SANDBOX_MEMORY against this host.
func SandboxResources() Sandbox {
	return SandboxFor(HostResources(), os.Getenv(SandboxCPUsEnv), os.Getenv(SandboxMemoryEnv))
}

// SandboxFor resolves the container size for a host. CPUs default to
// min(8, host CPUs); memory defaults to 8g. Both are clamped so a value
// above the host never reaches Docker: CPUs to the host's count, memory to
// half the host's total. An unparsable or non-positive value gives the
// default.
func SandboxFor(h Host, cpusEnv, memEnv string) Sandbox {
	hostCPUs := max(h.CPUs, 1)
	cpus := min(MaxDefaultSandboxCPUs, hostCPUs)
	if n, err := strconv.Atoi(strings.TrimSpace(cpusEnv)); err == nil && n > 0 {
		cpus = min(n, hostCPUs)
	}
	mem := DefaultSandboxMemory
	if n, ok := ParseMemory(memEnv); ok {
		mem = n
	}
	if h.MemoryBytes > 1 {
		mem = min(mem, h.MemoryBytes/2)
	}
	return Sandbox{CPUs: cpus, MemoryBytes: mem}
}

// ParseMemory reads bytes or a number with a k, m or g suffix (any case,
// an optional trailing b).
func ParseMemory(v string) (int64, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.TrimSuffix(v, "b")
	shift := 0
	switch {
	case strings.HasSuffix(v, "k"):
		shift = 10
	case strings.HasSuffix(v, "m"):
		shift = 20
	case strings.HasSuffix(v, "g"):
		shift = 30
	}
	if shift != 0 {
		v = v[:len(v)-1]
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 || n > (1<<62)>>shift {
		return 0, false
	}
	return n << shift, true
}

// FormatMemory renders bytes the way Docker and humans read them.
func FormatMemory(n int64) string {
	switch {
	case n%(1<<30) == 0:
		return strconv.FormatInt(n>>30, 10) + "g"
	case n%(1<<20) == 0:
		return strconv.FormatInt(n>>20, 10) + "m"
	}
	return strconv.FormatInt(n, 10)
}

// L5Jobs is how many of programs L5 runs at once inside s: $TARTARUS_L5_JOBS
// when set (at least 1, at most programs), else min(programs, CPUs/2,
// memory/2g), at least 1.
func L5Jobs(programs int, s Sandbox) int {
	programs = max(programs, 1)
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(L5JobsEnv))); err == nil && n > 0 {
		return min(n, programs)
	}
	return max(1, min(programs, s.CPUs/2, int(s.MemoryBytes/L5JobMemory)))
}

// L5SkipUnreached reports whether L5 may skip a harness x backend program
// that never reaches the backend's conditional sources; only "0" disables it.
func L5SkipUnreached() bool {
	return strings.TrimSpace(os.Getenv(L5SkipUnreachedEnv)) != "0"
}
