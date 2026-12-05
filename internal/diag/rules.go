package diag

import (
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
	"sort"
	"strings"
)

// RuleDoc describes a single Tartarus rule ID for `tartarus explain` and hint enrichment.
type RuleDoc struct {
	ID        string `json:"id"`
	Layer     string `json:"layer"`
	Summary   string `json:"summary"`
	Rationale string `json:"rationale"`
	Hint      string `json:"hint"`
	Example   string `json:"example"`
	// Agent-native fields (CP 1.6, Axiom 5): what the fingerprint hashes, the
	// fix kind, and why there is no mechanical fix when FixKind is "none".
	FingerprintInputs []string `json:"fingerprint_inputs"`
	FixKind           string   `json:"fix_kind"`
	NoMechanicalFix   string   `json:"no_mechanical_fix,omitempty"`
}

// Fix kinds (RuleDoc.FixKind). "machine" needs a working producer and a test
// (only T-L1-PROVENANCE-STAMP, CP 1.5); "suggested" is a fix an agent should
// review; "none" requires a NoMechanicalFix reason.
const (
	FixKindMachine   = "machine"
	FixKindSuggested = "suggested"
	FixKindNone      = "none"
)

// fpStd is the fingerprint input set of every rule today: computeFingerprint
// hashes rule_id|gate|file|normalized message (no line or column).
var fpStd = []string{"rule", "gate", "file", "message"}

// validFingerprintInputs is the fixed vocabulary for FingerprintInputs.
var validFingerprintInputs = map[string]bool{"rule": true, "gate": true, "file": true, "message": true, "symbol": true}

// CheckAgentNative (CP 1.6) reports why a rule is not agent-native: it must
// name its fingerprint inputs from the fixed set, declare a valid fix kind,
// and give a reason when there is no mechanical fix.
func CheckAgentNative(doc RuleDoc) error {
	if doc.ID == "" {
		return fmt.Errorf("rule without ID")
	}
	if len(doc.FingerprintInputs) == 0 {
		return fmt.Errorf("%s: no fingerprint inputs", doc.ID)
	}
	for _, in := range doc.FingerprintInputs {
		if !validFingerprintInputs[in] {
			return fmt.Errorf("%s: unknown fingerprint input %q", doc.ID, in)
		}
	}
	switch doc.FixKind {
	case FixKindMachine, FixKindSuggested:
	case FixKindNone:
		if strings.TrimSpace(doc.NoMechanicalFix) == "" {
			return fmt.Errorf("%s: fix kind none without a no_mechanical_fix reason", doc.ID)
		}
	default:
		return fmt.Errorf("%s: invalid fix kind %q", doc.ID, doc.FixKind)
	}
	return nil
}

