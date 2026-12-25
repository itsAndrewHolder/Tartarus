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
					"tartarus check <dir> --phase verify     Full L1-L5 verification",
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
					"- No function-like macros: asserts are t_assert(cond) / t_hot_assert(cond); compile-time checks are manifest static_checks.",
					"- Typed constants lattice (Tier 0): counts/sizes/discriminants and signed sentinels fitting 16-bit int (-32768..32767) use anonymous enum; ICEs > 32767 compose 16-bit-safe anonymous enum operands (e.g. (unsigned long)K_PAGES * (unsigned long)K_KIB or (((t_u32)K_HI << 16UL) | (t_u32)K_LO)); header-exported wide/unsigned values use extern const + .c definition + per-lane literal folding (never header static const, which trips MISRA Rule 8.9); file-private wide values use block/file static const.",
					"- Document every exported .h function & typedef struct/enum directly above it.",
					"- Greenfield APIs: prefix functions <slice>_ and enums <SLICE>_; test every export.",
					"- L4-coverage requires 100% function coverage and >= 85.0% line coverage.",
					"- v2 greenfield: each test is its own program (own main); source_when may limit a test to lanes, test_exit names the status a program that ends the process must end with.",
					"- Pointer casts/arith require /* SAFETY: ... */ within 2 lines above.",
					"- Mod-2^32 wrap/rotations: use t_wrap_add_u32/sub/mul & t_rotl_u32/t_rotr_u32.",
				},
			},
			{
				Title: "Assertion site IDs",
				Lines: []string{
					"Use t_assert(condition) for always-on assertions and t_hot_assert(condition) for side-effect-free conditions eligible for proof-based removal.",
					"Generated site IDs are stable across line moves. The build table maps them to source locations and conditions.",
					"Raw builds report site 0. Forks keep assert() until they ratchet to Tier 0.",
				},
			},
			{
				Title: "Why Tier 0 has no preprocessor variants",
				Lines: []string{
					"Tier 0 C uses only #include and one whole-file include guard per header (T-L1-PP-ALLOWLIST); constants are enums or typed const objects (T-L1-OBJ-MACRO-ENUM). A conditional directive makes one file mean different programs on different lanes, so each variant has a real mechanism instead:",
					"- extern \"C\" blocks -> the export-generated <slice>.hpp.",
					"- inline on/off switch -> tartarus export --std c89|c99.",
					"- T_RESTRICT -> @tartarus-restrict plus the opt-in, non-Tier-0 tartarus export --std c99 --restrict (CP 6.7; see \"Non-aliasing promise\" below).",
					"- #ifdef __CPROVER__ -> L5-cbmc injects tartarus_cprover.h and tartarus_runtime_verify.c into its private copy.",
					"- USHRT_MAX/UINT_MAX/ULONG_MAX chain + #error -> tartarus gen lanetypes (one generated tartarus_types.h per lane; tartarus gen check --all).",
					"- TARTARUS_SYNC_PTHREADS/_POSIX_C_SOURCE -> the lane registry's sync backend (tartarus_sync_pthreads.c or tartarus_sync_single.c).",
					"- register-cast macros -> linker-placed extern volatile structs.",
					"- KT_* / __OPENCL_VERSION__ -> no generator yet (tartarus gen kernel is planned).",
					"- T_STATIC_ASSERT -> manifest static_checks.",
					"- function-like macros -> plain C89 functions and t_assert(cond) / t_hot_assert(cond).",
					"- #pragma, _Pragma, #undef, #line, #ident, #error, #warning -> nothing: Tier 0 never needs them.",
				},
			},
			{
				Title: "Non-aliasing promise: @tartarus-restrict, never T_RESTRICT",
				Lines: []string{
					"C89 has no restrict and Rule 8.14 keeps the qualifier out of Tier 0, so the promise lives in a comment and an assert, never in a macro: a T_RESTRICT object-like macro would make one file mean two programs (see the section above).",
					"1. Annotate each promised pointer parameter right after its '*': void f(t_u32 * /* @tartarus-restrict */ dst, const t_u32 * /* @tartarus-restrict */ src, ...). Mark the prototype the same way.",
					"2. Check the promise at entry on offsets within one caller-known object: t_assert(t_ranges_disjoint(dst_off, n, src_off, n)); (declared in tartarus.h, overflow-safe, an empty range is disjoint). Never compare pointers into unrelated objects (Rule 18.3 family).",
					"3. Separate objects are proven, not asserted: a CBMC harness caller asserts t_same_object(dst, src) == 0 (tartarus_cprover.h, injected by L5 only).",
					"4. tartarus export --std c99 --restrict writes restrict on exactly the annotated parameters of <slice>.c and labels the export 'C99 consumer build from Tier 0 source; not a Tier 0 artifact (Rule 8.14)' (also evidence/restrict.json). The .h and .hpp keep plain prototypes so C++ still includes them; --std c89 and plain --std c99 carry no restrict. Dropping the flag is the ratchet back to Tier 0.",
					"5. Keep @tartarus-restrict off @tartarus-inline functions (their bodies go to the header the .hpp includes; export refuses). Reference: core/t_rtmath t_rtmath_vec_add_u32, identical output with and without restrict and never slower (TestRestrictParity).",
				},
			},
			{
				Title: "Object-like constants: why an enum or a typed const",
				Lines: []string{
					"Tier 0 has no object-like #define constants (T-L1-OBJ-MACRO-ENUM, CP 5.12a). A macro value has no type, no scope and no symbol; an enum constant or a typed const object has all three and compiles to the same immediate.",
					"1. Enum or typed const by kind of value: counts, sizes, discriminants and values in [-32768, 32767] -> enum { K = <literal> }; unsigned patterns and masks wider than that -> a typed t_u32 object.",
					"2. A value above the lane's int (32767 on 16-bit DOS): header export -> 'extern const t_u32 K;' + 'const t_u32 K = ...U;' (U, not UL: an unsigned long initializer narrows into t_u32 on LP64) in the .c; file-private -> block-scope 'static const' (one function) or file-scope 'static const' (two or more). Each lane's generated copy substitutes the literal, so DOS keeps immediate operands.",
					"3. Floats and 64-bit values -> t_const (tartarus gen const): 'static const double t_const_pi = <literal>;' plus a static check that the lane's double is the 8-byte IEEE form (the generator refuses a literal that does not round-trip); 64-bit values use t_u64 (tartarus gen const --u64).",
					"4. X-macro tables -> tartarus gen table: one data file emits the enum tags, the name array and the count checks; slice-local view templates derive printers and parsers; --from-xmacro imports an existing X-macro.",
					"5. Constant-expression contexts (case label, array bound, bit-field width, static initializer) need an enum constant; above 32767 compose 16-bit-safe operands, e.g. ((t_u32)K_HI << 16UL) | (t_u32)K_LO, or write the literal with a static check.",
					"6. MMIO registers are lvalues, never enums: they become linker-placed extern volatile objects (CP 12.15). Until then APBUART0_BASE and the three APBUART_* registers are the only kept macros besides _POSIX_C_SOURCE.",
					"7. Anonymous enum constants are essentially signed: write (t_u32)K at an unsigned use site (Rules 10.3/10.4), never a cast inside the enumerator initializer; a t_i32 compare needs no cast.",
					"8. ARRAY_LEN-style macros -> the inline expression sizeof(a) / sizeof((a)[0]).",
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
					"- Brownfield & C++: tartarus triage <dir> proposes cxx17_strict (or cxx20_strict/cxx23_strict) for C++ input — C++ slices get full Tartarus QC, and Tier 0 portable C89 is the gold path offered, never forced. For mixed projects, expose portable C kernels to C++ through the export-generated .hpp.",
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

// ---------------------------------------------------------------------------
// CP 4.14 — persona guides.
//
// A persona is one onboarding track for a class of projects. Status is NOT
// stored on the definition: it is derived from personaStatusTable so the
// catalogue and the status table cannot drift apart.
// ---------------------------------------------------------------------------

// PersonaStatus says whether the workflow a persona describes is usable today
// or is still planned.
type PersonaStatus string

const (
	// PersonaStatusAvailableNow marks a persona whose workflow ships today.
	PersonaStatusAvailableNow PersonaStatus = "available now"
	// PersonaStatusArrivesInM12 marks a persona whose full workflow lands in M12.
	PersonaStatusArrivesInM12 PersonaStatus = "arrives in M12"
)

// SharedMeetUsersOpening is the single sentence both the cxx and gnu-kernel
// personas open with, so a C++ or GNU C team reads the same promise first.
const SharedMeetUsersOpening = "Full Tartarus QC where you are; Tier 0 offered, never forced."

// PersonaGuide is one onboarding track for a class of projects.
type PersonaGuide struct {
	ID                    string        `json:"id"`
	Status                PersonaStatus `json:"status"`
	Opening               string        `json:"opening,omitempty"`
	Audience              string        `json:"audience"`
	RecommendedCompliance string        `json:"recommended_compliance"`
	DeliveredBy           string        `json:"delivered_by,omitempty"`
	FirstCommands         [3]string     `json:"first_commands"`
	Pitfalls              []string      `json:"pitfalls"`
	Rules                 []string      `json:"rules"`
}

// personaStatusTable is the one and only source of persona status.
var personaStatusTable = map[string]PersonaStatus{
	"portable":   PersonaStatusAvailableNow,
	"kernel":     PersonaStatusAvailableNow,
	"linux-gnu":  PersonaStatusAvailableNow,
	"adopt":      PersonaStatusAvailableNow,
	"cxx":        PersonaStatusAvailableNow,
	"gnu-kernel": PersonaStatusAvailableNow,
	"embedded":   PersonaStatusArrivesInM12,
	"driver":     PersonaStatusArrivesInM12,
	"hpc":        PersonaStatusArrivesInM12,
	"wasm":       PersonaStatusArrivesInM12,
}

// personaDef is one catalogue entry. It deliberately carries no Status field.
type personaDef struct {
	ID                    string
	Opening               string
	Audience              string
	RecommendedCompliance string
	DeliveredBy           string
	FirstCommands         [3]string
	Pitfalls              []string
	Rules                 []string
}

// personaDefs is the canonical persona catalogue, in display order.
var personaDefs = []personaDef{
	{
		ID:                    "portable",
		Audience:              "Greenfield firmware, safety-critical libraries, and any slice that must build unchanged on every C89 toolchain.",
		RecommendedCompliance: "portable (Tier 0 strict C89)",
		FirstCommands: [3]string{
			"tartarus init demo_slice --env freestanding",
			"tartarus check demo_slice --phase contract",
			"tartarus check demo_slice --phase verify",
		},
		Pitfalls: []string{
			"Tier 0 strict C89 allows zero exceptions and zero suppressions; every L1 finding is fixed in the source, not annotated away.",
			"Capabilities come from compliant mechanisms, not escapes: typed static containers, t_host layered over t_os, linker-placed registers, and hand-written .S adapters.",
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22); replace it with an explicit static work stack.",
		},
		Rules: []string{
			"T-L1-SUPPRESSION",
			"T-L1-NO-RECURSION",
			"T-L1-STACK-FRAME",
			"T-L1-LINE-LEN",
			"T-L1-SAFETY-COMMENT",
		},
	},
	{
		ID:                    "embedded",
		Audience:              "Bare-metal MCU firmware on Cortex-M0/M33 and RISC-V soft cores, where the linker script and the register map are part of the contract.",
		RecommendedCompliance: "portable (Tier 0 strict C89) plus the L3-armv6m and L3-riscv64-virt lanes",
		DeliveredBy:           "M12 for the lane primitives (CP 12.14, CP 12.15, CP 12.19, CP 12.20); reference slice in M13 (CP 13.2)",
		FirstCommands: [3]string{
			"tartarus init m0_slice --env freestanding",
			"tartarus check m0_slice --phase contract",
			"tartarus check m0_slice --phase verify",
		},
		Pitfalls: []string{
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22): boot and interrupt paths use explicit static work stacks.",
			"Planned, not shipped today: CP 12.14 accepts per-slice linker scripts, CP 12.15 maps device registers with linker-placed extern volatile structs, CP 12.19 adds the L3-armv6m strict-alignment lane, and CP 12.20 adds the L3-riscv64-virt bare-metal lane.",
			"Until those checkpoints land you can still scaffold and verify a freestanding slice; CP 13.2 (M13) is the reference examples/embedded_m0 project that shows the finished workflow.",
		},
		Rules: []string{
			"T-L1-STACK-FRAME",
			"T-L1-NO-RECURSION",
			"T-L1-SUPPRESSION",
		},
	},
	{
		ID:                    "driver",
		Audience:              "Device-driver and HAL authors who hand MMIO registers to upper layers through typed accessors.",
		RecommendedCompliance: "freestanding portable slice (Tier 0) with the kernel-style HAL lanes",
		DeliveredBy:           "M12 for the HAL primitives (CP 12.14, CP 12.15, CP 12.16, CP 12.17, CP 12.18, CP 12.21)",
		FirstCommands: [3]string{
			"tartarus init hal_slice --env freestanding",
			"tartarus check hal_slice --phase contract",
			"tartarus build hal_slice --target native",
		},
		Pitfalls: []string{
			"Planned, not shipped today: CP 12.14 per-slice linker scripts, CP 12.15 linker-placed extern volatile register structs, CP 12.16 the sync-hook contract wired to real HALs, CP 12.17 T-L0-CORE-DEPENDS-ON-HAL, CP 12.18 T-L1-MMIO-OUTSIDE-HAL, and CP 12.21 fixmap windows for runtime-discovered devices.",
			"Keep every MMIO access inside the HAL slice; upper layers only ever call typed accessors.",
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22).",
		},
		Rules: []string{
			"T-L1-NO-RECURSION",
			"T-L1-SAFETY-COMMENT",
			"T-L1-STACK-FRAME",
		},
	},
	{
		ID:                    "kernel",
		Audience:              "Linux-kernel-style freestanding C: no libc, no floating point, no recursion, small stacks.",
		RecommendedCompliance: "gnu11_kernel (CP 4.6)",
		FirstCommands: [3]string{
			"tartarus check kslice --phase contract",
			"tartarus check kslice --phase verify",
			"tartarus explain T-L1-KERNEL-NO-FLOAT",
		},
		Pitfalls: []string{
			"Set \"compliance\": \"gnu11_kernel\" and \"env\": \"kernel\" in tartarus.json; this compiles with -ffreestanding -fno-builtin -mgeneral-regs-only and caps local stack frames at 4096 B.",
			"T-L1-KERNEL-NO-FLOAT keeps floating point out of kernel slices; L4-musl and L4-msan are skipped on this profile.",
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22): kernel slices always use explicit loops.",
			"U7 claim: the MISRA C:2025 claim holds only while L1-gnu-inventory counts zero GNU extensions; otherwise the slice reports claim: none (uses GNU extensions: <kinds>) while every Tartarus gate still runs.",
		},
		Rules: []string{
			"T-L1-KERNEL-NO-FLOAT",
			"T-L1-GNU-INVENTORY",
			"T-L4-GCC-ANALYZER",
			"T-L1-NO-RECURSION",
			"T-L1-STACK-FRAME",
			"T-L1-SUPPRESSION",
		},
	},
	{
		ID:                    "hpc",
		Audience:              "Numerical and HPC kernels that want SIMD and accelerator paths inside a verifiable slice.",
		RecommendedCompliance: "portable (Tier 0 strict C89) with accelerator HAL slices",
		DeliveredBy:           "M12 for the accelerator primitives (CP 12.23, CP 12.24, CP 12.25, CP 12.31, CP 12.32); reference slice in M13 (CP 13.1)",
		FirstCommands: [3]string{
			"tartarus init hpc_slice --env freestanding",
			"tartarus check hpc_slice --phase contract",
			"tartarus build hpc_slice --target native",
		},
		Pitfalls: []string{
			"Planned, not shipped today: CP 12.23 adds hpc_accel triage with scalar_ref and L4-accel-diff, CP 12.24 accepts hand-written SIMD .S kernels as Tier 0, CP 12.25 adds NEON hpc_accel under qemu-aarch64, CP 12.31 adds the OpenCL wrapper, and CP 12.32 adds the CUDA/NVRTC wrapper.",
			"The scalar reference is the oracle: every vector or accelerator path is diffed against it before it counts as verified.",
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22).",
			"CP 13.1 (M13) builds the reference examples/hpc_fir_filter project: scalar, SIMD .S, NEON, and t_threads in one slice.",
		},
		Rules: []string{
			"T-L1-NO-RECURSION",
			"T-L1-STACK-FRAME",
			"T-L1-SUPPRESSION",
		},
	},
	{
		ID:                    "linux-gnu",
		Audience:              "GNU-flavoured Linux userspace projects that must keep their existing C dialect and still get full Tartarus QC.",
		RecommendedCompliance: "gnu99_linux, gnu11_linux, gnu17_linux (CP 4.5)",
		FirstCommands: [3]string{
			"tartarus triage gnu_slice",
			"tartarus check gnu_slice --phase contract",
			"tartarus check gnu_slice --phase verify --only L1-gnu-inventory",
		},
		Pitfalls: []string{
			"L1-gnu-inventory classifies every GNU extension in use, so the inventory stays a reviewed list rather than an accident.",
			"L4-gcc-analyzer runs -fanalyzer on this dialect; L4-win-llp64 is skipped on these profiles.",
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22).",
			"U7 claim: the MISRA C:2025 claim holds only while L1-gnu-inventory counts zero GNU extensions; otherwise the slice reports claim: none (uses GNU extensions: <kinds>) while every Tartarus gate still runs.",
		},
		Rules: []string{
			"T-L1-GNU-INVENTORY",
			"T-L4-GCC-ANALYZER",
			"T-L1-SUPPRESSION",
			"T-L1-NO-RECURSION",
			"T-L1-STACK-FRAME",
		},
	},
	{
		ID:                    "wasm",
		Audience:              "Portable sandboxed targets that want the same verified C sources compiled for wasm.",
		RecommendedCompliance: "portable (Tier 0 strict C89) plus the L4-wasm32 lane",
		DeliveredBy:           "M12 for the wasm lane primitives (CP 12.1, CP 12.2, CP 12.3)",
		FirstCommands: [3]string{
			"tartarus init wasm_slice --env freestanding",
			"tartarus check wasm_slice --phase contract",
			"tartarus check wasm_slice --phase verify",
		},
		Pitfalls: []string{
			"Planned, not shipped today: CP 12.1 records the L4-wasm32 lane, CP 12.2 guards against wasm-only false failures with a second interpreter, and CP 12.3 adds the wasm export target.",
			"Until that lane lands, verify the same sources as a freestanding portable slice; the QC gates are identical.",
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22).",
		},
		Rules: []string{
			"T-L1-NO-RECURSION",
			"T-L1-STACK-FRAME",
			"T-L1-SUPPRESSION",
		},
	},
	{
		ID:                    "adopt",
		Audience:              "Brownfield C/C++ projects that must start verifying as-is, today, without a rewrite.",
		RecommendedCompliance: "adopted brownfield profile with a shrink-only L1 ratchet",
		DeliveredBy:           "CP 4.9 and CP 4.10",
		FirstCommands: [3]string{
			"tartarus triage --compdb compile_commands.json --write",
			"tartarus adopt legacy_proj",
			"tartarus ratchet init legacy_proj",
		},
		Pitfalls: []string{
			"The .tartarus-adopted.json baseline is shrink-only: tartarus ratchet shows how much L1 debt remains and never lets it grow.",
			"Every adopted slice gets ASan/UBSan/LSan, an execution oracle, and fuzzing before its verdict counts.",
			"C++17 and newer translation units become sibling cxx*_strict slices; pre-C++17 code rides along as passengers.",
			"Recursion and dynamic allocation are allowed only in adopted code (Q22); brand-new Tier 0 code never gets either.",
		},
		Rules: []string{
			"T-ADOPT-RATCHET-REGRESSION",
			"T-ADOPT-PASSENGER",
			"T-ADOPT-ORACLE",
			"T-ADOPT-ASAN",
			"T-ADOPT-UBSAN",
			"T-ADOPT-LSAN",
			"T-ADOPT-FUZZ",
		},
	},
	{
		ID:                    "cxx",
		Opening:               SharedMeetUsersOpening,
		Audience:              "C++17/20/23 libraries and executables that want verification without leaving C++.",
		RecommendedCompliance: "cxx17_strict, cxx20_strict, cxx23_strict (or gnu++17_linux, gnu++20_linux, gnu++23_linux)",
		FirstCommands: [3]string{
			"tartarus triage cxx_slice",
			"tartarus check cxx_slice --phase contract",
			"tartarus check cxx_slice --phase verify",
		},
		Pitfalls: []string{
			"Every Tartarus gate that can run on C++ runs on C++, and the slice reports claim: none because MISRA C:2025 does not cover C++.",
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22); L1-tartarus-lint also enforces T-L1-NO-RECURSION on C++ slices.",
			"Optional gold path, never a requirement: tartarus migrate --to portable --extract cxx_slice moves a hot kernel into a Tier 0 C89 slice, and tartarus export cxx_slice --out dist --emit-cpp-header publishes it back as a header your C++ keeps including.",
		},
		Rules: []string{
			"T-L1-NO-RECURSION",
			"T-L1-SUPPRESSION",
			"T-L1-STACK-FRAME",
			"T-L1-LINE-LEN",
		},
	},
	{
		ID:                    "gnu-kernel",
		Opening:               SharedMeetUsersOpening,
		Audience:              "Teams that write GNU C for Linux userspace or for a freestanding kernel and cannot give up their extensions.",
		RecommendedCompliance: "gnu99_linux, gnu11_linux, gnu17_linux, or gnu11_kernel for freestanding builds",
		FirstCommands: [3]string{
			"tartarus check gnu_slice --phase contract",
			"tartarus check gnu_slice --phase verify",
			"tartarus check gnu_slice --phase verify --only L4-gcc-analyzer",
		},
		Pitfalls: []string{
			"L1-gnu-inventory classifies each GNU extension you use, and L4-gcc-analyzer adds -fanalyzer to the L4 lane.",
			"Freestanding limits on gnu11_kernel: -ffreestanding -fno-builtin -mgeneral-regs-only, a 4096 B stack cap, and T-L1-KERNEL-NO-FLOAT.",
			"Recursion is banned in Tiers 0-3 and allowed only in adopted code (Q22).",
			"U7 claim: the MISRA C:2025 claim holds only at zero GNU extensions; otherwise the slice reports claim: none (uses GNU extensions: <kinds>) while every Tartarus gate still runs.",
		},
		Rules: []string{
			"T-L1-GNU-INVENTORY",
			"T-L4-GCC-ANALYZER",
			"T-L1-KERNEL-NO-FLOAT",
			"T-L1-SUPPRESSION",
			"T-L1-NO-RECURSION",
			"T-L1-STACK-FRAME",
		},
	},
}

