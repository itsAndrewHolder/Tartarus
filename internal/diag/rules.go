package diag

import (
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/cwe"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
	"slices"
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
	// FaultClass (CP 3.6, D18) is the rule's default fault class, from the
	// closed set in faultclass.go; gate sites override it from the run result.
	FaultClass string `json:"fault_class"`
	// CP 8.1 (D17, C23 QC, C++ users): MISRA C:2025 guidelines enforced by
	// this rule, its claim ("misra" or "tartarus"), its active language
	// dialects, and whether it is a harness-only selftest rule excluded from
	// release `explain --list`.
	Guidelines []string `json:"guidelines,omitempty"`
	Claim      string   `json:"claim"`
	Dialects   []string `json:"dialects"`
	Selftest   bool     `json:"selftest,omitempty"`
	// ReplacesDisapplied (CP 8.6) marks a Tartarus-own rule that replaces a
	// GRP-Disapplied MISRA guideline (e.g. T-L1-TAGGED-UNION replacing 19.2),
	// so ApplyComplianceSeverity keeps its error severity instead of downgrading
	// it through the replaced guideline's Disapplied/Advisory category.
	ReplacesDisapplied bool `json:"replaces_disapplied,omitempty"`
	// GuidelineDialects (CP 8.15) are the dialects on which the rule's
	// Guidelines claim holds: MISRA C:2025 stops at C17, so the list never
	// holds c23 or C++ and is a subset of Dialects. A misra-claim rule's are
	// its Dialects; a tartarus-claim rule that carries Guidelines states them
	// itself (its own policy may run on more dialects than the claim covers).
	GuidelineDialects []string `json:"guideline_dialects,omitempty"`
	// OwnSeverity (CP 8.15) marks a tartarus-claim rule whose policy is
	// stricter than the MISRA guideline it also meets (T-L1-NO-FN-MACRO bans
	// every function-like macro; Dir 4.9 is Advisory): ApplyComplianceSeverity
	// keeps the rule's own severity instead of the guideline's category.
	OwnSeverity bool `json:"own_severity,omitempty"`
	// CWE (CP 8.17, D17) is every CWE id the rule is tagged with, from two
	// sources kept apart in CWEMisra and CWETartarus: MISRA C:2025 Addendum
	// 5's ids for each guideline the rule fully enforces, and Tartarus's own
	// claims, each proven by a fixture (docs/cwe/tartarus-cwe.json). Filled by
	// LookupRule and AllRules, never in the registry literal.
	CWE         []string    `json:"cwe"`
	CWEMisra    []string    `json:"cwe_misra"`
	CWETartarus []cwe.Claim `json:"cwe_tartarus"`
}

// Rule claim values (CP 8.1): "misra" covers MISRA C:2025 guidelines (C89..C17
// only, never C23 or C++); "tartarus" covers Tartarus-owned rules.
const (
	ClaimMisra    = "misra"
	ClaimTartarus = "tartarus"
)

var (
	dialectsMisraC    = []string{"c89", "c99", "c11", "c17"}
	dialectsAllCAndCx = []string{"c89", "c99", "c11", "c17", "c23", "cxx17", "cxx20", "cxx23"}
	validDialects     = map[string]bool{
		"c89": true, "c99": true, "c11": true, "c17": true, "c23": true,
		"cxx17": true, "cxx20": true, "cxx23": true,
	}
)

// CheckDialectTag (CP 8.1) verifies that a RuleDoc carries a valid claim and
// non-empty dialect list, and that a "misra" claim never lists c23 or C++.
func CheckDialectTag(doc RuleDoc) error {
	if doc.ID == "" {
		return fmt.Errorf("rule without ID")
	}
	switch doc.Claim {
	case ClaimMisra, ClaimTartarus:
	default:
		return fmt.Errorf("%s: invalid or missing claim %q", doc.ID, doc.Claim)
	}
	if len(doc.Dialects) == 0 {
		return fmt.Errorf("%s: empty dialect list", doc.ID)
	}
	for _, d := range doc.Dialects {
		if !validDialects[d] {
			return fmt.Errorf("%s: unknown dialect %q", doc.ID, d)
		}
		if doc.Claim == ClaimMisra && (d == "c23" || strings.HasPrefix(d, "cxx")) {
			return fmt.Errorf("%s: misra-claim rule must not list dialect %q", doc.ID, d)
		}
	}
	if len(doc.Guidelines) > 0 {
		if len(doc.GuidelineDialects) == 0 {
			return fmt.Errorf("%s: carries guidelines %v but records no guideline dialects", doc.ID, doc.Guidelines)
		}
		for _, d := range doc.GuidelineDialects {
			if !slices.Contains(dialectsMisraC, d) {
				return fmt.Errorf("%s: guideline dialect %q is outside MISRA C:2025 (c89..c17)", doc.ID, d)
			}
			if !slices.Contains(doc.Dialects, d) {
				return fmt.Errorf("%s: guideline dialect %q is not one of the rule's dialects", doc.ID, d)
			}
		}
	} else if len(doc.GuidelineDialects) > 0 {
		return fmt.Errorf("%s: guideline dialects without guidelines", doc.ID)
	}
	if doc.OwnSeverity && (doc.Claim != ClaimTartarus || len(doc.Guidelines) == 0) {
		return fmt.Errorf("%s: own severity is for a tartarus-claim rule that also carries guidelines", doc.ID)
	}
	return nil
}

func init() {
	for id, doc := range ruleRegistry {
		// CP 8.15: a misra-claim rule's guideline claim holds on its dialects.
		if doc.Claim == ClaimMisra && len(doc.Guidelines) > 0 && len(doc.GuidelineDialects) == 0 {
			doc.GuidelineDialects = slices.Clone(doc.Dialects)
			ruleRegistry[id] = doc
		}
		// Native M8 MISRA rules (T-M25-*) must declare Claim and Dialects
		// explicitly in ruleRegistry so omissions fail TestEveryRuleHasDialectTag.
		if strings.HasPrefix(id, "T-M25-") {
			continue
		}
		if doc.Claim == "" {
			if strings.HasPrefix(id, "T-MISRA-") {
				doc.Claim = ClaimMisra
			} else {
				doc.Claim = ClaimTartarus
			}
		}
		if len(doc.Dialects) == 0 {
			if doc.Claim == ClaimMisra {
				doc.Dialects = dialectsMisraC
			} else {
				doc.Dialects = dialectsAllCAndCx
			}
		}
		if len(doc.Guidelines) == 0 && strings.HasPrefix(id, "T-MISRA-") {
			g := strings.TrimPrefix(id, "T-MISRA-")
			if strings.HasPrefix(g, "DIR-") {
				g = "Dir " + strings.TrimPrefix(g, "DIR-")
			}
			doc.Guidelines = []string{g}
		}
		if doc.Claim == ClaimMisra && len(doc.Guidelines) > 0 && len(doc.GuidelineDialects) == 0 {
			doc.GuidelineDialects = slices.Clone(doc.Dialects)
		}
		ruleRegistry[id] = doc
	}
}

// Fix kinds (RuleDoc.FixKind). "machine" needs a working producer and a test
// (only T-L1-PROVENANCE-STAMP, CP 1.5); "suggested" is a fix an agent should
// review; "none" requires a NoMechanicalFix reason.
const (
	FixKindMachine   = "machine"
	FixKindSuggested = "suggested"
	FixKindNone      = "none"
)

// fpStd is the fingerprint default input set: computeFingerprint
// hashes rule_id|gate|file|normalized message (no line or column).
var fpStd = []string{"rule", "gate", "file", "message"}

