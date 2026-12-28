// Package envcfg holds environment overrides shared by the host CLI and the
// in-container runner.
package envcfg

import (
	"fmt"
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

// DefaultSandboxTimeout is what a check container gets with the default CBMC
// timeout. It was 180 s: with the 210 s for one proof that the project's own checks
// set, a whole check of a core with nothing stored did not fit in 360 s on a
// computer in power-saver. Now it has 480 s (Andrew, 2026-12-25).
const DefaultSandboxTimeout = 300 * time.Second

// SandboxTimeout is what this check's container gets.
func SandboxTimeout() time.Duration { return DefaultSandboxTimeout + FormalTimeoutExtra() }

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
	// L5SkipUnreachedEnv=0 proves every harness on every backend variant, even one
	// its program never reaches (CP 7.12a) and one that gives the prover the same
	// program as another (CP 9.14a).
	L5SkipUnreachedEnv = "TARTARUS_L5_SKIP_UNREACHED"
	// L5BudgetShareEnv sets each L5 program's time budget as a percentage
	// (1 to 100) of the formal timeout (CP 7.19f). A program past it gets a
	// report note, never a diagnostic, and its deadline does not change.
	L5BudgetShareEnv = "TARTARUS_L5_BUDGET_SHARE"
	// DefaultL5BudgetShare is the budget share when no override is set.
	DefaultL5BudgetShare = 50
	// L5AssertFormEnv forces every L5 program (and API-boundary coverage) to
	// "bare" or "halting" instead of looking up docs/bench/l5-assert-forms.json
	// (CP 7.19g).
	L5AssertFormEnv = "TARTARUS_L5_ASSERT_FORM"
	// L5OnlyProgramEnv limits L5-cbmc to a single "<harness>@<backend>" program
	// or "list" for scripts/measure-assert-forms.sh (CP 7.19g). The gate then
	// ends as skipped, "measurement only": the functions were not asked.
	L5OnlyProgramEnv = "TARTARUS_L5_ONLY_PROGRAM"
	// L5NoFallbackEnv=1 disables the bare-failure -> halting rerun during
	// measurement so scripts/measure-assert-forms.sh sees bare's true verdict
	// and timing (CP 7.19g).
	L5NoFallbackEnv = "TARTARUS_L5_NO_FALLBACK"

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

// HostResources reads the host's online CPU count and /proc/meminfo's
// MemTotal. The count comes from /sys, not from this process's affinity, so a
// process already pinned to the island (scripts/host-bounded.sh) still sees
// the whole machine.
func HostResources() Host {
	h := Host{CPUs: len(OnlineCPUs())}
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

// OnlineCPUs lists the host's online CPU ids in ascending order, read from
// /sys/devices/system/cpu/online; when that is unreadable, 0..NumCPU-1.
func OnlineCPUs() []int {
	if raw, err := os.ReadFile("/sys/devices/system/cpu/online"); err == nil {
		if ids, ok := ParseCPUList(string(raw)); ok && len(ids) > 0 {
			return ids
		}
	}
	ids := make([]int, runtime.NumCPU())
	for i := range ids {
		ids[i] = i
	}
	return ids
}

// ParseCPUList reads the kernel's CPU list format ("0-3,8,10-11").
func ParseCPUList(v string) ([]int, bool) {
	var out []int
	for _, part := range strings.Split(strings.TrimSpace(v), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(lo)
		if err != nil || a < 0 {
			return nil, false
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(hi); err != nil || b < a {
				return nil, false
			}
		}
		for c := a; c <= b; c++ {
			out = append(out, c)
		}
	}
	return out, true
}

// FormatCPUList writes ascending CPU ids in the kernel's list format.
func FormatCPUList(ids []int) string {
	var parts []string
	for i := 0; i < len(ids); {
		j := i
		for j+1 < len(ids) && ids[j+1] == ids[j]+1 {
			j++
		}
		if j == i {
			parts = append(parts, strconv.Itoa(ids[i]))
		} else {
			parts = append(parts, strconv.Itoa(ids[i])+"-"+strconv.Itoa(ids[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

// CP 7.15a: the desktop's share of the host. Tartarus keeps to the island
// (the first CPUs after the reserve is taken from the end) and leaves the
// reserve's memory alone (Andrew 2026-12-11: 12 of 16 CPUs, desktop keeps 4).
const (
	// HostReserveCPUsEnv is how many online CPUs Tartarus never uses.
	HostReserveCPUsEnv = "TARTARUS_HOST_RESERVE_CPUS"
	// HostReserveMemoryEnv is how much memory the caps of everything
	// Tartarus runs at once leave free (bytes, or k/m/g).
	HostReserveMemoryEnv = "TARTARUS_HOST_RESERVE_MEMORY"
	// BenchCPUEnv names the one CPU timing runs are pinned to.
	BenchCPUEnv = "TARTARUS_BENCH_CPU"

	DefaultHostReserveCPUs         = 4
	DefaultHostReserveMemory int64 = 10 << 30
	// HostScopeMemory is the memory cap of host-side make targets
	// (scripts/host-bounded.sh); it counts against the budget beside the
	// sandbox.
	HostScopeMemory int64 = 4 << 30
)

// Budget is what Tartarus may use on this host.
type Budget struct {
	// CPUs is the island's size; Island lists its CPU ids.
	CPUs   int
	Island []int
	// MemoryBytes is total memory less the reserve (0 when unknown).
	MemoryBytes int64
	// BenchCPU is the CPU timing runs are pinned to, inside the island.
	BenchCPU int
	// ReserveCPUs and ReserveMemory are what the desktop keeps; a host too
	// small for the reserve keeps today's sandbox default (Floored).
	ReserveCPUs   int
	ReserveMemory int64
	Floored       bool
}

// IslandList is the island in the kernel's list format (for --cpuset-cpus
// and taskset -c).
func (b Budget) IslandList() string { return FormatCPUList(b.Island) }

// HostBudget resolves the reserve variables against this host.
func HostBudget() Budget {
	return BudgetFor(OnlineCPUs(), HostResources().MemoryBytes,
		os.Getenv(HostReserveCPUsEnv), os.Getenv(HostReserveMemoryEnv), os.Getenv(BenchCPUEnv))
}

// BudgetFor computes the budget. The island is the first len(online) -
// reserve CPUs, never fewer than min(len(online), MaxDefaultSandboxCPUs) so a
// host too small for the reserve (a 4-CPU CI runner) keeps today's sandbox
// size: the reserve never costs a gate its CPUs or L5 its jobs. The memory
// budget is the total less the reserve, never below the default sandbox plus
// the host scope for the same reason. The bench CPU defaults to the island's
// last CPU; an explicit value outside the island is ignored for the default.
func BudgetFor(online []int, memTotal int64, reserveCPUsEnv, reserveMemEnv, benchEnv string) Budget {
	if len(online) == 0 {
		online = []int{0}
	}
	reserve := DefaultHostReserveCPUs
	if n, ok := smallCount(reserveCPUsEnv); ok {
		reserve = n
	}
	resMem := DefaultHostReserveMemory
	if v := strings.TrimSpace(reserveMemEnv); v == "0" {
		resMem = 0
	} else if n, ok := ParseMemory(v); ok {
		resMem = n
	}
	b := Budget{ReserveCPUs: reserve, ReserveMemory: resMem}
	floor := min(len(online), MaxDefaultSandboxCPUs)
	n := len(online) - reserve
	if n < floor {
		n, b.Floored = floor, true
	}
	b.CPUs = n
	b.Island = append([]int(nil), online[:n]...)
	if memTotal > 0 {
		b.MemoryBytes = memTotal - resMem
		// Never below today's default plan, even on a host smaller than
		// the plan plus the reserve: the reserve is then not met (Floored),
		// but the run keeps its capability.
		if want := min(DefaultSandboxMemory, memTotal/2) + HostScopeMemory; b.MemoryBytes < want {
			b.MemoryBytes, b.Floored = want, true
		}
	}
	b.BenchCPU = b.Island[len(b.Island)-1]
	if c, ok := smallCount(benchEnv); ok {
		for _, id := range b.Island {
			if id == c {
				b.BenchCPU = c
			}
		}
	}
	return b
}

// smallCount reads a CPU count or id: 1 to 6 decimal digits after trimming
// blanks, nothing else (scripts/host-budget.sh parses exactly the same way).
func smallCount(v string) (int, bool) {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 6 || strings.Trim(v, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	return n, err == nil
}

// CheckPlan refuses a run whose planned caps exceed the budget: the sandbox's
// CPUs must fit the island and the memory caps live at once (the sandbox and
// the host scope) must fit the memory budget.
func CheckPlan(b Budget, s Sandbox) error {
	if s.CPUs > b.CPUs {
		return fmt.Errorf("sandbox asks for %d CPUs, the host budget is %d (island %s, %s)", s.CPUs, b.CPUs, b.IslandList(), HostReserveCPUsEnv)
	}
	if b.MemoryBytes > 0 && s.MemoryBytes+HostScopeMemory > b.MemoryBytes {
		return fmt.Errorf("sandbox %s plus the host scope %s exceed the memory budget %s (%s)",
			FormatMemory(s.MemoryBytes), FormatMemory(HostScopeMemory), FormatMemory(b.MemoryBytes), HostReserveMemoryEnv)
	}
	return nil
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

// SandboxFor resolves the container size for a host. The default is one
// share of the host budget split CheckJobs ways, at most 8 CPUs and 8g.
// Both are clamped so a value above the host never reaches Docker: CPUs to
// the host budget's island (CP 7.15a; the reserve is
// $TARTARUS_HOST_RESERVE_CPUS), memory to half the host's total and to the
// memory budget less the host scope. An unparsable or non-positive value
// gives the default. CP 9.13b: every size that comes from the host's
// memory total is a whole number of SandboxMemorySteps (the total differs by
// a few pages from boot to boot, and the size is in every gate key); a
// size asked for is used as given.
func SandboxFor(h Host, cpusEnv, memEnv string) Sandbox {
	online := make([]int, max(h.CPUs, 1))
	for i := range online {
		online[i] = i
	}
	budget := BudgetFor(online, h.MemoryBytes, os.Getenv(HostReserveCPUsEnv), os.Getenv(HostReserveMemoryEnv), "")
	hostCPUs := budget.CPUs
	// CP 8.21e: by default the island holds CheckJobs sandboxes side by
	// side (one full-size sandbox on a small host). CP 9.13b: a single
	// check, the preflight, make dogfood and the E2E run all take this size
	// (SandboxSplit gives the E2E run the same share), so one gate key
	// serves them all. Until then only the comment said so: dogfood ran at
	// 6 CPUs, the E2E run at 4, and neither reused the other's results.
	jobs := CheckJobs(budget)
	cpus := min(MaxDefaultSandboxCPUs, max(hostCPUs/jobs, 1))
	if n, err := strconv.Atoi(strings.TrimSpace(cpusEnv)); err == nil && n > 0 {
		cpus = min(n, hostCPUs)
	}
	mem := DefaultSandboxMemory
	if jobs > 1 && budget.MemoryBytes > 0 {
		mem = min(mem, memoryShare(budget, jobs))
	}
	if n, ok := ParseMemory(memEnv); ok {
		mem = n
	}
	if h.MemoryBytes > 1 {
		// CP 7.15a: and to what the budget leaves beside the host scope,
		// so CheckPlan never refuses a size this function chose.
		if limit := min(h.MemoryBytes/2, budget.MemoryBytes-HostScopeMemory); mem > limit {
			mem = wholeSteps(limit)
		}
	}
	return Sandbox{CPUs: cpus, MemoryBytes: mem}
}

// SandboxMemoryStep (CP 9.13b) is the unit of a sandbox size taken from the
// host's memory total. A total that lands on either side of a step still
// gives two sizes; a few pages elsewhere do not.
const SandboxMemoryStep int64 = 256 << 20

// wholeSteps rounds n down to a whole number of steps; a size under one step
// stays as it is.
func wholeSteps(n int64) int64 {
	if n < SandboxMemoryStep {
		return n
	}
	return n - n%SandboxMemoryStep
}

// memoryShare is one of n equal shares of the memory budget less the host
// scope.
func memoryShare(b Budget, n int) int64 {
	return wholeSteps((b.MemoryBytes - HostScopeMemory) / int64(n))
}

// SandboxSplit (CP 9.13b) is the size of each of n sandboxes side by side:
// SandboxResources, cut to one share of the host budget where n of that size
// would not fit. For n up to CheckJobs that is the size a check takes.
func SandboxSplit(n int) Sandbox {
	return splitFor(SandboxResources(), HostBudget(), n)
}

func splitFor(s Sandbox, b Budget, n int) Sandbox {
	if n > 1 {
		s.CPUs = min(s.CPUs, max(b.CPUs/n, 1))
		if b.MemoryBytes > 0 {
			s.MemoryBytes = min(s.MemoryBytes, memoryShare(b, n))
		}
	}
	return s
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

// L5BudgetShare returns $TARTARUS_L5_BUDGET_SHARE, a whole percentage
// clamped to [1, 100]; unset or unparsable gives DefaultL5BudgetShare.
func L5BudgetShare() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(L5BudgetShareEnv)))
	if err != nil {
		return DefaultL5BudgetShare
	}
	return min(max(n, 1), 100)
}

// L5AssertForm returns $TARTARUS_L5_ASSERT_FORM when it is "bare" or "halting",
// else "" (use the per-program table, defaulting to halting; CP 7.19g).
func L5AssertForm() string {
	switch strings.TrimSpace(os.Getenv(L5AssertFormEnv)) {
	case "bare":
		return "bare"
	case "halting":
		return "halting"
	default:
		return ""
	}
}

// L5OnlyProgram returns $TARTARUS_L5_ONLY_PROGRAM trimmed ("" in normal runs).
func L5OnlyProgram() string {
	return strings.TrimSpace(os.Getenv(L5OnlyProgramEnv))
}

// L5NoFallback reports whether $TARTARUS_L5_NO_FALLBACK=1 (measurement only).
func L5NoFallback() bool {
	return strings.TrimSpace(os.Getenv(L5NoFallbackEnv)) == "1"
}

// CacheAuditEnv (CP 8.21e) is the share, in percent, of reused results
// (gate cache invocations, program runs, L5 proofs) that a check runs again
// to compare verdicts; a mismatch fails the check, naming the key, and
// deletes the entry. make verify-run sets 5; the default is 0.
const CacheAuditEnv = "TARTARUS_CACHE_AUDIT"

// CacheAuditPercent returns $TARTARUS_CACHE_AUDIT clamped to [0, 100];
// unset or unparsable gives 0.
func CacheAuditPercent() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(CacheAuditEnv)))
	if err != nil {
		return 0
	}
	return min(max(n, 0), 100)
}

// CP 8.21e: side by side on the island (Hecatoncheires: Briareus).
const (
	// CheckJobsEnv sets how many sandboxes run side by side (check over
	// several slices, make dogfood) and so the default sandbox size.
	// CP 9.13b: 3, the E2E run's count since CP 8.21j; it was 2.
	CheckJobsEnv     = "TARTARUS_CHECK_JOBS"
	DefaultCheckJobs = 3
	// MinSlotCPUs and MinSlotMemory are the smallest sandbox a split gives.
	MinSlotCPUs         = 4
	MinSlotMemory int64 = 4 << 30
)

// MaxSandboxSlots is the most sandboxes the budget holds at once, each at
// least MinSlotCPUs and MinSlotMemory; never below 1.
func MaxSandboxSlots(b Budget) int {
	n := b.CPUs / MinSlotCPUs
	if b.MemoryBytes > 0 {
		n = min(n, int((b.MemoryBytes-HostScopeMemory)/MinSlotMemory))
	}
	return max(n, 1)
}

// CheckJobs reads $TARTARUS_CHECK_JOBS (default DefaultCheckJobs), clamped
// to [1, MaxSandboxSlots(b)].
func CheckJobs(b Budget) int {
	n := DefaultCheckJobs
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(CheckJobsEnv))); err == nil && v > 0 {
		n = v
	}
	return min(n, MaxSandboxSlots(b))
}

// ToolSlots (CP 8.30) is how many tools one runner process starts at once:
// the sandbox's CPU count ($TARTARUS_SANDBOX_CPUS, which the container is
// given), never more than Go's own count of usable CPUs.
func ToolSlots() int {
	n := runtime.GOMAXPROCS(0)
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(SandboxCPUsEnv))); err == nil && v > 0 {
		n = min(n, v)
	}
	return max(n, 1)
}