// toGuide materialises a catalogue entry, deriving Status from the table.
func (d personaDef) toGuide() PersonaGuide {
	return PersonaGuide{
		ID:                    d.ID,
		Status:                personaStatusTable[d.ID],
		Opening:               d.Opening,
		Audience:              d.Audience,
		RecommendedCompliance: d.RecommendedCompliance,
		DeliveredBy:           d.DeliveredBy,
		FirstCommands:         d.FirstCommands,
		Pitfalls:              append([]string(nil), d.Pitfalls...),
		Rules:                 append([]string(nil), d.Rules...),
	}
}

// ListPersonas returns every persona in canonical order with Status filled in.
func ListPersonas() []PersonaGuide {
	out := make([]PersonaGuide, 0, len(personaDefs))
	for _, d := range personaDefs {
		out = append(out, d.toGuide())
	}
	return out
}

// LookupPersona resolves one persona by ID.
func LookupPersona(id string) (PersonaGuide, bool) {
	for _, d := range personaDefs {
		if d.ID == id {
			return d.toGuide(), true
		}
	}
	return PersonaGuide{}, false
}

// PersonaIDs lists every persona ID in canonical order.
func PersonaIDs() []string {
	out := make([]string, 0, len(personaDefs))
	for _, d := range personaDefs {
		out = append(out, d.ID)
	}
	return out
}