var ruleRegistry = map[string]RuleDoc{
	// --- Layer 0: Contract, Manifest, Deps, Lock, Circuit Breaker ---
	"T-L0-MANIFEST": {
		ID: "T-L0-MANIFEST", Layer: "L0",
		Summary:           "tartarus.json manifest is missing or fails schema/path validation.",
		Rationale:         "Every Tartarus slice declares its environment, concurrency, memory policy, header, sources, and tests upfront.",
		Hint:              "Fix tartarus.json fields and relative file paths (run 'tartarus init' for a valid template).",
		Example:           "Bad:  \"header\": \"/abs/path.h\"\nGood: \"header\": \"my_slice.h\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "manifest fields encode project intent and cannot be guessed mechanically",
	},
	"T-L0-DEVIATION-FORBIDDEN": {
		ID: "T-L0-DEVIATION-FORBIDDEN", Layer: "L0",
		Summary:           "A Tier 0 slice records a deviation or permit (a deviations/ directory or a deviation/permit key in tartarus.json).",
		Rationale:         "Tier 0 is zero-deviation (Q39, Axiom 11): there is no way to record a deviation; findings are fixed or stay visible.",
		Hint:              "Remove the deviations/ directory or the deviation/permit key and fix the findings it covered.",
		Example:           "Bad:  \"deviations\": [{\"guideline\": \"15.1\"}]\nGood: no deviation key; the code meets the guideline",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the findings a deviation covered need real code fixes",
	},
	"T-L0-STATE": {
		ID: "T-L0-STATE", Layer: "L0",
		Summary:           ".tartarus-state.json is unreadable or corrupt.",
		Rationale:         "Retry counts, amendment history, and monotonic ratchet floors are tracked deterministically in .tartarus-state.json.",
		Hint:              "Inspect .tartarus-state.json for valid JSON or remove it if uninitialized.",
		Example:           "Bad:  {corrupt\nGood: {\"attempts\": 0, \"amendments\": []}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "state-file corruption must be assessed by an operator before any deletion",
	},
	"T-L0-DEPS": {
		ID: "T-L0-DEPS", Layer: "L0",
		Summary:           "One or more declared slice dependencies in tartarus.json 'deps' could not be resolved.",
		Rationale:         "Composed slices must reference valid non-quarantine Tartarus slice directories with unique C identifier names.",
		Hint:              "Ensure every entry in 'deps' is a relative path to a valid Tartarus slice directory.",
		Example:           "\"deps\": [\"../t_json\", \"../t_sha256\"]",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding the correct relative dependency paths is a project structure decision",
	},
	"T-L0-DEP-CYCLE": {
		ID: "T-L0-DEP-CYCLE", Layer: "L0",
		Summary:           "Circular dependency detected in tartarus.json 'deps'.",
		Rationale:         "Tartarus dependency graphs must be strict DAGs so topological linking and lock hashing terminate.",
		Hint:              "Break the dependency cycle so dependencies form a directed acyclic graph.",
		Example:           "Bad: A -> B -> A\nGood: A -> B -> C",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "breaking a dependency cycle requires architectural restructuring chosen by the designer",
	},
	"T-L0-DEP-UNLOCKED": {
		ID: "T-L0-DEP-UNLOCKED", Layer: "L0",
		Summary:           "A declared dependency slice does not have a .tartarus-lock.json contract lock.",
		Rationale:         "Parent slices pin exact dependency lock_digests to prevent silent contract drift across composed modules.",
		Hint:              "Run 'tartarus check <dep_dir> --phase contract' on each dependency before locking or verifying the parent.",
		Example:           "tartarus check ../t_json --phase contract && tartarus check . --phase contract",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the dependency must be locked first, an ordered human workflow step",
	},
	"T-L0-DEP-DRIFT": {
		ID: "T-L0-DEP-DRIFT", Layer: "L0",
		Summary:           "A dependency's .tartarus-lock.json changed or no longer matches the parent's pinned dep_locks.",
		Rationale:         "Changes to a dependency's contract require explicit parent re-locking or amendment.",
		Hint:              "Verify the dependency slice and run 'tartarus amend <parent_dir> --reason \"...\"' to re-pin dep_locks.",
		Example:           "tartarus check ../t_sha256 --phase verify && tartarus amend . --reason \"Update t_sha256 dep lock\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "re-pinning dependency locks demands a human reason and correct verification ordering",
	},
	"T-L0-LOCK": {
		ID: "T-L0-LOCK", Layer: "L0",
		Summary:           "Failed to compute or write .tartarus-lock.json.",
		Rationale:         "Layer 0 freezes SHA-256 digests of manifest, header, tests, formal harnesses, and dep locks.",
		Hint:              "Ensure all files listed in tartarus.json exist and the slice directory is writable.",
		Example:           "tartarus check ./my_slice --phase contract --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "lock computation depends on files that only the author can create correctly",
	},
	"T-L0-CONTRACT-DRIFT": {
		ID: "T-L0-CONTRACT-DRIFT", Layer: "L0",
		Summary:           "Locked contract files (tartarus.json, header, tests, or formal harnesses) were modified after locking.",
		Rationale:         "Prevents agents from weakening tests or specs during implementation retries.",
		Hint:              "Restore the locked contract files or run 'tartarus amend <dir> --reason \"...\"' if a contract change is genuinely needed.",
		Example:           "tartarus amend ./my_slice --reason \"Add boundary test case\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding whether drift is intended needs a human contract amendment decision",
	},
	"T-L0-REVIEW-DRIFT": {
		ID: "T-L0-REVIEW-DRIFT", Layer: "L0",
		Summary:           "The locked review attestation (.tartarus-review.json) changed after the contract lock.",
		Rationale:         "Non-mechanical directives are met by recorded review evidence; the lock pins the attestation bytes so evidence cannot be rewritten to match new code after the fact.",
		Hint:              "Restore the locked .tartarus-review.json, or re-review the slice and run 'tartarus amend <dir> --reason \"...\"' if the attestation genuinely changed.",
		Example:           "tartarus review ./my_slice --directive 4.1 --evidence \"bounded loops; failures path-tested\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "only the reviewer who signed the attestation can say whether the new evidence is truthful",
	},
	"T-REVIEW-STALE": {
		ID: "T-REVIEW-STALE", Layer: "L0",
		Summary:           "A review attestation's covers hashes no longer match the slice's manifest, header, or sources.",
		Rationale:         "Review evidence is bound to the exact code it was written against; stale covers mean the directive is unproven for the current sources.",
		Hint:              "Re-run 'tartarus review <dir> --directive <id> --evidence \"...\"' after reading the changed code.",
		Example:           "tartarus review ./my_slice --directive 4.2 --evidence \"no inline assembly; see src/mul.c\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "restating the evidence requires re-reviewing the changed code, which a tool cannot do",
	},
	"T-L0-CORE-LOCK-VERIFY": {
		ID: "T-L0-CORE-LOCK-VERIFY", Layer: "L0",
		Summary:           "Native C89 tartarus-core lock-verify detected structural or digest corruption in .tartarus-lock.json.",
		Rationale:         "Dogfooded C89 t_lock independently cross-checks .tartarus-lock.json schema and SHA-256 lock_digest.",
		Hint:              "Re-lock the contract with 'tartarus check --phase contract' or 'tartarus amend'.",
		Example:           "tartarus check ./my_slice --phase contract --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "re-locking corrupted digests requires operator authorisation and a stated reason",
	},
	"T-L0-CIRCUIT-BREAKER": {
		ID: "T-L0-CIRCUIT-BREAKER", Layer: "L0",
		Summary:           "Retry or amendment budget exhausted (abort_and_escalate).",
		Rationale:         "Stops infinite blind retry loops and forces architectural review.",
		Hint:              "Stop retrying unchanged code: the message lists the findings that repeated since an earlier attempt. Fix their root cause, or escalate to a human/planner.",
		Example:           "Default budgets: max_retries=10, max_amendments=3",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "repeated findings signal a design problem needing escalation to a human planner",
	},
	"T-L0-SANDBOX": {
		ID: "T-L0-SANDBOX", Layer: "L0",
		Summary:           "Docker sandbox invocation failed before verification could complete.",
		Rationale:         "All verification gates execute inside an isolated, resource-capped Docker container.",
		Hint:              "Ensure dockerd is running, then run 'tartarus doctor'. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "dockerd availability and image pulling are host operations outside the repository",
	},
	"T-L0-RATCHET-FORBIDDEN": {
		ID: "T-L0-RATCHET-FORBIDDEN", Layer: "L0",
		Summary:           ".tartarus-ratchet.json is forbidden on greenfield slices.",
		Rationale:         "Shrink-only L1 ratchets exist solely for incremental brownfield adoption; greenfield code must be 100% clean.",
		Hint:              "Delete .tartarus-ratchet.json and resolve all Layer 1 diagnostics.",
		Example:           "rm -f ./my_slice/.tartarus-ratchet.json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "clearing all Layer 1 debt requires real code improvements chosen by a developer",
	},
	"T-L0-HEADER-C89": {
		ID: "T-L0-HEADER-C89", Layer: "L0",
		Summary:           "Slice header failed strict ISO C89 (-std=c89 -pedantic-errors) compilation.",
		Rationale:         "Every Tartarus slice header must be valid strict C89.",
		Hint:              "Remove C99/C++ syntax (// comments, <stdint.h>, inline, trailing commas) from the .h file.",
		Example:           "Bad:  // comment\nGood: /* comment */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "rewriting C99 constructs into C89 equivalents changes authoring style and intent",
	},
	"T-L0-HEADER-POLYGLOT": {
		ID: "T-L0-HEADER-POLYGLOT", Layer: "L0",
		Summary:           "Slice header failed C++17 extern \"C\" polyglot compilation.",
		Rationale:         "Headers must be directly consumable by both strict C89 and C++17 callers.",
		Hint:              "Wrap declarations in #ifdef __cplusplus extern \"C\" { #endif and avoid C++ keywords (class, new, template).",
		Example:           "#ifdef __cplusplus\nextern \"C\" {\n#endif\n/* API */\n#ifdef __cplusplus\n}\n#endif",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "extern C wrapping placement depends on understanding the header's role",
	},
	"T-L0-COMPILE": {
		ID: "T-L0-COMPILE", Layer: "L0",
		Summary:           "Contract phase failed to compile slice sources + tests.",
		Rationale:         "Tests and stubs must compile cleanly against the locked header before red-phase verification.",
		Hint:              "Fix syntax or signature mismatches between header, stub .c, and test .c.",
		Example:           "tartarus check ./my_slice --phase contract --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reconciling header, stub and test signatures is an authoring decision",
	},
	"T-L0-RED-PHASE-FAIL": {
		ID: "T-L0-RED-PHASE-FAIL", Layer: "L0",
		Summary:           "Tests exited 0 against the unimplemented stub (vacuous tests).",
		Rationale:         "Greenfield TDD requires proving tests actually fail before implementation.",
		Hint:              "Add real T_ASSERT checks in tests/*.c that fail against the stub return values.",
		Example:           "T_ASSERT(my_slice_ready(1U) == T_TRUE); /* stub returns T_FALSE */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "writing assertions that fail against the stub is a human authoring task",
	},
	"T-L0-RED-PHASE-TIMEOUT": {
		ID: "T-L0-RED-PHASE-TIMEOUT", Layer: "L0",
		Summary:           "Stub test binary timed out during Layer 0 red-phase.",
		Rationale:         "Stubs must return deterministic error codes immediately.",
		Hint:              "Remove any infinite loops from the stub or test harness.",
		Example:           "t_i32 my_fn(void) { return -1; }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "removing non-terminating stub loops needs understanding of the intended algorithm",
	},
	"T-L0-ORACLE-COMPILE": {
		ID: "T-L0-ORACLE-COMPILE", Layer: "L0",
		Summary:           "Brownfield legacy_oracle sources failed to compile.",
		Rationale:         "Brownfield characterization locks baseline behavior from the original legacy code.",
		Hint:              "Check legacy_oracle.dialect, sources, include_dirs, and cflags in tartarus.json.",
		Example:           "\"legacy_oracle\": {\"dialect\": \"gnu11\", \"sources\": [\"legacy/old.c\"]}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "legacy oracle dialect, sources and cflags are owner-supplied build knowledge",
	},
	"T-L0-ORACLE-FAIL": {
		ID: "T-L0-ORACLE-FAIL", Layer: "L0",
		Summary:           "Brownfield legacy_oracle test run failed or timed out.",
		Rationale:         "Characterization tests must pass against the legacy oracle before locking T_DIFF traces.",
		Hint:              "Fix characterization tests so they pass on the legacy oracle.",
		Example:           "t_emit_u32(\"crc\", legacy_crc(buf, 4U));",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "characterisation tests must be authored to match the legacy oracle behaviour",
	},
	"T-L0-BASELINE-TEST-FAIL": {
		ID: "T-L0-BASELINE-TEST-FAIL", Layer: "L0",
		Summary:           "Brownfield baseline tests failed during contract locking.",
		Rationale:         "In-place brownfield hardening requires a passing baseline before locking.",
		Hint:              "Ensure existing tests pass before running 'tartarus check --phase contract'.",
		Example:           "tartarus check ./brownfield_slice --phase contract --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "pre-existing test failures require domain judgement before any contract locking",
	},
	"T-L0-AMEND-READ": {
		ID: "T-L0-AMEND-READ", Layer: "L0",
		Summary:           "Could not read an amended test file during 'tartarus amend'.",
		Rationale:         "All test files listed in tartarus.json must be readable.",
		Hint:              "Verify all paths in tartarus.json 'tests' exist.",
		Example:           "\"tests\": [\"test_my_slice.c\"]",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "missing amended test files must be supplied by the contract owner",
	},
	"T-L0-AMEND-VACUOUS": {
		ID: "T-L0-AMEND-VACUOUS", Layer: "L0",
		Summary:           "Amended test file lacks T_ASSERT or non-zero failure return paths.",
		Rationale:         "Zero-clobber amend checks that tests remain non-vacuous without wiping existing .c code.",
		Hint:              "Include real T_ASSERT(...) checks or non-zero failure return paths in the test file.",
		Example:           "T_ASSERT(fn(0U) == T_TRUE);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "only a human can author meaningful assertions describing expected behaviour",
	},
	"T-L0-AMEND-TIMEOUT": {
		ID: "T-L0-AMEND-TIMEOUT", Layer: "L0",
		Summary:           "Amended test binary timed out during 'tartarus amend'.",
		Rationale:         "Tests must terminate within TestRunTimeout.",
		Hint:              "Ensure bounded execution in all test cases.",
		Example:           "for (i = 0U; i < 16U; ++i) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "making test cases terminate needs author knowledge of the intended workload",
	},
	"T-L0-INTERNAL": {
		ID: "T-L0-INTERNAL", Layer: "L0",
		Summary:           "Internal sandbox setup error during Layer 0 execution.",
		Rationale:         "Temp directory creation inside the container failed.",
		Hint:              "Check container /tmp permissions and disk space.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "sandbox setup failure is an environment fault with no editable source location",
	},

	// --- Layer 1: Static C89 / AST / PP / Hygiene / Quarantine / Compilers ---
	"T-FIX-LOCKED": {
		ID: "T-FIX-LOCKED", Layer: "Fix",
		Summary:           "tartarus fix refused a mechanical fix because its file is locked by the L0 contract.",
		Rationale:         "The manifest, header, tests and formal harnesses are frozen by tartarus.lock; fix never edits them (D14), so it cannot silently change the contract an agent is held to.",
		Hint:              "Apply the change by hand through an explicit contract amendment (tartarus amend), or fix the finding in an unlocked source file.",
		Example:           "T-FIX-LOCKED: Refusing to apply fix provenance-stamp for T-L1-PROVENANCE-STAMP: lib.h is locked by the L0 contract.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "amending an L0 contract needs a justified human decision recorded via amend",
	},
	"T-L1-PROVENANCE-STAMP": {
		ID: "T-L1-PROVENANCE-STAMP", Layer: "L1",
		Summary:           "Line 1 of .h/.c file is missing the required @tartarus-file provenance stamp.",
		Rationale:         "Embeds Tartarus version, schema, env, and memory contract directly in every source file.",
		Hint:              "Add line 1: /* @tartarus-file version=" + version.Number + " schema=1 env=<env> mem=<mem> */",
		Example:           "/* @tartarus-file version=" + version.Number + " schema=1 env=freestanding mem=no_alloc */",
		FingerprintInputs: fpStd, FixKind: FixKindMachine,
	},
	"T-L1-LINE-LEN": {
		ID: "T-L1-LINE-LEN", Layer: "L1",
		Summary:           "Source line exceeds the 100-column limit.",
		Rationale:         "Keeps C89 code readable for humans and diff tools without horizontal scrolling.",
		Hint:              "Wrap long declarations, expressions, or string literals to <= 100 columns.",
		Example:           "Bad:  /* 110-char line */\nGood: /* Split across two <=100-col lines */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "wrapping long expressions requires choosing formatting that preserves readability",
	},
	"T-L1-STACK-FRAME": {
		ID: "T-L1-STACK-FRAME", Layer: "L1",
		Summary:           "Function local stack variables exceed 2048 bytes in freestanding mode.",
		Rationale:         "Prevents silent stack overflow on 16-bit DOS (8 KB stack) and embedded targets.",
		Hint:              "Move large local buffers to caller-owned arguments or static storage (in tests).",
		Example:           "Bad:  t_u8 buf[4096];\nGood: static t_u8 buf[4096]; /* in tests */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing which locals become caller-owned arguments is a design decision",
	},
	"T-L1-SAFETY-COMMENT": {
		ID: "T-L1-SAFETY-COMMENT", Layer: "L1",
		Summary:           "Explicit pointer cast or pointer arithmetic lacks a nearby /* SAFETY: ... */ comment.",
		Rationale:         "Forces explicit human-auditable justification for alignment, bounds, and aliasing invariants.",
		Hint:              "Prefer buf[idx] indexing, or add /* SAFETY: ... */ on the same line or within 2 lines above.",
		Example:           "/* SAFETY: buf is 4-byte aligned and len >= 4 checked above. */\np = (const t_u32 *)buf;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the safety justification text must be reasoned and written by the author",
	},
	"T-L1-PUBLIC-DOC": {
		ID: "T-L1-PUBLIC-DOC", Layer: "L1",
		Summary:           "Exported header function or typedef struct/enum lacks a /* ... */ contract comment immediately above it.",
		Rationale:         "Public C89 headers must be self-documenting for humans and naive agents (zero tribal knowledge).",
		Hint:              "Add a C89 /* ... */ comment directly above the declaration describing behavior and return values.",
		Example:           "/* Initialize ring buffer with caller-owned storage. Returns 0 on success. */\nint rb_init(...);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "only the human can supply the missing contract comment text",
	},
	"T-L1-API-PREFIX": {
		ID: "T-L1-API-PREFIX", Layer: "L1",
		Summary:           "Greenfield exported function or enum constant lacks the <slice_name>_ / <SLICE_NAME>_ prefix.",
		Rationale:         "Prevents symbol collisions when multiple Tartarus libraries are linked into one application.",
		Hint:              "Prefix exported functions with '<slice_name>_' and enum constants with '<SLICE_NAME>_'.",
		Example:           "Bad:  int init(void);\nGood: int my_slice_init(void);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "renaming exported symbols breaks callers; the author must approve the rename",
	},
	"T-L1-API-TESTED": {
		ID: "T-L1-API-TESTED", Layer: "L1",
		Summary:           "An exported header function is never called or referenced in slice tests.",
		Rationale:         "Every public API entry point must be exercised by tests (no untested dead exports).",
		Hint:              "Add at least one test case calling this exported function in tests/*.c.",
		Example:           "T_ASSERT(my_slice_helper(0U) == T_TRUE);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "someone must design a meaningful test exercising the exported function",
	},
	"T-L1-HEADER-POLYGLOT": {
		ID: "T-L1-HEADER-POLYGLOT", Layer: "L1",
		Summary:           "Header is missing #ifndef/#define/#endif guards, extern \"C\", or uses #pragma once.",
		Rationale:         "Portable C89 headers must work in both ISO C89 and C++17 without compiler extensions.",
		Hint:              "Use #ifndef NAME_H / #define NAME_H / #ifdef __cplusplus extern \"C\" { #endif / #endif.",
		Example:           "#ifndef FOO_H\n#define FOO_H\n#ifdef __cplusplus\nextern \"C\" {\n#endif\n...\n#endif",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "guard naming and extern C placement depend on header ownership conventions",
	},
	"T-L1-NO-FN-MACRO": {
		ID: "T-L1-NO-FN-MACRO", Layer: "L1",
		Summary:           "Forbidden function-like macro, #undef, #, or ## token-pasting detected.",
		Rationale:         "Only T_ASSERT and T_STATIC_ASSERT are permitted; eliminates preprocessor metaprogramming hazards.",
		Hint:              "Replace function-like macros with typed static/public C89 functions.",
		Example:           "Bad:  #define MAX(a,b) ((a)>(b)?(a):(b))\nGood: static t_u32 max_u32(t_u32 a, t_u32 b) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "converting macros to functions changes evaluation semantics the author must confirm",
	},
	"T-L1-NO-BITFIELD-PACK": {
		ID: "T-L1-NO-BITFIELD-PACK", Layer: "L1",
		Summary:           "#pragma pack, __attribute__((packed)), or signed bit-field detected.",
		Rationale:         "Packed structs cause unaligned word traps on SPARC LEON3 and implementation-defined layouts.",
		Hint:              "Order struct fields naturally and serialize/deserialize wire bytes explicitly.",
		Example:           "Bad:  #pragma pack(1)\nGood: t_u32 load_be32(const t_u8 *b);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "replacing packed layouts with explicit serialisation changes the wire format design",
	},
	"T-L1-NO-SIGNAL": {
		ID: "T-L1-NO-SIGNAL", Layer: "L1",
		Summary:           "<signal.h>, signal(), or raise() used in a non-quarantine slice.",
		Rationale:         "Asynchronous signal handlers introduce UB and nondeterminism.",
		Hint:              "Return explicit error status codes synchronously instead of using signals.",
		Example:           "Bad:  #include <signal.h>\nGood: return MY_ERR_ABORT;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "propagating error codes instead of signals changes the error-handling contract",
	},
	"T-L1-BANNED-LIBC": {
		ID: "T-L1-BANNED-LIBC", Layer: "L1",
		Summary:           "Unsafe or nondeterministic libc function (strcpy, sprintf, atoi, rand, system, etc.) called.",
		Rationale:         "Prevents buffer overflows, UB on invalid strings, and non-deterministic execution.",
		Hint:              "Use bounded C89 alternatives with explicit length checks (e.g., strtol with errno/endptr).",
		Example:           "Bad:  atoi(s)\nGood: strtol(s, &endp, 10)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "selecting a bounded replacement changes semantics and needs developer judgement",
	},
	"T-L1-NO-MALLOC": {
		ID: "T-L1-NO-MALLOC", Layer: "L1",
		Summary:           "Direct libc heap allocation (malloc/calloc/realloc/free/alloca) used.",
		Rationale:         "no_alloc slices use caller-owned buffers; explicit_allocator slices inject an explicit allocator.",
		Hint:              "Pass caller-owned bounded buffers and capacity parameters.",
		Example:           "Bad:  p = malloc(64);\nGood: t_i32 fn(t_u8 *buf, t_u32 cap);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "introducing caller-owned buffers alters every related API signature by design",
	},
	"T-L1-NO-MEMCMP-STRUCT": {
		ID: "T-L1-NO-MEMCMP-STRUCT", Layer: "L1",
		Summary:           "memcmp() called on a struct/union pointer.",
		Rationale:         "Struct padding bytes are uninitialized and cause false mismatches.",
		Hint:              "Compare struct fields explicitly field-by-field.",
		Example:           "return (a->x == b->x) && (a->y == b->y);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "field-by-field comparison needs knowledge of padding and field semantics",
	},
	"T-L1-CTYPE-CAST": {
		ID: "T-L1-CTYPE-CAST", Layer: "L1",
		Summary:           "Signed or raw 'char' passed to <ctype.h> function without (unsigned char) cast.",
		Rationale:         "Negative char values trigger undefined behavior in <ctype.h>.",
		Hint:              "Cast argument to (unsigned char) before calling isdigit/isalpha/isspace/etc.",
		Example:           "Bad:  isdigit(c)\nGood: isdigit((unsigned char)c)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding whether char is signed here depends on the buffer's data contract",
	},
	"T-L1-FLOAT-EQ": {
		ID: "T-L1-FLOAT-EQ", Layer: "L1",
		Summary:           "Direct == or != comparison on floating-point values.",
		Rationale:         "Floating-point rounding makes exact bit equality fragile across architectures.",
		Hint:              "Compare fabs(a - b) <= eps against an explicit tolerance.",
		Example:           "if (fabs(a - b) <= 1e-6) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the right epsilon tolerance is a numeric analysis judgement by the author",
	},
	"T-L1-NO-TENTATIVE-DEF": {
		ID: "T-L1-NO-TENTATIVE-DEF", Layer: "L1",
		Summary:           "Tentative definition in .h or explicit extern declaration inside .c file.",
		Rationale:         "Keeps linkage clean: extern declarations belong in .h headers, definitions in .c files.",
		Hint:              "Move extern declarations to the slice .h header and define objects once in .c.",
		Example:           "/* foo.h */ extern const t_u32 foo_table[4];",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding where objects are defined affects linker and header ownership policy",
	},
	"T-L1-PARAMS": {
		ID: "T-L1-PARAMS", Layer: "L1",
		Summary:           "Function has more than 6 parameters.",
		Rationale:         "Keeps interfaces simple and compatible with register-passing ABIs.",
		Hint:              "Group related parameters into a validated struct.",
		Example:           "t_i32 fn(const my_opts_t *opts);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "grouping parameters into a struct changes the public API by design",
	},
	"T-L1-PTR-DEPTH": {
		ID: "T-L1-PTR-DEPTH", Layer: "L1",
		Summary:           "Pointer indirection depth exceeds 2 levels (e.g., T ***).",
		Rationale:         "Deep pointer chains obscure ownership and alias analysis.",
		Hint:              "Limit pointer depth to <= 2 or wrap handles in structs.",
		Example:           "Bad:  int ***p;\nGood: int **p;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "collapsing indirection via handles restructures the data model by design",
	},
	"T-L1-FNPTR-CONST": {
		ID: "T-L1-FNPTR-CONST", Layer: "L1",
		Summary:           "Function pointer parameter, variable, or field is not const-qualified.",
		Rationale:         "Prevents mutable function-pointer hijacking and simplifies control-flow auditing.",
		Hint:              "Mark function pointers const: ret (* const cb)(...).",
		Example:           "void register_cb(void (* const cb)(void));",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "const placement interacts with API compatibility the designer must weigh",
	},
	"T-L1-FUNC-LEN": {
		ID: "T-L1-FUNC-LEN", Layer: "L1",
		Summary:           "Function exceeds 120 logical lines.",
		Rationale:         "Small single-purpose functions are easier to audit, test, and verify formally.",
		Hint:              "Extract cohesive static helpers.",
		Example:           "Split a 150-line parser into validate() + parse_header() + parse_body().",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing cohesive helper boundaries is a refactoring judgement, not a mechanical rewrite",
	},
	"T-L1-ASSERT-DENSITY": {
		ID: "T-L1-ASSERT-DENSITY", Layer: "L1",
		Summary:           "Function > 10 logical lines lacks a T_ASSERT(...) invariant check.",
		Rationale:         "NASA JPL Rule 5: non-trivial functions must assert preconditions or postconditions.",
		Hint:              "Add a real defensive T_ASSERT(...) precondition or loop postcondition.",
		Example:           "T_ASSERT(buf != NULL);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing a genuine invariant to assert requires understanding the algorithm",
	},
	"T-L1-COMPLEXITY": {
		ID: "T-L1-COMPLEXITY", Layer: "L1",
		Summary:           "Function cyclomatic complexity exceeds 20.",
		Rationale:         "High branching density multiplies test/CBMC paths exponentially.",
		Hint:              "Extract helpers or use a flat switch dispatch table.",
		Example:           "Move inner branch logic into a static helper function.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "extracting helpers or a dispatch table is a structural refactoring decision",
	},
	"T-L1-SUPPRESSION": {
		ID: "T-L1-SUPPRESSION", Layer: "L1",
		Summary:           "A suppression marker (cppcheck-suppress, NOLINT, #pragma GCC/clang diagnostic, #pragma warning) is in a Tier 0 slice.",
		Rationale:         "Tier 0 is zero-deviation (Q39, Axiom 11): silencing a finding is itself a failure; only the GRP may Disapply a guideline.",
		Hint:              "Delete the marker and fix the code it hid, or leave the finding visible.",
		Example:           "Bad:  x = 0U; /* cppcheck-suppress unreadVariable */\nGood: remove the unread store (or use the value)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deleting the marker is mechanical, but the finding it hid needs a real code fix",
	},
	"T-L1-GOTO-POLICY": {
		ID: "T-L1-GOTO-POLICY", Layer: "L1",
		Summary:           "Backward or non-cleanup goto detected.",
		Rationale:         "Only early-return guards and forward-only 'goto cleanup;' resource teardown are allowed.",
		Hint:              "Use bounded loops for iteration, and name forward teardown labels 'cleanup*'.",
		Example:           "if (err) { goto cleanup; }\n...\ncleanup:\n  return rc;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "restructuring control flow away from goto needs understanding of cleanup semantics",
	},
	"T-L1-BOUNDED-LOOP": {
		ID: "T-L1-BOUNDED-LOOP", Layer: "L1",
		Summary:           "Unbounded, constant-true, or non-progressing loop detected.",
		Rationale:         "NASA JPL Rule 2: every loop must have an explicit statically bounded termination condition.",
		Hint:              "Use an explicit counter/capacity upper bound modified on every iteration.",
		Example:           "Bad:  while (1) { ... }\nGood: for (i = 0U; i < max_iters; ++i) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "establishing the correct loop bound depends on domain knowledge of the data",
	},
	"T-L1-ASM-INLINE": {
		ID: "T-L1-ASM-INLINE", Layer: "L1",
		Summary:           "Inline assembly (asm, __asm__, __asm or #pragma aux) in a Tier 0 C file or header.",
		Rationale:         "MISRA Dir 4.3: assembly must be encapsulated and isolated. Tier 0 allows assembly only in a separate <name>.<arch>.S file behind a C prototype (Q39, CP 3.4).",
		Hint:              "Move the instructions into <name>.<arch>.S with an @tartarus-asm annotation, declare the symbol in the slice header, and call it from C.",
		Example:           "Bad:  __asm__(\"addl %1, %0\" : \"+r\"(a) : \"r\"(b));\nGood: a = t_asm_add32(a, b);  /* defined in asm_add.x86_64.S */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "moving inline assembly into an isolated file needs a hand-written calling convention per arch",
	},
	"T-L1-ASM-UNDOCUMENTED": {
		ID: "T-L1-ASM-UNDOCUMENTED", Layer: "L1",
		Summary:           "An isolated assembly file has no valid @tartarus-asm annotation in its first comment block.",
		Rationale:         "MISRA Dir 4.2: all use of assembly language should be documented. The annotation records the arch, the reason assembly is needed and the exported symbols, so review (CP 2.17) has something to attest.",
		Hint:              "Start the file with a comment containing @tartarus-asm arch=<arch> reason=<why C cannot do this> symbols=<a,b>; arch must match the file name.",
		Example:           "/* @tartarus-asm arch=x86_64 reason=carry-flag access symbols=t_asm_add32 */",
		FingerprintInputs: fpStd, FixKind: FixKindSuggested,
	},
	"T-L1-ASM-UNDECLARED": {
		ID: "T-L1-ASM-UNDECLARED", Layer: "L1",
		Summary:           "A global symbol in an isolated assembly file is not declared in the slice header, or the @tartarus-asm symbols list does not match the file.",
		Rationale:         "MISRA Dir 4.3: assembly is isolated behind C prototypes. Every exported symbol must have a header declaration so callers and the C-only gates see a typed interface.",
		Hint:              "Declare each .globl/PUBLIC symbol in the slice header and list exactly those symbols in the @tartarus-asm annotation.",
		Example:           "asm_add.x86_64.S: .globl t_asm_add32\nasm.h: unsigned long t_asm_add32(unsigned long a, unsigned long b);",
		FingerprintInputs: fpStd, FixKind: FixKindSuggested,
	},
	"T-L1-NO-RECURSION": {
		ID: "T-L1-NO-RECURSION", Layer: "L1",
		Summary:           "Direct or mutual recursion detected.",
		Rationale:         "NASA JPL Rule 1: recursion risks unbounded stack growth on 16-bit DOS and embedded targets.",
		Hint:              "Rewrite using an explicit bounded loop and fixed-size stack array if needed.",
		Example:           "Replace recursive descent with an explicit iterative state/stack loop.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "rewriting recursion iteratively requires an explicit stack design chosen by hand",
	},
	"T-L1-PURE-GLOBALS": {
		ID: "T-L1-PURE-GLOBALS", Layer: "L1",
		Summary:           "Mutable global or static local variable used in 'pure' concurrency mode.",
		Rationale:         "Pure slices must be reentrant and thread-safe without hidden mutable state.",
		Hint:              "Move state into a caller-owned context struct or mark read-only tables 'const'.",
		Example:           "Bad:  static t_u32 count = 0U;\nGood: static const t_u32 k_table[4] = { ... };",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "moving state into a context struct is an API-level architectural change",
	},
	"T-L1-CONCURRENT-LOCK": {
		ID: "T-L1-CONCURRENT-LOCK", Layer: "L1",
		Summary:           "Shared state accessed without holding t_mutex_lock(), imbalanced unlock, or lock-order cycle.",
		Rationale:         "Enforces deterministic deadlock-free locking in 'concurrent' slices.",
		Hint:              "Acquire t_mutex_lock() before shared access, unlock on all paths, and keep global lock order consistent.",
		Example:           "t_mutex_lock(&g_mtx);\n/* access shared */\nt_mutex_unlock(&g_mtx);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "lock placement and ordering require reasoning about the whole concurrency design",
	},
	"T-L1-QUARANTINE-UNJUSTIFIED": {
		ID: "T-L1-QUARANTINE-UNJUSTIFIED", Layer: "L1",
		Summary:           "foreign_quarantine slice has no statically detected non-C89, OS, GNU, or C++ dependency.",
		Rationale:         "Prevents using foreign_quarantine as an escape hatch for pure portable C89 code.",
		Hint:              "Change triage to 'tartarus_core' or 'extract_core' and verify across all 19 gates.",
		Example:           "\"triage\": \"tartarus_core\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "re-triaging a slice changes the verification strategy the author must decide",
	},
	"T-L1-QUARANTINE-LOC": {
		ID: "T-L1-QUARANTINE-LOC", Layer: "L1",
		Summary:           "foreign_quarantine thin shell exceeds logical LOC cap.",
		Rationale:         "Quarantine adapters must stay minimal thin shims around unverified foreign boundaries.",
		Hint:              "Extract pure logic into a Tartarus C89 core slice and keep only minimal adapter glue here.",
		Example:           "Default cap: 150 logical LOC (hard ceiling 200).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing what adapter glue stays behind is an architectural judgement",
	},
	"T-L1-QUARANTINE-FUNC-LEN": {
		ID: "T-L1-QUARANTINE-FUNC-LEN", Layer: "L1",
		Summary:           "foreign_quarantine function exceeds thin-shell line limit.",
		Rationale:         "Keeps foreign adapters small and auditable.",
		Hint:              "Move computational logic into a verified C89 slice.",
		Example:           "Default cap: 40 logical lines/fn (hard ceiling 60).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "splitting the thin shell requires knowing which logic belongs in the core",
	},
	"T-L1-QUARANTINE-COMPLEXITY": {
		ID: "T-L1-QUARANTINE-COMPLEXITY", Layer: "L1",
		Summary:           "foreign_quarantine function exceeds thin-shell cyclomatic complexity cap.",
		Rationale:         "Complex branching belongs in the verified C89 core, not in quarantine glue.",
		Hint:              "Move branching logic into a Tartarus C89 core slice.",
		Example:           "Default cap: complexity <= 8 (hard ceiling 10).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding which branching logic to extract into a core slice is a design call",
	},
	"T-C23-FORWARD": {
		ID: "T-C23-FORWARD", Layer: "L1",
		Summary:           "Tier 0 source does not compile as C23.",
		Rationale:         "Tier 0 must stay forward-compatible: C23 made bool, true, false, nullptr, static_assert, typeof, constexpr, alignas, alignof and thread_local keywords and removed old-style definitions.",
		Hint:              "Rename the identifier (use t_bool, T_TRUE, T_FALSE) or replace the removed construct with its C89-and-C23 form.",
		Example:           "Rename a parameter named true to is_set.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "renaming an identifier that crosses a header boundary changes the slice's API",
	},
	"T-GCC": {
		ID: "T-GCC", Layer: "L1",
		Summary:           "GCC strict ISO C89 diagnostic.",
		Rationale:         "GCC -std=c89 -pedantic-errors -Wall -Wextra -Werror -fanalyzer enforces strict portability.",
		Hint:              "Fix the reported C89 syntax, conversion, or analyzer warning.",
		Example:           "Declare all locals at the top of the block before statements.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "interpreting the GCC conversion or analyzer warning requires knowing intended semantics",
	},
	"T-GCC-ERROR": {
		ID: "T-GCC-ERROR", Layer: "L1",
		Summary:           "GCC failed with an unparsed error.",
		Rationale:         "GCC could not compile the slice under strict C89 flags.",
		Hint:              "Inspect the GCC error message and fix syntax/include paths.",
		Example:           "tartarus check ./my_slice --phase verify --fast",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "unparsed compiler failure demands manual diagnosis of the actual error text",
	},
	"T-CLANG-ERROR": {
		ID: "T-CLANG-ERROR", Layer: "L1",
		Summary:           "Clang strict ISO C89 diagnostic.",
		Rationale:         "Clang -std=c89 -pedantic-errors -Wall -Wextra -Werror catches mixed decls, conversion, and fallthrough.",
		Hint:              "Fix the reported Clang C89 warning or error.",
		Example:           "Use explicit (t_u32) casts and top-of-block declarations.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "resolving the reported C89 diagnostic needs judgement about intended semantics",
	},
	"T-CLANG-TIDY": {
		ID: "T-CLANG-TIDY", Layer: "L1",
		Summary:           "Clang-Tidy bugprone/cert/readability diagnostic.",
		Rationale:         "Enforces CERT C and bugprone safety checks.",
		Hint:              "Fix the reported Clang-Tidy finding at the cited file and line.",
		Example:           "Check parameter types, const correctness, and unreachable code.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing the idiomatic rewrite for a bugprone finding is a design call",
	},
	"T-CPPCHECK-TMP": {
		ID: "T-CPPCHECK-TMP", Layer: "L1",
		Summary:           "Failed to create temporary build dir for Cppcheck.",
		Rationale:         "Cppcheck MISRA addon requires a writable build directory.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "container temp-directory provisioning failure; nothing inside the source tree to change",
	},
	"T-CPPCHECK-PARSE": {
		ID: "T-CPPCHECK-PARSE", Layer: "L1",
		Summary:           "Failed to parse Cppcheck XML v2 output.",
		Rationale:         "Cppcheck must emit valid XML v2 diagnostics.",
		Hint:              "Check Cppcheck stderr output or run 'tartarus doctor'.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "toolchain or invocation problem in the Cppcheck run; no source line to edit",
	},
	"T-CPPCHECK-ERROR": {
		ID: "T-CPPCHECK-ERROR", Layer: "L1",
		Summary:           "Cppcheck static analysis finding.",
		Rationale:         "Cppcheck checks dataflow, null dereferences, variable scope, and portability.",
		Hint:              "Address the reported Cppcheck warning cleanly in the source.",
		Example:           "Move local declarations into the narrowest inner { } block.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding whether a Cppcheck warning is a real bug needs author intent",
	},
	"T-CPPCHECK-variableScope": {
		ID: "T-CPPCHECK-variableScope", Layer: "L1",
		Summary:           "Local variable scope can be reduced to an inner block.",
		Rationale:         "Narrowing variable scope prevents stale reuse and improves readability.",
		Hint:              "Declare the local variable at the top of the innermost { } block where it is used.",
		Example:           "Bad:  t_u32 tmp; if (ok) { tmp = 1U; }\nGood: if (ok) { t_u32 tmp = 1U; }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "narrowing scope safely depends on which branch genuinely first uses the variable",
	},
	"T-CPPCHECK-nullPointerRedundantCheck": {
		ID: "T-CPPCHECK-nullPointerRedundantCheck", Layer: "L1",
		Summary:           "Pointer was dereferenced before a NULL check, or a redundant NULL check follows dereference.",
		Rationale:         "Dereferencing a pointer before checking for NULL is undefined behavior if NULL is passed.",
		Hint:              "Move the NULL check or T_ASSERT(ptr != NULL) BEFORE any dereference of ptr.",
		Example:           "Bad:  x = *p; if (p != NULL) ...\nGood: if (p == NULL) { return ERR; } x = *p;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "relocating the NULL check safely requires reasoning about the actual dereference site",
	},
	"T-MISRA-10.3": {
		ID: "T-MISRA-10.3", Layer: "L1",
		Summary:           "Implicit narrowing or signedness-changing assignment conversion.",
		Rationale:         "Prevents silent truncation or sign-bit corruption across 16/32/64-bit targets.",
		Hint:              "Use an explicit cast matching the target type, e.g. (t_u32)0U instead of 0UL.",
		Example:           "Bad:  t_u32 x = 0UL;\nGood: t_u32 x = (t_u32)0U;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing the correct explicit cast type requires knowledge of the target's intent",
	},
	"T-MISRA-10.4": {
		ID: "T-MISRA-10.4", Layer: "L1",
		Summary:           "Binary operator mixes mismatched essential types (e.g. signed vs unsigned).",
		Rationale:         "Implicit usual arithmetic conversions can silently turn negative signed ints into huge unsigned values.",
		Hint:              "Cast or declare both operands with the exact same essential type before operating.",
		Example:           "Bad:  if (u32_val < 0)\nGood: if (u32_val == (t_u32)0U)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "harmonising essential types requires deciding the intended arithmetic semantics",
	},
	"T-MISRA-10.8": {
		ID: "T-MISRA-10.8", Layer: "L1",
		Summary:           "Composite expression cast directly to a wider or different essential type.",
		Rationale:         "Arithmetic overflows at the narrower width before the outer cast takes effect.",
		Hint:              "Compute the composite expression in a typed local variable before casting.",
		Example:           "Bad:  (t_i32)(a + b)\nGood: t_u32 sum = a + b; (void)sum;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "introducing a typed intermediate variable is a stylistic refactor chosen by the author",
	},
	"T-MISRA-15.4": {
		ID: "T-MISRA-15.4", Layer: "L1",
		Summary:           "Loop contains more than one break or goto exit.",
		Rationale:         "Multiple loop exits obscure loop invariants and termination proofs.",
		Hint:              "Fold exit conditions into the loop's while/for predicate or a single status variable.",
		Example:           "while ((i < n) && (err == 0)) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "folding multiple loop exits into one predicate is a control-flow redesign",
	},
	"T-MISRA-15.7": {
		ID: "T-MISRA-15.7", Layer: "L1",
		Summary:           "if / else-if chain lacks a terminating else branch.",
		Rationale:         "Forces explicit handling of unexpected states.",
		Hint:              "Add a trailing 'else { ... }' branch at the end of every if / else-if chain.",
		Example:           "if (a) { ... } else if (b) { ... } else { return ERR; }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "adding a terminating else branch requires knowing what should happen there",
	},
	"T-MISRA-17.8": {
		ID: "T-MISRA-17.8", Layer: "L1",
		Summary:           "Function parameter variable is modified directly inside the function body.",
		Rationale:         "Preserves original input values for debugging, assertions, and readability.",
		Hint:              "Copy the parameter into a local variable and mutate the local instead.",
		Example:           "t_u32 cur = offset; /* mutate cur, not offset */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "copying a parameter into a local changes how the function is written",
	},
	"T-LINT-PARSE": {
		ID: "T-LINT-PARSE", Layer: "L1",
		Summary:           "Failed to parse JSON output from tartarus-lint.",
		Rationale:         "tartarus-lint emits structured JSON diagnostics.",
		Hint:              "Check tartarus-lint stderr or run 'tartarus doctor'.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "lint JSON parse failure points to tooling output outside the editable sources",
	},
	"T-LINT-ERROR": {
		ID: "T-LINT-ERROR", Layer: "L1",
		Summary:           "tartarus-lint exited non-zero without diagnostic output.",
		Rationale:         "Indicates an unexpected Clang LibTooling driver or flag error.",
		Hint:              "Inspect the stderr message and verify include paths in tartarus.json.",
		Example:           "tartarus check ./my_slice --phase verify --fast",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "unclassified lint failure must be diagnosed from stderr by a human",
	},

	// --- Layer 2: Open Watcom 16/32-bit DOS + FreeDOS ---
	"T-L2-SETUP": {
		ID: "T-L2-SETUP", Layer: "L2",
		Summary:           "Failed to create temporary DOS build directory.",
		Rationale:         "Layer 2 compiles and boots FreeDOS in a temp directory.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "temporary DOS build directory creation fails at container level, not in source",
	},
	"T-L2-DOS-COMPILE": {
		ID: "T-L2-DOS-COMPILE", Layer: "L2",
		Summary:           "Open Watcom (wcc/wcc386) failed to compile the slice for DOS.",
		Rationale:         "Catches 16-bit int vs 32-bit long assumptions, missing UL suffixes, and C89 violations.",
		Hint:              "Use t_u32/t_i32 and UL suffixes for constants > 65535; check Open Watcom compiler errors.",
		Example:           "Bad:  t_u32 mask = 0xFFFFFFFFU;\nGood: t_u32 mask = (t_u32)0xFFFFFFFFUL;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "porting code to Open Watcom's DOS dialect is a manual hardware-width port",
	},
	"T-L2-DOS-LINK": {
		ID: "T-L2-DOS-LINK", Layer: "L2",
		Summary:           "Open Watcom wlink failed to link DOS executable.",
		Rationale:         "Verifies symbol resolution and segment layout for DOS.",
		Hint:              "Ensure all referenced symbols are defined in slice sources or declared deps.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "resolving undefined DOS link symbols requires knowing intended module boundaries",
	},
	"T-L2-DOS16-LINK": {
		ID: "T-L2-DOS16-LINK", Layer: "L2",
		Summary:           "A 16-bit DOS link left a symbol undefined; the lane fails instead of retrying in 32-bit mode.",
		Rationale:         "Layer 2 falls back to 32-bit DOS only for size overflow or 64-bit integers (CP 2.10a); any other missing symbol is a real defect or a missing library.",
		Hint:              "Define the symbol in the slice or a declared dependency; if it belongs to the C library, report it: the image may lack a 16-bit library.",
		Example:           "tartarus check ./my_slice --phase verify --only L2-dos",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "an undefined symbol needs its intended definition or library, which only the author knows",
	},
	"T-L2-FLOPPY": {
		ID: "T-L2-FLOPPY", Layer: "L2",
		Summary:           "Failed to prepare FreeDOS boot floppy image.",
		Rationale:         "Layer 2 boots a real FreeDOS 1.4 floppy image in QEMU.",
		Hint:              "Verify /opt/tartarus/dos/freedos-boot.img exists in the container ('tartarus doctor').",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the FreeDOS boot image is container content that sources cannot create",
	},
	"T-L2-IMAGE": {
		ID: "T-L2-IMAGE", Layer: "L2",
		Summary:           "Failed to inject TEST.EXE onto the FreeDOS floppy image via mtools.",
		Rationale:         "Copies the compiled DOS binary into the FreeDOS boot image.",
		Hint:              "Ensure mcopy is installed and executable size fits on the 1.44 MB floppy.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "mtools installation and floppy size limits are environment constraints, not code",
	},
	"T-L2-DOS-TIMEOUT": {
		ID: "T-L2-DOS-TIMEOUT", Layer: "L2",
		Summary:           "FreeDOS QEMU execution timed out.",
		Rationale:         "Usually caused by an infinite loop or 16-bit DOS stack overflow.",
		Hint:              "Reduce local stack frame sizes (<= 2048 B) and verify loop bounds.",
		Example:           "Move large test buffers from local stack to static storage.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "shrinking stack frames and fixing loop bounds needs algorithmic understanding",
	},
	"T-L2-DOS-ASSERT": {
		ID: "T-L2-DOS-ASSERT", Layer: "L2",
		Summary:           "T_ASSERT failed at runtime inside FreeDOS.",
		Rationale:         "A test or precondition assertion triggered on 16/32-bit DOS.",
		Hint:              "Check 16-bit int overflow, UL constant suffixes, and pointer/size assumptions.",
		Example:           "Use (t_u32) casts before shifting >= 16 bits.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "16-bit overflow diagnosis requires reasoning about DOS integer width on real hardware",
	},
	"T-L2-DOS-CANARY": {
		ID: "T-L2-DOS-CANARY", Layer: "L2",
		Summary:           "JPL Rule 10 memory canary corruption detected on DOS exit.",
		Rationale:         "Indicates an out-of-bounds write corrupted the guarded scratch canary.",
		Hint:              "Audit array indexing and buffer bounds; run ASan/UBSan to pinpoint the OOB write.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "locating the out-of-bounds write needs investigative debugging by a developer",
	},
	"T-L2-DOS-FAULT": {
		ID: "T-L2-DOS-FAULT", Layer: "L2",
		Summary:           "A CPU fault (divide error, INT 0) stopped the 16-bit DOS binary.",
		Rationale:         "The 16-bit runtime hooks INT 0 and reports the faulting cs:ip; Tartarus maps it through the wlink map and the objects' line records to the function, file and line (D4). 32-bit DOS/32A builds have no handler and report the crash as unlocated.",
		Hint:              "Guard the divisor at the reported line: check it is non-zero (and that the quotient fits 16 bits) before dividing.",
		Example:           "tartarus check ./my_slice --phase verify --only L2-dos",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the right guard for a zero divisor depends on the slice's contract (reject, clamp or report)",
	},
	"T-L2-DOS-CRASH": {
		ID: "T-L2-DOS-CRASH", Layer: "L2",
		Summary:           "DOS test binary crashed before emitting T_DOS_EXIT.",
		Rationale:         "Often indicates 16-bit stack overflow or null pointer dereference in real mode.",
		Hint:              "Check local array sizes in tests and production functions; keep stack frames <= 2048 B.",
		Example:           "static t_u8 big_test_buf[4096];",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "diagnosing where the DOS binary crashed needs live emulator debugging",
	},
	"T-L2-DOS-RUNTIME": {
		ID: "T-L2-DOS-RUNTIME", Layer: "L2",
		Summary:           "DOS test binary exited with a non-zero exit code.",
		Rationale:         "A test case returned failure under 16/32-bit DOS.",
		Hint:              "Inspect the failing test case for 16-bit integer width or signedness differences.",
		Example:           "Use t_u32 / t_i32 instead of raw int for values > 32767.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "16-bit signedness bugs must be traced by inspecting the failing assertion manually",
	},

	// --- Layer 3: 32-bit Big-Endian SPARC (LEON3 + qemu-sparc32plus) ---
	"T-L3-SETUP": {
		ID: "T-L3-SETUP", Layer: "L3",
		Summary:           "Failed to create temporary SPARC build directory.",
		Rationale:         "Layer 3 compiles and boots SPARC binaries in a temp directory.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "SPARC temp directory creation is a container filesystem failure, not code",
	},
	"T-L3-SPARC-ASM": {
		ID: "T-L3-SPARC-ASM", Layer: "L3",
		Summary:           "Failed to assemble LEON3 crt0.S startup/trap table.",
		Rationale:         "Bare-metal LEON3 requires assembling crt0.S for SPARC V8.",
		Hint:              "Run 'tartarus doctor' to verify sparc64-linux-gnu-gcc.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "assembling crt0.S needs the SPARC cross-toolchain present only in the image",
	},
	"T-L3-SPARC-COMPILE": {
		ID: "T-L3-SPARC-COMPILE", Layer: "L3",
		Summary:           "SPARC V8 cross-compiler failed to build the slice.",
		Rationale:         "Enforces strict C89 and alignment safety on 32-bit big-endian SPARC.",
		Hint:              "Fix the reported SPARC compiler error or warning.",
		Example:           "Avoid unaligned pointer casts; read multi-byte integers byte-by-byte.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "fixing SPARC compiler diagnostics requires understanding target-specific semantics",
	},
	"T-L3-SPARC-TIMEOUT": {
		ID: "T-L3-SPARC-TIMEOUT", Layer: "L3",
		Summary:           "SPARC QEMU execution timed out.",
		Rationale:         "Indicates an infinite loop or hang on SPARC.",
		Hint:              "Check loop bounds and test termination.",
		Example:           "Ensure all loops have bounded iteration counts.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "QEMU SPARC termination needs manual investigation of loop and exit logic",
	},
	"T-L3-SPARC-TRAP": {
		ID: "T-L3-SPARC-TRAP", Layer: "L3",
		Summary:           "Bare-metal LEON3 hardware trap fired (e.g., UNALIGNED_ACCESS).",
		Rationale:         "SPARC V8 traps fatally on unaligned 16/32-bit memory accesses or illegal instructions.",
		Hint:              "Never cast unaligned t_u8* buffers to t_u32*; assemble words byte-by-byte.",
		Example:           "Bad:  *(const t_u32 *)p\nGood: ((t_u32)p[0] << 24U) | ...",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "replacing unaligned casts with byte assembly is a manual, intent-preserving rewrite",
	},
	"T-L3-SPARC-ASSERT": {
		ID: "T-L3-SPARC-ASSERT", Layer: "L3",
		Summary:           "T_ASSERT failed at runtime on big-endian 32-bit SPARC.",
		Rationale:         "Catches endianness bugs or alignment assumptions on big-endian hardware.",
		Hint:              "Audit byte-order / endianness logic; avoid host-endian casts.",
		Example:           "Use explicit shifts instead of casting byte arrays to t_u32.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "endianness bugs require reasoning about byte order on big-endian hardware",
	},
	"T-L3-SPARC-BOOT": {
		ID: "T-L3-SPARC-BOOT", Layer: "L3",
		Summary:           "LEON3 QEMU kernel crashed before emitting T_LEON3_EXIT.",
		Rationale:         "Indicates a fatal boot/stack/trap failure on bare-metal LEON3.",
		Hint:              "Check stack usage and pointer validity.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "kernel crash before exit needs bare-metal debugging knowledge and emulator access",
	},
	"T-L3-SPARC-RUNTIME": {
		ID: "T-L3-SPARC-RUNTIME", Layer: "L3",
		Summary:           "SPARC test binary exited with a non-zero exit code.",
		Rationale:         "A test case failed on big-endian 32-bit SPARC.",
		Hint:              "Check endianness and 32-bit word assumptions.",
		Example:           "Use t_emit_u32() to compare values across Linux and SPARC.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "32-bit word assumptions on SPARC must be diagnosed by a human developer",
	},

	// --- Layer 4: Linux Compilers, Sanitizers, musl, Win LLP64, Diff-Exec, Coverage ---
	"T-L4-SETUP": {
		ID: "T-L4-SETUP", Layer: "L4",
		Summary:           "Failed to create temporary Layer 4 build directory.",
		Rationale:         "Layer 4 compiles and runs multiple Linux/Windows targets in parallel.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Layer 4 temporary directory creation fails inside the container, not in code",
	},
	"T-L4-GCC-O0": {
		ID: "T-L4-GCC-O0", Layer: "L4",
		Summary:           "GCC -O0 compile or test execution failed.",
		Rationale:         "Verifies unoptimized strict C89 behavior.",
		Hint:              "Fix the reported GCC error or failing test assertion.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "diagnosing the GCC build or assertion failure requires developer investigation",
	},
	"T-L4-GCC-O2": {
		ID: "T-L4-GCC-O2", Layer: "L4",
		Summary:           "GCC -O2 -fstrict-aliasing compile or test execution failed.",
		Rationale:         "Catches strict-aliasing UB and optimization-sensitive bugs.",
		Hint:              "Avoid type-punning pointer casts; use byte reads or memcpy.",
		Example:           "Bad:  *(t_u32 *)u8_ptr\nGood: memcpy(&v, u8_ptr, sizeof(v));",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "replacing type punning with byte reads alters code by intentional restructuring",
	},
	"T-L4-CLANG-O0": {
		ID: "T-L4-CLANG-O0", Layer: "L4",
		Summary:           "Clang -O0 compile or test execution failed.",
		Rationale:         "Verifies unoptimized strict C89 behavior under Clang 20.",
		Hint:              "Fix the reported Clang error or failing test assertion.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "root-causing the Clang failure needs the developer's semantic understanding",
	},
	"T-L4-CLANG-O2": {
		ID: "T-L4-CLANG-O2", Layer: "L4",
		Summary:           "Clang -O2 -fstrict-aliasing compile or test execution failed.",
		Rationale:         "Catches strict-aliasing and optimizer UB under Clang 20.",
		Hint:              "Eliminate UB and strict-aliasing violations.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "eliminating aliasing UB requires restructuring code with intent, not blind edits",
	},
	"T-L4-ASAN-UBSAN": {
		ID: "T-L4-ASAN-UBSAN", Layer: "L4",
		Summary:           "AddressSanitizer, LeakSanitizer, UBSan, or unsigned-integer-overflow tripped.",
		Rationale:         "Catches memory safety bugs, leaks, signed/unsigned overflow, and shift UB.",
		Hint:              "For intentional mod-2^32 wraparound or bit rotation, use t_wrap_add_u32 / t_wrap_sub_u32 / t_wrap_mul_u32 / t_rotl_u32 / t_rotr_u32 from tartarus.h.",
		Example:           "Bad:  a + b; /* wraps */\nGood: t_wrap_add_u32(a, b);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding whether overflow is intentional and which wrapper fits is a judgement",
	},
	"T-L4-MSAN": {
		ID: "T-L4-MSAN", Layer: "L4",
		Summary:           "MemorySanitizer detected a read of uninitialized memory.",
		Rationale:         "Reading uninitialized stack/heap memory is undefined behavior.",
		Hint:              "Deterministically initialize every local variable, struct, and array before reading.",
		Example:           "t_my_ctx_t ctx; t_secure_zero(&ctx, sizeof(ctx));",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "determining which fields need initialisation requires understanding the data flow",
	},
	"T-L4-TYSAN": {
		ID: "T-L4-TYSAN", Layer: "L4",
		Summary:           "TypeSanitizer detected a strict-aliasing violation.",
		Rationale:         "Accessing an object through an incompatible lvalue type is UB in C89.",
		Hint:              "Use unsigned char / t_u8 byte accesses or memcpy instead of punning pointers.",
		Example:           "Bad:  *((t_u32 *)u8_buf)\nGood: ((t_u32)u8_buf[0] << 24U) | ...",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing byte-wise access instead of punning changes the accessor design",
	},
	"T-L4-MUSL": {
		ID: "T-L4-MUSL", Layer: "L4",
		Summary:           "musl-gcc strict C89 compile or test execution failed.",
		Rationale:         "Verifies zero glibc-specific assumptions.",
		Hint:              "Remove any glibc-only headers or extensions and fix test failures.",
		Example:           "Use pure C89 headers (<stddef.h>, <limits.h>, <string.h>).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "removing glibc-only extensions requires portability decisions across C libraries",
	},
	"T-L4-TSAN": {
		ID: "T-L4-TSAN", Layer: "L4",
		Summary:           "ThreadSanitizer detected a data race or lock order violation.",
		Rationale:         "Concurrent slices must be 100% free of data races.",
		Hint:              "Protect all shared state accesses with t_mutex_lock / t_mutex_unlock.",
		Example:           "t_mutex_lock(&mtx); g_val++; t_mutex_unlock(&mtx);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "adding mutex protection requires designing the locking strategy deliberately",
	},
	"T-L4-WIN-LLP64": {
		ID: "T-L4-WIN-LLP64", Layer: "L4",
		Summary:           "Windows LLP64 (mingw-w64 / clang-msvc / clang-cl UCRT) check failed.",
		Rationale:         "On Windows x64, sizeof(long)==4 while sizeof(void*)==8; catches LLP64 truncation and MSVC issues.",
		Hint:              "Never cast pointers to long, and fix any MSVC/mingw-w64 conversion warnings.",
		Example:           "Bad:  (long)ptr\nGood: keep pointers as typed pointers or size_t",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "LLP64 fixes depend on Windows type-width reasoning across the codebase",
	},
	"T-L4-TIMEOUT": {
		ID: "T-L4-TIMEOUT", Layer: "L4",
		Summary:           "Layer 4 test binary timed out after TestRunTimeout.",
		Rationale:         "Tests must complete quickly and deterministically.",
		Hint:              "Reduce test iteration count or fix non-terminating loops.",
		Example:           "Keep unit tests bounded and fast.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reducing iteration counts or fixing livelock needs algorithmic judgement",
	},
	"T-L4-DIFF-DIVERGENCE": {
		ID: "T-L4-DIFF-DIVERGENCE", Layer: "L4",
		Summary:           "Cross-architecture Differential Execution trace or exit code diverged.",
		Rationale:         "Verified C89 slices must produce identical T_DIFF outputs across Linux, DOS, SPARC, and legacy oracles.",
		Hint:              "Eliminate host-endian, 16-bit vs 32-bit int width, or uninitialized-byte differences.",
		Example:           "Use t_u32 / t_i32 and explicit byte-order shifts.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reconciling cross-architecture divergence needs reasoning about integer widths",
	},
	"T-L4-COVERAGE-COMPILE": {
		ID: "T-L4-COVERAGE-COMPILE", Layer: "L4",
		Summary:           "Failed to compile slice with clang-20 coverage instrumentation.",
		Rationale:         "L4-coverage compiles with -fprofile-instr-generate -fcoverage-mapping.",
		Hint:              "Fix the reported Clang compile error.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the coverage Clang compile error must be diagnosed and fixed by hand",
	},
	"T-L4-COVERAGE-RUN": {
		ID: "T-L4-COVERAGE-RUN", Layer: "L4",
		Summary:           "Coverage-instrumented test binary exited non-zero.",
		Rationale:         "All unit tests must pass to record valid coverage profiles.",
		Hint:              "Fix failing test assertions.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "failing assertions must be diagnosed and corrected with real behavioural intent",
	},
	"T-L4-COVERAGE-PROFDATA": {
		ID: "T-L4-COVERAGE-PROFDATA", Layer: "L4",
		Summary:           "llvm-profdata-20 failed to merge .profraw coverage profile.",
		Rationale:         "Corrupt or missing profraw data prevents coverage measurement.",
		Hint:              "Ensure tests return cleanly from main() without calling _exit().",
		Example:           "Return 0 from main() in tests/*.c.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "removing _exit calls to flush profiles needs understanding of test control flow",
	},
	"T-L4-COVERAGE-EXPORT": {
		ID: "T-L4-COVERAGE-EXPORT", Layer: "L4",
		Summary:           "llvm-cov-20 failed to export coverage summary.",
		Rationale:         "Requires valid merged profdata and debug info.",
		Hint:              "Run 'tartarus doctor' to verify llvm-cov-20.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "llvm-cov export failure is a container toolchain availability problem",
	},
	"T-L4-COVERAGE-PARSE": {
		ID: "T-L4-COVERAGE-PARSE", Layer: "L4",
		Summary:           "Failed to parse JSON output from llvm-cov-20.",
		Rationale:         "L4-coverage expects llvm-cov export JSON format.",
		Hint:              "Verify llvm-cov-20 version in the container via 'tartarus doctor'.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "llvm-cov output version mismatch is an image tooling issue, not source",
	},
	"T-L4-COVERAGE-EMPTY": {
		ID: "T-L4-COVERAGE-EMPTY", Layer: "L4",
		Summary:           "llvm-cov reported zero functions or executable lines for slice production sources.",
		Rationale:         "Every slice must have real compiled production functions exercised by tests.",
		Hint:              "Ensure tartarus.json 'sources' lists real .c files called by tests.",
		Example:           "\"sources\": [\"my_slice.c\"]",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing which real sources the tests should call is a project decision",
	},
	"T-L4-COVERAGE-FN": {
		ID: "T-L4-COVERAGE-FN", Layer: "L4",
		Summary:           "Production function coverage is below the required 100.0%.",
		Rationale:         "Untested functions (including internal static helpers) harbor silent bugs.",
		Hint:              "Add test cases in tests/*.c exercising every uncovered function listed in the diagnostic.",
		Example:           "Add tests for error branches and helper paths until 100% of functions are hit.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "writing tests that reach every function requires designing meaningful cases",
	},
	"T-L4-COVERAGE-LINE": {
		ID: "T-L4-COVERAGE-LINE", Layer: "L4",
		Summary:           "Production line coverage is below the required 85.0%.",
		Rationale:         "High line coverage ensures error paths, edge cases, and branches are tested.",
		Hint:              "Add tests covering invalid arguments, boundary sizes, and error returns until >= 85.0%.",
		Example:           "Test NULL pointers, zero lengths, capacity limits, and overflow paths.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "boundary and error-path test cases must be authored from the behavioural contract",
	},

	// --- Layer 5: CBMC Formal Verification ---
	"T-L5-SETUP": {
		ID: "T-L5-SETUP", Layer: "L5",
		Summary:           "Failed to create temporary directory for CBMC.",
		Rationale:         "CBMC runs inside a temp directory.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "CBMC temp directory creation is a container prerequisite failure, not source",
	},
	"T-L5-CBMC": {
		ID: "T-L5-CBMC", Layer: "L5",
		Summary:           "CBMC formal verification found an assertion, bounds, pointer, or overflow counterexample.",
		Rationale:         "Proves absence of UB, OOB, null deref, and invariant violations across all symbolic inputs.",
		Hint:              "Inspect the failing CBMC property/line; tighten defensive checks or adjust cbmc_unwind if unwinding assertions failed.",
		Example:           "if (len > MAX_CAP) { return ERR_ARG; }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "interpreting a CBMC counterexample and tightening the property is a formal-design task",
	},
	"T-L5-CBMC-TIMEOUT": {
		ID: "T-L5-CBMC-TIMEOUT", Layer: "L5",
		Summary:           "CBMC symbolic execution timed out after FormalTimeout (30s).",
		Rationale:         "Symbolic loop-driving lengths or 3-level nested loops cause Symex/SAT explosion.",
		Hint:              "Keep loop-driving lengths concrete in formal_*.c (e.g. buf[8]), avoid 3-level nested loops, and use compositional harnesses for multi-dep slices.",
		Example:           "Bad:  t_u32 len = t_nondet_u32(); while (i < len) ...\nGood: t_u8 buf[8]; /* nondet bytes, concrete len=8 */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "making harness bounds concrete requires formal-modelling choices by the verifier",
	},

	// --- Doctor / Cleanup / Ratchet / Export ---
	"T-DOCTOR-SANDBOX": {
		ID: "T-DOCTOR-SANDBOX", Layer: "Doctor",
		Summary:           "Docker sandbox failed while running 'tartarus doctor'.",
		Rationale:         "Doctor verifies all toolchains inside the tartarus:dev container.",
		Hint:              "Ensure the Docker daemon is running. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image && tartarus doctor",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Docker daemon startup is a host-level operation the harness cannot perform",
	},
	"T-DOCTOR-TOOL": {
		ID: "T-DOCTOR-TOOL", Layer: "Doctor",
		Summary:           "Required toolchain binary failed its version/help check.",
		Rationale:         "All compilers, emulators, and analyzers must be present in tartarus:dev.",
		Hint:              "Re-run the command. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "installing or repairing a toolchain binary needs an image rebuild by a human",
	},
	"T-DOCTOR-TMP": {
		ID: "T-DOCTOR-TMP", Layer: "Doctor",
		Summary:           "Failed to create temporary probe directory in doctor.",
		Rationale:         "Doctor runs live probes in /tmp.",
		Hint:              "Verify container /tmp permissions.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "container /tmp permissions require host or daemon intervention, not code edits",
	},
	"T-DOCTOR-MISRA": {
		ID: "T-DOCTOR-MISRA", Layer: "Doctor",
		Summary:           "Cppcheck MISRA addon probe failed.",
		Rationale:         "Layer 1 relies on Cppcheck --addon=misra.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Cppcheck MISRA addon availability is fixed by the image, not by sources",
	},
	"T-DOCTOR-SANITIZER-COMPILE": {
		ID: "T-DOCTOR-SANITIZER-COMPILE", Layer: "Doctor",
		Summary:           "Live sanitizer probe failed to compile.",
		Rationale:         "Clang 20 sanitizer runtimes must be installed.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "sanitizer runtime headers come from the image; slice sources cannot supply them",
	},
	"T-DOCTOR-SANITIZER-RUNTIME": {
		ID: "T-DOCTOR-SANITIZER-RUNTIME", Layer: "Doctor",
		Summary:           "Live sanitizer probe did not catch the injected fault.",
		Rationale:         "Confirms ASan/LSan/MSan/TySan/TSan actively catch bugs on this host kernel.",
		Hint:              "Check Docker security flags (--cap-add=SYS_PTRACE) and kernel ASLR/ptrace settings.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "kernel ptrace and ASLR settings are host configuration only a human changes",
	},
	"T-DOCTOR-DOS-BUILD": {
		ID: "T-DOCTOR-DOS-BUILD", Layer: "Doctor",
		Summary:           "Open Watcom 16-bit DOS doctor probe failed to compile/link.",
		Rationale:         "Validates Open Watcom installation in /opt/watcom.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Open Watcom toolchain exists only in the image; source edits cannot install it",
	},
	"T-DOCTOR-DOS-IMG": {
		ID: "T-DOCTOR-DOS-IMG", Layer: "Doctor",
		Summary:           "FreeDOS boot image missing in container.",
		Rationale:         "Layer 2 boots /opt/tartarus/dos/freedos-boot.img.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "missing FreeDOS boot image is an image-baking concern, not a source edit",
	},
	"T-DOCTOR-DOS-RUN": {
		ID: "T-DOCTOR-DOS-RUN", Layer: "Doctor",
		Summary:           "FreeDOS QEMU probe failed to emit expected T_DIFF/exit.",
		Rationale:         "Validates headless FreeDOS COM1 serial output.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "QEMU emulation behaviour in the container is outside the project tree",
	},
	"T-DOCTOR-LEON3-ASM": {
		ID: "T-DOCTOR-LEON3-ASM", Layer: "Doctor",
		Summary:           "LEON3 crt0.S assembly probe failed.",
		Rationale:         "Validates SPARC V8 assembler.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "LEON3 startup assembly probe depends on the cross-toolchain and image, not slice code",
	},
	"T-DOCTOR-LEON3-BUILD": {
		ID: "T-DOCTOR-LEON3-BUILD", Layer: "Doctor",
		Summary:           "LEON3 unaligned-trap probe failed to compile/link.",
		Rationale:         "Validates bare-metal SPARC toolchain and linker script.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "SPARC cross-compiler availability is an image property no source change affects",
	},
	"T-DOCTOR-LEON3-TRAP": {
		ID: "T-DOCTOR-LEON3-TRAP", Layer: "Doctor",
		Summary:           "LEON3 QEMU probe did not catch the injected UNALIGNED_ACCESS trap.",
		Rationale:         "Confirms SPARC V8 hardware alignment traps are active.",
		Hint:              "Check arch/leon3/crt0.S. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "whether QEMU raises the trap depends on emulator settings and hardware modelling",
	},
	"T-DOCTOR-SPARC32-BUILD": {
		ID: "T-DOCTOR-SPARC32-BUILD", Layer: "Doctor",
		Summary:           "32-bit SPARC user-mode probe failed to compile.",
		Rationale:         "Validates 32-bit SPARC glibc cross-compilation.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "32-bit SPARC cross toolchain provisioning is an image concern, not a source concern",
	},
	"T-DOCTOR-SPARC32-RUN": {
		ID: "T-DOCTOR-SPARC32-RUN", Layer: "Doctor",
		Summary:           "qemu-sparc32plus user-mode probe failed.",
		Rationale:         "Validates 32-bit big-endian SPARC execution.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "qemu-sparc32plus user-mode emulation failures are environmental, not source defects",
	},
	"T-DOCTOR-CBMC": {
		ID: "T-DOCTOR-CBMC", Layer: "Doctor",
		Summary:           "CBMC live probe did not detect injected symbolic T_ASSERT failure.",
		Rationale:         "Confirms CBMC __CPROVER_assert integration works.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "image pull or sandbox environment issue; no repo file can repair it",
	},
	"T-DOCTOR-CSCAN": {
		ID: "T-DOCTOR-CSCAN", Layer: "Doctor",
		Summary:           "tartarus-cscan compat wrapper probe failed.",
		Rationale:         "Confirms /usr/local/bin/tartarus-cscan classifies foreign headers.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "compat wrapper probe depends on image contents, not on editable slice files",
	},
	"T-DOCTOR-CORE": {
		ID: "T-DOCTOR-CORE", Layer: "Doctor",
		Summary:           "Unified C89 tartarus-core binary probe failed.",
		Rationale:         "Confirms cscan, sha256, diff, and lock-verify inside /usr/local/bin/tartarus-core.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "container image or binary packaging problem beyond anything the sources control",
	},
	"T-DOCTOR-MSVC": {
		ID: "T-DOCTOR-MSVC", Layer: "Doctor",
		Summary:           "Optional host MSVC UCRT probe failed under clang-cl.",
		Rationale:         "Checks ~/.cache/tartarus/msvc-sdk when configured.",
		Hint:              "Re-run 'tartarus setup-msvc --accept-ms-eula' if SDK cache is incomplete.",
		Example:           "tartarus setup-msvc --accept-ms-eula",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "host SDK cache and EULA acceptance need human consent and host setup",
	},
	"T-IMAGE-OVER-BUDGET": {
		ID: "T-IMAGE-OVER-BUDGET", Layer: "Doctor",
		Summary:           "The image is larger than its budget: the 4.5 GB cap (plus the Wine lane's measured allowance) or the previous release's size plus recorded additions.",
		Rationale:         "Image size is paid on every pull and CI run. Q12 caps v0.4.0 at 4.5 GB and makes size shrink-only between releases except for measured, justified additions (Axiom 8).",
		Hint:              "record a measured, justified addition in docker/image-budget.json or remove content",
		Example:           "{\"cap_bytes\": 4500000000, \"release_bytes\": 3519517397, \"additions\": [{\"checkpoint\": \"12.8\", \"bytes\": 400000000, \"reason\": \"Wine\"}], \"wine_allowance_bytes\": 400000000}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "justifying measured image additions requires human review and a recorded rationale",
	},
	"T-IMAGE-BUDGET-FILE": {
		ID: "T-IMAGE-BUDGET-FILE", Layer: "Doctor",
		Summary:           "The image budget file (default docker/image-budget.json) is missing or is not valid JSON.",
		Rationale:         "The image report enforces cap_bytes, release_bytes, additions and wine_allowance_bytes from this file and never guesses a budget.",
		Hint:              "Run from the repo root or pass --budget-file <path>, and check the file parses as JSON.",
		Example:           "tartarus doctor --image tartarus:dev --image-report --budget-file docker/image-budget.json --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the budget file path and JSON content are repository-owner policy decisions",
	},
	"T-IMAGE-PULL": {
		ID: "T-IMAGE-PULL", Layer: "Docker",
		Summary:           "The Tartarus sandbox image is missing locally and could not be pulled.",
		Rationale:         "The CLI pulls the digest-pinned GHCR image on first use so users never build it (Q36); without it no gate can run.",
		Hint:              "Start the Docker daemon and get online (the ghcr.io package must be public, or run 'docker login ghcr.io'); for a local build run 'TARTARUS_IMAGE=tartarus:dev make image'.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image && TARTARUS_IMAGE=tartarus:dev tartarus doctor",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "registry authentication and network reachability are host and credential concerns",
	},
	"T-DOCKER-CLEANUP": {
		ID: "T-DOCKER-CLEANUP", Layer: "Docker",
		Summary:           "Failed to list or remove orphaned tartarus.ephemeral=true containers.",
		Rationale:         "Host safety relies on cleaning up any stray sandbox containers.",
		Hint:              "Ensure dockerd is reachable and run 'docker ps -a --filter label=tartarus.ephemeral=true'.",
		Example:           "tartarus cleanup --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "docker daemon and orphan-container hygiene live outside the project sources",
	},
	"T-RATCHET-INVALID": {
		ID: "T-RATCHET-INVALID", Layer: "Ratchet",
		Summary:           ".tartarus-ratchet.json is malformed or unreadable.",
		Rationale:         "Brownfield ratchet baselines must be valid JSON.",
		Hint:              "Restore .tartarus-ratchet.json or re-initialize after fixing debt below the recorded floor.",
		Example:           "tartarus ratchet status ./my_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "ratchet file repair depends on recorded floor history only a human knows",
	},
	"T-RATCHET-INFLATE-FORBIDDEN": {
		ID: "T-RATCHET-INFLATE-FORBIDDEN", Layer: "Ratchet",
		Summary:           "Ratchet baseline debt exceeds the monotonic floor in .tartarus-state.json.",
		Rationale:         "Ratchets are shrink-only; delete-and-reinit debt inflation is blocked.",
		Hint:              "Fix excess L1 debt below the historical floor before continuing.",
		Example:           "tartarus check ./my_slice --phase verify --fast",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reducing debt below the historical floor requires actual code remediation work",
	},
	"T-RATCHET-GREENFIELD-FORBIDDEN": {
		ID: "T-RATCHET-GREENFIELD-FORBIDDEN", Layer: "Ratchet",
		Summary:           "Ratchet commands apply only to brownfield slices.",
		Rationale:         "Greenfield slices must pass 100% of Layer 1 checks with zero debt.",
		Hint:              "Fix all Layer 1 diagnostics directly in greenfield mode.",
		Example:           "tartarus check ./my_slice --phase verify --fast",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "fixing Layer 1 diagnostics properly demands real code changes by a developer",
	},
	"T-RATCHET-MISSING": {
		ID: "T-RATCHET-MISSING", Layer: "Ratchet",
		Summary:           ".tartarus-ratchet.json does not exist yet.",
		Rationale:         "Run 'tartarus ratchet init <dir>' to record an initial brownfield L1 baseline.",
		Hint:              "Initialize the ratchet baseline with 'tartarus ratchet init <dir>'.",
		Example:           "tartarus ratchet init ./brownfield_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "initialising the ratchet baseline is an operator workflow step, not a code fix",
	},
	"T-RATCHET-ALREADY-EXISTS": {
		ID: "T-RATCHET-ALREADY-EXISTS", Layer: "Ratchet",
		Summary:           ".tartarus-ratchet.json already exists; re-initializing is forbidden.",
		Rationale:         "Prevents resetting a shrunk baseline back up.",
		Hint:              "Run 'tartarus ratchet status <dir>' or fix remaining L1 debt.",
		Example:           "tartarus ratchet status ./brownfield_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "ratchet state must be inspected and cleared through an operator judgement",
	},
	"T-RATCHET-WRITE": {
		ID: "T-RATCHET-WRITE", Layer: "Ratchet",
		Summary:           "Failed to write .tartarus-ratchet.json.",
		Rationale:         "Persists the shrink-only L1 debt baseline.",
		Hint:              "Check directory permissions.",
		Example:           "tartarus ratchet init ./brownfield_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "directory permission problems are filesystem state outside the source files",
	},
	"T-RATCHET-UNSAFE-BASELINE": {
		ID: "T-RATCHET-UNSAFE-BASELINE", Layer: "Ratchet",
		Summary:           "Non-ratchetable compiler, sanitizer, DOS, SPARC, diff, or CBMC failure cannot be baselined.",
		Rationale:         "Hard safety floor: only L1-tartarus-lint, L1-cppcheck-misra, and L1-clang-tidy debt may be ratcheted.",
		Hint:              "Fix all compiler, sanitizer, and hardware/formal failures before initializing a ratchet.",
		Example:           "tartarus check ./brownfield_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "non-ratchetable failures require real fixes before any baseline is recorded",
	},
	"T-RATCHET-HARD-FLOOR": {
		ID: "T-RATCHET-HARD-FLOOR", Layer: "Ratchet",
		Summary:           "A hard-floor gate (compiler, sanitizer, DOS, SPARC, diff, coverage, or CBMC) failed.",
		Rationale:         "Safety-critical gates are never suppressed by a brownfield ratchet.",
		Hint:              "Fix the non-ratchetable failure immediately.",
		Example:           "tartarus check ./brownfield_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "hard-floor failures need genuine defect fixes across compiler, sanitizer or hardware lanes",
	},
	"T-RATCHET-REGRESSION": {
		ID: "T-RATCHET-REGRESSION", Layer: "Ratchet",
		Summary:           "Layer 1 debt increased above the recorded shrink-only ratchet baseline.",
		Rationale:         "Brownfield debt may only stay flat or shrink.",
		Hint:              "Fix the newly introduced L1 diagnostic.",
		Example:           "tartarus ratchet status ./brownfield_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the newly introduced diagnostic must be understood and fixed by the author",
	},
	"T-EXPORT-MANIFEST": {
		ID: "T-EXPORT-MANIFEST", Layer: "Export",
		Summary:           "Cannot export slice: tartarus.json is missing or invalid.",
		Rationale:         "Export requires a valid Tartarus slice manifest.",
		Hint:              "Fix tartarus.json before running 'tartarus export'.",
		Example:           "tartarus export ./my_slice --out ./dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "tartarus.json content reflects the author's contract intent and must be authored",
	},
	"T-EXPORT-LOCK": {
		ID: "T-EXPORT-LOCK", Layer: "Export",
		Summary:           "Cannot export slice: .tartarus-lock.json is missing or has contract drift.",
		Rationale:         "Only contract-locked, verified slices can be exported with provenance banners.",
		Hint:              "Run 'tartarus check <dir> --phase contract && tartarus check <dir> --phase verify' first.",
		Example:           "tartarus check ./my_slice --phase verify && tartarus export ./my_slice --out ./dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the lock must be regenerated through the proper check phases by an operator",
	},
	"T-EXPORT-DEPS": {
		ID: "T-EXPORT-DEPS", Layer: "Export",
		Summary:           "Cannot export slice: one or more dependencies failed resolution or lock verification.",
		Rationale:         "Standalone amalgamation bundles transitive deps and pins their lock digests.",
		Hint:              "Lock and verify every dependency slice before exporting the parent.",
		Example:           "tartarus check ../dep --phase contract && tartarus export . --out ./dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "dependency slices must first be locked and verified in deliberate human sequence",
	},
	"T-EXPORT-ASM": {
		ID: "T-EXPORT-ASM", Layer: "Export",
		Summary:           "The slice or a dependency carries isolated assembly (.S/.asm), which export cannot emit yet.",
		Rationale:         "Export produces C files only; pasting assembly into them would ship code that does not compile (CP 3.4).",
		Hint:              "Vendor the slice directory as is, or export a slice without assembly.",
		Example:           "tartarus export ./t_asm  ->  T-EXPORT-ASM: t_asm",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "shipping assembly needs a per-arch build integration that export does not have yet",
	},
	"T-EXPORT-IO": {
		ID: "T-EXPORT-IO", Layer: "Export",
		Summary:           "I/O failure reading slice sources or writing exported artifacts.",
		Rationale:         "Exporter must read all slice/dep sources and write output files cleanly.",
		Hint:              "Verify source files exist and --out directory is writable.",
		Example:           "tartarus export ./my_slice --out /tmp/dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "source existence and output-directory writability are filesystem problems outside the tree",
	},
	"T-EXPORT-NO-COMPILER": {
		ID: "T-EXPORT-NO-COMPILER", Layer: "Export",
		Summary:           "No host C89 compiler (gcc/clang) found to standalone-verify exported files.",
		Rationale:         "tartarus export automatically compile-checks exported files unless --no-verify is passed.",
		Hint:              "Install gcc/clang on the host or pass '--no-verify' to skip standalone compile verification.",
		Example:           "tartarus export ./my_slice --out ./dist --no-verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "installing a host compiler is a machine provisioning step, not a code change",
	},
	"T-EXPORT-VERIFY": {
		ID: "T-EXPORT-VERIFY", Layer: "Export",
		Summary:           "Exported standalone files failed strict C89 (-std=c89 -pedantic-errors -Werror) or C++17 compile check.",
		Rationale:         "Guarantees consumers can drop exported files into C89 or C++17 builds with zero warnings.",
		Hint:              "Inspect the compiler error in the export verify log and ensure slice headers/sources are self-contained.",
		Example:           "gcc -std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 -c my_slice.c",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "making exported headers self-contained requires design choices about include structure",
	},
}

