package gates

import (
	"path/filepath"
	"syscall"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// The gates of the contract phase (CP 9.13i), which check a contract before it
// is locked. The lanes' gates have their plans in laneplan.go.
const (
	headerGate   = "L0-polyglot-header"
	compileGate  = "L0-contract-compile"
	redPhaseGate = "L0-red-phase"
	amendGate    = "L0-amend-nonvacuous"
	oracleGate   = "L0-brownfield-oracle"
	baselineGate = "L0-brownfield-baseline-tests"
)

// contractPlans says what each gate of the contract phase, or of an amendment
// to a contract, has to look at.
func contractPlans(sliceDir string, m *contract.Manifest, amend bool) map[string]gatePlan {
	var programs, tests []string
	for _, p := range testPrograms(sliceDir, m, lanes.LaneX8664GCC) {
		programs = append(programs, programItem(sliceDir, p))
	}
	for _, t := range m.Tests {
		tests = append(tests, "text:"+sliceItem(sliceDir, t))
	}
	header := []string{headerItem(m, "C")}
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		header = []string{headerItem(m, "C++")}
	} else if headerServesCxx(m) {
		header = append(header, headerItem(m, "C++"))
	}
	const none = "no test program selected on x86_64-gcc"
	plans := map[string]gatePlan{
		headerGate:  planOf(header, ""),
		compileGate: planOf(programs, none),
	}
	ran := planOf(programs, none)
	switch {
	case m.Mode == contract.ModeBrownfield && m.LegacyOracle != nil:
		plans[oracleGate] = planOf([]string{legacyProgram}, "")
	case m.Mode == contract.ModeBrownfield:
		plans[baselineGate] = ran
	case amend:
		plans[amendGate] = planOf(append(tests, programs...), none)
	default:
		ran.idle = len(programs) == 0
		plans[redPhaseGate] = ran
	}
	return plans
}

const legacyProgram = "the tests with the legacy sources"

func headerItem(m *contract.Manifest, language string) string {
	return filepath.ToSlash(filepath.Clean(m.Header)) + " read as " + language
}

// headerServesCxx (CP 4.2, U1/U8/U9/U10): that C++17 code can use a C header is
// a promise of Tiers 0 and 1.
func headerServesCxx(m *contract.Manifest) bool {
	rank, ok := contract.TierRank(m.EffectiveCompliance())
	return !ok || rank < contract.RankStrictC
}

// endedItself reports a program that came to an end of its own: it returned a
// status, or stopped itself, as a failed assertion or a fault does. One that
// something else killed says nothing about its slice.
func (r cmdResult) endedItself() bool {
	if !r.Signaled {
		return !r.broken()
	}
	switch syscall.Signal(r.Signal) {
	case syscall.SIGABRT, syscall.SIGTRAP, syscall.SIGILL, syscall.SIGSEGV, syscall.SIGBUS, syscall.SIGFPE:
		return !r.TimedOut
	}
	return false
}