// PersonaStatusFor reports the status of one persona ID.
func PersonaStatusFor(id string) (PersonaStatus, bool) {
	st, ok := personaStatusTable[id]
	return st, ok
}

// FormatHuman renders one persona as a terminal card.
func (p PersonaGuide) FormatHuman() string {
	var b strings.Builder
	if p.Opening != "" {
		b.WriteString(p.Opening)
		b.WriteString("\n\n")
	}
	fmt.Fprintf(&b, "Persona: %s\n", p.ID)
	fmt.Fprintf(&b, "Status: %s\n", p.Status)
	fmt.Fprintf(&b, "Audience: %s\n", p.Audience)
	fmt.Fprintf(&b, "Recommended compliance: %s\n", p.RecommendedCompliance)
	if p.DeliveredBy != "" {
		fmt.Fprintf(&b, "Delivered by: %s\n", p.DeliveredBy)
	}
	b.WriteString("First three commands:\n")
	for i, cmd := range p.FirstCommands {
		fmt.Fprintf(&b, "  %d. %s\n", i+1, cmd)
	}
	b.WriteString("Pitfalls:\n")
	for _, pitfall := range p.Pitfalls {
		fmt.Fprintf(&b, "  - %s\n", pitfall)
	}
	b.WriteString("Rules:\n")
	for _, rule := range p.Rules {
		fmt.Fprintf(&b, "  - %s  (tartarus explain %s)\n", rule, rule)
	}
	return b.String()
}

// FormatPersonaList renders one aligned line per persona: id, status, and the
// recommended compliance profile.
func FormatPersonaList() string {
	personas := ListPersonas()
	idWidth := 0
	statusWidth := 0
	for _, p := range personas {
		if len(p.ID) > idWidth {
			idWidth = len(p.ID)
		}
		if len(p.Status) > statusWidth {
			statusWidth = len(p.Status)
		}
	}
	var b strings.Builder
	for _, p := range personas {
		fmt.Fprintf(&b, "%-*s  %-*s  %s\n", idWidth, p.ID, statusWidth, string(p.Status), p.RecommendedCompliance)
	}
	return b.String()
}