// LookupRule resolves a Tartarus rule ID (exact or dynamic family like T-MISRA-10.3 / T-CPPCHECK-*)
// to a complete RuleDoc with Summary, Rationale, Hint, and Example.
func LookupRule(ruleID string) (RuleDoc, bool) {
	id := strings.TrimSpace(ruleID)
	if id == "" {
		return RuleDoc{}, false
	}
	if doc, ok := ruleRegistry[id]; ok {
		return doc, true
	}
	upper := strings.ToUpper(id)
	if doc, ok := ruleRegistry[upper]; ok {
		return doc, true
	}

	// Dynamic MISRA rule IDs: T-MISRA-<X.Y>
	if strings.HasPrefix(upper, "T-MISRA-") {
		suffix := strings.TrimPrefix(upper, "T-MISRA-")
		if suffix == "" {
			return RuleDoc{}, false
		}
		// CP 2.8: output IDs carry MISRA C:2025 numbers; an older ID that
		// still carries an addon number (T-MISRA-11.7) resolves to its 2025 one.
		num := strings.ToLower(suffix)
		if strings.HasPrefix(upper, "T-MISRA-DIR-") {
			num = "Dir " + strings.TrimPrefix(upper, "T-MISRA-DIR-")
		} else if to, ok := legacyToC2025(num); ok {
			num = to
		}
		suffix = strings.TrimPrefix(misraOutputID(num), "T-MISRA-")
		desc := fmt.Sprintf("MISRA C:2025 %s violation.", num)
		hint := "Review C89 essential types, conversions, and control flow at this location."
		if tr, ok := cppcheckLegacyInputs[num]; ok {
			desc = tr.Desc
			hint = tr.Hint
		}
		return RuleDoc{
			ID:                "T-MISRA-" + suffix,
			Layer:             "L1",
			Summary:           desc,
			Rationale:         "Enforces strict C89 portability, essential-type safety, and predictable control flow.",
			Hint:              hint,
			Example:           "Run 'tartarus guide' for Top 5 Layer 1 / MISRA Gotchas.",
			FingerprintInputs: fpStd,
			FixKind:           FixKindNone,
			NoMechanicalFix:   "MISRA findings need a reviewed code change; the right rewrite depends on intent.",
		}, true
	}

	// Dynamic Cppcheck rule IDs: T-CPPCHECK-<id>
	if strings.HasPrefix(id, "T-CPPCHECK-") || strings.HasPrefix(upper, "T-CPPCHECK-") {
		rawID := strings.TrimPrefix(id, "T-CPPCHECK-")
		if rawID == id {
			rawID = strings.TrimPrefix(upper, "T-CPPCHECK-")
		}
		if rawID == "" {
			return RuleDoc{}, false
		}
		hint := cppcheckStyleHints[rawID]
		if hint == "" {
			hint = "Inspect the reported Cppcheck dataflow/null/scope finding and fix the underlying C89 code."
		}
		return RuleDoc{
			ID:                "T-CPPCHECK-" + rawID,
			Layer:             "L1",
			Summary:           fmt.Sprintf("Cppcheck static analysis finding (%s).", rawID),
			Rationale:         "Catches dead stores, scope leaks, uninitialized variables, and null-deref hazards.",
			Hint:              hint,
			Example:           "Move local declarations to inner { } blocks and check pointers before dereference.",
			FingerprintInputs: fpStd,
			FixKind:           FixKindNone,
			NoMechanicalFix:   "Cppcheck dataflow findings need the author to decide the intended behavior.",
		}, true
	}

	// Dynamic Clang-Tidy check IDs: T-CLANG-TIDY-<check>
	if strings.HasPrefix(upper, "T-CLANG-TIDY-") {
		base := ruleRegistry["T-CLANG-TIDY"]
		base.ID = id
		return base, true
	}

	// Dynamic compiler flag suffixes: T-GCC-*, T-CLANG-*, T-CLANG++-*
	if strings.HasPrefix(upper, "T-GCC-") {
		base := ruleRegistry["T-GCC"]
		base.ID = id
		return base, true
	}
	if strings.HasPrefix(upper, "T-CLANG-") || strings.HasPrefix(upper, "T-CLANG++-") {
		base := ruleRegistry["T-CLANG-ERROR"]
		base.ID = id
		return base, true
	}

	// Dynamic L4 compile suffix: T-L4-*-COMPILE
	if strings.HasSuffix(upper, "-COMPILE") {
		stem := strings.TrimSuffix(upper, "-COMPILE")
		if base, ok := ruleRegistry[stem]; ok {
			base.ID = upper
			base.Summary = fmt.Sprintf("%s compilation failed.", stem)
			return base, true
		}
	}

	return RuleDoc{}, false
}

// AllRules returns all statically registered RuleDocs sorted by ID.
func AllRules() []RuleDoc {
	out := make([]RuleDoc, 0, len(ruleRegistry))
	for _, doc := range ruleRegistry {
		out = append(out, doc)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// FormatRuleHuman renders a RuleDoc cleanly for terminal display.
func FormatRuleHuman(doc RuleDoc) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s [%s]\n", doc.ID, doc.Layer)
	fmt.Fprintf(&b, "  Summary:   %s\n", doc.Summary)
	fmt.Fprintf(&b, "  Rationale: %s\n", doc.Rationale)
	fmt.Fprintf(&b, "  Fix Hint:  %s\n", doc.Hint)
	if doc.FixKind != "" {
		fmt.Fprintf(&b, "  Fix kind:  %s\n", doc.FixKind)
	}
	if doc.NoMechanicalFix != "" {
		fmt.Fprintf(&b, "  No mechanical fix: %s\n", doc.NoMechanicalFix)
	}
	fmt.Fprintf(&b, "  Example:\n")
	for _, line := range strings.Split(doc.Example, "\n") {
		fmt.Fprintf(&b, "    %s\n", line)
	}
	return b.String()
}
