package diag

import (
	"fmt"
	tver "github.com/itsAndrewHolder/Tartarus/internal/version"
	"strings"
)

// GuideSection represents one compact onboarding section for `tartarus guide`.
type GuideSection struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

// GuideDoc is the machine- and human-readable Tartarus onboarding playbook.
type GuideDoc struct {
	Version  string         `json:"version"`
	Summary  string         `json:"summary"`
	Sections []GuideSection `json:"sections"`
}

// BuildGuide returns the built-in zero-tribal-knowledge Tartarus onboarding playbook.
func BuildGuide(version string) GuideDoc {
	return GuideDoc{
		Version: version,
		Summary: "Tartarus Verification Playbook (Tier 0 C89 portable through Tier 5 GNU C++; zero tribal knowledge)",
		Sections: []GuideSection{
			{
				Title: "1. Core Workflow",
				Lines: []string{
					"tartarus doctor --json                  Verify container toolchains & emulators",
					"tartarus init <dir>                     Scaffold greenfield slice + header",
					"tartarus check <dir> --phase contract   Lock manifest/header/tests (red-phase)",
					"tartarus check <dir> --phase verify --fast   ~1.5s L1 pre-flight (0 retry cost)",
					"tartarus check <dir> --phase verify     Full 22-gate L1-L5 verification",
					"tartarus amend <dir> --reason \"...\"     Zero-clobber contract amendment",
					"tartarus cleanup --json                 Sweep any orphaned ephemeral containers",
				},
			},
			{
				Title: "2. Mandatory Compliance & rulebook_rev: 3 Rules",
				Lines: []string{
					"- Line 1 of every .h/.c: /* @tartarus-file version=" + tver.Number + " schema=1 env=... mem=... */ in a schema_version 1 slice; in a schema_version 2 slice: schema=2 env=... mem=... compliance=portable */ (non-portable tiers: compliance=non_portable profile=<tier> reason=<why> */). 'tartarus fix --apply' writes a missing one.",
					"- Keep lines <= 100 columns; freestanding local stack frames <= 2048 bytes.",
					"- Language standard: Tier 0/1 uses strict C89 (/* */ comments, top-of-block decls, (void) empty params, no VLAs); Tier 2 uses C99/C11/C17/C23; Tier 3 allows GNU C extensions; Tier 4/5 (cxx17/20/23_strict, gnu++17/20/23_linux) give C++ slices full Tartarus QC with claim: none (MISRA C:2025 does not cover C++).",
					"- Portable widths: t_u8..t_u32, t_i8..t_i32, t_bool (T_TRUE/T_FALSE) from tartarus.h.",
					"- Preprocessor & constants (Tier 0): only 2 transitional function-like macros today — T_ASSERT(cond) and T_STATIC_ASSERT(cond, tag) (M5 CP 5.9-5.12a retires both and eliminates all conditional directives and user object-like #define constants, leaving ONLY #include and one whole-file include guard per header).",
					"- Typed constants lattice (Tier 0): counts/sizes/discriminants and signed sentinels fitting 16-bit int (-32768..32767) use anonymous enum; ICEs > 32767 compose 16-bit-safe anonymous enum operands (e.g. (unsigned long)K_PAGES * (unsigned long)K_KIB or (((t_u32)K_HI << 16UL) | (t_u32)K_LO)); header-exported wide/unsigned values use extern const + .c definition + per-lane literal folding (never header static const, which trips MISRA Rule 8.9); file-private wide values use block/file static const.",
					"- Document every exported .h function & typedef struct/enum directly above it.",
					"- Greenfield APIs: prefix functions <slice>_ and enums <SLICE>_; test every export.",
					"- L4-coverage requires 100% function coverage and >= 85.0% line coverage.",
					"- Pointer casts/arith require /* SAFETY: ... */ within 2 lines above.",
					"- Mod-2^32 wrap/rotations: use t_wrap_add_u32/sub/mul & t_rotl_u32/t_rotr_u32.",
				},
			},
			{
				Title: "3. Top 5 Layer 1 Gotchas (Zero-Retry Checklist)",
				Lines: []string{
					"1) variableScope: declare locals in the tightest inner { } block.",
					"2) T-MISRA-10.3:  use (t_u32)0U (not 0UL) for t_u32 values.",
					"3) T-MISRA-10.8:  store composite t_u32 math in a local before casting to t_i32.",
					"4) T-MISRA-15.4:  max 1 break per loop; fold stop conditions into loop predicate.",
					"5) T-MISRA-15.7:  end every if / else-if chain with a trailing else { ... }.",
				},
			},
			{
				Title: "4. Composition, Standalone Export & Brownfield",
				Lines: []string{
					"- Deps: add \"deps\": [\"../dep\"] in tartarus.json (lock deps first).",
					"- Export: tartarus export <dir> --out <dist> [--modular] (zero-collision 2-file C89).",
					"- Brownfield & C++: tartarus triage <dir> proposes cxx17_strict (or cxx20_strict/cxx23_strict) for C++ input — C++ slices get full Tartarus QC, and Tier 0 portable C89 is the gold path offered, never forced (moving C++ behind extern \"C\" is a recommendation for mixed projects, not a requirement).",
					"- Collapse the pieces, not the codebase: keep your C++ where it is; move hot or critical kernels into Tier 0 C89 slices, which link into every C++ standard from C++98 to C++26 through the generated .hpp (measured 2026-12-05) — see tartarus migrate --extract.",
				},
			},
			{
				Title: "5. Layer 5 CBMC Symex Rule (Avoid Timeouts)",
				Lines: []string{
					"- Keep loop-driving lengths concrete in formal_*.c (e.g. t_u8 buf[8] with nondet bytes).",
					"- Avoid 3-level nested loops and use compositional harnesses for multi-dep slices.",
				},
			},
			{
				Title: "6. Self-Service Rule Docs",
				Lines: []string{
					"- tartarus explain <RULE_ID>   Detailed rationale, bad/good example & exact fix",
					"- tartarus explain --tiers     Show all 16 compliance tiers (C89..C23, GNU, C++17..23) & skip reasons",
					"- tartarus explain --misra ID  Show MISRA C:2025 guideline facts, Tier 0 GRP & coverage",
					"- tartarus explain --list      List all registered Tartarus rule IDs",
				},
			},
		},
	}
}

// FormatHuman renders the GuideDoc as a compact ~75-line terminal playbook.
func (g GuideDoc) FormatHuman() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tartarus %s — %s\n\n", g.Version, g.Summary)
	for _, sec := range g.Sections {
		fmt.Fprintf(&b, "%s\n", sec.Title)
		for _, line := range sec.Lines {
			fmt.Fprintf(&b, "  %s\n", line)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
