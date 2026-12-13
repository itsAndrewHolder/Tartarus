package gates

import "sort"

// gateCatalogue is the exhaustive list of gate names Tartarus can report in a
// verify run. It is the source of truth for the tier x gate matrix (CP 3.2) and
// is checked against the string literals in this package by
// TestEveryGateIsClassified, so any new gate must be added here.
//
// Not listed, deliberately:
//   - the "doc-*" diagnostic gates in doctor.go: they are doctor probes, not
//     verify gates, and never appear in a verify report;
//   - prefix fragments such as "L4-" or "L4-gcc-" (used for prefix matching in
//     verify.go and layer4.go): they name a gate family, not a gate.
//
// The list is kept in sort order; AllGateNames sorts anyway so callers never
// depend on the literal's ordering.
var gateCatalogue = []string{
	// Layer 0: contract, manifest, brownfield and run-orchestration gates.
	"L0-amend-nonvacuous",
	"L0-brownfield-baseline-tests",
	"L0-brownfield-oracle",
	"L0-circuit-breaker",
	"L0-cleanroom-similarity",
	"L0-cleanroom-spec",
	"L0-contract-compile",
	"L0-contract-lock",
	"L0-core-lock-verify",
	"L0-deps",
	"L0-exec-oracle",
	"L0-fast-mode",
	"L0-lock",
	"L0-manifest",
	"L0-polyglot-header",
	"L0-ratchet-policy",
	"L0-red-phase",
	"L0-sandbox",
	"L0-setup",
	"L0-state",
	"L0-version",

	// Layer 1: native LP64 toolchain, lint, MISRA floor, ratchet.
	"L1-asm-isolation",
	"L1-c23-forward",
	"L1-clang",
	"L1-clang-tidy",
	"L1-cppcheck-misra",
	"L1-gcc",
	"L1-no-suppress",
	"L1-gnu-inventory",
	"L1-quarantine-shell",
	"L1-ratchet",
	"L1-ratchet-init",
	"L1-stamp-justified",
	"L1-tartarus-lint",

	// Layer 2: 16/32-bit DOS lane.
	"L2-dos",

	// Layer 3: SPARC lanes and the real-kernel lanes (CP 7.13d).
	kernelGate,
	"L3-sparc-leon3",
	"L3-sparc-user",
	sparc64UserGate, // CP 7.13e

	// Layer 4: optimisation, sanitizer, data-model and trace-diff gates.
	"L4-asan-ubsan",
	"L4-bench",
	"L4-clang-O0",
	"L4-clang-O2",
	"L4-coverage",
	"L4-diff-exec",
	asmCheckGate,
	"L4-gcc-O0",
	"L4-gcc-O2",
	"L4-msan",
	"L4-musl",
	"L4-negprobe",
	"L4-setup",
	"L4-size",
	spillGate, // CP 7.19
	"L4-tsan",
	"L4-tysan",
	"L4-win-llp64",
	"L4-gcc-analyzer",

	// Layer 5: bounded model checking.
	"L5-cbmc",
}

// AllGateNames returns every gate name Tartarus can report, sorted and as a
// fresh slice (callers may modify it).
func AllGateNames() []string {
	names := make([]string, len(gateCatalogue))
	copy(names, gateCatalogue)
	sort.Strings(names)
	return names
}