// RecursionHint is the T-L1-NO-RECURSION fix hint (CP 7.7, Q22). tartarus-lint
// emits the same text (checks_ast.cpp), so a diagnostic and `tartarus explain`
// agree; TestRecursionHintNamesVec pins both. The hint is not a fingerprint
// input, so changing it moves no fingerprint.
const RecursionHint = "Replace the recursion with an explicit worklist on t_vec (core/t_vec): put the locals of one call in a frame struct, " +
	"generate a vec instance for it (tartarus gen container --kind vec --type <frame_t> --type-header <file.h>), " +
	"then loop while the worklist is not empty: pop a frame, and to descend push that frame back with its next step before pushing the child " +
	"(see the worklist comment in the generated t_vec.h). A full worklist returns FULL instead of overflowing the stack."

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
		ID:         "T-L0-MANIFEST",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "tartarus.json manifest is missing or fails schema/path validation.",
		Rationale:         "Every Tartarus slice declares its environment, concurrency, memory policy, header, sources, and tests upfront.",
		Hint:              "Fix tartarus.json fields and relative file paths (run 'tartarus init' for a valid template).",
		Example:           "Bad:  \"header\": \"/abs/path.h\"\nGood: \"header\": \"my_slice.h\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "manifest fields encode project intent and cannot be guessed mechanically",
	},
	"T-L0-DEVIATION-FORBIDDEN": {
		ID:         "T-L0-DEVIATION-FORBIDDEN",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "A Tier 0 slice records a deviation or permit (a deviations/ directory or a deviation/permit key in tartarus.json).",
		Rationale:         "Tier 0 is zero-deviation (Q39, Axiom 11): there is no way to record a deviation; findings are fixed or stay visible.",
		Hint:              "Remove the deviations/ directory or the deviation/permit key and fix the findings it covered.",
		Example:           "Bad:  \"deviations\": [{\"guideline\": \"15.1\"}]\nGood: no deviation key; the code meets the guideline",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the findings a deviation covered need real code fixes",
	},
	"T-L0-CLEANROOM-SPEC": {
		ID:         "T-L0-CLEANROOM-SPEC",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Clean-room behavioural specification violates the code-free format or embeds upstream internal identifiers.",
		Rationale:         "Rev 8.2 Q2: Team A specs must describe observable behaviour and black-box vectors only, never C code, preprocessor directives, or coined upstream symbols.",
		Hint:              "Include all five required H2 sections (Purpose, Public Contract & Invariants, Edge Cases & Error Semantics, Black-Box Test Vectors, Out-of-Scope / Upstream Gaps) and remove all C code blocks, preprocessor directives, and upstream internal identifiers.",
		Example:           "Bad:  ```c\\nstruct ref_parser { int parentidx; };\\n```\nGood: Prose contract describing parser state invariants and black-box vectors",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "rewriting a behavioural specification without upstream code requires spec-role judgment",
	},
	"T-L0-CLEANROOM-SIMILARITY": {
		ID:         "T-L0-CLEANROOM-SIMILARITY",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Clean-room slice exceeds the winnowed token or non-generic identifier similarity threshold against upstream.",
		Rationale:         "Rev 8.2 Q4: Tier 0 clean-room slices must be independently implemented from a code-free spec, never copied or translated from upstream source.",
		Hint:              "Reimplement the slice in a clean implementer session from a code-free behavioural spec with upstream clones outside ~/Work.",
		Example:           "Run: tartarus audit <slice> --clean-room --upstream ~/Reference/<proj>",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "clean-room provenance cannot be repaired mechanically; independent reimplementation is required",
	},
	"T-L0-CLEANROOM-EVIDENCE": {
		ID:         "T-L0-CLEANROOM-EVIDENCE",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Clean-room claim lacks a valid locked clean_room manifest entry, JSON evidence log, or workspace visibility separation.",
		Rationale:         "Rev 8.2 Q1/Q3/Q5: no slice, README, or manifest may claim clean-room without a locked spec, valid JSON evidence log, visibility attestation, and >= 1.00x upstream acceptance.",
		Hint:              "Declare clean_room in tartarus.json (schema_version 2), record the passing JSON evidence log, and keep upstream clones outside ~/Work.",
		Example:           "\"clean_room\": {\"spec\": \"docs/specs/x.md\", \"upstream\": {...}, \"evidence_log\": \"docs/cleanroom/x.json\"}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "clean-room session attestation and benchmark evidence must come from real clean-room runs",
	},
	"T-L0-STATE": {
		ID:         "T-L0-STATE",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           ".tartarus-state.json is unreadable or corrupt.",
		Rationale:         "Retry counts, amendment history, and monotonic ratchet floors are tracked deterministically in .tartarus-state.json.",
		Hint:              "Inspect .tartarus-state.json for valid JSON or remove it if uninitialized.",
		Example:           "Bad:  {corrupt\nGood: {\"attempts\": 0, \"amendments\": []}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "state-file corruption must be assessed by an operator before any deletion",
	},
	"T-L0-DEPS": {
		ID:         "T-L0-DEPS",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "One or more declared slice dependencies in tartarus.json 'deps' could not be resolved.",
		Rationale:         "Composed slices must reference valid non-quarantine Tartarus slice directories with unique C identifier names.",
		Hint:              "Ensure every entry in 'deps' is a relative path to a valid Tartarus slice directory.",
		Example:           "\"deps\": [\"../t_json\", \"../t_sha256\"]",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding the correct relative dependency paths is a project structure decision",
	},
	"T-L0-DEP-CYCLE": {
		ID:         "T-L0-DEP-CYCLE",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Circular dependency detected in tartarus.json 'deps'.",
		Rationale:         "Tartarus dependency graphs must be strict DAGs so topological linking and lock hashing terminate.",
		Hint:              "Break the dependency cycle so dependencies form a directed acyclic graph.",
		Example:           "Bad: A -> B -> A\nGood: A -> B -> C",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "breaking a dependency cycle requires architectural restructuring chosen by the designer",
	},
	"T-L0-VERSION-SKEW": {
		ID:         "T-L0-VERSION-SKEW",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "The slice's tartarus_version (major.minor) differs from this Tartarus CLI.",
		Rationale:         "D15: a contract is judged only by the release it targets. An older slice is migrated mechanically and honestly by `tartarus upgrade` (manifest, stamps and lock re-pin, locked files changed only by the stamp line, no amendment spent); a newer slice needs a newer CLI. Checked on the host before anything reaches the sandbox.",
		Hint:              "Run 'tartarus upgrade <dir> --to <version>' (dry run first, then --apply), or install the release a newer slice targets.",
		Example:           "slice ringbuf targets Tartarus 0.2.0, older than this CLI (0.4.0)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the upgrade is mechanical but must be run deliberately, dry run first",
	},
	"T-L0-TIER-CONTAGION": {
		ID:         "T-L0-TIER-CONTAGION",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "A slice depends on a slice of a less portable tier, or a non-quarantine slice depends on quarantine code.",
		Rationale:         "D2 lock 4: portability cannot leak in through a dependency. Ladder (lower is more portable): portable 0 < c89_lp64 1 < c99/c11/c17/c23_strict 2 < gnu99/gnu11/gnu17_linux, gnu11_kernel 3 < cxx17/20/23_strict 4 < gnu++17/20/23_linux 5; every edge must point to an equal or lower rung, so a C slice never depends on C++. Q10: only foreign_quarantine shells (and, from M4, adopted-mode slices) may depend on quarantine code. There is no override.",
		Hint:              "Raise the dependent's compliance tier honestly (with a compliance_reason), or move the needed code behind a portable interface in a slice of the dependent's tier or lower.",
		Example:           "slice \"app\" (portable) depends on slice \"fast\" (c99_strict): a dependency may not be less portable than its dependent (rank 2 > 0)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "raising a tier or restructuring the dependency graph is a design decision",
	},
	"T-L0-MEMORY-POLICY": {
		ID:         "T-L0-MEMORY-POLICY",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "A no_alloc slice depends on a static or paged slice.",
		Rationale:         "CP 7.1 (Q39): memory declares the storage policy. no_alloc promises fixed arrays only, no containers; static admits typed static-capacity containers and t_arena over caller-supplied storage; paged adds page spaces that may spill on hosted lanes. A no_alloc slice that depends on a static or paged slice would hide containers behind its own claim. Adopted projects make no storage claim. There is no override.",
		Hint:              "Declare the dependent's memory as static or paged (it uses containers through the dependency), or depend on a no_alloc slice instead (compliant-mechanism catalogue mech-static-containers).",
		Example:           "slice \"app\" (memory no_alloc) depends on slice \"vec\" (memory static): a no_alloc slice may not depend on a static slice, which would hide containers",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing a storage policy is a design decision",
	},
	"T-L0-DEP-UNLOCKED": {
		ID:         "T-L0-DEP-UNLOCKED",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "A declared dependency slice does not have a .tartarus-lock.json contract lock.",
		Rationale:         "Parent slices pin exact dependency lock_digests to prevent silent contract drift across composed modules.",
		Hint:              "Run 'tartarus check <dep_dir> --phase contract' on each dependency before locking or verifying the parent.",
		Example:           "tartarus check ../t_json --phase contract && tartarus check . --phase contract",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the dependency must be locked first, an ordered human workflow step",
	},
	"T-L0-DEP-DRIFT": {
		ID:         "T-L0-DEP-DRIFT",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "A dependency's .tartarus-lock.json changed or no longer matches the parent's pinned dep_locks.",
		Rationale:         "Changes to a dependency's contract require explicit parent re-locking or amendment.",
		Hint:              "Verify the dependency slice and run 'tartarus amend <parent_dir> --reason \"...\"' to re-pin dep_locks.",
		Example:           "tartarus check ../t_sha256 --phase verify && tartarus amend . --reason \"Update t_sha256 dep lock\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "re-pinning dependency locks demands a human reason and correct verification ordering",
	},
	"T-L0-LOCK": {
		ID:         "T-L0-LOCK",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Failed to compute or write .tartarus-lock.json.",
		Rationale:         "Layer 0 freezes SHA-256 digests of manifest, header, tests, formal harnesses, and dep locks.",
		Hint:              "Ensure all files listed in tartarus.json exist and the slice directory is writable.",
		Example:           "tartarus check ./my_slice --phase contract --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "lock computation depends on files that only the author can create correctly",
	},
	"T-L0-CONTRACT-DRIFT": {
		ID:         "T-L0-CONTRACT-DRIFT",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Locked contract files (tartarus.json, header, tests, or formal harnesses) were modified after locking.",
		Rationale:         "Prevents agents from weakening tests or specs during implementation retries.",
		Hint:              "Restore the locked contract files or run 'tartarus amend <dir> --reason \"...\"' if a contract change is genuinely needed.",
		Example:           "tartarus amend ./my_slice --reason \"Add boundary test case\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding whether drift is intended needs a human contract amendment decision",
	},
	"T-L0-REVIEW-DRIFT": {
		ID:         "T-L0-REVIEW-DRIFT",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "The locked review attestation (.tartarus-review.json) changed after the contract lock.",
		Rationale:         "Non-mechanical directives are met by recorded review evidence; the lock pins the attestation bytes so evidence cannot be rewritten to match new code after the fact.",
		Hint:              "Restore the locked .tartarus-review.json, or re-review the slice and run 'tartarus amend <dir> --reason \"...\"' if the attestation genuinely changed.",
		Example:           "tartarus review ./my_slice --directive 4.1 --evidence \"bounded loops; failures path-tested\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "only the reviewer who signed the attestation can say whether the new evidence is truthful",
	},
	"T-REVIEW-STALE": {
		ID:         "T-REVIEW-STALE",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "A review attestation's covers hashes no longer match the slice's manifest, header, or sources.",
		Rationale:         "Review evidence is bound to the exact code it was written against; stale covers mean the directive is unproven for the current sources.",
		Hint:              "Re-run 'tartarus review <dir> --directive <id> --evidence \"...\"' after reading the changed code.",
		Example:           "tartarus review ./my_slice --directive 4.2 --evidence \"no inline assembly; see src/mul.c\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "restating the evidence requires re-reviewing the changed code, which a tool cannot do",
	},
	"T-L0-CORE-LOCK-VERIFY": {
		ID:         "T-L0-CORE-LOCK-VERIFY",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Native C89 tartarus-core lock-verify detected structural or digest corruption in .tartarus-lock.json.",
		Rationale:         "Dogfooded C89 t_lock independently cross-checks .tartarus-lock.json schema and SHA-256 lock_digest.",
		Hint:              "Re-lock the contract with 'tartarus check --phase contract' or 'tartarus amend'.",
		Example:           "tartarus check ./my_slice --phase contract --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "re-locking corrupted digests requires operator authorisation and a stated reason",
	},
	"T-L0-CIRCUIT-BREAKER": {
		ID:         "T-L0-CIRCUIT-BREAKER",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Retry or amendment budget exhausted (abort_and_escalate).",
		Rationale:         "Stops infinite blind retry loops and forces architectural review.",
		Hint:              "Stop retrying unchanged code: the message lists the findings that repeated since an earlier attempt. Fix their root cause, or escalate to a human/planner.",
		Example:           "Default budgets: max_retries=10, max_amendments=3",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "repeated findings signal a design problem needing escalation to a human planner",
	},
	"T-L0-SANDBOX": {
		ID:         "T-L0-SANDBOX",
		FaultClass: FaultInfrastructure, Layer: "L0",
		Summary:           "Docker sandbox invocation failed before verification could complete.",
		Rationale:         "All verification gates execute inside an isolated, resource-capped Docker container.",
		Hint:              "Ensure dockerd is running, then run 'tartarus doctor'. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "dockerd availability and image pulling are host operations outside the repository",
	},
	"T-L0-RATCHET-FORBIDDEN": {
		ID:         "T-L0-RATCHET-FORBIDDEN",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           ".tartarus-ratchet.json is forbidden on greenfield slices.",
		Rationale:         "Shrink-only L1 ratchets exist solely for incremental brownfield adoption; greenfield code must be 100% clean.",
		Hint:              "Delete .tartarus-ratchet.json and resolve all Layer 1 diagnostics.",
		Example:           "rm -f ./my_slice/.tartarus-ratchet.json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "clearing all Layer 1 debt requires real code improvements chosen by a developer",
	},
	"T-L0-HEADER-C89": {
		ID:         "T-L0-HEADER-C89",
		FaultClass: FaultCompile, Layer: "L0",
		Summary:           "Slice header failed compilation under the slice's C standard.",
		Rationale:         "Every Tartarus slice header must compile cleanly under the slice's declared C standard (C89 at Tier 0/1; C99/C11/C17/C23/GNU at higher tiers).",
		Hint:              "Fix header syntax not permitted by the slice's C standard (e.g., at Tier 0 remove // comments, <stdint.h>, inline, or trailing commas).",
		Example:           "Tier 0 Bad:  // comment\nTier 0 Good: /* comment */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "rewriting constructs into the slice's C standard changes authoring style and intent",
	},
	"T-L0-HEADER-POLYGLOT": {
		ID:         "T-L0-HEADER-POLYGLOT",
		FaultClass: FaultCompile, Layer: "L0",
		Summary:           "Slice header carries extern \"C\" (Tier 0) or failed C++17 compilation through the generated <slice>.hpp.",
		Rationale:         "Tier 0 headers stay preprocessor-free (Q44): C++ callers include the export-generated <slice>.hpp, which owns the extern \"C\" linkage (higher tiers skip the C++ probe).",
		Hint:              "Delete the #ifdef __cplusplus extern \"C\" block from the Tier 0 header, avoid C++ keywords (class, new, template), and include the generated <slice>.hpp from C++.",
		Example:           "/* C++ consumer */\n#include \"ringbuf.hpp\" /* generated by tartarus export; carries extern \"C\" */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deleting the guard block is mechanical, but C++ callers must switch to the generated .hpp by hand",
	},
	"T-L0-COMPILE": {
		ID:         "T-L0-COMPILE",
		FaultClass: FaultCompile, Layer: "L0",
		Summary:           "Contract phase failed to compile slice sources + tests.",
		Rationale:         "Tests and stubs must compile cleanly against the locked header before red-phase verification.",
		Hint:              "Fix syntax or signature mismatches between header, stub .c, and test .c.",
		Example:           "tartarus check ./my_slice --phase contract --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reconciling header, stub and test signatures is an authoring decision",
	},
	"T-L0-RED-PHASE-FAIL": {
		ID:         "T-L0-RED-PHASE-FAIL",
		FaultClass: FaultTestFailure, Layer: "L0",
		Summary:           "Tests exited 0 against the unimplemented stub (vacuous tests).",
		Rationale:         "Greenfield TDD requires proving tests actually fail before implementation.",
		Hint:              "Add real t_assert checks in tests/*.c that fail against the stub return values.",
		Example:           "t_assert(my_slice_ready(1U) == T_TRUE); /* stub returns T_FALSE */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "writing assertions that fail against the stub is a human authoring task",
	},
	"T-L0-RED-PHASE-TIMEOUT": {
		ID:         "T-L0-RED-PHASE-TIMEOUT",
		FaultClass: FaultTimeout, Layer: "L0",
		Summary:           "Stub test binary timed out during Layer 0 red-phase.",
		Rationale:         "Stubs must return deterministic error codes immediately.",
		Hint:              "Remove any infinite loops from the stub or test harness.",
		Example:           "t_i32 my_fn(void) { return -1; }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "removing non-terminating stub loops needs understanding of the intended algorithm",
	},
	"T-L0-ORACLE-COMPILE": {
		ID:         "T-L0-ORACLE-COMPILE",
		FaultClass: FaultCompile, Layer: "L0",
		Summary:           "Brownfield legacy_oracle sources failed to compile.",
		Rationale:         "Brownfield characterization locks baseline behavior from the original legacy code.",
		Hint:              "Check legacy_oracle.dialect, sources, include_dirs, and cflags in tartarus.json.",
		Example:           "\"legacy_oracle\": {\"dialect\": \"gnu11\", \"sources\": [\"legacy/old.c\"]}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "legacy oracle dialect, sources and cflags are owner-supplied build knowledge",
	},
	"T-L0-ORACLE-FAIL": {
		ID:         "T-L0-ORACLE-FAIL",
		FaultClass: FaultTestFailure, Layer: "L0",
		Summary:           "Brownfield legacy_oracle test run failed or timed out.",
		Rationale:         "Characterization tests must pass against the legacy oracle before locking T_DIFF traces.",
		Hint:              "Fix characterization tests so they pass on the legacy oracle.",
		Example:           "t_emit_u32(\"crc\", legacy_crc(buf, 4U));",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "characterisation tests must be authored to match the legacy oracle behaviour",
	},
	"T-L0-EXEC-ORACLE-DIFF": {
		ID:         "T-L0-EXEC-ORACLE-DIFF",
		FaultClass: FaultTestFailure, Layer: "L0",
		Summary:           "Candidate executable output or exit status differed from the reference executable on a locked exec_oracle corpus case.",
		Rationale:         "An exec_oracle compares the candidate and reference executables across every locked corpus case (argv, stdin, input files) by normalized stdout, stderr, and exit status so whole-program ports match reference behaviour.",
		Hint:              "Inspect the reported case name and first differing line, then fix the candidate executable so its normalized stdout, stderr, and exit status match the reference.",
		Example:           "\"exec_oracle\": {\"reference_cmd\": \"./ref\", \"candidate_cmd\": \"./cand\", \"corpus_dir\": \"corpus\", \"normalize\": [\"strip_ansi\", \"mask_paths\"]}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reconciling executable output or exit-status differences against a reference oracle requires fixing the candidate implementation",
	},
	"T-L0-EXEC-ORACLE-RUN": {
		ID:         "T-L0-EXEC-ORACLE-RUN",
		FaultClass: FaultInfrastructure, Layer: "L0",
		Summary:           "An exec_oracle corpus case could not be prepared or one of the commands failed to start or timed out in the sandbox.",
		Rationale:         "Both reference_cmd and candidate_cmd must execute cleanly inside the sandbox within the per-case timeout over a valid corpus tree.",
		Hint:              "Verify exec_oracle.reference_cmd, candidate_cmd, and corpus_dir/<case>/args run cleanly inside the Tartarus sandbox without timing out.",
		Example:           "Ensure each corpus case directory contains a regular args file and both commands finish within the sandbox timeout",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "repairing a broken exec_oracle command, timeout, or corpus layout requires inspecting the manifest and sandbox execution environment",
	},
	"T-L0-BASELINE-TEST-FAIL": {
		ID:         "T-L0-BASELINE-TEST-FAIL",
		FaultClass: FaultTestFailure, Layer: "L0",
		Summary:           "Brownfield baseline tests failed during contract locking.",
		Rationale:         "In-place brownfield hardening requires a passing baseline before locking.",
		Hint:              "Ensure existing tests pass before running 'tartarus check --phase contract'.",
		Example:           "tartarus check ./brownfield_slice --phase contract --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "pre-existing test failures require domain judgement before any contract locking",
	},
	"T-L0-AMEND-READ": {
		ID:         "T-L0-AMEND-READ",
		FaultClass: FaultInfrastructure, Layer: "L0",
		Summary:           "Could not read an amended test file during 'tartarus amend'.",
		Rationale:         "All test files listed in tartarus.json must be readable.",
		Hint:              "Verify all paths in tartarus.json 'tests' exist.",
		Example:           "\"tests\": [\"test_my_slice.c\"]",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "missing amended test files must be supplied by the contract owner",
	},
	"T-L0-AMEND-VACUOUS": {
		ID:         "T-L0-AMEND-VACUOUS",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Amended test file lacks t_assert or non-zero failure return paths.",
		Rationale:         "Zero-clobber amend checks that tests remain non-vacuous without wiping existing .c code.",
		Hint:              "Include real t_assert(...) checks or non-zero failure return paths in the test file.",
		Example:           "t_assert(fn(0U) == T_TRUE);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "only a human can author meaningful assertions describing expected behaviour",
	},
	"T-AMEND-L1-FIRST": {
		ID:         "T-AMEND-L1-FIRST",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "tartarus amend refused: the slice's Layer 1 gates have no passing result in the gate cache for its current bytes.",
		Rationale:         "CP 8.21d: an amendment re-locks the contract, so every L1 gate must have passed on the exact bytes being locked first; amending before the lint (CP 8.21b) cost a second amendment when the lint then failed. The key is the full verify's layer1 entry, which check --fast also stores, even on a drifted contract.",
		Hint:              "Run `tartarus check <dir> --phase verify --fast` after the last edit (a re-recorded review included), fix what it finds, then amend. There is no override: the order is the fix.",
		Example:           "tartarus amend core/t_os: no passing Layer 1 result for the current bytes",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the fix is to run the Layer 1 gates and act on their findings",
	},
	"T-AMEND-REVIEW-STALE": {
		ID:         "T-AMEND-REVIEW-STALE",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "tartarus amend refused: a recorded review attestation (.tartarus-review.json) is stale against the manifest or sources.",
		Rationale:         "CP 8.21d: the lock pins the review record, and the record pins the manifest hash and source hashes, so amending over a stale record locks evidence for code it never covered. CP 8.21b amended before re-recording the review and needed another amendment. The order is: cap, review, then amend.",
		Hint:              "Re-record each named directive with `tartarus review <dir> --directive <id> --evidence ...` (after any cap change), run check --fast, then amend.",
		Example:           "tartarus amend core/t_os: review attestation for Dir 4.2 is stale against the manifest or sources",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "re-recording a review is a reviewer's attestation, not a mechanical edit",
	},
	"T-L0-AMEND-TIMEOUT": {
		ID:         "T-L0-AMEND-TIMEOUT",
		FaultClass: FaultTimeout, Layer: "L0",
		Summary:           "Amended test binary timed out during 'tartarus amend'.",
		Rationale:         "Tests must terminate within TestRunTimeout.",
		Hint:              "Ensure bounded execution in all test cases.",
		Example:           "for (i = 0U; i < 16U; ++i) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "making test cases terminate needs author knowledge of the intended workload",
	},
	"T-L0-INTERNAL": {
		ID:         "T-L0-INTERNAL",
		FaultClass: FaultInfrastructure, Layer: "L0",
		Summary:           "Internal sandbox setup error during Layer 0 execution.",
		Rationale:         "Temp directory creation inside the container failed.",
		Hint:              "Check container /tmp permissions and disk space.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "sandbox setup failure is an environment fault with no editable source location",
	},
	"T-L0-COMPDB": {
		ID:         "T-L0-COMPDB",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "compile_commands.json is unreadable, empty, or malformed.",
		Rationale:         "tartarus triage --compdb requires a valid Clang JSON Compilation Database array with at least one C/C++ translation unit and well-formed compiler command or arguments.",
		Hint:              "Regenerate compile_commands.json (e.g. via cmake -DCMAKE_EXPORT_COMPILE_COMMANDS=ON or bear -- make) and verify it is a non-empty JSON array.",
		Example:           "[{\"directory\": \".\", \"file\": \"src/a.c\", \"arguments\": [\"cc\", \"-std=c99\", \"-c\", \"src/a.c\"]}]",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a missing or corrupt compile_commands.json must be regenerated from the project's build system",
	},
	"T-L0-COMPDB-DIALECT": {
		ID:         "T-L0-COMPDB-DIALECT",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "A translation unit's compdb -std flag conflicts with its slice compliance tier's StdFlag.",
		Rationale:         "A slice compiles every translation unit under one declared compliance StdFlag; silently rewriting a -std=c23 unit to -std=c99 hides contract drift.",
		Hint:              "Split translation units with distinct -std dialects into separate slices, or update the slice's compliance tier to match the compdb dialect.",
		Example:           "Split mixed/modern.c (-std=c23) into a c23_strict slice instead of mixing it into a c99_strict slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "resolving conflicting C/C++ dialect requirements across translation units needs slice-boundary design",
	},

	// --- Adopted Mode (CP 4.9, Q8 / U3) ---
	"T-ADOPT-MANIFEST": {
		ID:         "T-ADOPT-MANIFEST",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "Adopted-mode manifest is missing, malformed, or does not declare mode 'adopted'.",
		Rationale:         "tartarus adopt requires a valid tartarus.json with mode='adopted', an adopted.test_cmd, and an adopted.compdb or adopted.build_cmd, with no compliance tier or MISRA claim.",
		Hint:              "Create or fix tartarus.json with mode='adopted', adopted.compdb (or adopted.build_cmd), and adopted.test_cmd, and omit compliance.",
		Example:           `{"schema_version":2,"name":"myproj","mode":"adopted","purpose":"Adopt project","env":"hosted","adopted":{"compdb":"compile_commands.json","test_cmd":"./test_proj"},"unverified_boundary":"Adopted whole project"}`,
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "defining an adopted project's build, compilation database, and test oracle contract requires human project knowledge",
	},
	"T-ADOPT-BUILD": {
		ID:         "T-ADOPT-BUILD",
		FaultClass: FaultCompile, Layer: "Adopt",
		Summary:           "Adopted project failed to compile or link inside the sandbox.",
		Rationale:         "Adopted mode builds translation units from compile_commands.json (and optional build_cmd) strictly inside the container sandbox, never on the host.",
		Hint:              "Inspect the compiler or linker error in the diagnostic message and confirm compile_commands.json flags and sandbox dependencies match the project.",
		Example:           "Check missing include paths or flags in compile_commands.json before rerunning tartarus adopt",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "fixing a failing upstream C/C++ project build or its compilation database requires source or build-system edits",
	},
	"T-ADOPT-ORACLE": {
		ID:         "T-ADOPT-ORACLE",
		FaultClass: FaultTestFailure, Layer: "Adopt",
		Summary:           "Adopted project's upstream test_cmd exited with a non-zero status.",
		Rationale:         "Adopted mode uses the project's own test suite as its behavioural oracle; a green adoption requires oracle_exit == 0.",
		Hint:              "Fix the failing upstream test or adopted.test_cmd invocation inside the sandbox so it exits 0.",
		Example:           "Run tartarus adopt <dir> and inspect the test_cmd stdout/stderr captured in the diagnostic",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "diagnosing and repairing a failing upstream test suite requires understanding project semantics",
	},
	"T-ADOPT-ASAN": {
		ID:         "T-ADOPT-ASAN",
		FaultClass: FaultSanitizer, Layer: "Adopt",
		Summary:           "AddressSanitizer detected a memory safety error in the adopted project.",
		Rationale:         "Adopted mode rebuilds C translation units with ASan/UBSan/LSan inside the sandbox and runs the upstream test oracle to surface memory errors.",
		Hint:              "Inspect the symbolized frame and fix the out-of-bounds, use-after-free, or stack-buffer bug in the adopted C code.",
		Example:           "Check array index bounds and pointer lifetimes at the reported file:line",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "repairing an AddressSanitizer memory error requires correcting ownership or bounds logic in the adopted code",
	},
	"T-ADOPT-UBSAN": {
		ID:         "T-ADOPT-UBSAN",
		FaultClass: FaultSanitizer, Layer: "Adopt",
		Summary:           "UndefinedBehaviorSanitizer detected undefined behaviour in the adopted project.",
		Rationale:         "Adopted mode enables UBSan on rebuilt C translation units so signed overflow, bad shifts, and misaligned or null dereferences are caught during oracle execution.",
		Hint:              "Inspect the symbolized UBSan frame and guard the arithmetic, shift, or pointer operation that triggered undefined behaviour.",
		Example:           "Check signed overflow or null pointer dereference at the reported file:line",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "eliminating undefined behaviour in adopted C code requires semantic checks on operands and pointers",
	},
	"T-ADOPT-LSAN": {
		ID:         "T-ADOPT-LSAN",
		FaultClass: FaultSanitizer, Layer: "Adopt",
		Summary:           "LeakSanitizer reported one or more memory leaks in the adopted project.",
		Rationale:         "Adopted mode requires leak_count == 0 (or an explicit baseline under CP 4.10's ratchet) so allocations made during the oracle run are properly released.",
		Hint:              "Free all heap allocations reported by LeakSanitizer before the test oracle exits.",
		Example:           "Match every malloc/calloc/realloc in the test path with a corresponding free",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "freeing leaked allocations in adopted C code requires tracing ownership across call sites",
	},
	"T-ADOPT-PASSENGER": {
		ID:         "T-ADOPT-PASSENGER",
		FaultClass: FaultCompile, Layer: "Adopt",
		Summary:           "A pre-C++17 passenger translation unit failed to compile or link under its recorded compdb flags.",
		Rationale:         "Pre-C++17 translation units that the C++17+ tiers cannot take remain unlinted passengers, but they must still compile and link cleanly with their recorded flags so the oracle runs.",
		Hint:              "Verify the passenger TU's recorded -std and include flags in compile_commands.json compile cleanly with g++ inside the sandbox.",
		Example:           "Ensure compile_commands.json passes the original -std=c++98/-std=c++11 flags for the passenger TU",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "repairing a broken pre-C++17 passenger translation unit or its compdb entry requires inspecting its legacy flags and source",
	},
	"T-ADOPT-CPP17-CONSUMER": {
		ID:         "T-ADOPT-CPP17-CONSUMER",
		FaultClass: FaultCompile, Layer: "Adopt",
		Summary:           "Export-generated <slice>.hpp failed C++17 direct-include syntax verification inside the sandbox.",
		Rationale:         "A C slice's exported <slice>.hpp carries its own extern \"C\" guards and must compile cleanly under g++ -std=c++17 -fsyntax-only when included directly by a C++17 consumer.",
		Hint:              "Inspect the C++17 compiler diagnostic on the exported header and ensure no C++-incompatible syntax or missing guards leak from the slice header.",
		Example:           "Include <slice>.hpp directly in a C++17 TU without wrapping it in extern \"C\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "making a slice's public C header valid when consumed from C++17 requires adjusting header declarations or type definitions",
	},
	"T-ADOPT-FUZZ": {
		ID:         "T-ADOPT-FUZZ",
		FaultClass: FaultTestFailure, Layer: "Adopt",
		Summary:           "Opt-in adopted fuzzing failed to build, crashed, or regressed against the recorded baseline.",
		Rationale:         "When tartarus adopt --fuzz <harness> is requested, the harness runs bounded inside the sandbox and is compared against the recorded fuzz crash baseline.",
		Hint:              "Fix the crash or harness build error reported in the fuzz output and rerun tartarus adopt --fuzz <harness>.",
		Example:           "Reproduce the failing input inside the sandbox against the adopted fuzz harness",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "fixing a fuzz-discovered crash or harness defect requires root-cause debugging of the parser or target code",
	},
	"T-ADOPT-RATCHET-REGRESSION": {
		ID:         "T-ADOPT-RATCHET-REGRESSION",
		FaultClass: FaultContract, Layer: "Adopt",
		Summary:           "An adopted project's per-rule finding count or LSan leak count increased above its recorded shrink-only .tartarus-adopted.json baseline.",
		Rationale:         "Once an adopted project is baselined in .tartarus-adopted.json (Q9), per-rule finding counts and LSan leak counts may only stay equal or shrink; any increase or newly introduced rule fails verification.",
		Hint:              "Fix the newly introduced leak or finding reported in the regression diagnostic and rerun tartarus adopt <dir>; the baseline tightens automatically as counts shrink.",
		Example:           "tartarus ratchet status ./adopted_project",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "resolving a newly introduced leak or finding regression in an adopted project requires fixing the offending C or C++ source",
	},

	// --- Layer 1: Static C89 / AST / PP / Hygiene / Quarantine / Compilers ---
	"T-FIX-LOCKED": {
		ID:         "T-FIX-LOCKED",
		FaultClass: FaultContract, Layer: "Fix",
		Summary:           "tartarus fix refused a mechanical fix because its file is locked by the L0 contract.",
		Rationale:         "The manifest, header, tests and formal harnesses are frozen by tartarus.lock; fix never edits them (D14), so it cannot silently change the contract an agent is held to.",
		Hint:              "Apply the change by hand through an explicit contract amendment (tartarus amend), or fix the finding in an unlocked source file.",
		Example:           "T-FIX-LOCKED: Refusing to apply fix provenance-stamp for T-L1-PROVENANCE-STAMP: lib.h is locked by the L0 contract.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "amending an L0 contract needs a justified human decision recorded via amend",
	},
	"T-L1-PROVENANCE-STAMP": {
		ID:         "T-L1-PROVENANCE-STAMP",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Line 1 of .h/.c file is missing the required @tartarus-file provenance stamp, or its mem= differs from the manifest's memory.",
		Rationale:         "Embeds Tartarus version, schema, env, and memory contract directly in every source file. In a schema_version 2 slice the stamp's mem= must equal tartarus.json memory (no_alloc, static or paged; CP 7.1).",
		Hint:              "Add line 1: /* @tartarus-file version=" + version.Number + " schema=1 env=<env> mem=<mem> */ (schema_version 2 manifests: schema=2 ... compliance=<portable|non_portable profile=<tier> reason=<why>>; a schema=1 stamp there means run tartarus upgrade).",
		Example:           "/* @tartarus-file version=" + version.Number + " schema=1 env=freestanding mem=no_alloc */",
		FingerprintInputs: fpStd, FixKind: FixKindMachine,
	},
	"T-STAMP-UNJUSTIFIED": {
		ID:         "T-STAMP-UNJUSTIFIED",
		FaultClass: FaultContract, Layer: "L1",
		Summary:           "A file is stamped non_portable, but nothing in it needs the stamped profile.",
		Rationale:         "D2 lock 3: a non-portable stamp must be earned, so code that is really portable C89 cannot be parked in a lax tier. Minimum evidence (t_cscan): c89_lp64 an #include of tartarus_u64opt.h or a use of t_u64n; c99/c11/c17_strict class MODERN_C with no GNU, OS or C++ evidence (a GNU extension fails a strict dialect instead of justifying it); c23_strict nullptr or constexpr in the code, confirmed by the scanner's C23 bit, class MODERN_C and no GNU, OS or C++ evidence (typeof, bool/true/false, #embed and [[attributes]] are not detected yet and fail closed); gnu*_linux and gnu11_kernel GNU extensions, modern C or OS headers, no C++.",
		Hint:              "Restamp the file compliance=portable and move it to a portable slice, or use the construct the profile exists for; the message names the scanner class found and the minimum evidence.",
		Example:           "np.c is stamped non_portable profile=c99_strict, but class CORE: nothing here needs c99_strict.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "whether to restamp the file portable or to keep the tier is a contract decision",
	},
	"T-STAMP-TIER-MISMATCH": {
		ID:         "T-STAMP-TIER-MISMATCH",
		FaultClass: FaultContract, Layer: "L1",
		Summary:           "A file's schema=2 provenance stamp disagrees with the manifest's compliance tier.",
		Rationale:         "Stamp v2 is the first of the four non-portability locks (D2): every file declares its compliance, so a non-portable file cannot hide in a portable slice, and a non-portable stamp must name the tier and say why.",
		Hint:              "Make line 1 match tartarus.json: compliance=portable for a portable slice, or compliance=non_portable profile=<compliance> reason=<why> otherwise ('tartarus fix --apply' writes it for a missing stamp).",
		Example:           "/* @tartarus-file version=" + version.Number + " schema=2 env=hosted mem=no_alloc compliance=non_portable profile=gnu11_linux reason=uses epoll for the event loop */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "whether the file or the manifest declares the wrong tier, and the reason text, are author decisions",
	},
	"T-L1-LINE-LEN": {
		ID:         "T-L1-LINE-LEN",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Source line exceeds the 100-column limit.",
		Rationale:         "Keeps C89 code readable for humans and diff tools without horizontal scrolling.",
		Hint:              "Wrap long declarations, expressions, or string literals to <= 100 columns.",
		Example:           "Bad:  /* 110-char line */\nGood: /* Split across two <=100-col lines */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "wrapping long expressions requires choosing formatting that preserves readability",
	},
	"T-L1-STACK-FRAME": {
		ID:         "T-L1-STACK-FRAME",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Function local stack variables exceed 2048 bytes in freestanding mode.",
		Rationale:         "Prevents silent stack overflow on 16-bit DOS (8 KB stack) and embedded targets.",
		Hint:              "Move large local buffers to caller-owned arguments or static storage (in tests).",
		Example:           "Bad:  t_u8 buf[4096];\nGood: static t_u8 buf[4096]; /* in tests */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing which locals become caller-owned arguments is a design decision",
	},
	"T-L1-SAFETY-COMMENT": {
		ID:         "T-L1-SAFETY-COMMENT",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Explicit pointer cast or pointer arithmetic lacks a nearby /* SAFETY: ... */ comment.",
		Rationale:         "Forces explicit human-auditable justification for alignment, bounds, and aliasing invariants.",
		Hint:              "Prefer buf[idx] indexing, or add /* SAFETY: ... */ on the same line or within 2 lines above.",
		Example:           "/* SAFETY: buf is 4-byte aligned and len >= 4 checked above. */\np = (const t_u32 *)buf;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the safety justification text must be reasoned and written by the author",
	},
	"T-L1-PUBLIC-DOC": {
		ID:         "T-L1-PUBLIC-DOC",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Exported header function or typedef struct/enum lacks a /* ... */ contract comment immediately above it.",
		Rationale:         "Public headers must be self-documenting for humans and naive agents (zero tribal knowledge).",
		Hint:              "Add a /* ... */ comment directly above the declaration describing behavior and return values.",
		Example:           "/* Initialize ring buffer with caller-owned storage. Returns 0 on success. */\nint rb_init(...);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "only the human can supply the missing contract comment text",
	},
	"T-L1-API-PREFIX": {
		ID:         "T-L1-API-PREFIX",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Greenfield exported function or enum constant lacks the <slice_name>_ / <SLICE_NAME>_ prefix.",
		Rationale:         "Prevents symbol collisions when multiple Tartarus libraries are linked into one application.",
		Hint:              "Prefix exported functions with '<slice_name>_' and enum constants with '<SLICE_NAME>_'.",
		Example:           "Bad:  int init(void);\nGood: int my_slice_init(void);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "renaming exported symbols breaks callers; the author must approve the rename",
	},
	"T-L1-API-TESTED": {
		ID:         "T-L1-API-TESTED",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "An exported header function is never called or referenced in slice tests.",
		Rationale:         "Every public API entry point must be exercised by tests (no untested dead exports).",
		Hint:              "Add at least one test case calling this exported function in tests/*.c.",
		Example:           "t_assert(my_slice_helper(0U) == T_TRUE);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "someone must design a meaningful test exercising the exported function",
	},
	"T-L1-HEADER-POLYGLOT": {
		ID:         "T-L1-HEADER-POLYGLOT",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Header is missing #ifndef/#define/#endif guards, uses #pragma once, or (Tier 0) carries extern \"C\".",
		Rationale:         "Portable C89 headers use one whole-file include guard; Tier 0 C++ callers include the export-generated <slice>.hpp instead of in-header extern \"C\" blocks (Q44).",
		Hint:              "Use #ifndef NAME_H / #define NAME_H / #endif; from C++, include the <slice>.hpp that tartarus export generates.",
		Example:           "#ifndef FOO_H\n#define FOO_H\n...\n#endif",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "guard naming depends on header ownership conventions",
	},
	"T-L1-NO-FN-MACRO": {
		ID:         "T-L1-NO-FN-MACRO",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Forbidden function-like macro, #undef, #, or ## token-pasting detected (enforces Dir 4.9).",
		Rationale:         "Tartarus-owned C has no function-like macros at all (Q44, CP 5.10): callable operations are typed C functions, asserts are t_assert(cond) / t_hot_assert(cond), and compile-time checks are manifest static_checks. This meets MISRA C:2025 Dir 4.9 (prefer a function to a function-like macro) on C89..C17; the ban itself is Tartarus policy and stays an error on every dialect, C23 and C++ included.",
		Hint:              "Replace function-like macros with typed static/public C89 functions.",
		Example:           "Bad:  #define MAX(a,b) ((a)>(b)?(a):(b))   (Dir 4.9)\nGood: static t_u32 max_u32(t_u32 a, t_u32 b) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix:   "converting macros to functions changes evaluation semantics the author must confirm",
		Guidelines:        []string{"Dir 4.9"},
		Claim:             ClaimTartarus,
		Dialects:          dialectsAllCAndCx,
		GuidelineDialects: dialectsMisraC,
		OwnSeverity:       true,
	},
	"T-L1-PP-ALLOWLIST": {
		ID:         "T-L1-PP-ALLOWLIST",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Preprocessor directive or macro body outside the Tier 0 allow-list.",
		Rationale:         "Tier 0 preprocessor use is #include, one whole-file include guard per header and object-like constants whose bodies are literals, other constants, casts and parentheses (Q44, Q39b). Conditional directives, #error, #warning, #pragma, _Pragma, #undef, #line, #ident and extension directives make one source mean different programs on different lanes; each has a real mechanism instead (tartarus guide: \"Why Tier 0 has no preprocessor variants\").",
		Hint:              "Replace the variant with its mechanism: lane types from tartarus gen lanetypes, the sync backend from the lane registry, per-lane implementations from manifest source_when (one backend source per lane), CBMC hooks from the injected tartarus_cprover.h, C++ linkage from the export .hpp, compile-time checks from manifest static_checks.",
		Example:           "Bad:  #ifdef __CPROVER__ ... #endif\nGood: L5 injects tartarus_cprover.h and tartarus_runtime_verify.c into its private copy",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "each banned directive maps to a different mechanism the author must choose",
	},
	"T-L1-OBJ-MACRO-ENUM": {
		ID:         "T-L1-OBJ-MACRO-ENUM",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Object-like macro constant in Tier 0 C; use an anonymous enum or a typed const object.",
		Rationale:         "Tier 0 keeps no object-like #define constants (GM obj-constants Q1-Q8, CP 5.12a): a macro value has no type, no scope and no debugger symbol, and its text is pasted into every use. The rule covers include/, core/, arch/, examples/ and tools/ and every tartarus_core slice; extract_core, foreign_quarantine and adopted slices are exempt by triage class, and the only kept names are _POSIX_C_SOURCE and the four LEON3 MMIO macros (APBUART0_BASE, APBUART_DATA, APBUART_STATUS, APBUART_CTRL; retired by CP 12.15). Eight topics: (1) enum or typed const by kind of value: counts, sizes, discriminants and values in [-32768, 32767] are anonymous enum constants; unsigned patterns and masks wider than that are typed t_u32 objects. (2) A value above the lane's int (32767 on 16-bit DOS): a header export becomes 'extern const t_u32 K;' plus 'const t_u32 K = ...U;' (U, not UL: an unsigned long initializer narrows into t_u32 on LP64) in the .c file, a file-private value becomes a block-scope 'static const' (one function) or a file-scope 'static const' (two or more), and each lane's generated copy substitutes the literal, so DOS keeps immediate operands. (3) Floats and 64-bit values come from t_const (tartarus gen const): 'static const double t_const_pi = <literal>;' plus a static check that the lane's double is the 8-byte IEEE form (the generator refuses a literal that does not round-trip); 64-bit values use t_u64 once CP 6.4 provides it. (4) X-macro tables come from tartarus gen table (enum tags, a name array and count checks from one data file; slice-local view templates; --from-xmacro imports an existing X-macro). (5) Constant-expression contexts (case label, array bound, bit-field width, static initializer) need an enum constant; above 32767 compose 16-bit-safe enum operands, e.g. ((t_u32)K_HI << 16UL) | (t_u32)K_LO, or write the literal with a static check. (6) An MMIO register is an lvalue, never an enum: it becomes a linker-placed extern volatile object (CP 12.15). (7) Anonymous enum constants are essentially signed: cast to (t_u32) at an unsigned use site (Rules 10.3/10.4), never inside the enumerator initializer; a t_i32 compare needs no cast. (8) ARRAY_LEN-style macros become the inline expression sizeof(a) / sizeof((a)[0]).",
		Hint:              "(1) enum { K = 64 }; for counts/sizes/discriminants within [-32768, 32767]; (2) wider values: 'extern const t_u32 K;' + .c definition for a header export, block or file 'static const t_u32' when file-private; (3) floats/64-bit: t_const; (4) X-macros: tartarus gen table; (5) case labels/array bounds need an enum (compose 16-bit-safe operands above 32767); (6) MMIO lvalues wait for CP 12.15; (7) cast to (t_u32) at unsigned use sites, never in the enumerator; (8) ARRAY_LEN -> sizeof(a) / sizeof((a)[0]).",
		Example:           "Bad:  #define K_SENT 0x1234U\nGood: enum { K_SENT = 0x1234 };   /* use: x ^ (t_u32)K_SENT */\nBad:  #define K_MASK 0x00FF0000UL\nGood: extern const t_u32 K_MASK;  /* .c: const t_u32 K_MASK = 0x00FF0000UL; */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the enum-or-typed-const choice depends on the value's kind, width and use sites, which the author must confirm",
	},
	"T-L1-NO-BITFIELD-PACK": {
		ID:         "T-L1-NO-BITFIELD-PACK",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "#pragma pack, __attribute__((packed)), or signed bit-field detected.",
		Rationale:         "Packed structs cause unaligned word traps on SPARC LEON3 and implementation-defined layouts.",
		Hint:              "Order struct fields naturally and serialize/deserialize wire bytes explicitly.",
		Example:           "Bad:  #pragma pack(1)\nGood: t_u32 load_be32(const t_u8 *b);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "replacing packed layouts with explicit serialisation changes the wire format design",
	},
	"T-L1-NO-SIGNAL": {
		ID:         "T-L1-NO-SIGNAL",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "signal() or raise() called in a non-quarantine slice (including <signal.h> is T-L1-BANNED-HEADER).",
		Rationale:         "Asynchronous signal handlers introduce UB and nondeterminism.",
		Hint:              replacementHintForRule("T-L1-NO-SIGNAL", "Return explicit error status codes synchronously instead of signal handlers; for watched signals (INT, TERM, HUP, USR1, USR2, ALRM) use ", " and poll with t_os_flag_take."),
		Example:           "Bad:  #include <signal.h>\nGood: t_os_signal_watch(T_OS_SIG_TERM, &g_stop); ... t_os_flag_take(&g_stop, &stop);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "propagating error codes instead of signals changes the error-handling contract",
	},
	"T-L1-BANNED-LIBC": {
		ID:         "T-L1-BANNED-LIBC",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Banned standard library facility used: unsafe or nondeterministic calls (strcpy, sprintf, atoi, rand, system, ...), qsort/bsearch (Rule 21.9), <time.h> functions (Rule 21.10), <stdarg.h> or setjmp macros (Rules 17.1, 21.4), memcmp on character data (Rule 21.14), or strcmp/strncmp in Tier 0.",
		Rationale:         "Prevents buffer overflows, UB on invalid strings, and non-deterministic execution; every ban names a verified core/ replacement (Q39, CP 8.20 table in checks_misra25.cpp).",
		Hint:              replacementHintForRule("T-L1-BANNED-LIBC", "Use bounded Tier 0 core/ replacements: ", "."),
		Example:           "Bad:  atoi(s)\nGood: t_str_parse_i32(t_str_from_cstr(s), 10U, &val);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "selecting a bounded replacement changes semantics and needs developer judgement",
	},
	"T-L1-BANNED-HEADER": {
		ID:         "T-L1-BANNED-HEADER",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Banned standard header included: <stdarg.h> (Rule 17.1), <setjmp.h> (Rule 21.4), <signal.h> (Rule 21.5) or <time.h> (Rule 21.10).",
		Rationale:         "These headers bring variadic argument access, non-local jumps, asynchronous signals and unbounded time and date conversions; every ban names its core/ replacement (Q39, CP 8.20).",
		Hint:              replacementHintForRule("T-L1-BANNED-HEADER", "Use Tier 0 core/ replacements: ", "; replace <setjmp.h> with status codes returned up the call chain."),
		Example:           "Bad:  #include <time.h>\nGood: t_os_clock_mono(&now);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "removing a header means rewriting the code that uses it around a different API",
	},
	"T-L1-NO-MALLOC": {
		ID:         "T-L1-NO-MALLOC",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Direct libc heap allocation (malloc/calloc/realloc/free/alloca) used.",
		Rationale:         "Q39: no heap, no permits. no_alloc slices use caller-owned buffers; static and paged slices use typed static-capacity containers and t_arena over caller-supplied storage (compliant-mechanism catalogue mech-static-containers).",
		Hint:              replacementHintForRule("T-L1-NO-MALLOC", "Pass caller-owned bounded buffers (no_alloc) or use static/paged containers over caller-supplied storage (mech-static-containers): ", "."),
		Example:           "Bad:  p = malloc(64);\nGood: t_i32 fn(t_u8 *buf, t_u32 cap);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "introducing caller-owned buffers alters every related API signature by design",
	},
	"T-L1-NO-MEMCMP-STRUCT": {
		ID:         "T-L1-NO-MEMCMP-STRUCT",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "memcmp() called on a struct/union pointer.",
		Rationale:         "Struct padding bytes are uninitialized and cause false mismatches.",
		Hint:              "Compare struct fields explicitly field-by-field.",
		Example:           "return (a->x == b->x) && (a->y == b->y);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "field-by-field comparison needs knowledge of padding and field semantics",
	},
	"T-L1-U64-OPAQUE": {
		ID:         "T-L1-U64-OPAQUE",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Code outside core/t_u64 depends on the t_u64 representation (member access, cast, operator or sizeof).",
		Rationale:         "t_u64 is opaque (Q15): the pair and native backends are proved equal only through the t_u64_* API, so code that reads its fields, casts it, applies operators to it or measures it can work on one lane and break on another.",
		Hint:              "use `t_u64_add` etc.: the t_u64_* API (t_u64_add, t_u64_sub, t_u64_cmp, t_u64_eq, t_u64_lo, t_u64_hi); only pass, return and assign whole t_u64 values.",
		Example:           "t_u64 s = t_u64_add(a, b); t_u32 low = t_u64_lo(s);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the replacement API call depends on what the representation-dependent expression computes",
	},
	"T-L1-F64-OP": {
		ID:         "T-L1-F64-OP",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "A *, /, *= or /= with a double operand in a Tier 0 slice (outside core/t_f64).",
		Rationale:         "D10 requires bit-exact double results on every lane. On x87 lanes (dos16, dos32) the hardware rounds a product or quotient to 53 bits with a wide exponent and again when storing it, so a subnormal result can differ from binary64 by one bit; t_f64_mul and t_f64_div are proven correctly rounded on every lane (core/t_f64, CP 6.10a/b). Addition, subtraction and float operations round once on every current lane and stay allowed.",
		Hint:              "Call t_f64_mul(a, b) or t_f64_div(a, b) from core/t_f64 (include t_f64.h and add the core/t_f64 path to the manifest's deps); x *= y becomes x = t_f64_mul(x, y).",
		Example:           "#include \"t_f64.h\"\ndouble area = t_f64_mul(w, h);\ndouble mean = t_f64_div(sum, (double)n);",
		FingerprintInputs: fpStd, FixKind: FixKindSuggested,
	},
	"T-L1-CTYPE-CAST": {
		ID:         "T-L1-CTYPE-CAST",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Signed or raw 'char' passed to <ctype.h> function without (unsigned char) cast.",
		Rationale:         "Negative char values trigger undefined behavior in <ctype.h>.",
		Hint:              "Cast argument to (unsigned char) before calling isdigit/isalpha/isspace/etc.",
		Example:           "Bad:  isdigit(c)\nGood: isdigit((unsigned char)c)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding whether char is signed here depends on the buffer's data contract",
	},
	"T-L1-FLOAT-EQ": {
		ID:         "T-L1-FLOAT-EQ",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Direct == or != comparison on floating-point values.",
		Rationale:         "Floating-point rounding makes exact bit equality fragile across architectures.",
		Hint:              "Compare fabs(a - b) <= eps against an explicit tolerance.",
		Example:           "if (fabs(a - b) <= 1e-6) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the right epsilon tolerance is a numeric analysis judgement by the author",
	},
	"T-L1-NO-TENTATIVE-DEF": {
		ID:         "T-L1-NO-TENTATIVE-DEF",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Tentative object definition (Rule 8.18) or explicit extern declaration inside a .c file (Rule 8.19).",
		Rationale:         "MISRA C:2025 Rules 8.18 and 8.19 forbid tentative definitions and in-source external declarations so linkage stays explicit: extern declarations live in .h headers, and each object has one initialized definition in a .c file.",
		Hint:              "Move extern object/function declarations into the slice .h header, and replace tentative definitions with a single initialized definition in one .c file.",
		Example:           "/* foo.h */ extern const t_u32 foo_table[4];\n/* foo.c */ const t_u32 foo_table[4] = { 1U, 2U, 3U, 4U };",
		Guidelines:        []string{"8.18", "8.19"},
		GuidelineDialects: dialectsMisraC,
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding where objects are defined affects linker and header ownership policy",
	},
	"T-L1-PARAMS": {
		ID:         "T-L1-PARAMS",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Function has more than 6 parameters.",
		Rationale:         "Keeps interfaces simple and compatible with register-passing ABIs.",
		Hint:              "Group related parameters into a validated struct.",
		Example:           "t_i32 fn(const my_opts_t *opts);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "grouping parameters into a struct changes the public API by design",
	},
	"T-L1-PTR-DEPTH": {
		ID:         "T-L1-PTR-DEPTH",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Pointer indirection depth exceeds 2 levels (e.g., T ***).",
		Rationale:         "Deep pointer chains obscure ownership and alias analysis.",
		Hint:              "Limit pointer depth to <= 2 or wrap handles in structs.",
		Example:           "Bad:  int ***p;\nGood: int **p;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "collapsing indirection via handles restructures the data model by design",
	},
	"T-L1-FNPTR-CONST": {
		ID:         "T-L1-FNPTR-CONST",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Function pointer parameter, variable, or field is not const-qualified.",
		Rationale:         "Prevents mutable function-pointer hijacking and simplifies control-flow auditing.",
		Hint:              "Mark function pointers const: ret (* const cb)(...).",
		Example:           "void register_cb(void (* const cb)(void));",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "const placement interacts with API compatibility the designer must weigh",
	},
	"T-L1-FUNC-LEN": {
		ID:         "T-L1-FUNC-LEN",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Function exceeds 120 logical lines.",
		Rationale:         "Small single-purpose functions are easier to audit, test, and verify formally.",
		Hint:              "Extract cohesive static helpers.",
		Example:           "Split a 150-line parser into validate() + parse_header() + parse_body().",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing cohesive helper boundaries is a refactoring judgement, not a mechanical rewrite",
	},
	"T-L1-ASSERT-FORM": {
		ID:         "T-L1-ASSERT-FORM",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Tier 0 assertions are t_assert or t_hot_assert expression statements taking one t_bool.",
		Rationale:         "Each statement has a hidden site id. A proven hot assertion can be removed, so its condition must be side-effect free.",
		Hint:              "Use t_assert for a condition with side effects. Convert integer conditions using (condition) != 0.",
		Example:           "t_assert(count != 0);",
		FingerprintInputs: fpStd, FixKind: FixKindMachine,
	},
	"T-L1-ASSERT-DENSITY": {
		ID:         "T-L1-ASSERT-DENSITY",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Function > 10 logical lines lacks a t_assert(...) invariant check.",
		Rationale:         "NASA JPL Rule 5: non-trivial functions must assert preconditions or postconditions.",
		Hint:              "Add a real defensive t_assert(...) precondition or loop postcondition.",
		Example:           "t_assert(buf != NULL);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing a genuine invariant to assert requires understanding the algorithm",
	},
	"T-L1-COMPLEXITY": {
		ID:         "T-L1-COMPLEXITY",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Function cyclomatic complexity exceeds 20.",
		Rationale:         "High branching density multiplies test/CBMC paths exponentially.",
		Hint:              "Extract helpers or use a flat switch dispatch table.",
		Example:           "Move inner branch logic into a static helper function.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "extracting helpers or a dispatch table is a structural refactoring decision",
	},
	"T-L1-SUPPRESSION": {
		ID:         "T-L1-SUPPRESSION",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "A suppression marker (cppcheck-suppress, NOLINT, #pragma GCC/clang diagnostic, #pragma warning) is in a Tier 0 slice.",
		Rationale:         "Tier 0 is zero-deviation (Q39, Axiom 11): silencing a finding is itself a failure; only the GRP may Disapply a guideline.",
		Hint:              "Delete the marker and fix the code it hid, or leave the finding visible.",
		Example:           "Bad:  x = 0U; /* cppcheck-suppress unreadVariable */\nGood: remove the unread store (or use the value)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deleting the marker is mechanical, but the finding it hid needs a real code fix",
	},
	"T-L1-STATIC-CHECK": {
		ID:         "T-L1-STATIC-CHECK",
		FaultClass: FaultContract, Layer: "L1",
		Summary:           "Manifest static check failed.",
		Rationale:         "A compile-time expression must hold on every selected lane matching its when filter.",
		Hint:              "Fix the layout or the type, or correct the manifest entry.",
		Example:           "See testdata/negative/93_static_check_false for a false wire-header size check.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Resolving the mismatch requires knowing the intended layout.",
	},
	"T-L1-TIER0-U64OPT": {
		ID:         "T-L1-TIER0-U64OPT",
		FaultClass: FaultContract, Layer: "L1",
		Summary:           "A Tier 0 (portable) slice includes tartarus_u64opt.h.",
		Rationale:         "tartarus_u64opt.h exposes native 64-bit unsigned long operators (t_u64n), which cannot compile on 16/32-bit or LLP64 lanes (Q15). It is permitted only from Tier 1 (c89_lp64) up.",
		Hint:              "Remove #include \"tartarus_u64opt.h\" and use opaque t_u64 for Tier 0, or declare compliance: c89_lp64 in tartarus.json.",
		Example:           "Bad (Tier 0):  #include \"tartarus_u64opt.h\"\nGood (Tier 0): use opaque t_u64_* operations\nGood (Tier 1): set \"compliance\": \"c89_lp64\" in tartarus.json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing between opaque t_u64 for Tier 0 portability and raising the slice tier to c89_lp64 is a design decision",
	},
	"T-L1-GNU-INVENTORY": {
		ID:         "T-L1-GNU-INVENTORY",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "GNU C extension use recorded by L1-gnu-inventory (informational).",
		Rationale:         "Tier 3 GNU slices keep a MISRA C:2025 claim only while zero GNU extensions are used (U7); each use is inventoried for transparency and ratcheting.",
		Hint:              "Replace the GNU extension with standard ISO C if you want to retain a MISRA C:2025 claim.",
		Example:           "Replace typeof(x) or ({ ... }) with standard C declarations.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "rewriting a GNU extension to ISO C requires choosing an equivalent portable construct",
	},
	"T-L1-KERNEL-NO-FLOAT": {
		ID:         "T-L1-KERNEL-NO-FLOAT",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Floating-point type or operation used in a gnu11_kernel slice.",
		Rationale:         "Kernel code compiles with -mgeneral-regs-only and cannot use FPU/SSE registers (D6).",
		Hint:              "Replace float/double types and operations with integer or fixed-point arithmetic.",
		Example:           "Bad:  float x = 1.5f * y;\nGood: t_u32 x = (y * 3U) / 2U;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "converting floating-point math to fixed-point or integer arithmetic requires choosing scaling and rounding semantics",
	},
	"T-L4-GCC-ANALYZER": {
		ID:         "T-L4-GCC-ANALYZER",
		FaultClass: FaultStatic, Layer: "L4",
		Summary:           "GCC -fanalyzer detected a static bug (double-free, use-after-free, leak, or null dereference).",
		Rationale:         "Tier 3 GNU slices run GCC -fanalyzer with -Werror=analyzer-* to catch interprocedural memory and lifetime bugs.",
		Hint:              "Fix the reported memory lifetime, double-free, or null-dereference defect at the cited file:line.",
		Example:           "Ensure each allocation is freed at most once and never dereferenced after free.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "fixing a static analyzer lifetime or double-free bug requires redesigning ownership",
	},
	"T-L1-GOTO-POLICY": {
		ID:         "T-L1-GOTO-POLICY",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Backward or non-cleanup goto detected.",
		Rationale:         "Only early-return guards and forward-only 'goto cleanup;' resource teardown are allowed.",
		Hint:              "Use bounded loops for iteration, and name forward teardown labels 'cleanup*'.",
		Example:           "if (err) { goto cleanup; }\n...\ncleanup:\n  return rc;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "restructuring control flow away from goto needs understanding of cleanup semantics",
	},
	"T-L1-BOUNDED-LOOP": {
		ID:         "T-L1-BOUNDED-LOOP",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Unbounded, constant-true, or non-progressing loop detected.",
		Rationale:         "NASA JPL Rule 2: every loop must have an explicit statically bounded termination condition.",
		Hint:              "Use an explicit counter/capacity upper bound modified on every iteration.",
		Example:           "Bad:  while (1) { ... }\nGood: for (i = 0U; i < max_iters; ++i) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "establishing the correct loop bound depends on domain knowledge of the data",
	},
	"T-L1-ASM-INLINE": {
		ID:         "T-L1-ASM-INLINE",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Inline assembly (asm, __asm__, __asm or #pragma aux) in a Tier 0 C file or header.",
		Rationale:         "MISRA Dir 4.3: assembly must be encapsulated and isolated. Tier 0 allows assembly only in a separate <name>.<arch>.S file behind a C prototype (Q39, CP 3.4).",
		Hint:              "Move the instructions into <name>.<arch>.S with an @tartarus-asm annotation, declare the symbol in the slice header, and call it from C.",
		Example:           "Bad:  __asm__(\"addl %1, %0\" : \"+r\"(a) : \"r\"(b));\nGood: a = t_asm_add32(a, b);  /* defined in asm_add.x86_64.S */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "moving inline assembly into an isolated file needs a hand-written calling convention per arch",
	},
	"T-L1-ASM-UNDOCUMENTED": {
		ID:         "T-L1-ASM-UNDOCUMENTED",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "An isolated assembly file has no valid @tartarus-asm annotation in its first comment block.",
		Rationale:         "MISRA Dir 4.2: all use of assembly language should be documented. The annotation records the arch, the reason assembly is needed and the exported symbols, so review (CP 2.17) has something to attest.",
		Hint:              "Start the file with a comment containing @tartarus-asm arch=<arch> reason=<why C cannot do this> symbols=<a,b>; arch must match the file name.",
		Example:           "/* @tartarus-asm arch=x86_64 reason=carry-flag access symbols=t_asm_add32 */",
		FingerprintInputs: fpStd, FixKind: FixKindSuggested,
	},
	"T-L1-ASM-UNDECLARED": {
		ID:         "T-L1-ASM-UNDECLARED",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "A global symbol in an isolated assembly file is not declared in the slice header, or the @tartarus-asm symbols list does not match the file.",
		Rationale:         "MISRA Dir 4.3: assembly is isolated behind C prototypes. Every exported symbol must have a header declaration so callers and the C-only gates see a typed interface.",
		Hint:              "Declare each .globl/PUBLIC symbol in the slice header and list exactly those symbols in the @tartarus-asm annotation.",
		Example:           "asm_add.x86_64.S: .globl t_asm_add32\nasm.h: unsigned long t_asm_add32(unsigned long a, unsigned long b);",
		FingerprintInputs: fpStd, FixKind: FixKindSuggested,
	},
	"T-L1-ASM-TREE-DRIFT": {
		ID:         "T-L1-ASM-TREE-DRIFT",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "A tree source (arch/ assembly a manifest lists in tree_sources) in the image's arch directory is missing or differs from the copy built into Tartarus, which the lock pins.",
		Rationale:         "The gates assemble and check the image's arch/ copy, while the lock's tree_source_hashes, review covers and the export use the copy embedded in the binary (CP 7.13). If the two differ, L1 would attest a file other than the one the contract pins.",
		Hint:              "Rebuild the image from the same tree as the tartarus binary (make image), or point --image at the image built with it.",
		Example:           "tree source arch/linux/t_os_sys.x86_64.S in /opt/tartarus/arch differs from the copy built into Tartarus (the bytes the lock pins)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the image and the binary come from different builds; only rebuilding one from the other's tree reconciles them",
	},
	"T-L1-NO-RECURSION": {
		ID:         "T-L1-NO-RECURSION",
		FaultClass: FaultStatic, Layer: "L1",
		Summary: "Direct or mutual recursion detected.",
		Rationale: "MISRA C:2025 Rule 17.2 and NASA JPL Rule 1: recursion risks unbounded stack growth on 16-bit DOS and embedded targets. " +
			"Q22: banned in Tiers 0-3 (portable, c89_lp64, the strict C99-C23 tiers, the GNU tiers) and in foreign_quarantine shells; " +
			"only mode: adopted code is exempt, and there is no bounded-recursion exception. " +
			"A C23 slice gets the same t_vec worklist hint written in C89 terms: the hint teaches a design, and core/t_vec is a Tartarus library every C tier can depend on.",
		Hint: RecursionHint,
		Example: "/* visit(n) { use(n); for each child c: visit(c); } becomes a worklist of walk_frame_t { t_u32 node; t_u32 next; }\n" +
			"   on a vec generated with: tartarus gen container --kind vec --type walk_frame_t --type-header walk.h --name walk_vec */\n" +
			"f.node = root; f.next = 0U; st = walk_vec_push(&wl, &f);\n" +
			"while ((st == WALK_VEC_OK) && (walk_vec_len(&wl) > 0U)) {\n" +
			"    st = walk_vec_pop(&wl, &f);\n" +
			"    if ((st == WALK_VEC_OK) && (f.next == 0U)) { use(f.node); }\n" +
			"    if ((st == WALK_VEC_OK) && (f.next < child_count(f.node))) {\n" +
			"        c.node = child(f.node, f.next); c.next = 0U; f.next = f.next + 1U;\n" +
			"        st = walk_vec_push(&wl, &f);                          /* frame back first */\n" +
			"        if (st == WALK_VEC_OK) { st = walk_vec_push(&wl, &c); } /* then the child */\n" +
			"    }\n" +
			"}   /* ends OK when complete, FULL when deeper than the worklist holds */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "needs a frame struct for the locals",
	},
	"T-L1-PURE-GLOBALS": {
		ID:         "T-L1-PURE-GLOBALS",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Mutable global or static local variable used in 'pure' concurrency mode.",
		Rationale:         "Pure slices must be reentrant and thread-safe without hidden mutable state.",
		Hint:              "Move state into a caller-owned context struct or mark read-only tables 'const'.",
		Example:           "Bad:  static t_u32 count = 0U;\nGood: static const t_u32 k_table[4] = { ... };",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "moving state into a context struct is an API-level architectural change",
	},
	"T-L1-CONCURRENT-LOCK": {
		ID:         "T-L1-CONCURRENT-LOCK",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Shared state accessed without holding t_mutex_lock(), imbalanced unlock, or lock-order cycle.",
		Rationale:         "Enforces deterministic deadlock-free locking in 'concurrent' slices.",
		Hint:              "Acquire t_mutex_lock() before shared access, unlock on all paths, and keep global lock order consistent.",
		Example:           "t_mutex_lock(&g_mtx);\n/* access shared */\nt_mutex_unlock(&g_mtx);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "lock placement and ordering require reasoning about the whole concurrency design",
	},
	"T-L1-QUARANTINE-UNJUSTIFIED": {
		ID:         "T-L1-QUARANTINE-UNJUSTIFIED",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "foreign_quarantine slice has no statically detected non-C89, OS, GNU, or C++ dependency.",
		Rationale:         "Prevents using foreign_quarantine as an escape hatch for pure portable C89 code.",
		Hint:              "Change triage to 'tartarus_core' or 'extract_core' and verify across all 19 gates.",
		Example:           "\"triage\": \"tartarus_core\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "re-triaging a slice changes the verification strategy the author must decide",
	},
	"T-L1-QUARANTINE-LOC": {
		ID:         "T-L1-QUARANTINE-LOC",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "foreign_quarantine thin shell exceeds logical LOC cap.",
		Rationale:         "Quarantine adapters must stay minimal thin shims around unverified foreign boundaries.",
		Hint:              "Extract pure logic into a Tartarus C89 core slice and keep only minimal adapter glue here.",
		Example:           "Default cap: 150 logical LOC (hard ceiling 200).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing what adapter glue stays behind is an architectural judgement",
	},
	"T-L1-QUARANTINE-FUNC-LEN": {
		ID:         "T-L1-QUARANTINE-FUNC-LEN",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "foreign_quarantine function exceeds thin-shell line limit.",
		Rationale:         "Keeps foreign adapters small and auditable.",
		Hint:              "Move computational logic into a verified C89 slice.",
		Example:           "Default cap: 40 logical lines/fn (hard ceiling 60).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "splitting the thin shell requires knowing which logic belongs in the core",
	},
	"T-L1-QUARANTINE-COMPLEXITY": {
		ID:         "T-L1-QUARANTINE-COMPLEXITY",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "foreign_quarantine function exceeds thin-shell cyclomatic complexity cap.",
		Rationale:         "Complex branching belongs in the verified C89 core, not in quarantine glue.",
		Hint:              "Move branching logic into a Tartarus C89 core slice.",
		Example:           "Default cap: complexity <= 8 (hard ceiling 10).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding which branching logic to extract into a core slice is a design call",
	},
	"T-C23-FORWARD": {
		ID:         "T-C23-FORWARD",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Tier 0 source does not compile as C23.",
		Rationale:         "Tier 0 must stay forward-compatible: C23 made bool, true, false, nullptr, static_assert, typeof, constexpr, alignas, alignof and thread_local keywords and removed old-style definitions.",
		Hint:              "Rename the identifier (use t_bool, T_TRUE, T_FALSE) or replace the removed construct with its C89-and-C23 form.",
		Example:           "Rename a parameter named true to is_set.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "renaming an identifier that crosses a header boundary changes the slice's API",
	},
	"T-GCC": {
		ID:         "T-GCC",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "GCC diagnostic under the slice's C standard.",
		Rationale:         "GCC compiles the slice under its declared C standard with -Wall -Wextra -Werror -fanalyzer to enforce portability and safety.",
		Hint:              "Fix the reported syntax, conversion, or analyzer warning for the slice's C standard.",
		Example:           "Check types, casts, and declarations against the slice's declared C standard.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "interpreting the GCC conversion or analyzer warning requires knowing intended semantics",
	},
	"T-GCC-ERROR": {
		ID:         "T-GCC-ERROR",
		FaultClass: FaultCompile, Layer: "L1",
		Summary:           "GCC failed with an unparsed error.",
		Rationale:         "GCC could not compile the slice under the slice's C standard flags.",
		Hint:              "Inspect the GCC error message and fix syntax/include paths.",
		Example:           "tartarus check ./my_slice --phase verify --fast",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "unparsed compiler failure demands manual diagnosis of the actual error text",
	},
	"T-CLANG-ERROR": {
		ID:         "T-CLANG-ERROR",
		FaultClass: FaultCompile, Layer: "L1",
		Summary:           "Clang diagnostic under the slice's C standard.",
		Rationale:         "Clang compiles the slice under its declared C standard with -Wall -Wextra -Werror to catch syntax, conversion, and fallthrough issues.",
		Hint:              "Fix the reported Clang warning or error for the slice's C standard.",
		Example:           "Use explicit (t_u32) casts and declarations valid in the slice's C standard.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "resolving the reported compiler diagnostic needs judgement about intended semantics",
	},
	"T-CLANG-TIDY": {
		ID:         "T-CLANG-TIDY",
		FaultClass: FaultStatic, Layer: "L1",
		Summary:           "Clang-Tidy bugprone/cert/readability diagnostic.",
		Rationale:         "Enforces CERT C and bugprone safety checks.",
		Hint:              "Fix the reported Clang-Tidy finding at the cited file and line.",
		Example:           "Check parameter types, const correctness, and unreachable code.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing the idiomatic rewrite for a bugprone finding is a design call",
	},
	"T-CPPCHECK-TMP": {
		ID:         "T-CPPCHECK-TMP",
		FaultClass: FaultInfrastructure, Layer: "L1",
		Summary:           "Failed to create temporary build dir for Cppcheck.",
		Rationale:         "Cppcheck MISRA addon requires a writable build directory.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "container temp-directory provisioning failure; nothing inside the source tree to change",
	},
	"T-CPPCHECK-PARSE": {
		ID:         "T-CPPCHECK-PARSE",
		FaultClass: FaultInfrastructure, Layer: "L1",
		Summary:           "Failed to parse Cppcheck XML v2 output.",
		Rationale:         "Cppcheck must emit valid XML v2 diagnostics.",
		Hint:              "Check Cppcheck stderr output or run 'tartarus doctor'.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "toolchain or invocation problem in the Cppcheck run; no source line to edit",
	},
	"T-CPPCHECK-ERROR": {
		ID:         "T-CPPCHECK-ERROR",
		FaultClass: FaultStatic, Layer: "L1",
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
		FaultClass:      FaultStatic,
	},
	"T-CPPCHECK-nullPointerRedundantCheck": {
		ID: "T-CPPCHECK-nullPointerRedundantCheck", Layer: "L1",
		Summary:           "Pointer was dereferenced before a NULL check, or a redundant NULL check follows dereference.",
		Rationale:         "Dereferencing a pointer before checking for NULL is undefined behavior if NULL is passed.",
		Hint:              "Move the NULL check or t_assert(ptr != NULL) BEFORE any dereference of ptr.",
		Example:           "Bad:  x = *p; if (p != NULL) ...\nGood: if (p == NULL) { return ERR; } x = *p;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "relocating the NULL check safely requires reasoning about the actual dereference site",
		FaultClass:      FaultStatic,
	},
	"T-MISRA-10.3": {
		ID: "T-MISRA-10.3", Layer: "L1",
		Summary:           "Implicit narrowing or signedness-changing assignment conversion.",
		Rationale:         "Prevents silent truncation or sign-bit corruption across 16/32/64-bit targets.",
		Hint:              "Check the value fits, then cast it to the target type; tartarus fix --apply adds the cast when the target and operand are unambiguous.",
		Example:           "Bad:  low = word;   /* t_u8 low, t_u32 word */\nGood: low = (t_u8)word;",
		FingerprintInputs: fpStd, FixKind: FixKindMachine,
		FaultClass: FaultStatic,
	},
	"T-MISRA-10.4": {
		ID: "T-MISRA-10.4", Layer: "L1",
		Summary:           "Binary operator mixes mismatched essential types (e.g. signed vs unsigned).",
		Rationale:         "Implicit usual arithmetic conversions can silently turn negative signed ints into huge unsigned values.",
		Hint:              "Cast or declare both operands with the exact same essential type before operating.",
		Example:           "Bad:  if (u32_val < 0)\nGood: if (u32_val == (t_u32)0U)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "harmonising essential types requires deciding the intended arithmetic semantics",
		FaultClass:      FaultStatic,
	},
	"T-MISRA-10.8": {
		ID: "T-MISRA-10.8", Layer: "L1",
		Summary:           "Composite expression cast directly to a wider or different essential type.",
		Rationale:         "Arithmetic overflows at the narrower width before the outer cast takes effect.",
		Hint:              "Compute the composite expression in a typed local variable before casting.",
		Example:           "Bad:  (t_i32)(a + b)\nGood: t_u32 sum = a + b; (void)sum;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "introducing a typed intermediate variable is a stylistic refactor chosen by the author",
		FaultClass:      FaultStatic,
	},
	"T-MISRA-15.4": {
		ID: "T-MISRA-15.4", Layer: "L1",
		Summary:           "Loop has multiple early exit statements (break or goto).",
		Rationale:         "Multiple loop exits obscure loop invariants and termination proofs.",
		Hint:              "Fold exit conditions into the loop's while/for predicate or a single status variable.",
		Example:           "while ((i < n) && (err == 0)) { ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "folding multiple loop exits into one predicate is a control-flow redesign",
		FaultClass:      FaultStatic,
	},
	"T-MISRA-15.7": {
		ID: "T-MISRA-15.7", Layer: "L1",
		Summary:           "if / else-if chain lacks a terminating else branch.",
		Rationale:         "Forces explicit handling of unexpected states.",
		Hint:              "Add a trailing 'else { ... }' branch at the end of every if / else-if chain.",
		Example:           "if (a) { ... } else if (b) { ... } else { return ERR; }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "adding a terminating else branch requires knowing what should happen there",
		FaultClass:      FaultStatic,
	},
	"T-MISRA-17.8": {
		ID: "T-MISRA-17.8", Layer: "L1",
		Summary:           "Function parameter variable is modified directly inside the function body.",
		Rationale:         "Preserves original input values for debugging, assertions, and readability.",
		Hint:              "Copy the parameter into a local variable and mutate the local instead.",
		Example:           "t_u32 cur = offset; /* mutate cur, not offset */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "copying a parameter into a local changes how the function is written",
		FaultClass:      FaultStatic,
	},
	"T-LINT-PARSE": {
		ID:         "T-LINT-PARSE",
		FaultClass: FaultInfrastructure, Layer: "L1",
		Summary:           "Failed to parse JSON output from tartarus-lint.",
		Rationale:         "tartarus-lint emits structured JSON diagnostics.",
		Hint:              "Check tartarus-lint stderr or run 'tartarus doctor'.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "lint JSON parse failure points to tooling output outside the editable sources",
	},
	"T-LINT-ERROR": {
		ID:         "T-LINT-ERROR",
		FaultClass: FaultInfrastructure, Layer: "L1",
		Summary:           "tartarus-lint exited non-zero without diagnostic output.",
		Rationale:         "Indicates an unexpected Clang LibTooling driver or flag error.",
		Hint:              "Inspect the stderr message and verify include paths in tartarus.json.",
		Example:           "tartarus check ./my_slice --phase verify --fast",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "unclassified lint failure must be diagnosed from stderr by a human",
	},

	// --- Layer 2: Open Watcom 16/32-bit DOS + FreeDOS ---
	"T-L2-SETUP": {
		ID:         "T-L2-SETUP",
		FaultClass: FaultInfrastructure, Layer: "L2",
		Summary:           "Failed to create temporary DOS build directory.",
		Rationale:         "Layer 2 compiles and boots FreeDOS in a temp directory.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "temporary DOS build directory creation fails at container level, not in source",
	},
	"T-L2-DOS-COMPILE": {
		ID:         "T-L2-DOS-COMPILE",
		FaultClass: FaultCompile, Layer: "L2",
		Summary:           "Open Watcom (wcc/wcc386) failed to compile the slice for DOS.",
		Rationale:         "Catches 16-bit int vs 32-bit long assumptions, missing UL suffixes, and C89 violations.",
		Hint:              "Use t_u32/t_i32 and UL suffixes for constants > 65535; check Open Watcom compiler errors.",
		Example:           "Bad:  t_u32 mask = 0xFFFFFFFFU;\nGood: t_u32 mask = (t_u32)0xFFFFFFFFUL;",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "porting code to Open Watcom's DOS dialect is a manual hardware-width port",
	},
	"T-L2-DOS-LINK": {
		ID:         "T-L2-DOS-LINK",
		FaultClass: FaultCompile, Layer: "L2",
		Summary:           "Open Watcom wlink failed to link DOS executable.",
		Rationale:         "Verifies symbol resolution and segment layout for DOS.",
		Hint:              "Ensure all referenced symbols are defined in slice sources or declared deps.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "resolving undefined DOS link symbols requires knowing intended module boundaries",
	},
	"T-L2-DOS16-LINK": {
		ID:         "T-L2-DOS16-LINK",
		FaultClass: FaultCompile, Layer: "L2",
		Summary:           "A 16-bit DOS link left a symbol undefined; the lane fails instead of retrying in 32-bit mode.",
		Rationale:         "Layer 2 falls back to 32-bit DOS only for size overflow or 64-bit integers (CP 2.10a); any other missing symbol is a real defect or a missing library.",
		Hint:              "Define the symbol in the slice or a declared dependency; if it belongs to the C library, report it: the image may lack a 16-bit library.",
		Example:           "tartarus check ./my_slice --phase verify --only L2-dos",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "an undefined symbol needs its intended definition or library, which only the author knows",
	},
	"T-L2-FLOPPY": {
		ID:         "T-L2-FLOPPY",
		FaultClass: FaultInfrastructure, Layer: "L2",
		Summary:           "Failed to prepare FreeDOS boot floppy image.",
		Rationale:         "Layer 2 boots a real FreeDOS 1.4 floppy image in QEMU.",
		Hint:              "Verify /opt/tartarus/dos/freedos-boot.img exists in the container ('tartarus doctor').",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the FreeDOS boot image is container content that sources cannot create",
	},
	"T-L2-IMAGE": {
		ID:         "T-L2-IMAGE",
		FaultClass: FaultInfrastructure, Layer: "L2",
		Summary:           "Failed to inject TEST.EXE onto the FreeDOS floppy image via mtools.",
		Rationale:         "Copies the compiled DOS binary into the FreeDOS boot image.",
		Hint:              "Ensure mcopy is installed and executable size fits on the 1.44 MB floppy.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "mtools installation and floppy size limits are environment constraints, not code",
	},
	"T-L2-DOS-TIMEOUT": {
		ID:         "T-L2-DOS-TIMEOUT",
		FaultClass: FaultTimeout, Layer: "L2",
		Summary:           "FreeDOS QEMU execution timed out.",
		Rationale:         "Usually caused by an infinite loop or 16-bit DOS stack overflow.",
		Hint:              "Reduce local stack frame sizes (<= 2048 B) and verify loop bounds.",
		Example:           "Move large test buffers from local stack to static storage.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "shrinking stack frames and fixing loop bounds needs algorithmic understanding",
	},
	"T-L2-DOS-ASSERT": {
		ID:         "T-L2-DOS-ASSERT",
		FaultClass: FaultAssert, Layer: "L2",
		Summary:           "t_assert failed at runtime inside FreeDOS.",
		Rationale:         "A test or precondition assertion triggered on 16/32-bit DOS.",
		Hint:              "Check 16-bit int overflow, UL constant suffixes, and pointer/size assumptions.",
		Example:           "Use (t_u32) casts before shifting >= 16 bits.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "16-bit overflow diagnosis requires reasoning about DOS integer width on real hardware",
	},
	"T-L2-DOS-CANARY": {
		ID:         "T-L2-DOS-CANARY",
		FaultClass: FaultSanitizer, Layer: "L2",
		Summary:           "JPL Rule 10 memory canary corruption detected on DOS exit.",
		Rationale:         "Indicates an out-of-bounds write corrupted the guarded scratch canary.",
		Hint:              "Audit array indexing and buffer bounds; run ASan/UBSan to pinpoint the OOB write.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "locating the out-of-bounds write needs investigative debugging by a developer",
	},
	"T-L2-DOS-FAULT": {
		ID:         "T-L2-DOS-FAULT",
		FaultClass: FaultTrap, Layer: "L2",
		Summary:           "A CPU fault (divide error, INT 0) stopped the 16-bit DOS binary.",
		Rationale:         "The 16-bit runtime hooks INT 0 and reports the faulting cs:ip; Tartarus maps it through the wlink map and the objects' line records to the function, file and line (D4). 32-bit DOS/32A builds have no handler and report the crash as unlocated.",
		Hint:              "Guard the divisor at the reported line: check it is non-zero (and that the quotient fits 16 bits) before dividing.",
		Example:           "tartarus check ./my_slice --phase verify --only L2-dos",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the right guard for a zero divisor depends on the slice's contract (reject, clamp or report)",
	},
	"T-L2-DOS-CRASH": {
		ID:         "T-L2-DOS-CRASH",
		FaultClass: FaultTrap, Layer: "L2",
		Summary:           "DOS test binary crashed before emitting T_DOS_EXIT.",
		Rationale:         "Often indicates 16-bit stack overflow or null pointer dereference in real mode.",
		Hint:              "Check local array sizes in tests and production functions; keep stack frames <= 2048 B.",
		Example:           "static t_u8 big_test_buf[4096];",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "diagnosing where the DOS binary crashed needs live emulator debugging",
	},
	"T-L2-DOS-RUNTIME": {
		ID:         "T-L2-DOS-RUNTIME",
		FaultClass: FaultTestFailure, Layer: "L2",
		Summary:           "DOS test binary exited with a non-zero exit code.",
		Rationale:         "A test case returned failure under 16/32-bit DOS.",
		Hint:              "Inspect the failing test case for 16-bit integer width or signedness differences.",
		Example:           "Use t_u32 / t_i32 instead of raw int for values > 32767.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "16-bit signedness bugs must be traced by inspecting the failing assertion manually",
	},

	// --- Layer 3: 32-bit Big-Endian SPARC (LEON3 + qemu-sparc32plus) ---
	"T-L3-SETUP": {
		ID:         "T-L3-SETUP",
		FaultClass: FaultInfrastructure, Layer: "L3",
		Summary:           "Failed to create temporary SPARC build directory.",
		Rationale:         "Layer 3 compiles and boots SPARC binaries in a temp directory.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "SPARC temp directory creation is a container filesystem failure, not code",
	},
	"T-L3-SPARC-ASM": {
		ID:         "T-L3-SPARC-ASM",
		FaultClass: FaultCompile, Layer: "L3",
		Summary:           "Failed to assemble LEON3 crt0.S startup/trap table.",
		Rationale:         "Bare-metal LEON3 requires assembling crt0.S for SPARC V8.",
		Hint:              "Run 'tartarus doctor' to verify sparc64-linux-gnu-gcc.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "assembling crt0.S needs the SPARC cross-toolchain present only in the image",
	},
	"T-L3-SPARC-COMPILE": {
		ID:         "T-L3-SPARC-COMPILE",
		FaultClass: FaultCompile, Layer: "L3",
		Summary:           "SPARC V8 cross-compiler failed to build the slice.",
		Rationale:         "Enforces strict C89 and alignment safety on 32-bit big-endian SPARC.",
		Hint:              "Fix the reported SPARC compiler error or warning.",
		Example:           "Avoid unaligned pointer casts; read multi-byte integers byte-by-byte.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "fixing SPARC compiler diagnostics requires understanding target-specific semantics",
	},
	"T-L3-SPARC-TIMEOUT": {
		ID:         "T-L3-SPARC-TIMEOUT",
		FaultClass: FaultTimeout, Layer: "L3",
		Summary:           "SPARC QEMU execution timed out.",
		Rationale:         "Indicates an infinite loop or hang on SPARC.",
		Hint:              "Check loop bounds and test termination.",
		Example:           "Ensure all loops have bounded iteration counts.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "QEMU SPARC termination needs manual investigation of loop and exit logic",
	},
	"T-L3-SPARC-TRAP": {
		ID:         "T-L3-SPARC-TRAP",
		FaultClass: FaultTrap, Layer: "L3",
		Summary:           "Bare-metal LEON3 hardware trap fired (e.g., UNALIGNED_ACCESS).",
		Rationale:         "SPARC V8 traps fatally on unaligned 16/32-bit memory accesses or illegal instructions.",
		Hint:              "Never cast unaligned t_u8* buffers to t_u32*; assemble words byte-by-byte.",
		Example:           "Bad:  *(const t_u32 *)p\nGood: ((t_u32)p[0] << 24U) | ...",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "replacing unaligned casts with byte assembly is a manual, intent-preserving rewrite",
	},
	"T-L3-SPARC-ASSERT": {
		ID:         "T-L3-SPARC-ASSERT",
		FaultClass: FaultAssert, Layer: "L3",
		Summary:           "t_assert failed at runtime on big-endian 32-bit SPARC.",
		Rationale:         "Catches endianness bugs or alignment assumptions on big-endian hardware.",
		Hint:              "Audit byte-order / endianness logic; avoid host-endian casts.",
		Example:           "Use explicit shifts instead of casting byte arrays to t_u32.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "endianness bugs require reasoning about byte order on big-endian hardware",
	},
	"T-L3-SPARC-BOOT": {
		ID:         "T-L3-SPARC-BOOT",
		FaultClass: FaultTrap, Layer: "L3",
		Summary:           "LEON3 QEMU kernel crashed before emitting T_LEON3_EXIT.",
		Rationale:         "Indicates a fatal boot/stack/trap failure on bare-metal LEON3.",
		Hint:              "Check stack usage and pointer validity.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "kernel crash before exit needs bare-metal debugging knowledge and emulator access",
	},
	"T-L3-SPARC-RUNTIME": {
		ID:         "T-L3-SPARC-RUNTIME",
		FaultClass: FaultTestFailure, Layer: "L3",
		Summary:           "SPARC test binary exited with a non-zero exit code.",
		Rationale:         "A test case failed on big-endian 32-bit SPARC.",
		Hint:              "Check endianness and 32-bit word assumptions.",
		Example:           "Use t_emit_u32() to compare values across Linux and SPARC.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "32-bit word assumptions on SPARC must be diagnosed by a human developer",
	},
	"T-L3-KERNEL-ASM": {
		ID:         "T-L3-KERNEL-ASM",
		FaultClass: FaultCompile, Layer: "L3",
		Summary:           "A real-kernel lane failed to assemble the slice's isolated assembly or an OS-call thunk (CP 7.13d).",
		Rationale:         "L3-kernel links the assembly of the row's asm_arch with the row's compiler and ABI flags, as the user-mode lane of the same CPU does.",
		Hint:              "Fix the reported assembler error; a generated thunk is regenerated with go generate ./internal/osgen.",
		Example:           "tartarus check --only L3-kernel",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "an assembler error needs a change to the assembly source or its generator",
	},
	"T-L3-KERNEL-COMPILE": {
		ID:         "T-L3-KERNEL-COMPILE",
		FaultClass: FaultCompile, Layer: "L3",
		Summary:           "A real-kernel lane failed to build a static test program or the guest init (CP 7.13d).",
		Rationale:         "L3-kernel links each selected test program statically as strict C89 with the row's compiler, so the program runs on the booted kernel with nothing but the kernel beneath it.",
		Hint:              "Fix the reported compiler or linker error; run 'tartarus doctor' if the row's static C library is missing.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "compiler diagnostics on a 32-bit Linux lane need target-specific understanding",
	},
	"T-L3-KERNEL-BOOT": {
		ID:         "T-L3-KERNEL-BOOT",
		FaultClass: FaultInfrastructure, Layer: "L3",
		Summary:           "A real-kernel lane's kernel did not start the guest init (CP 7.13d).",
		Rationale:         "Init prints T_KERNEL_BOOT before the first test program; without it no slice code ran, so the kernel image, the emulator or the initramfs is at fault, not the slice.",
		Hint:              "Run 'tartarus doctor' (doc-kernel-<row>) and read the console lines in the message.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a kernel that does not boot is an image or emulator fault, not a source edit",
	},
	"T-L3-KERNEL-TIMEOUT": {
		ID:         "T-L3-KERNEL-TIMEOUT",
		FaultClass: FaultTimeout, Layer: "L3",
		Summary:           "A test program did not report its end on a real-kernel lane: the boot ran over its budget or ended early (CP 7.13d).",
		Rationale:         "Init prints T_KERNEL_EXIT or T_KERNEL_SIGNAL after each program; a missing marker means the program hung, waits for something the guest lacks (it has no network), or took the kernel down.",
		Hint:              "Check loop bounds and blocking calls in the named test program; the message holds the last lines of its output and of the console.",
		Example:           "Ensure every loop and every wait in the test program is bounded.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a hang on a real kernel needs manual investigation of the program's blocking calls",
	},
	"T-L3-KERNEL-RUNTIME": {
		ID:         "T-L3-KERNEL-RUNTIME",
		FaultClass: FaultTestFailure, Layer: "L3",
		Summary:           "A test program failed on a real-kernel lane: an unexpected exit status, an assert, or a signal (CP 7.13d).",
		Rationale:         "The real-kernel lanes run the slice's own system-call code against a real Linux kernel's system-call entry, signal frames and error returns, which QEMU's user mode only models.",
		Hint:              "Compare with the user-mode lane of the same CPU: a failure only here points at an OS-call thunk or at a kernel behaviour the user-mode emulator models differently.",
		Example:           "tartarus check --only L3-kernel --lane-profile testdata/lane_all_thunk",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a kernel-only failure must be diagnosed against the kernel's ABI by a human developer",
	},

	// CP 7.13b: a test program's declared exit status, judged on every lane
	// gate that runs it (L2, L3, L4).
	"T-TEST-EXIT": {
		ID:         "T-TEST-EXIT",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "A test program ended cleanly with a status other than the one its test_exit entry names.",
		Rationale:         "A program that must end the process (a halt, an exit path) declares the status it ends with; any other status means the code under test misbehaved or never reached its end.",
		Hint:              "Make the program end with the status test_exit names, or correct test_exit if the expectation is wrong.",
		Example:           "\"test_exit\": {\"test_t_os_trace.c\": 3} for a program that ends with t_os_sys_exit(3).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Whether the code or the expectation is wrong is a judgement about the contract",
	},

	"T-L4-HANDLE-LEAK": {
		ID:         "T-L4-HANDLE-LEAK",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "A test program ended with t_os handles still open.",
		Rationale:         "A handle left open is silently closed by t_os_halt or the OS, so no sanitizer or descriptor count sees it; the only witness is the line t_os_halt prints before it exits.",
		Hint:              "close each handle on every path, or end with t_os_fini/t_os_halt and check its status; a test that halts with handles open on purpose declares open_at_halt in its manifest",
		Example:           "\"open_at_halt\": {\"test_t_os_trace.c\": 2} for a test that halts with two handles open on purpose.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix:   "which path leaked the handle, and whether the halt was meant to leave it open, is a judgement about the test's intent",
		Guidelines:        []string{"Dir 4.13"},
		Claim:             ClaimTartarus,
		Dialects:          dialectsAllCAndCx,
		GuidelineDialects: dialectsMisraC,
		OwnSeverity:       true,
	},

	// --- Layer 4: Linux Compilers, Sanitizers, musl, Win LLP64, Diff-Exec, Coverage ---
	"T-L4-SETUP": {
		ID:         "T-L4-SETUP",
		FaultClass: FaultInfrastructure, Layer: "L4",
		Summary:           "Failed to create temporary Layer 4 build directory.",
		Rationale:         "Layer 4 compiles and runs multiple Linux/Windows targets in parallel.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Layer 4 temporary directory creation fails inside the container, not in code",
	},
	"T-L4-GCC-O0": {
		ID:         "T-L4-GCC-O0",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "GCC -O0 compile or test execution failed.",
		Rationale:         "Verifies unoptimized strict C89 behavior.",
		Hint:              "Fix the reported GCC error or failing test assertion.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "diagnosing the GCC build or assertion failure requires developer investigation",
	},
	"T-L4-GCC-O2": {
		ID:         "T-L4-GCC-O2",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "GCC -O2 -fstrict-aliasing compile or test execution failed.",
		Rationale:         "Catches strict-aliasing UB and optimization-sensitive bugs.",
		Hint:              "Avoid type-punning pointer casts; use byte reads or memcpy.",
		Example:           "Bad:  *(t_u32 *)u8_ptr\nGood: memcpy(&v, u8_ptr, sizeof(v));",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "replacing type punning with byte reads alters code by intentional restructuring",
	},
	"T-L4-CLANG-O0": {
		ID:         "T-L4-CLANG-O0",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "Clang -O0 compile or test execution failed.",
		Rationale:         "Verifies unoptimized strict C89 behavior under Clang 20.",
		Hint:              "Fix the reported Clang error or failing test assertion.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "root-causing the Clang failure needs the developer's semantic understanding",
	},
	"T-L4-CLANG-O2": {
		ID:         "T-L4-CLANG-O2",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "Clang -O2 -fstrict-aliasing compile or test execution failed.",
		Rationale:         "Catches strict-aliasing and optimizer UB under Clang 20.",
		Hint:              "Eliminate UB and strict-aliasing violations.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "eliminating aliasing UB requires restructuring code with intent, not blind edits",
	},
	"T-L4-ASAN-UBSAN": {
		ID:         "T-L4-ASAN-UBSAN",
		FaultClass: FaultSanitizer, Layer: "L4",
		Summary:           "AddressSanitizer, LeakSanitizer, UBSan, or unsigned-integer-overflow tripped.",
		Rationale:         "Catches memory safety bugs, leaks, signed/unsigned overflow, and shift UB.",
		Hint:              "For intentional mod-2^32 wraparound or bit rotation, use t_wrap_add_u32 / t_wrap_sub_u32 / t_wrap_mul_u32 / t_rotl_u32 / t_rotr_u32 from tartarus.h.",
		Example:           "Bad:  a + b; /* wraps */\nGood: t_wrap_add_u32(a, b);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "deciding whether overflow is intentional and which wrapper fits is a judgement",
	},
	"T-L4-MSAN": {
		ID:         "T-L4-MSAN",
		FaultClass: FaultSanitizer, Layer: "L4",
		Summary:           "MemorySanitizer detected a read of uninitialized memory.",
		Rationale:         "Reading uninitialized stack/heap memory is undefined behavior.",
		Hint:              "Deterministically initialize every local variable, struct, and array before reading.",
		Example:           "t_my_ctx_t ctx; t_secure_zero(&ctx, sizeof(ctx));",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "determining which fields need initialisation requires understanding the data flow",
	},
	"T-L4-TYSAN": {
		ID:         "T-L4-TYSAN",
		FaultClass: FaultSanitizer, Layer: "L4",
		Summary:           "TypeSanitizer detected a strict-aliasing violation.",
		Rationale:         "Accessing an object through an incompatible lvalue type is UB in C89.",
		Hint:              "Use unsigned char / t_u8 byte accesses or memcpy instead of punning pointers.",
		Example:           "Bad:  *((t_u32 *)u8_buf)\nGood: ((t_u32)u8_buf[0] << 24U) | ...",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing byte-wise access instead of punning changes the accessor design",
	},
	"T-L4-NEGPROBE-PASSED": {
		ID:         "T-L4-NEGPROBE-PASSED",
		FaultClass: FaultContract, Layer: "L4",
		Summary:           "A negative probe passed: the gate it names is blind to the fault the probe injects.",
		Rationale:         "A negative probe (CP 3.7) proves a gate really catches a bug class for this slice; if the deliberately faulty probe runs clean, every pass of that gate proves nothing for that class.",
		Hint:              "Find out why the gate missed the probe (wrong flags, a sanitizer that is off, an optimised-away fault) and fix the gate or lane; editing the locked probe needs 'tartarus amend'.",
		Example:           "negative_probes: [{\"id\": \"stack-oob\", \"file\": \"probe_oob.c\", \"gate\": \"L4-asan-ubsan\", \"expect_fault_class\": \"sanitizer\"}] must fail with a sanitizer report.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "restoring a blind gate means repairing the lane or toolchain, which no edit to the slice can do",
	},
	"T-L4-NEGPROBE-SKIPPED": {
		ID:         "T-L4-NEGPROBE-SKIPPED",
		FaultClass: FaultContract, Layer: "L4",
		Summary:           "A negative probe names a gate that does not run for this slice, so it cannot prove anything.",
		Rationale:         "A probe that silently skips would leave the gate unproven while verify passes; a probe must target a gate that runs at the slice's tier and on its lanes.",
		Hint:              "Move the probe to an L4 gate the tier matrix keeps for this compliance tier (see 'tartarus explain --tiers'), or add the x86_64 assembly variant the native lanes need; editing the locked probe needs 'tartarus amend'.",
		Example:           "A c17_strict slice whose probe names L4-gcc-O2 (skipped for non-C89 tiers) should name L4-asan-ubsan instead.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing which gate should prove the bug class is a contract decision",
	},
	"T-L4-NEGPROBE-WRONG-CLASS": {
		ID:         "T-L4-NEGPROBE-WRONG-CLASS",
		FaultClass: FaultContract, Layer: "L4",
		Summary:           "A negative probe failed with a different fault_class than it expects.",
		Rationale:         "A probe that fails for another reason (a compile error, a plain non-zero exit, a timeout) does not show that the gate catches the intended bug class.",
		Hint:              "Read the gate output in the message: fix the probe so it reaches the fault (it must compile with the slice sources), or amend the contract if the expected class was wrong.",
		Example:           "A probe expecting sanitizer that exits 1 before the out-of-bounds write reports fault_class test_failure.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "whether the probe or its expected class is wrong is a judgement about the contract",
	},
	"T-L4-MUSL": {
		ID:         "T-L4-MUSL",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "musl-gcc strict C89 compile or test execution failed.",
		Rationale:         "Verifies zero glibc-specific assumptions.",
		Hint:              "Remove any glibc-only headers or extensions and fix test failures.",
		Example:           "Use pure C89 headers (<stddef.h>, <limits.h>, <string.h>).",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "removing glibc-only extensions requires portability decisions across C libraries",
	},
	"T-L4-TSAN": {
		ID:         "T-L4-TSAN",
		FaultClass: FaultSanitizer, Layer: "L4",
		Summary:           "ThreadSanitizer detected a data race or lock order violation.",
		Rationale:         "Concurrent slices must be 100% free of data races.",
		Hint:              "Protect all shared state accesses with t_mutex_lock / t_mutex_unlock.",
		Example:           "t_mutex_lock(&mtx); g_val++; t_mutex_unlock(&mtx);",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "adding mutex protection requires designing the locking strategy deliberately",
	},
	"T-L4-WIN-LLP64": {
		ID:         "T-L4-WIN-LLP64",
		FaultClass: FaultCompile, Layer: "L4",
		Summary:           "Windows LLP64 (mingw-w64 / clang-msvc / clang-cl UCRT) check failed.",
		Rationale:         "On Windows x64, sizeof(long)==4 while sizeof(void*)==8; catches LLP64 truncation and MSVC issues.",
		Hint:              "Never cast pointers to long, and fix any MSVC/mingw-w64 conversion warnings.",
		Example:           "Bad:  (long)ptr\nGood: keep pointers as typed pointers or size_t",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "LLP64 fixes depend on Windows type-width reasoning across the codebase",
	},
	"T-L4-TIMEOUT": {
		ID:         "T-L4-TIMEOUT",
		FaultClass: FaultTimeout, Layer: "L4",
		Summary:           "Layer 4 test binary timed out after TestRunTimeout.",
		Rationale:         "Tests must complete quickly and deterministically.",
		Hint:              "Reduce test iteration count or fix non-terminating loops.",
		Example:           "Keep unit tests bounded and fast.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reducing iteration counts or fixing livelock needs algorithmic judgement",
	},
	"T-L4-DIFF-DIVERGENCE": {
		ID:         "T-L4-DIFF-DIVERGENCE",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "Cross-architecture Differential Execution trace or exit code diverged.",
		Rationale:         "Verified C89 slices must produce identical T_DIFF outputs across Linux, DOS, SPARC, and legacy oracles.",
		Hint:              "Eliminate host-endian, 16-bit vs 32-bit int width, or uninitialized-byte differences.",
		Example:           "Use t_u32 / t_i32 and explicit byte-order shifts.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reconciling cross-architecture divergence needs reasoning about integer widths",
	},
	"T-L4-BENCH-RUN": {
		ID: "T-L4-BENCH-RUN", Layer: "L4", FaultClass: FaultInfrastructure,
		Summary:           "The export benchmark could not complete.",
		Rationale:         "Export requires a measured result when the slice declares a benchmark oracle.",
		Hint:              "Inspect the reported error and rerun tartarus bench on the slice.",
		Example:           "Rebuild the sandbox image if it cannot load the benchmark manifest.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the report identifies the underlying build, lock, or execution failure",
	},
	"T-L4-BENCH-REGRESSION": {
		ID: "T-L4-BENCH-REGRESSION", Layer: "L4", FaultClass: FaultContract,
		Summary:           "The candidate benchmark falls below its locked oracle throughput ratio.",
		Rationale:         "The same workload must meet the minimum throughput relative to the reference.",
		Hint:              "Use the candidate and oracle medians to reproduce and investigate the slowdown.",
		Example:           "A candidate at 50 MB/s against an oracle at 100 MB/s fails a minimum ratio of 1.00.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "throughput regressions require workload-specific performance analysis",
	},
	"T-L4-ASM-CALL-CLIFF": {
		ID: "T-L4-ASM-CALL-CLIFF", Layer: "L4", FaultClass: FaultContract,
		Summary:           "A marked hot function branches to an out-of-line runtime helper.",
		Rationale:         "A runtime call can impose a performance penalty on a verified lane.",
		Hint:              "Use operations that compile to inline instructions on the named lane.",
		Example:           "Use a narrower division when the operands fit the lane's hardware width.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "replacing the helper needs lane-specific arithmetic and range reasoning",
	},
	"T-L4-ASM-FUSED-OP": {
		ID: "T-L4-ASM-FUSED-OP", Layer: "L4", FaultClass: FaultContract,
		Summary:           "A disassembled function contains a fused multiply-add instruction.",
		Rationale:         "Fused multiply-add rounds once where separate operations round twice, so scalar float results differ by lane (CP 6.10, D10).",
		Hint:              "Build with -ffp-contract=off and never call fma(); keep the multiply and the add as separate rounded operations.",
		Example:           "Store a * b in a double before adding c when the bit-exact result matters.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a fused instruction comes from compiler flags or an explicit fma call that only the author can change",
	},
	"T-L4-ASM-INSPECT": {
		ID: "T-L4-ASM-INSPECT", Layer: "L4", FaultClass: FaultInfrastructure,
		Summary:           "A hot function could not be inspected on a verification lane.",
		Rationale:         "A missing or unreadable object cannot establish that a hot function is call-free.",
		Hint:              "Check the compiler or disassembler output for the named source and lane.",
		Example:           "Ensure the hot definition emits an object symbol on the named lane.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the inspection error depends on the compiler, disassembler, or input source",
	},
	"T-L4-SIZE-BUDGET": {
		FaultClass: FaultContract,
		ID:         "T-L4-SIZE-BUDGET", Layer: "L4",
		Summary:           "A linked section or memory region exceeds its byte budget.",
		Rationale:         "Fixed byte budgets catch deterministic code and memory growth across verified lanes.",
		Hint:              "Reduce the measured size or raise the budget with a reason.",
		Example:           "Set size_budget.text to the maximum linked text size in bytes.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "size trade-offs and budget changes need an engineering decision",
	},
	"T-L4-SPILL-DIVERGENCE": {
		ID:         "T-L4-SPILL-DIVERGENCE",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "Paging changed what a container does: a minimum-cache or spill-fault run of its L4-spill workload differs from the all-resident run, or left the container inconsistent (CP 7.19).",
		Rationale:         "A paged container must behave as if every page were resident. L4-spill runs the workload with one resident frame and under each spill fault kind, transient and permanent; transient faults must be invisible and a permanent one must end in T_PAGE_BACKEND_FAULT with the invariants intact and the paging policy degraded.",
		Hint:              "Read the first differing T_DIFF line the message names and the generated spill glue (write_frame, read_frame) or the page cache around it; a permanent fault must leave every acknowledged value readable.",
		Example:           "tartarus check core/t_pool --phase verify --only L4-spill",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a paging divergence needs reasoning about eviction, write-back and fault recovery",
	},
	"T-L4-SPILL-VACUOUS": {
		ID:         "T-L4-SPILL-VACUOUS",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "An L4-spill run proved nothing: the minimum-cache run evicted no page, a fault never fired, or spilling was not available (CP 7.19).",
		Rationale:         "Matching traces only show paging is invisible when pages really spilled and every injected fault really happened.",
		Hint:              "Make the workload touch more pages than the minimum cache holds and reach the spill store after the paging probe; check doctor doc-spill when spilling is unavailable.",
		Example:           "Fill all eight pages of the container before reading them back.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a workload that never spills needs a new access pattern",
	},
	"T-L4-SPILL-NO-WORKLOAD": {
		ID:         "T-L4-SPILL-NO-WORKLOAD",
		FaultClass: FaultContract, Layer: "L4",
		Summary:           "A paged pool or vec slice declares no L4-spill workload, or no spill dependency offers a fault backend (CP 7.19).",
		Rationale:         "Every paged container must prove that paging never changes its behaviour; the proof needs a workload and the test-only fault backend of the spill store.",
		Hint:              "Add a spill block to tartarus.json: a workload, its generated minimum-cache and all-resident instances, and deps on ../t_spill (see core/t_pool and docs/manifest.md).",
		Example:           "\"spill\": {\"workload\": \"spill_t_pool.c\", \"generated\": [...], \"deps\": [\"../t_spill\"]}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a spill workload is new test code",
	},
	"T-L4-SPILL-COMPILE": {
		ID:         "T-L4-SPILL-COMPILE",
		FaultClass: FaultCompile, Layer: "L4",
		Summary:           "The L4-spill program did not compile, link or take its fault redirection (CP 7.19).",
		Rationale:         "The spill workload is built with the slice, its deps, its spill deps and the fault backend on x86_64-gcc; a build failure leaves paging unproven.",
		Hint:              "Fix the compiler or linker error the message quotes; the workload includes its generated instances' headers and links t_spill through spill.deps.",
		Example:           "#include \"t_pool_min.h\"",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "build errors need the code fixed",
	},
	"T-L4-SIZE-MEASURE": {
		FaultClass: FaultInfrastructure,
		ID:         "T-L4-SIZE-MEASURE", Layer: "L4",
		Summary:           "A linked artifact or configured memory region could not be measured.",
		Rationale:         "Missing measurements cannot establish compliance with a size budget.",
		Hint:              "Inspect the lane artifact and check that the region is declared in the lane's linker script.",
		Example:           "Use RAM as the region name for the bundled LEON3 linker script.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the measurement failure depends on the artifact format or linker configuration",
	},
	"T-L4-COVERAGE-COMPILE": {
		ID:         "T-L4-COVERAGE-COMPILE",
		FaultClass: FaultCompile, Layer: "L4",
		Summary:           "Failed to compile slice with clang-20 coverage instrumentation.",
		Rationale:         "L4-coverage compiles with -fprofile-instr-generate -fcoverage-mapping.",
		Hint:              "Fix the reported Clang compile error.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the coverage Clang compile error must be diagnosed and fixed by hand",
	},
	"T-L4-COVERAGE-RUN": {
		ID:         "T-L4-COVERAGE-RUN",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "Coverage-instrumented test binary exited non-zero.",
		Rationale:         "All unit tests must pass to record valid coverage profiles.",
		Hint:              "Fix failing test assertions.",
		Example:           "tartarus check ./my_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "failing assertions must be diagnosed and corrected with real behavioural intent",
	},
	"T-L4-COVERAGE-PROFDATA": {
		ID:         "T-L4-COVERAGE-PROFDATA",
		FaultClass: FaultInfrastructure, Layer: "L4",
		Summary:           "llvm-profdata-20 failed to merge .profraw coverage profile.",
		Rationale:         "Corrupt or missing profraw data prevents coverage measurement.",
		Hint:              "Ensure tests return cleanly from main() without calling _exit().",
		Example:           "Return 0 from main() in tests/*.c.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "removing _exit calls to flush profiles needs understanding of test control flow",
	},
	"T-L4-COVERAGE-EXPORT": {
		ID:         "T-L4-COVERAGE-EXPORT",
		FaultClass: FaultInfrastructure, Layer: "L4",
		Summary:           "llvm-cov-20 failed to export coverage summary.",
		Rationale:         "Requires valid merged profdata and debug info.",
		Hint:              "Run 'tartarus doctor' to verify llvm-cov-20.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "llvm-cov export failure is a container toolchain availability problem",
	},
	"T-L4-COVERAGE-PARSE": {
		ID:         "T-L4-COVERAGE-PARSE",
		FaultClass: FaultInfrastructure, Layer: "L4",
		Summary:           "Failed to parse JSON output from llvm-cov-20.",
		Rationale:         "L4-coverage expects llvm-cov export JSON format.",
		Hint:              "Verify llvm-cov-20 version in the container via 'tartarus doctor'.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "llvm-cov output version mismatch is an image tooling issue, not source",
	},
	"T-L4-COVERAGE-EMPTY": {
		ID:         "T-L4-COVERAGE-EMPTY",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "llvm-cov reported zero functions or executable lines for slice production sources.",
		Rationale:         "Every slice must have real compiled production functions exercised by tests.",
		Hint:              "Ensure tartarus.json 'sources' lists real .c files called by tests.",
		Example:           "\"sources\": [\"my_slice.c\"]",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing which real sources the tests should call is a project decision",
	},
	"T-L4-COVERAGE-FN": {
		ID:         "T-L4-COVERAGE-FN",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "Production function coverage is below the required 100.0%.",
		Rationale:         "Untested functions (including internal static helpers) harbor silent bugs.",
		Hint:              "Add test cases in tests/*.c exercising every uncovered function listed in the diagnostic.",
		Example:           "Add tests for error branches and helper paths until 100% of functions are hit.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "writing tests that reach every function requires designing meaningful cases",
	},
	"T-L4-COVERAGE-LINE": {
		ID:         "T-L4-COVERAGE-LINE",
		FaultClass: FaultTestFailure, Layer: "L4",
		Summary:           "Production line coverage is below the required 85.0%.",
		Rationale:         "High line coverage ensures error paths, edge cases, and branches are tested.",
		Hint:              "Add tests covering invalid arguments, boundary sizes, and error returns until >= 85.0%.",
		Example:           "Test NULL pointers, zero lengths, capacity limits, and overflow paths.",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "boundary and error-path test cases must be authored from the behavioural contract",
	},

	// --- Layer 5: CBMC Formal Verification ---
	"T-L5-SETUP": {
		ID:         "T-L5-SETUP",
		FaultClass: FaultInfrastructure, Layer: "L5",
		Summary:           "Failed to create temporary directory for CBMC.",
		Rationale:         "CBMC runs inside a temp directory.",
		Hint:              "Verify container /tmp is writable.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "CBMC temp directory creation is a container prerequisite failure, not source",
	},
	"T-L5-CBMC": {
		ID:         "T-L5-CBMC",
		FaultClass: FaultProofFailure, Layer: "L5",
		Summary:           "CBMC formal verification found an assertion, bounds, pointer, or overflow counterexample.",
		Rationale:         "Proves absence of UB, OOB, null deref, and invariant violations across all symbolic inputs.",
		Hint:              "Inspect the failing CBMC property/line; tighten defensive checks or adjust cbmc_unwind if unwinding assertions failed. Note: a GNU range designator ([a ... b] = v) in a harness is a known false-failure source in CBMC 6.6.0 (deferred to v0.5.0 Horkos work).",
		Example:           "if (len > MAX_CAP) { return ERR_ARG; }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "interpreting a CBMC counterexample and tightening the property is a formal-design task",
	},
	"T-L5-HANDLE-LEAK": {
		ID:         "T-L5-HANDLE-LEAK",
		FaultClass: FaultProofFailure, Layer: "L5",
		Summary:           "CBMC found a path on which the program ends with a file it opened still open.",
		Rationale:         "L5's model OS counts every descriptor open() hands out until close() takes it back, so a handle that outlives the program on any symbolic path is a counterexample, not a run that happened to close it (CP 8.21a).",
		Hint:              "Close every handle on every path before the program ends (error paths included); end with t_os_fini and check its status.",
		Example:           "if (t_os_write(&os, fd, b, n, &done) != T_OS_OK) { (void)t_os_close(&os, fd); return 1; }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix:   "which path must close the handle is a judgement about the program's design",
		Guidelines:        []string{"Dir 4.13"},
		Claim:             ClaimTartarus,
		Dialects:          dialectsAllCAndCx,
		GuidelineDialects: dialectsMisraC,
		OwnSeverity:       true,
	},
	"T-L5-CBMC-FRONTEND": {
		ID:         "T-L5-CBMC-FRONTEND",
		FaultClass: FaultProofFailure, Layer: "L5",
		Summary:           "CBMC's front end could not parse or convert a Tier 0 slice, so nothing was proved (a skip in other tiers).",
		Rationale:         "Tier 0 code passed every compiler gate as plain C89; a proof that never ran must fail the slice, not pass it as a skip (CP 8.11d).",
		Hint:              "Read the raw CBMC line in the message: rewrite the construct CBMC cannot read, or report a CBMC front-end bug with the line.",
		Example:           "file t_x.c line 12: syntax error before 'x'",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "which construct the CBMC front end cannot read, and how to restate it, is a judgement on the reported line",
	},
	"T-L5-CBMC-TIMEOUT": {
		ID:         "T-L5-CBMC-TIMEOUT",
		FaultClass: FaultTimeout, Layer: "L5",
		Summary:           "CBMC symbolic execution timed out after FormalTimeout (30s).",
		Rationale:         "Symbolic loop-driving lengths or 3-level nested loops cause Symex/SAT explosion.",
		Hint:              "Keep loop-driving lengths concrete in formal_*.c (e.g. buf[8]), avoid 3-level nested loops, and use compositional harnesses for multi-dep slices.",
		Example:           "Bad:  t_u32 len = t_nondet_u32(); while (i < len) ...\nGood: t_u8 buf[8]; /* nondet bytes, concrete len=8 */",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "making harness bounds concrete requires formal-modelling choices by the verifier",
	},

	"T-L5-OOM": {
		ID:         "T-L5-OOM",
		FaultClass: FaultInfrastructure, Layer: "L5",
		Summary:           "A CBMC program was killed (SIGKILL without a timeout): the check container ran out of memory.",
		Rationale:         "A program the kernel killed proved nothing; it is a resource failure of the sandbox, never a counterexample.",
		Hint:              "Lower TARTARUS_L5_JOBS (1 runs the programs one at a time) or raise TARTARUS_SANDBOX_MEMORY, then run the check again.",
		Example:           "TARTARUS_L5_JOBS=1 tartarus check core/t_str",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the sandbox's memory budget is a host setting, not a source change",
	},

	// --- Doctor / Cleanup / Ratchet / Export ---
	"T-DOCTOR-SANDBOX": {
		ID:         "T-DOCTOR-SANDBOX",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Docker sandbox failed while running 'tartarus doctor'.",
		Rationale:         "Doctor verifies all toolchains inside the tartarus:dev container.",
		Hint:              "Ensure the Docker daemon is running. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image && tartarus doctor",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Docker daemon startup is a host-level operation the harness cannot perform",
	},
	"T-DOCTOR-TOOL": {
		ID:         "T-DOCTOR-TOOL",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Required toolchain binary failed its version/help check.",
		Rationale:         "All compilers, emulators, and analyzers must be present in tartarus:dev.",
		Hint:              "Re-run the command. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "installing or repairing a toolchain binary needs an image rebuild by a human",
	},
	"T-DOCTOR-TMP": {
		ID:         "T-DOCTOR-TMP",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Failed to create temporary probe directory in doctor.",
		Rationale:         "Doctor runs live probes in /tmp.",
		Hint:              "Verify container /tmp permissions.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "container /tmp permissions require host or daemon intervention, not code edits",
	},
	"T-DOCTOR-KERNEL": {
		ID:         "T-DOCTOR-KERNEL",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "A real-kernel row's kernel did not boot and run the doctor's smoke program (CP 7.13d).",
		Rationale:         "doc-kernel-<row> boots the image's own kernel under QEMU's system emulation exactly as L3-kernel does and needs the init's exit marker and the program's T_DIFF line.",
		Hint:              "Rebuild the image (the kernels are built by docker/build-kernels.sh from the pinned kernel.org source): TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a kernel that does not boot is an image or emulator fault, not a source edit",
	},
	"T-DOCTOR-OS-DECLS": {
		ID:         "T-DOCTOR-OS-DECLS",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "A posix lane's strict-C89 OS declaration table does not match the lane's headers (CP 7.12).",
		Rationale:         "core/t_os calls the C library directly only where a strict C89 compile with no feature-test macro declares the function; arch/<lane>/os_decls.json records that per function and must equal a fresh probe of the image's headers.",
		Hint:              "Re-derive the table with TARTARUS_UPDATE_OSDECLS=1 go test ./internal/gates -run TestOsDeclsProbeFixture; a function the headers lack is supplied by its generated thunk (T-DOCTOR-OS-THUNK).",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the table follows the image's system headers; a header change needs a toolchain decision, not a source edit",
	},
	"T-DOCTOR-OS-THUNK": {
		ID:         "T-DOCTOR-OS-THUNK",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "A posix lane's table marks a function thunk, but no generated OS-call thunk serves the lane's CPU (CP 7.13).",
		Rationale:         "core/t_os links arch/<os>/t_os_sys_<fn>.<cpu>.S for every function a lane's os_decls.json marks thunk; that needs a syscalls.tbl row for the lane's (OS, CPU) and the generated file, or the lane cannot link the function.",
		Hint:              "Add the row to arch/os/syscalls.tbl, re-derive arch/os/syscall_numbers.tbl and run go generate ./internal/osgen.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a new thunk row is an assembly-surface decision (Q39 leftover 2), not a source edit",
	},
	"T-DOCTOR-OS-SYSCALLS": {
		ID:         "T-DOCTOR-OS-SYSCALLS",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "The committed system-call numbers do not match the image's kernel UAPI headers (CP 7.13).",
		Rationale:         "The OS-call thunks' numbers are never typed by hand: arch/os/syscall_numbers.tbl is derived from the image's UAPI unistd headers and must equal a fresh derivation byte for byte.",
		Hint:              "Re-derive the file from the probe output (or go run ./internal/osgen/gen -numbers-from <copy of the image's /usr/include root>) and run go generate ./internal/osgen.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the numbers follow the image's kernel headers; a mismatch needs a toolchain decision",
	},
	"T-DOCTOR-KERNEL-ABI": {
		ID:         "T-DOCTOR-KERNEL-ABI",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "The real-kernel init's ABI numbers (internal/gen/kernelabi.go) do not match the image's headers (CP 8.21).",
		Rationale:         "The init makes its own system calls with no C library or OS header, so its call numbers, ioctl requests and record layout come from a generated per-lane header; they are measured with each kernel row's compiler and must equal a fresh measurement.",
		Hint:              "Set the table in internal/gen/kernelabi.go to the measured values the message lists and run tartarus gen lanetypes.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the numbers follow the image's kernel headers; a mismatch needs a toolchain decision",
	},
	"T-DOCTOR-SPILL": {
		ID:         "T-DOCTOR-SPILL",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "The sandbox cannot spill a page: the doc-spill probe could not create an anonymous temporary file, or write one page and read it back through t_spill and t_os (CP 7.19).",
		Rationale:         "The L4-spill lane pages container data through an O_TMPFILE file in /tmp; without one, every paged container would only run resident and its proof would be vacuous.",
		Hint:              "Check that the sandbox's /tmp is writable and its file system supports O_TMPFILE (tmpfs and ext4 do).",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a sandbox file system problem needs the environment fixed",
	},
	"T-DOCTOR-OS-HOOKS": {
		ID:         "T-DOCTOR-OS-HOOKS",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "The committed sanitizer system-call hooks do not match the image's sanitizer header or runtimes (CP 7.13c).",
		Rationale:         "The sanitizer gates call every OS-call thunk between compiler-rt's __sanitizer_syscall_pre_<call> and _post_<call>, so the sanitizer sees the memory the call reads and writes. arch/os/syscall_hooks.tbl is derived from the image's sanitizer/linux_syscall_hooks.h and must equal a fresh derivation byte for byte, and the hooks must link under exactly the sanitizers whose gates wrap the thunks.",
		Hint:              "Re-derive the file from the probe output (or go run ./internal/osgen/gen -hooks-from <copy of the image's root>) and run go generate ./internal/osgen.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the hooks follow the image's LLVM; a mismatch needs a toolchain decision",
	},
	"T-DOCTOR-MISRA": {
		ID:         "T-DOCTOR-MISRA",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Cppcheck MISRA addon probe failed.",
		Rationale:         "Layer 1 relies on Cppcheck --addon=misra.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Cppcheck MISRA addon availability is fixed by the image, not by sources",
	},
	"T-DOCTOR-SANITIZER-COMPILE": {
		ID:         "T-DOCTOR-SANITIZER-COMPILE",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Live sanitizer probe failed to compile.",
		Rationale:         "Clang 20 sanitizer runtimes must be installed.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "sanitizer runtime headers come from the image; slice sources cannot supply them",
	},
	"T-DOCTOR-SANITIZER-RUNTIME": {
		ID:         "T-DOCTOR-SANITIZER-RUNTIME",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Live sanitizer probe did not catch the injected fault.",
		Rationale:         "Confirms ASan/LSan/MSan/TySan/TSan actively catch bugs on this host kernel.",
		Hint:              "Check Docker security flags (--cap-add=SYS_PTRACE) and kernel ASLR/ptrace settings.",
		Example:           "tartarus doctor --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "kernel ptrace and ASLR settings are host configuration only a human changes",
	},
	"T-DOCTOR-DOS-BUILD": {
		ID:         "T-DOCTOR-DOS-BUILD",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Open Watcom 16-bit DOS doctor probe failed to compile/link.",
		Rationale:         "Validates Open Watcom installation in /opt/watcom.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Open Watcom toolchain exists only in the image; source edits cannot install it",
	},
	"T-DOCTOR-DOS-IMG": {
		ID:         "T-DOCTOR-DOS-IMG",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "FreeDOS boot image missing in container.",
		Rationale:         "Layer 2 boots /opt/tartarus/dos/freedos-boot.img.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "missing FreeDOS boot image is an image-baking concern, not a source edit",
	},
	"T-DOCTOR-DOS-RUN": {
		ID:         "T-DOCTOR-DOS-RUN",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "FreeDOS QEMU probe failed to emit expected T_DIFF/exit.",
		Rationale:         "Validates headless FreeDOS COM1 serial output.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "QEMU emulation behaviour in the container is outside the project tree",
	},
	"T-DOCTOR-LEON3-ASM": {
		ID:         "T-DOCTOR-LEON3-ASM",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "LEON3 crt0.S assembly probe failed.",
		Rationale:         "Validates SPARC V8 assembler.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "LEON3 startup assembly probe depends on the cross-toolchain and image, not slice code",
	},
	"T-DOCTOR-LEON3-BUILD": {
		ID:         "T-DOCTOR-LEON3-BUILD",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "LEON3 unaligned-trap probe failed to compile/link.",
		Rationale:         "Validates bare-metal SPARC toolchain and linker script.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "SPARC cross-compiler availability is an image property no source change affects",
	},
	"T-DOCTOR-LEON3-TRAP": {
		ID:         "T-DOCTOR-LEON3-TRAP",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "LEON3 QEMU probe did not catch the injected UNALIGNED_ACCESS trap.",
		Rationale:         "Confirms SPARC V8 hardware alignment traps are active.",
		Hint:              "Check arch/leon3/crt0.S. Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "whether QEMU raises the trap depends on emulator settings and hardware modelling",
	},
	"T-DOCTOR-SPARC32-BUILD": {
		ID:         "T-DOCTOR-SPARC32-BUILD",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "32-bit SPARC user-mode probe failed to compile.",
		Rationale:         "Validates 32-bit SPARC glibc cross-compilation.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "32-bit SPARC cross toolchain provisioning is an image concern, not a source concern",
	},
	"T-DOCTOR-SPARC32-RUN": {
		ID:         "T-DOCTOR-SPARC32-RUN",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "qemu-sparc32plus user-mode probe failed.",
		Rationale:         "Validates 32-bit big-endian SPARC execution.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "qemu-sparc32plus user-mode emulation failures are environmental, not source defects",
	},
	"T-DOCTOR-SPARC64-BUILD": {
		ID:         "T-DOCTOR-SPARC64-BUILD",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "64-bit SPARC user-mode probe failed to compile.",
		Rationale:         "Validates 64-bit SPARC glibc cross-compilation (the LP64 big-endian lane).",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "64-bit SPARC cross toolchain provisioning is an image concern, not a source concern",
	},
	"T-DOCTOR-SPARC64-RUN": {
		ID:         "T-DOCTOR-SPARC64-RUN",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "qemu-sparc64 user-mode probe failed.",
		Rationale:         "Validates 64-bit big-endian SPARC execution and the lane's 64-bit unsigned long.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "qemu-sparc64 user-mode emulation failures are environmental, not source defects",
	},
	"T-DOCTOR-CBMC": {
		ID:         "T-DOCTOR-CBMC",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "CBMC live probe did not detect injected symbolic t_assert failure.",
		Rationale:         "Confirms CBMC __CPROVER_assert integration works.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "image pull or sandbox environment issue; no repo file can repair it",
	},
	"T-DOCTOR-CSCAN": {
		ID:         "T-DOCTOR-CSCAN",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "tartarus-cscan compat wrapper probe failed.",
		Rationale:         "Confirms /usr/local/bin/tartarus-cscan classifies foreign headers.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "compat wrapper probe depends on image contents, not on editable slice files",
	},
	"T-DOCTOR-CORE": {
		ID:         "T-DOCTOR-CORE",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Unified C89 tartarus-core binary probe failed.",
		Rationale:         "Confirms cscan, sha256, diff, and lock-verify inside /usr/local/bin/tartarus-core.",
		Hint:              "Re-run the command; Tartarus pulls the pinned image automatically. For a local build: TARTARUS_IMAGE=tartarus:dev make image.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "container image or binary packaging problem beyond anything the sources control",
	},
	"T-DOCTOR-MSVC": {
		ID:         "T-DOCTOR-MSVC",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "Optional host MSVC UCRT probe failed under clang-cl.",
		Rationale:         "Checks ~/.cache/tartarus/msvc-sdk when configured.",
		Hint:              "Re-run 'tartarus setup-msvc --accept-ms-eula' if SDK cache is incomplete.",
		Example:           "tartarus setup-msvc --accept-ms-eula",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "host SDK cache and EULA acceptance need human consent and host setup",
	},
	"T-IMAGE-OVER-BUDGET": {
		ID:         "T-IMAGE-OVER-BUDGET",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "The image is larger than its budget: the 4.5 GB cap (plus the Wine lane's measured allowance) or the previous release's size plus recorded additions.",
		Rationale:         "Image size is paid on every pull and CI run. Q12 caps v0.4.0 at 4.5 GB and makes size shrink-only between releases except for measured, justified additions (Axiom 8).",
		Hint:              "record a measured, justified addition in docker/image-budget.json or remove content",
		Example:           "{\"cap_bytes\": 4500000000, \"release_bytes\": 3519517397, \"additions\": [{\"checkpoint\": \"12.8\", \"bytes\": 400000000, \"reason\": \"Wine\"}], \"wine_allowance_bytes\": 400000000}",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "justifying measured image additions requires human review and a recorded rationale",
	},
	"T-IMAGE-BUDGET-FILE": {
		ID:         "T-IMAGE-BUDGET-FILE",
		FaultClass: FaultInfrastructure, Layer: "Doctor",
		Summary:           "The image budget file (default docker/image-budget.json) is missing or is not valid JSON.",
		Rationale:         "The image report enforces cap_bytes, release_bytes, additions and wine_allowance_bytes from this file and never guesses a budget.",
		Hint:              "Run from the repo root or pass --budget-file <path>, and check the file parses as JSON.",
		Example:           "tartarus doctor --image tartarus:dev --image-report --budget-file docker/image-budget.json --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the budget file path and JSON content are repository-owner policy decisions",
	},
	"T-IMAGE-PULL": {
		ID:         "T-IMAGE-PULL",
		FaultClass: FaultInfrastructure, Layer: "Docker",
		Summary:           "The Tartarus sandbox image is missing locally and could not be pulled.",
		Rationale:         "The CLI pulls the digest-pinned GHCR image on first use so users never build it (Q36); without it no gate can run.",
		Hint:              "Start the Docker daemon and get online (the ghcr.io package must be public, or run 'docker login ghcr.io'); for a local build run 'TARTARUS_IMAGE=tartarus:dev make image'.",
		Example:           "TARTARUS_IMAGE=tartarus:dev make image && TARTARUS_IMAGE=tartarus:dev tartarus doctor",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "registry authentication and network reachability are host and credential concerns",
	},
	"T-CACHE-AUDIT": {
		ID:         "T-CACHE-AUDIT",
		FaultClass: FaultInfrastructure, Layer: "Cache",
		Summary:           "A sampled cache audit re-ran a reused result and got a different verdict.",
		Rationale:         "Reused results (gate cache, program runs keyed by what runs, proofs keyed by the goto program) are trusted only while a sampled re-run agrees with them (CP 8.21e).",
		Hint:              "The named entry was deleted; run the check again. A repeat means a key misses an input: report the kind, gate and key.",
		Example:           "TARTARUS_CACHE_AUDIT=100 tartarus check ./my_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "a cache key that misses an input is a Tartarus defect, not a project-source fault",
	},
	"T-DOCKER-CLEANUP": {
		ID:         "T-DOCKER-CLEANUP",
		FaultClass: FaultInfrastructure, Layer: "Docker",
		Summary:           "Failed to list or remove orphaned tartarus.ephemeral=true containers.",
		Rationale:         "Host safety relies on cleaning up any stray sandbox containers.",
		Hint:              "Ensure dockerd is reachable and run 'docker ps -a --filter label=tartarus.ephemeral=true'.",
		Example:           "tartarus cleanup --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "docker daemon and orphan-container hygiene live outside the project sources",
	},
	"T-RATCHET-INVALID": {
		ID:         "T-RATCHET-INVALID",
		FaultClass: FaultContract, Layer: "Ratchet",
		Summary:           ".tartarus-ratchet.json is malformed or unreadable.",
		Rationale:         "Brownfield ratchet baselines must be valid JSON.",
		Hint:              "Restore .tartarus-ratchet.json or re-initialize after fixing debt below the recorded floor.",
		Example:           "tartarus ratchet status ./my_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "ratchet file repair depends on recorded floor history only a human knows",
	},
	"T-RATCHET-INFLATE-FORBIDDEN": {
		ID:         "T-RATCHET-INFLATE-FORBIDDEN",
		FaultClass: FaultContract, Layer: "Ratchet",
		Summary:           "Ratchet baseline debt exceeds the monotonic floor in .tartarus-state.json.",
		Rationale:         "Ratchets are shrink-only; delete-and-reinit debt inflation is blocked.",
		Hint:              "Fix excess L1 debt below the historical floor before continuing.",
		Example:           "tartarus check ./my_slice --phase verify --fast",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "reducing debt below the historical floor requires actual code remediation work",
	},
	"T-RATCHET-GREENFIELD-FORBIDDEN": {
		ID:         "T-RATCHET-GREENFIELD-FORBIDDEN",
		FaultClass: FaultContract, Layer: "Ratchet",
		Summary:           "Ratchet commands apply only to brownfield slices.",
		Rationale:         "Greenfield slices must pass 100% of Layer 1 checks with zero debt.",
		Hint:              "Fix all Layer 1 diagnostics directly in greenfield mode.",
		Example:           "tartarus check ./my_slice --phase verify --fast",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "fixing Layer 1 diagnostics properly demands real code changes by a developer",
	},
	"T-RATCHET-MISSING": {
		ID:         "T-RATCHET-MISSING",
		FaultClass: FaultContract, Layer: "Ratchet",
		Summary:           ".tartarus-ratchet.json does not exist yet.",
		Rationale:         "Run 'tartarus ratchet init <dir>' to record an initial brownfield L1 baseline.",
		Hint:              "Initialize the ratchet baseline with 'tartarus ratchet init <dir>'.",
		Example:           "tartarus ratchet init ./brownfield_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "initialising the ratchet baseline is an operator workflow step, not a code fix",
	},
	"T-RATCHET-ALREADY-EXISTS": {
		ID:         "T-RATCHET-ALREADY-EXISTS",
		FaultClass: FaultContract, Layer: "Ratchet",
		Summary:           ".tartarus-ratchet.json already exists; re-initializing is forbidden.",
		Rationale:         "Prevents resetting a shrunk baseline back up.",
		Hint:              "Run 'tartarus ratchet status <dir>' or fix remaining L1 debt.",
		Example:           "tartarus ratchet status ./brownfield_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "ratchet state must be inspected and cleared through an operator judgement",
	},
	"T-RATCHET-WRITE": {
		ID:         "T-RATCHET-WRITE",
		FaultClass: FaultInfrastructure, Layer: "Ratchet",
		Summary:           "Failed to write .tartarus-ratchet.json.",
		Rationale:         "Persists the shrink-only L1 debt baseline.",
		Hint:              "Check directory permissions.",
		Example:           "tartarus ratchet init ./brownfield_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "directory permission problems are filesystem state outside the source files",
	},
	"T-RATCHET-UNSAFE-BASELINE": {
		ID:         "T-RATCHET-UNSAFE-BASELINE",
		FaultClass: FaultContract, Layer: "Ratchet",
		Summary:           "Non-ratchetable compiler, sanitizer, DOS, SPARC, diff, or CBMC failure cannot be baselined.",
		Rationale:         "Hard safety floor: only L1-tartarus-lint, L1-cppcheck-misra, and L1-clang-tidy debt may be ratcheted.",
		Hint:              "Fix all compiler, sanitizer, and hardware/formal failures before initializing a ratchet.",
		Example:           "tartarus check ./brownfield_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "non-ratchetable failures require real fixes before any baseline is recorded",
	},
	"T-RATCHET-HARD-FLOOR": {
		ID:         "T-RATCHET-HARD-FLOOR",
		FaultClass: FaultContract, Layer: "Ratchet",
		Summary:           "A hard-floor gate (compiler, sanitizer, DOS, SPARC, diff, coverage, or CBMC) failed.",
		Rationale:         "Safety-critical gates are never suppressed by a brownfield ratchet.",
		Hint:              "Fix the non-ratchetable failure immediately.",
		Example:           "tartarus check ./brownfield_slice --phase verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "hard-floor failures need genuine defect fixes across compiler, sanitizer or hardware lanes",
	},
	"T-RATCHET-REGRESSION": {
		ID:         "T-RATCHET-REGRESSION",
		FaultClass: FaultContract, Layer: "Ratchet",
		Summary:           "Layer 1 debt increased above the recorded shrink-only ratchet baseline.",
		Rationale:         "Brownfield debt may only stay flat or shrink.",
		Hint:              "Fix the newly introduced L1 diagnostic.",
		Example:           "tartarus ratchet status ./brownfield_slice",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the newly introduced diagnostic must be understood and fixed by the author",
	},
	"T-TIER-REGRESSION": {
		ID:         "T-TIER-REGRESSION",
		FaultClass: FaultContract, Layer: "L0",
		Summary:           "A slice declared or targeted a compliance tier weaker than its recorded TierRatchet best tier.",
		Rationale:         "The shrink-only TierRatchet (.tartarus-tier.json) prevents a slice from silently weakening its portability or compliance tier once a stricter tier has been reached.",
		Hint:              "Restore tartarus.json compliance to at least the tier recorded in .tartarus-tier.json, or continue migrating strictly upward with 'tartarus migrate --to <tier>'.",
		Example:           "slice \"mc99\" declared weaker compliance tier \"c99_strict\" (rank 2) than recorded TierRatchet best tier \"portable\" (rank 0)",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "preventing a tier downgrade requires keeping or strengthening the slice's compliance tier rather than weakening .tartarus-tier.json",
	},
	"T-EXPORT-MANIFEST": {
		ID:         "T-EXPORT-MANIFEST",
		FaultClass: FaultContract, Layer: "Export",
		Summary:           "Cannot export slice: tartarus.json is missing or invalid.",
		Rationale:         "Export requires a valid Tartarus slice manifest.",
		Hint:              "Fix tartarus.json before running 'tartarus export'.",
		Example:           "tartarus export ./my_slice --out ./dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "tartarus.json content reflects the author's contract intent and must be authored",
	},
	"T-EXPORT-LOCK": {
		ID:         "T-EXPORT-LOCK",
		FaultClass: FaultContract, Layer: "Export",
		Summary:           "Cannot export slice: .tartarus-lock.json is missing or has contract drift.",
		Rationale:         "Only contract-locked, verified slices can be exported with provenance banners.",
		Hint:              "Run 'tartarus check <dir> --phase contract && tartarus check <dir> --phase verify' first.",
		Example:           "tartarus check ./my_slice --phase verify && tartarus export ./my_slice --out ./dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the lock must be regenerated through the proper check phases by an operator",
	},
	"T-EXPORT-DEPS": {
		ID:         "T-EXPORT-DEPS",
		FaultClass: FaultContract, Layer: "Export",
		Summary:           "Cannot export slice: one or more dependencies failed resolution or lock verification.",
		Rationale:         "Standalone amalgamation bundles transitive deps and pins their lock digests.",
		Hint:              "Lock and verify every dependency slice before exporting the parent.",
		Example:           "tartarus check ../dep --phase contract && tartarus export . --out ./dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "dependency slices must first be locked and verified in deliberate human sequence",
	},
	"T-EXPORT-ASM": {
		ID:         "T-EXPORT-ASM",
		FaultClass: FaultContract, Layer: "Export",
		Summary:           "The slice or a dependency carries isolated assembly (.S/.asm), which export cannot emit yet.",
		Rationale:         "Export produces C files only; pasting assembly into them would ship code that does not compile (CP 3.4).",
		Hint:              "Vendor the slice directory as is, or export a slice without assembly.",
		Example:           "tartarus export ./t_asm  ->  T-EXPORT-ASM: t_asm",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "shipping assembly needs a per-arch build integration that export does not have yet",
	},
	"T-EXPORT-INLINE": {
		ID:         "T-EXPORT-INLINE",
		FaultClass: FaultContract, Layer: "Export",
		Summary:           "A /* @tartarus-inline */ marker is unbound or its definition cannot be emitted.",
		Rationale:         "The --std c99 header and every <slice>.hpp emit the exact source text of each @tartarus-inline definition; a marker that binds to nothing, a static or mutually recursive definition, or text the export cannot find would ship a different function (CP 5.11).",
		Hint:              "Put /* @tartarus-inline */ directly above an external function definition (other marker comments may sit between), and keep inline functions free of call cycles.",
		Example:           "/* @tartarus-inline */\nt_u32 t_rotl_u32(t_u32 x, t_u32 n)\n{ ... }",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "which definition the marker meant to annotate is a design choice",
	},
	"T-EXPORT-STD": {
		ID:         "T-EXPORT-STD",
		FaultClass: FaultContract, Layer: "Export",
		Summary:           "tartarus export --std got a value or mode it does not support.",
		Rationale:         "--std c89 (default) writes prototypes plus the .c; --std c99 writes @tartarus-inline functions as static inline definitions in the amalgamated header; a C++ slice exports its own .hpp (CP 5.11).",
		Hint:              "Use --std c89 or --std c99 on an amalgamated export of a C slice.",
		Example:           "tartarus export core/t_rtmath --std c99 --out dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the consumer's C standard is the caller's choice",
	},
	"T-EXPORT-LANE": {
		ID:         "T-EXPORT-LANE",
		FaultClass: FaultContract, Layer: "Export",
		Summary:           "tartarus export --lane named no registry lane, or the lane's types header could not be generated.",
		Rationale:         "An export ships the generated tartarus_types.h and the sync backend of the lane it targets (CP 5.12), so the lane must be one the registry knows.",
		Hint:              "Pass a lane from tartarus doctor (for example --lane x86_64-gcc or --lane dos16), or omit --lane for the host lane.",
		Example:           "tartarus export core/t_rtmath --lane dos16 --out dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "the target lane is the caller's choice",
	},
	"T-EXPORT-IO": {
		ID:         "T-EXPORT-IO",
		FaultClass: FaultInfrastructure, Layer: "Export",
		Summary:           "I/O failure reading slice sources or writing exported artifacts.",
		Rationale:         "Exporter must read all slice/dep sources and write output files cleanly.",
		Hint:              "Verify source files exist and --out directory is writable.",
		Example:           "tartarus export ./my_slice --out /tmp/dist",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "source existence and output-directory writability are filesystem problems outside the tree",
	},
	"T-EXPORT-NO-COMPILER": {
		ID:         "T-EXPORT-NO-COMPILER",
		FaultClass: FaultInfrastructure, Layer: "Export",
		Summary:           "No host C89 compiler (gcc/clang) found to standalone-verify exported files.",
		Rationale:         "tartarus export automatically compile-checks exported files unless --no-verify is passed.",
		Hint:              "Install gcc/clang on the host or pass '--no-verify' to skip standalone compile verification.",
		Example:           "tartarus export ./my_slice --out ./dist --no-verify",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "installing a host compiler is a machine provisioning step, not a code change",
	},
	"T-EXPORT-VERIFY": {
		ID:         "T-EXPORT-VERIFY",
		FaultClass: FaultCompile, Layer: "Export",
		Summary:           "Exported standalone files failed strict C89 (-std=c89 -pedantic-errors -Werror) or C++17 compile check.",
		Rationale:         "Guarantees consumers can drop exported files into C89 or C++17 builds with zero warnings.",
		Hint:              "Inspect the compiler error in the export verify log and ensure slice headers/sources are self-contained.",
		Example:           "gcc -std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 -c my_slice.c",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "making exported headers self-contained requires design choices about include structure",
	},
	"T-BUILD-MANIFEST": {
		ID:         "T-BUILD-MANIFEST",
		FaultClass: FaultContract, Layer: "Build",
		Summary:           "Slice manifest (tartarus.json) could not be loaded or validated for build.",
		Rationale:         "tartarus build reads slice sources, dependencies, and compliance tier from tartarus.json before compiling.",
		Hint:              "Fix the manifest error reported in the message and re-run 'tartarus build'.",
		Example:           "tartarus build examples/ringbuf --target native",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "manifest fields such as compliance tier and sources reflect slice design choices",
	},
	"T-BUILD-UNSUPPORTED-TARGET": {
		ID:         "T-BUILD-UNSUPPORTED-TARGET",
		FaultClass: FaultContract, Layer: "Build",
		Summary:           "The slice compliance tier cannot build for the requested target lane.",
		Rationale:         "Target lanes enforce data-model and language-dialect requirements (for example, c89_lp64 requires 64-bit unsigned long and cannot build on 16/32-bit DOS or 32-bit SPARC).",
		Hint:              "Choose a compatible --target (such as --target native) or migrate the slice to a portable tier.",
		Example:           "tartarus build examples/ringbuf --target dos",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "choosing a different build target or changing compliance tier is an architectural decision",
	},
	"T-BUILD-COMPILE": {
		ID:         "T-BUILD-COMPILE",
		FaultClass: FaultCompile, Layer: "Build",
		Summary:           "Sandbox compiler or archiver failed while building slice artifacts for the target lane.",
		Rationale:         "tartarus build compiles every slice source inside the sandbox with strict warnings and deterministic flags.",
		Hint:              "Inspect the compiler diagnostic output and fix the source error before rebuilding.",
		Example:           "tartarus build examples/ringbuf --target sparc --json",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "resolving target compiler or archiver errors requires source-level changes",
	},
	"T-BUILD-IO": {
		ID:         "T-BUILD-IO",
		FaultClass: FaultInfrastructure, Layer: "Build",
		Summary:           "Sandbox execution or artifact I/O failed during tartarus build.",
		Rationale:         "tartarus build must execute the target toolchain in Docker and write reproducible artifacts and BUILD.json.",
		Hint:              "Verify Docker is running, the Tartarus image is built, and the output directory is writable.",
		Example:           "tartarus build examples/ringbuf --target native --out build/ringbuf/native",
		FingerprintInputs: fpStd, FixKind: FixKindNone,
		NoMechanicalFix: "Docker availability and host filesystem permissions are infrastructure issues outside source code",
	},
	"T-M25-R11-1": {
		ID:                "T-M25-R11-1",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Conversion between a function pointer and another type (Rule 11.1).",
		Rationale:         "Calling a function through a pointer of another function type is undefined behavior, and a function pointer need not fit in an object pointer or an integer. MISRA C:2025 Rule 11.1 (Required; Mandatory in Tier 0) forbids these conversions. Tartarus reports every conversion, written or implicit, from a function-pointer type to any other type (a different function-pointer type, void *, an object pointer or an integer) and to a function-pointer type from any other type. Not reported: a function becoming a pointer to its own type, a null pointer constant becoming a function pointer, a cast to void, and a truth test of a function pointer (Rule 11.11's).",
		Hint:              "Keep each function-pointer object or table to one function-pointer type whose signature matches every function stored in it; pass data through a typed argument instead of converting the function pointer.",
		Example:           "Bad:  const void *slot = (const void *)&step_twice;\nGood: static const step_t steps[2] = { &step_twice, &step_thrice };",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the fix is a design change (one matching signature, or a typed argument for the data) that differs per site",
		Guidelines:        []string{"11.1"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R11-2": {
		ID:                "T-M25-R11-2",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Conversion to or from a pointer whose pointed-to type is not complete (Rule 11.2).",
		Rationale:         "Where a structure is only declared, its size and alignment are unknown, so a pointer converted to or from it may be misaligned or name the wrong object. MISRA C:2025 Rule 11.2 (Required; Mandatory in Tier 0) forbids these conversions. Tartarus reports every conversion, written or implicit, whose source or target points to a type not yet complete at that point (a structure or union with no definition yet, or an array of unknown size), to or from any other type, void * included. A pointer to void is not itself counted (Rule 11.5 governs it). Not reported: a null pointer constant becoming such a pointer, a cast to void, a truth test, and a conversion that only adds qualifiers to the same pointed-to type.",
		Hint:              "Keep an opaque handle in its own pointer type end to end; only the slice that defines the structure converts or reads it.",
		Example:           "Bad:  const struct peer *p = (const struct peer *)&boxes[0];\nGood: const box_t *b = box_get(0U); t = box_total(b);",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "keeping the handle in its own type changes the interface at each site",
		Guidelines:        []string{"11.2"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R17-12": {
		ID:                "T-M25-R17-12",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Function named without a call or a preceding & (Rule 17.12).",
		Rationale:         "A bare function name silently becomes a pointer, so a missing argument list or a test of the function itself (if (f)) reads like a call that never happens. MISRA C:2025 Rule 17.12 (Advisory; Required in Tier 0 by the GRP) allows a function's name only as the function a call calls or as the operand of a unary &. Tartarus reports every other use: an initializer or table entry, an assignment, an argument, a return value, a comparison, a cast and a truth test. Parentheses around the name do not change the use ((f)(x) is a call).",
		Hint:              "Write &name to take the function's address, or call it with an argument list.",
		Example:           "Bad:  step = step_thrice;  static const step_t steps[1] = { step_twice };\nGood: step = &step_thrice;  static const step_t steps[1] = { &step_twice };",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "adding & keeps the value, but a bare name may instead be a missing call (if (f)), so the intended form is a choice per site",
		Guidelines:        []string{"17.12"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R17-13": {
		ID:                "T-M25-R17-13",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "const or volatile on a function type (Rule 17.13).",
		Rationale:         "A typedef can name a function type, and const or volatile written beside that name lands on the function type, not on a pointer. C leaves the meaning undefined: one compiler drops the qualifier, another refuses it, and older GNU C read it as a promise about the function. The writer almost always wanted a pointer that cannot change. MISRA C:2025 Rule 17.13 (Required; Mandatory in Tier 0) forbids it. Tartarus reports every const or volatile written on a function type: in a typedef, an object, a parameter, a structure member, a return type, a cast or sizeof. A const pointer to a function (step_fn *const p) is a different type and is not reported.",
		Hint:              "Delete the qualifier; where the pointer must not change, qualify the pointer: name its type (typedef step_fn *step_t; const step_t p) or write step_fn *const p.",
		Example:           "typedef t_u32 step_fn(t_u32 n); typedef step_fn *step_t;\nBad:  const step_fn *step = &step_twice;  static void run(const step_fn step);\nGood: step_fn *const step = &step_twice;  static void run(const step_t step);",
		FingerprintInputs: fpStd,
		FixKind:           FixKindMachine,
		Guidelines:        []string{"17.13"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R18-9": {
		ID:                "T-M25-R18-9",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Array of a temporary value converted to a pointer (Rule 18.9).",
		Rationale:         "An array member of a structure or union value (a call's result, an assignment, a conditional or a comma expression) lives only until the end of the full expression, so a pointer to it dangles at once, and writing through it is undefined behavior. C90 does not convert such an array at all, so code that relies on it does not port. MISRA C:2025 Rule 18.9 (Required; Mandatory in Tier 0) forbids the conversion. Tartarus reports every array-to-pointer conversion whose array is not an lvalue, subscripting included.",
		Hint:              "Store the structure or union value in a local object first, then index or pass the local object's array member.",
		Example:           "Bad:  return make_quad(s).bytes[2];\nGood: const quad_t q = make_quad(s); return q.bytes[2];",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the local object's name, type and scope are chosen per site",
		Guidelines:        []string{"18.9"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R20-1": {
		ID:                "T-M25-R20-1",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "An include appears after program text in the same file (Rule 20.1).",
		Rationale:         "Late includes make declarations depend on where the header enters the file. Comments and other directives may precede an include.",
		Hint:              "Group includes before the first declaration in each source and header.",
		Example:           "Bad:\nint x;\n#include \"local.h\"\nGood:\n#include \"local.h\"\nint x;",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "moving an include can change which macros and names are visible",
		Guidelines:        []string{"20.1"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R20-2": {
		ID:                "T-M25-R20-2",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A header name contains a quote, backslash or comment opener (Rule 20.2).",
		Rationale:         "Quotes, backslashes and comment openers inside header names can change how a tool reads the path.",
		Hint:              "Use portable names and single forward slashes between directories.",
		Example:           "Bad:\n#include \"lib//one.h\"\nGood:\n#include \"lib/one.h\"",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the portable replacement depends on the file system and search paths",
		Guidelines:        []string{"20.2"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R20-6": {
		ID:                "T-M25-R20-6",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A directive occurs inside a macro argument (Rule 20.6).",
		Rationale:         "Tools may disagree about which tokens belong to the argument when a directive interrupts a macro call.",
		Hint:              "Choose the value outside the invocation and pass it as one argument.",
		Example:           "Bad:\nPICK(\n#if FLAG\n1\n#else\n0\n#endif\n)\nGood:\nPICK(FLAG)",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the selection must preserve the intended argument in every configuration",
		Guidelines:        []string{"20.6"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R20-8": {
		ID:                "T-M25-R20-8",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A conditional directive evaluates to a value outside 0 and 1 (Rule 20.8).",
		Rationale:         "Treating every nonzero value as true can hide an incorrect configuration value or a missing comparison.",
		Hint:              "Use an explicit comparison in #if and #elif expressions.",
		Example:           "Bad:\n#if COUNT\n#endif\nGood:\n#if COUNT != 0\n#endif",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the intended comparison depends on the meaning of the value",
		Guidelines:        []string{"20.8"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R20-15": {
		ID:                "T-M25-R20-15",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "#define or #undef of a reserved name (Rule 20.15).",
		Rationale:         "Defining or removing a name the compiler or the library owns changes how their headers read, with no message. Feature-test macros are such names: they make a program depend on what one system chose to declare.",
		Hint:              "Use a macro name of your own without a leading underscore. For a feature-test macro, ask the capability probe (arch/<lane>/os_decls.json, core/t_os), never define it.",
		Example:           "Bad:\n#define _GNU_SOURCE\nGood:\n#include \"t_os.h\"",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "removing or renaming the directive changes which declarations are visible",
		Guidelines:        []string{"20.15"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R21-15": {
		ID:                "T-M25-R21-15",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "memcpy, memmove or memcmp given pointers to different types (Rule 21.15).",
		Rationale:         "The three functions take void pointers, so the compiler accepts any two objects. Copying bytes into a structure, or an int array into a short array, then depends on padding, byte order and type sizes, which differ between targets. MISRA C:2025 Rule 21.15 (Required; Mandatory in Tier 0) asks for pointers to compatible types. Tartarus reads each argument as written: an array counts as its element type, a cast to void * is looked through, and const or volatile on the pointed-to type itself does not matter. char, signed char and unsigned char are three different types, and &array is not a pointer to an element. A void * against a typed pointer is reported; two void * arguments are not.",
		Hint:              "Pass two pointers to the same type; move a record to or from bytes field by field, through an accessor or a pack and an unpack function.",
		Example:           "Bad:  (void)memcpy(&rec, bytes, sizeof(rec));  /* bytes is const t_u8 * */\nGood: rec.key = (t_u32)bytes[0] | ((t_u32)bytes[1] << 8U);  (void)memcpy(&rec, &other, sizeof(rec));",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "an accessor, a pack or unpack function, or another buffer type depends on what the bytes mean at each site",
		Guidelines:        []string{"21.15"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R11-4": {
		ID:                "T-M25-R11-4",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Conversion between a pointer and an arithmetic value.",
		Rationale:         "A number need not represent a valid, aligned address. Encoding a pointer as a number can also lose information.",
		Hint:              "Use a linker-placed register struct for MMIO, a fixmap window for discovered devices, a handle or index for identity, or a t_bytes_t view for hashing or printing.",
		Example:           "extern volatile struct device_regs device; /* placed by the linker */",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the replacement depends on the device mapping or intended use of the address",
		Guidelines:        []string{"11.4"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R11-11": {
		ID:                "T-M25-R11-11",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A condition or logical operator tests a pointer implicitly.",
		Rationale:         "An explicit null check makes it clear whether the branch handles a missing pointer or a present one.",
		Hint:              "Compare the pointer with NULL using != or ==.",
		Example:           "if (p != NULL) { use(p); }",
		FingerprintInputs: []string{"rule", "file", "symbol"},
		FixKind:           FixKindMachine,
		Guidelines:        []string{"11.11"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R5-1": {
		ID:                "T-M25-R5-1",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "An external name exceeds the lane limit or shares its significant prefix with another name (Rule 5.1).",
		Rationale:         "A linker that ignores a suffix can bind a call or object reference to the wrong definition, even across separately compiled files.",
		Hint:              "Keep the slice prefix and shorten the suffix so each external name is unique within the lane limit.",
		Example:           "Bad:\nvoid pool_release_all_allocated_blocks(void);\nGood:\nvoid pool_release_all(void);",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the author must choose a shorter name and update all callers",
		Guidelines:        []string{"5.1"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R5-10": {
		ID:                "T-M25-R5-10",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A declaration uses a name reserved for the compiler or the C library (Rule 5.10).",
		Rationale:         "The compiler and the library may use these names for themselves, so a program that declares one can change or lose the meaning of code it never sees. Every name that begins with an underscore counts, and so do the macro names of the standard headers in the slice's C standard and the words C23 turned into keywords. The library's functions, objects and types count at file scope and for every declaration with external linkage.",
		Hint:              "Include the standard header when the library's own name is meant; otherwise pick a name with the slice's prefix and no leading underscore.",
		Example:           "Bad:\nvoid _exit(int code);\nGood:\nvoid app_stop(int code);",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "a rename reaches every use, also in other translation units",
		Guidelines:        []string{"5.10"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R10-2": {
		ID:                "T-M25-R10-2",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Arithmetic on a character value outside the digit and letter offset forms (Rule 10.2).",
		Rationale:         "A character holds a code in the execution character set, not a number, so adding or subtracting characters depends on that set's layout. MISRA C:2025 Rule 10.2 (Required; Mandatory in Tier 0) limits + and - on character operands. Tartarus keeps three forms that read as conversions: c - '0' (digit value), c - 'a' or c - 'A' (letter offset), and c + <numeric integer constant> (a constant that is not itself a character) stored straight back into a char. Every other + or - with a character operand is reported, including '0' + n for a variable n, char + char ('0' + (char)d), c - 1 and pointer + char. The categories come from the shared essential-type helper (t_bool is the Boolean type).",
		Hint:              "Keep byte data in t_u8 and cast character constants to it ((t_u8)'0'); convert a digit or letter with c - '0', c - 'a' or c - 'A'; or map values through a lookup table (\"0123456789\"[d]).",
		Example:           "Bad:  buf[i] = (char)('0' + (int)(v % 10U));\nGood: static const char digits[] = \"0123456789\"; buf[i] = digits[v % 10U];",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the replacement (a lookup table, byte arithmetic in t_u8 or an offset form) depends on what the arithmetic means at each site",
		Guidelines:        []string{"10.2"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R10-5": {
		ID:                "T-M25-R10-5",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Explicit cast to an essential type that cannot carry the value's meaning (Rule 10.5).",
		Rationale:         "A cast keeps the bits and drops the meaning when it crosses unrelated essential-type categories. MISRA C:2025 Rule 10.5 (Advisory; Required in Tier 0 by the GRP) asks for casts that stay meaningful. Tartarus reports a cast to a Boolean type from anything but a Boolean, a cast of a Boolean to anything but a Boolean, a cast to an enum type from anything but the same enum, and casts between character and floating types. t_bool and T_TRUE/T_FALSE are the Boolean type and constants; constants of an enum with neither tag nor typedef name are signed numbers.",
		Hint:              "Turn a Boolean into a number with a choice (b == T_TRUE) ? 1U : 0U and a number into a Boolean with a comparison (x != 0U); map other values into an enum with a switch or lookup table.",
		Example:           "Bad:  n += (t_u32)(a == b);  k = (color_t)raw;\nGood: n += (a == b) ? 1U : 0U;  k = colors[raw % 3U];",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the meaningful conversion (a comparison, a choice, or a switch or table onto the enum) differs per site",
		Guidelines:        []string{"10.5"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R14-1": {
		ID:                "T-M25-R14-1",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Loop counter with floating type (Rule 14.1).",
		Rationale:         "Rounding makes the number of iterations of a floating loop counter depend on the platform's arithmetic, so a loop can run once more or once less on another lane. MISRA C:2025 Rule 14.1 (Required; Mandatory in Tier 0) forbids floating loop counters. Tartarus reports a for, while or do loop when a floating variable, or a floating field reached through one, decides when the loop ends (read in the controlling expression or in the condition of an if that breaks out of the loop) and is modified inside the loop: assigned, incremented or decremented, or its address taken. The check is per function; a counter modified only through a pointer held elsewhere is not seen.",
		Hint:              "Count iterations with an integer (t_u32) and compute the floating value from the count inside the loop (x = start + ((double)i * step)).",
		Example:           "Bad:  for (x = 0.0; x < 1.0; x += 0.1) { use(x); }\nGood: for (i = 0U; i < 10U; ++i) { x = (double)i * 0.1; use(x); }",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the integer counter's range and step must be chosen so the loop keeps its exact iteration count",
		Guidelines:        []string{"14.1"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R17-7": {
		ID:                "T-M25-R17-7",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Non-void function return value discarded without an explicit (void) cast (Rule 17.7, Dir 4.7).",
		Rationale:         "MISRA C:2025 Rule 17.7 (Required; Mandatory in Tier 0) requires every non-void return value to be used or explicitly cast to (void), and Dir 4.7 requires checking returned error information. Silently discarding a <slice>_status_t return hides failures.",
		Hint:              "Check the returned _status_t or value first (handle errors); use (void) only for results that carry no information.",
		Example:           "Bad:  foo_step(ctx);\nGood: st = foo_step(ctx); if (st != T_FOO_OK) { return st; }  /* or (void)foo_info(); */",
		FingerprintInputs: []string{"rule", "file", "symbol"},
		FixKind:           FixKindSuggested,
		Guidelines:        []string{"17.7", "Dir 4.7"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R18-2": {
		ID:                "T-M25-R18-2",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Pointer subtraction between pointers not provably into the same array (Rule 18.2).",
		Rationale:         "Subtracting two pointers that do not address the same array object (or one past its end) is undefined behavior under MISRA C:2025 Rule 18.2 (Required; Mandatory in Tier 0). Because general pointer provenance is undecidable, Tartarus accepts subtraction only when both operands derive from the same declared object or tracked pointer variable in the same function or translation-unit initializer, and flags unknown provenance (parameters, function results, loads through pointers).",
		Hint:              "Replace pointer subtraction with integer array indices or offsets into the same array, or pass a base pointer and index instead of two independent pointers.",
		Example:           "Bad:  ptrdiff_t d = &b[1] - &a[1];\nGood: t_u32 diff = idx_b - idx_a;  /* or &a[3] - &a[1] within one array */",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "replacing pointer subtraction with array indices or offsets requires redesigning the data flow",
		Guidelines:        []string{"18.2"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R18-3": {
		ID:                "T-M25-R18-3",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Relational comparison between pointers not provably into the same object (Rule 18.3).",
		Rationale:         "Ordering pointers with <, <=, >, or >= when they do not address the same object (or one past its end) is undefined behavior under MISRA C:2025 Rule 18.3 (Required; Mandatory in Tier 0). Because general pointer provenance is undecidable, Tartarus accepts relational comparison only when both operands derive from the same declared object or tracked pointer variable in the same function or translation-unit initializer, and flags unknown provenance (parameters, function results, loads through pointers). Equality (== and !=) and NULL comparisons are excluded.",
		Hint:              "Replace address ordering with integer array indices or t_pool handles instead of comparing pointer addresses.",
		Example:           "Bad:  if (a < b) { ... }\nGood: if (idx_a < idx_b) { ... }  /* or p < &arr[4] within one array */",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "replacing pointer address ordering with integer indices or t_pool handles is a data-model decision",
		Guidelines:        []string{"18.3"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-D4-5": {
		ID:                "T-M25-D4-5",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Two identifiers have look-alike spellings (Dir 4.5).",
		Rationale:         "A reader can mistake one name for another in the same scope. Compare file and external names and macros across the slice. Ignore case, repeated underscores and the differences within l/I/1, O/0, S/5, Z/2, B/8, rn/m and vv/w.",
		Hint:              "Rename one identifier so the names differ by a whole word.",
		Example:           "Use total_count and item_count instead of total and tota1.",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "choosing a meaningful new name requires a design decision",
		Guidelines:        []string{"Dir 4.5"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-D4-6": {
		ID:                "T-M25-D4-6",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A declaration uses a basic integer type instead of a sized typedef (Dir 4.6).",
		Rationale:         "The width of short, int and long changes between lanes (int is 16 bits on DOS, long is 64 bits on LP64), so an object declared with them hides its storage size. Objects, parameters, fields, return types and typedef targets use t_u8, t_i8, t_u16, t_i16, t_u32 and t_i32 (or the t_u64 API) instead. Plain char stays the character type, typedef names such as size_t are accepted as written, and main's result and argc keep int, as the environment sizes them.",
		Hint:              "Declare it with a sized typedef from tartarus_types.h (t_u8, t_i8, t_u16, t_i16, t_u32, t_i32) or the t_u64 API for 64-bit values; plain char stays for text.",
		Example:           "Bad:  unsigned int count; static int find(long key);\nGood: t_u32 count; static t_i32 find(t_i32 key);",
		FingerprintInputs: fpStd,
		FixKind:           FixKindSuggested,
		Guidelines:        []string{"Dir 4.6"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-D4-8": {
		ID:                "T-M25-D4-8",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A unit sees a struct or union complete but only handles pointers to it (Dir 4.8).",
		Rationale:         "A translation unit that never touches a type's members, size or storage does not need its definition, and seeing it invites changes the owning unit does not expect. Each non-test unit is judged on its own: a member access, sizeof, _Alignof or offsetof, an object, field, parameter or return of the type (arrays included), any expression of the type and pointer arithmetic on it all need the type complete, so Tier 0's caller-supplied storage keeps its complete header. Only types defined in the slice's own headers are judged; test and spill units are exempt.",
		Hint:              "Split the header: <slice>.h keeps 'typedef struct x_s x_t;' and the functions, <slice>_impl.h defines 'struct x_s { ... };', and only the units that touch members, sizeof or storage include <slice>_impl.h.",
		Example:           "x.h:      typedef struct x_s x_t;  t_u32 x_len(const x_t *x);\nx_impl.h: #include \"x.h\"  struct x_s { t_u32 len; };  (x.c and storage owners include it)\nx_use.c:  #include \"x.h\"  t_u32 twice(const x_t *x) { return x_len(x) * 2U; }",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "splitting a header into an opaque and an implementation part restructures the slice's includes and its locked header",
		Guidelines:        []string{"Dir 4.8"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-D4-13": {
		ID:                "T-M25-D4-13",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A handle from a declared acquirer can reach the end of its function still open (Dir 4.13).",
		Rationale:         "A handle a function acquires and neither releases, returns nor hands to its caller leaks on that path. The intraprocedural check follows the pairs a header declares with @tartarus-resource (t_os_open and its kin with t_os_close) and treats the handle as held only once the acquirer reported success. Whole programs are checked at run time and by L5.",
		Hint:              "Release the handle on every path, error paths included, or hand it to the caller through an out-parameter or the return value.",
		Example:           "Bad:  if (t_os_temp_open(os, &fd) == T_OS_OK) { if (n > 1U) { st = T_OS_ERR_ARG; } else { (void)t_os_close(os, fd); } }\nGood: close fd on both branches.",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "which path must release the handle, and whether it belongs to the caller, depends on the function's contract",
		Guidelines:        []string{"Dir 4.13"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-D4-14": {
		ID:                "T-M25-D4-14",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "External input reaches a sensitive operation without validation (Dir 4.14).",
		Rationale:         "A return value or output from a t_os or t_host dependency can exceed local limits. The intraprocedural check follows assignments and arithmetic to array indices, copy and fill sizes, loop bounds, shift counts and divisors. Review across functions is still required.",
		Hint:              "Validate against the buffer capacity or documented range before use, with a dominating comparison or a declared taint_sanitizers function.",
		Example:           "Bad:  x = a[n];\nGood: if (n < capacity) { x = a[n]; }",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the valid input range and error response depend on the caller's contract",
		Guidelines:        []string{"Dir 4.14"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-D4-15": {
		ID:                "T-M25-D4-15",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Floating-point boundary operation lacks a dominating guard (Dir 4.15).",
		Rationale:         "Floating-point division by zero, out-of-domain math calls, and out-of-range float-to-integer conversions can silently produce infinity, NaN, or undefined behavior, violating MISRA C:2025 Directive 4.15 (Required; Mandatory in Tier 0). Static checking requires a dominating comparison or range guard in the same or an enclosing block; runtime L4-asan-ubsan checks float-cast-overflow and float-divide-by-zero dynamically.",
		Hint:              "Guard the floating-point divisor against zero, test domain-limited call arguments against the function domain, or test float-to-integer inputs against both lower and upper bounds before converting.",
		Example:           "Bad:  return a / b;\nGood: if (b > 0.0f) { return a / b; } return 0.0f;",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "choosing the safe guard threshold, fallback value, or clamp bound for a floating-point boundary is a domain decision",
		Guidelines:        []string{"Dir 4.15"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R18-6": {
		ID:                "T-M25-R18-6",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Address of an automatic object escapes its lifetime (Rule 18.6).",
		Rationale:         "Copying the address of an automatic object (or a decayed local array) to storage that outlives it leaves a dangling pointer and violates MISRA C:2025 Rule 18.6 (Required; Mandatory in Tier 0). Tartarus checks intraprocedural escapes via return, stores through pointer or struct parameters, stores into file-scope or static pointers, and stores into enclosing-block locals; callee-stored pointers are not tracked.",
		Hint:              "Pass caller-supplied storage as a parameter (Q20) or return an index/handle instead of an automatic object's address.",
		Example:           "Bad:  int x = 1; return &x;\nGood: *out = 1;  /* fill caller-supplied storage or return an index/handle */",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "replacing an escaping stack address with caller-supplied storage or an index/handle requires changing the function API",
		Guidelines:        []string{"18.6"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-M25-R19-3": {
		ID:                "T-M25-R19-3",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Union member read after a different member was stored (Rule 19.3).",
		Rationale:         "Reading a union through a member other than the one last written relies on representation layout and is forbidden by MISRA C:2025 Rule 19.3 (Required; Mandatory in Tier 0). Pointer and parameter cases are closed by the tagged-union rule.",
		Hint:              "Keep reading the member that was last stored, or use the tagged-union pattern (checked tag on every read).",
		Example:           "Bad:  u.as_u32 = x; return u.as_i32;\nGood: u.as_u32 = x; return u.as_u32;  /* or use a tagged-union struct */",
		FingerprintInputs: []string{"rule", "file", "symbol"},
		FixKind:           FixKindNone,
		NoMechanicalFix:   "the intended union member is a design decision",
		Guidelines:        []string{"19.3"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
	},
	"T-L1-TAGGED-UNION": {
		ID:                 "T-L1-TAGGED-UNION",
		FaultClass:         FaultStatic,
		Layer:              "L1",
		Summary:            "Unions are permitted only inside a tagged-variant struct with guarded reads and paired tag stores (replaces Disapplied Rule 19.2).",
		Rationale:          "MISRA C:2025 Rule 19.2 is Disapplied in the Tier 0 GRP and replaced by this stricter Tartarus rule: a union may appear only as the second field of a struct whose first field is an enum or t_u8/t_u16 tag (with no bit-fields), every payload read must be guarded by a switch or if test on that tag in the same function, and every payload store must be accompanied by a tag store in the same block. Rule 19.3 remains enforced underneath.",
		Hint:               "Wrap the union as the second field of a struct immediately after an enum or t_u8/t_u16 tag (no bit-fields), guard every payload read with switch(v.tag) or if(v.tag == ...), and set v.tag in the same compound statement as every payload store.",
		Example:            "Bad:  union raw { t_u32 a; t_i32 b; };\nGood: typedef enum { V_A = 0, V_B = 1 } v_tag_t;\n      typedef struct { v_tag_t tag; union { t_u32 a; t_i32 b; } u; } v_t;\n      v.tag = V_A; v.u.a = x; if (v.tag == V_A) { out = v.u.a; }",
		FingerprintInputs:  []string{"rule", "file", "symbol"},
		FixKind:            FixKindNone,
		NoMechanicalFix:    "designing a tagged-variant enum and tag-guarded control flow is an API and data-model decision",
		Guidelines:         []string{"19.2"},
		Claim:              ClaimTartarus,
		Dialects:           []string{"c89", "c99", "c11", "c17", "c23"},
		GuidelineDialects:  dialectsMisraC,
		ReplacesDisapplied: true,
	},
	"T-M25-OS-CONFINE": {
		ID:                "T-M25-OS-CONFINE",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "A Tier 0 file uses an OS interface outside core/t_os, or anything from <stdio.h> or <time.h> (CP 8.21).",
		Rationale:         "OS interfaces live only in the core/t_os adapter family (Q39b), so its resource and error handling (Rules 22.1, 22.3, 22.7-22.10) is proved by inspecting one module, and stdio and time stay out of Tier 0 altogether, t_os included (Q39; Rules 21.6, 21.10). It reports an OS header (<unistd.h>, <fcntl.h>, <sys/*.h>, <windows.h>, <errno.h>, <dirent.h>) included outside a slice named t_os, and every use of a name declared or defined in such a header, or in <stdio.h> or <time.h> (whose includes are T-L1-BANNED-HEADER), as well as FILE, EOF and errno wherever they come from. Tier 1-3 code keeps MISRA's Rules 21.6 and 21.10 through Cppcheck and the banned-library table.",
		Hint:              "Write through core/t_host (t_host_out, t_host_write_file, t_host_read_file) or call core/t_os (t_os_*) over t_bytes_t buffers and t_os status codes; only core/t_os includes OS headers or reads errno.",
		Example:           "Bad:  #include <unistd.h> ... (void)write(1, msg, n);\nGood: (void)t_host_out(msg);   /* msg is a t_bytes_t */",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "moving an OS call behind core/t_host or core/t_os changes the slice's dependencies and error handling",
		Guidelines:        []string{"22.1", "22.3", "22.7", "22.8", "22.9", "22.10", "21.6", "21.10"},
		Claim:             ClaimTartarus,
		Dialects:          []string{"c89", "c99", "c11", "c17", "c23"},
		GuidelineDialects: dialectsMisraC,
	},
	// --- CP 8.1: MISRA C:2025 harness selftest rules (excluded from release explain --list) ---
	"T-M25-R0-0": {
		ID:                "T-M25-R0-0",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Selftest rule verifying the native MISRA C:2025 lint, fix-it, and fixture pipeline.",
		Rationale:         "Exercises Misra25Visitor, structured fixes[], fingerprint stability, and TestMisra25 end to end.",
		Hint:              "Rename the selftest function from 'm25_example_bad' to 'm25_example_ok'.",
		Example:           "Bad:  static t_u32 m25_example_bad(t_u32 x)\nGood: static t_u32 m25_example_ok(t_u32 x)",
		FingerprintInputs: fpStd,
		FixKind:           FixKindSuggested,
		Guidelines:        []string{"0.0"},
		Claim:             ClaimMisra,
		Dialects:          dialectsMisraC,
		Selftest:          true,
	},
	"T-L1-SELFTEST-T0": {
		ID:                "T-L1-SELFTEST-T0",
		FaultClass:        FaultStatic,
		Layer:             "L1",
		Summary:           "Selftest rule verifying Tier 0-only scope gating and Tartarus-claim dialect selection.",
		Rationale:         "Exercises SCOPE_TIER0 skipping under --compliance=tier1 and CLAIM_TARTARUS execution across C23 and C++.",
		Hint:              "Rename the Tier 0 selftest function from 'm25_example_tier0_bad'.",
		Example:           "Bad:  static t_u32 m25_example_tier0_bad(t_u32 x)\nGood: static t_u32 m25_example_ok(t_u32 x)",
		FingerprintInputs: fpStd,
		FixKind:           FixKindNone,
		NoMechanicalFix:   "selftest fixture identifier rename is controlled by the harness test case",
		Claim:             ClaimTartarus,
		Dialects:          dialectsAllCAndCx,
		Selftest:          true,
	},
}

// LookupRule resolves a Tartarus rule ID (exact or dynamic family like T-MISRA-10.3 / T-CPPCHECK-*)
// to a complete RuleDoc with Summary, Rationale, Hint, and Example.
func LookupRule(ruleID string) (RuleDoc, bool) {
	doc, ok := lookupRuleRaw(ruleID)
	if !ok {
		return doc, false
	}
	return withCWE(doc), true
}

// lookupRuleRaw is LookupRule without the CWE tags (CP 8.17).
func lookupRuleRaw(ruleID string) (RuleDoc, bool) {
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
			FaultClass:        FaultStatic,
			Guidelines:        []string{num},
			Claim:             ClaimMisra,
			Dialects:          dialectsMisraC,
			GuidelineDialects: slices.Clone(dialectsMisraC),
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
			FaultClass:        FaultStatic,
			Claim:             ClaimTartarus,
			Dialects:          dialectsAllCAndCx,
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
		base.FaultClass = FaultStatic // a strict-C89 warning flag from the L1 clang gate
		return base, true
	}

	// Dynamic L4 compile suffix: T-L4-*-COMPILE
	if strings.HasSuffix(upper, "-COMPILE") {
		stem := strings.TrimSuffix(upper, "-COMPILE")
		if base, ok := ruleRegistry[stem]; ok {
			base.ID = upper
			base.Summary = fmt.Sprintf("%s compilation failed.", stem)
			base.FaultClass = FaultCompile
			return base, true
		}
	}

	return RuleDoc{}, false
}

// AllRules returns all public statically registered RuleDocs sorted by ID
// (excluding harness-only Selftest rules, CP 8.1).
func AllRules() []RuleDoc {
	out := make([]RuleDoc, 0, len(ruleRegistry))
	for _, doc := range ruleRegistry {
		if doc.Selftest {
			continue
		}
		out = append(out, withCWE(doc))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// AllRegisteredRules returns every statically registered RuleDoc sorted by ID,
// including harness-only Selftest rules (for test and fixture validation).
func AllRegisteredRules() []RuleDoc {
	out := make([]RuleDoc, 0, len(ruleRegistry))
	for _, doc := range ruleRegistry {
		out = append(out, withCWE(doc))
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
	if len(doc.Guidelines) > 0 {
		fmt.Fprintf(&b, "  Guidelines: %s\n", strings.Join(doc.Guidelines, ", "))
	}
	b.WriteString(formatRuleCWE(doc))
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
