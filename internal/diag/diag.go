package diag

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/misra"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

const (
	StatusPass             = "pass"
	StatusFail             = "fail"
	StatusSkipped          = "skipped"
	StatusAbortAndEscalate = "abort_and_escalate"

	PhaseContract = "contract"
	PhaseVerify   = "verify"
	PhaseDoctor   = "doctor"
	PhaseTriage   = "triage"
	PhaseRatchet  = "ratchet"
	PhaseAdopt    = "adopt"
)

// ReportSchemaVersion is the wire schema version stamped into every Report
// (report_schema) and described by schemas/report.v2.json.
const ReportSchemaVersion = 2

// DefaultMaxDiagnostics is the D3 default diagnostic budget: at most this many
// fingerprint groups are shown. 0 means unlimited (--max-diagnostics 0).
const DefaultMaxDiagnostics = 50

// maxRelatedPerGroup is how many further locations of a grouped finding are
// listed in related[] (D3: "up to 3 further locations").
const maxRelatedPerGroup = 3

// Fix applicability values (Diagnostic.Fixes[].applicability).
const (
	ApplicabilityMachine   = "machine"
	ApplicabilitySuggested = "suggested"
	ApplicabilityNone      = "none"
)

// RatchetSummary describes shrink-only brownfield L1 baseline evaluation results.
type RatchetSummary struct {
	BaselineBefore int  `json:"baseline_before"`
	BaselineAfter  int  `json:"baseline_after"`
	ShrunkBy       int  `json:"shrunk_by"`
	Suppressed     int  `json:"suppressed,omitempty"`
	DebtCleared    bool `json:"debt_cleared"`
}

// Summary carries the pre-budget totals of a report (D3): the budget only trims
// what is printed, so an agent can always see how much work remains.
// ByRule and ByGate count individual findings (not groups), Total is the number
// of individual findings before grouping and budget, Shown is the number of
// groups actually printed, and Truncated reports whether groups were dropped.
type Summary struct {
	ByRule    map[string]int `json:"by_rule"`
	ByGate    map[string]int `json:"by_gate"`
	Total     int            `json:"total"`
	Shown     int            `json:"shown"`
	Truncated bool           `json:"truncated"`
}

// Diagnostic represents a single normalized Tartarus finding across any gate.
// Occurrences is 1 for a finding that stands alone and N for a group of N
// findings that share one fingerprint (D3).
type Diagnostic struct {
	Gate        string `json:"gate"`
	Tool        string `json:"tool"`
	RuleID      string `json:"rule_id"`
	Severity    string `json:"severity"`
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitempty"`
	Column      int    `json:"column,omitempty"`
	Message     string `json:"message"`
	Hint        string `json:"hint,omitempty"`
	Fingerprint string `json:"fingerprint"`
	Occurrences int    `json:"occurrences"`
	// RepeatOfAttempt (CP 1.3) is the earlier failed verify attempt in which
	// this fingerprint already appeared; 0 (omitted) when it is new.
	RepeatOfAttempt int              `json:"repeat_of_attempt,omitempty"`
	Related         []Location       `json:"related,omitempty"`
	Fixes           []Fix            `json:"fixes,omitempty"`
	FaultClass      string           `json:"fault_class,omitempty"`
	Provenance      *ProvenanceEntry `json:"provenance,omitempty"`
}

// Location is a secondary place a diagnostic points at. Only Message is
// required, so a finding can reference an address or instruction text that has
// no file position.
type Location struct {
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
	Message string `json:"message"`
}

// Range is the 1-based source range a Fix rewrites.
type Range struct {
	StartLine int `json:"start_line"`
	StartCol  int `json:"start_col"`
	EndLine   int `json:"end_line"`
	EndCol    int `json:"end_col"`
}

// Fix is a repair proposal for a diagnostic. Applicability is one of
// ApplicabilityMachine, ApplicabilitySuggested or ApplicabilityNone;
// NoMechanicalFixReason explains ApplicabilityNone.
type Fix struct {
	ID                    string `json:"id"`
	Range                 Range  `json:"range"`
	Replacement           string `json:"replacement"`
	Applicability         string `json:"applicability"`
	NoMechanicalFixReason string `json:"no_mechanical_fix_reason,omitempty"`
}

// ProvenanceEntry is the provenance of one lane/toolchain pair behind a result
// (CP 3.3, D18). Lane names the execution lane (internal/lanes),
// ToolchainSource is pinned_image, user_supplied or substitute, and entries with
// different sources are never merged: a user_supplied or substitute toolchain
// always appears as its own entry beside the pinned one.
type ProvenanceEntry struct {
	Lane             string `json:"lane"`
	Toolchain        string `json:"toolchain,omitempty"`
	ToolchainVersion string `json:"toolchain_version,omitempty"`
	ToolchainSource  string `json:"toolchain_source"`
	Emulator         string `json:"emulator,omitempty"`
	EmulatorVersion  string `json:"emulator_version,omitempty"`
}

// Provenance is the name CP 1.1 reserved for Diagnostic.provenance. It is now an
// alias of ProvenanceEntry, so existing &Provenance{} literals keep compiling
// while the type carries the D18 fields. New code should name ProvenanceEntry.
type Provenance = ProvenanceEntry

// GateResult captures the outcome and timing of one mechanical verification gate.
type GateResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMs int64  `json:"duration_ms"`
	Summary    string `json:"summary,omitempty"`
	// Repro (CP 1.7) is set on failed verify gates: one shell command that
	// reruns just this gate in the sandbox without consuming a retry.
	Repro string `json:"repro,omitempty"`
	// Provenance (CP 3.3, D18) records the lane(s) the gate ran on with the
	// toolchain and emulator versions behind them. A gate that runs on two lanes
	// with different toolchain sources (L4-win-llp64 with the MS SDK present) has
	// one entry per lane, and those entries are never collapsed.
	Provenance []ProvenanceEntry `json:"provenance,omitempty"`
	// NegativeProbes (CP 3.7) lists every negative probe the L4-negprobe gate
	// ran, with the class it expected and the class the run decoded.
	NegativeProbes []NegativeProbeRun  `json:"negative_probes,omitempty"`
	Sizes          []LaneSize          `json:"sizes,omitempty"`
	AsmCalls       map[string][]string `json:"asm_calls,omitempty"`
	// AsmOps (CP 6.5) counts, per lane and hot function, the instructions
	// that do work: moves, returns, end-branch markers and padding are left
	// out, so a native t_u64_add that is one add (or lea) reports 1.
	AsmOps           map[string]map[string]int `json:"asm_ops,omitempty"`
	AssertProperties map[string]AssertProperty `json:"assert_properties,omitempty"`
	// ProvenAsserts (CP 6.8) holds one record per t_hot_assert site of the
	// slice: L5-cbmc's proof status under a key that binds the site to its
	// exact inputs, harnesses and CBMC options.
	ProvenAsserts []ProvenAssert `json:"proven_asserts,omitempty"`
	// Notes (CP 7.19f) are facts about how the gate ran, such as an L5
	// harness past its time budget. A note is never a diagnostic: it changes
	// no verdict and does not stop the report from being cached.
	Notes []string `json:"notes,omitempty"`
	// Functions (CP 9.13l) is what L5-cbmc proved of each exported function.
	Functions *FunctionProofs `json:"functions,omitempty"`
	// Account (CP 9.13h) is what the gate shows that it looked at. A gate that
	// has one can pass in no other way (internal/gates/account.go).
	Account *Account `json:"account,omitempty"`
}

// NotRun is a gate, or a part of one, that did not judge the slice, and why.
type NotRun struct {
	Gate   string `json:"gate"`
	Reason string `json:"reason"`
}

// Account is the short form of a gate's account: how many things its plan
// names, a digest over their names, and, with none, why nothing was eligible.
type Account struct {
	Items  int    `json:"items"`
	Digest string `json:"digest,omitempty"`
	None   string `json:"none,omitempty"`
}

// ProvenAssert is one t_hot_assert site's L5 proof record (CP 6.8). Status is
// proven, failed or not_checked; only a proven record whose key matches the
// export input lets `tartarus export --release-hotpath` delete the site.
type ProvenAssert struct {
	Site     string `json:"site"`
	CondText string `json:"cond_text"`
	Key      string `json:"key"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

type AssertProperty struct {
	CondText  string `json:"cond_text"`
	Status    string `json:"status"`
	Instances int    `json:"instances"`
}

// SectionBytes counts the bytes of one part of a link by section family.
type SectionBytes struct {
	Text   uint64 `json:"text"`
	ROData uint64 `json:"rodata"`
	Data   uint64 `json:"data"`
	BSS    uint64 `json:"bss"`
}

// LaneSize records section and linker-region byte counts for one artifact.
type LaneSize struct {
	Lane    string            `json:"lane"`
	Text    uint64            `json:"text"`
	ROData  uint64            `json:"rodata"`
	Data    uint64            `json:"data"`
	BSS     uint64            `json:"bss"`
	Regions map[string]uint64 `json:"regions,omitempty"`
	// Own (CP 9.13g) is the slice's own share of the same link: the sections
	// of the objects built from its sources, before the linker merges strings
	// or drops what nothing calls. Tests, dependencies, the runtime and the
	// libraries are the rest. Absent when the link does not show it.
	Own *SectionBytes `json:"own,omitempty"`
}

// Negative probe outcomes (CP 3.7).
const (
	ProbeCaught     = "caught"      // the gate rejected the probe with the expected class
	ProbeBlind      = "blind"       // the probe passed: the gate did not catch it
	ProbeWrongClass = "wrong_class" // the probe failed, but with another class
	ProbeSkipped    = "skipped"     // the named gate does not run for this slice or tier
)

// NegativeProbeRun is one negative probe's result. NegativeProbe is the
// probe id from tartarus.json.
type NegativeProbeRun struct {
	NegativeProbe    string `json:"negative_probe"`
	File             string `json:"file"`
	Gate             string `json:"gate"`
	ExpectFaultClass string `json:"expect_fault_class"`
	FaultClass       string `json:"fault_class,omitempty"`
	Outcome          string `json:"outcome"`
}

// ShellQuote quotes s for a POSIX shell: plain words pass through, anything
// else is wrapped in single quotes with embedded quotes escaped.
func ShellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("/._-+=:@,%", c)) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// ReproCommand is the `repro` line of a failed gate (CP 1.7): bin is the
// tartarus binary ("tartarus" when it is on PATH, else an absolute path);
// image is included only when it is not empty.
func ReproCommand(bin, dir, gate, image string) string {
	if bin == "" {
		bin = "tartarus"
	}
	cmd := ShellQuote(bin) + " check " + ShellQuote(dir) + " --phase verify --only " + ShellQuote(gate)
	if image != "" {
		cmd += " --image " + ShellQuote(image)
	}
	return cmd
}

// Report is the unified machine- and human-readable output emitted by tartarus.
type Report struct {
	PagingState     string          `json:"paging_state,omitempty"`
	ReportSchema    int             `json:"report_schema"`
	Status          string          `json:"status"`
	Phase           string          `json:"phase"`
	Slice           string          `json:"slice,omitempty"`
	Attempt         int             `json:"attempt,omitempty"`
	MaxRetries      int             `json:"max_retries,omitempty"`
	Amendments      int             `json:"amendments,omitempty"`
	MaxAmendments   int             `json:"max_amendments,omitempty"`
	OracleDiffLines []string        `json:"oracle_diff_lines,omitempty"`
	Ratchet         *RatchetSummary `json:"ratchet,omitempty"`
	Summary         *Summary        `json:"summary,omitempty"`
	// NotRun (CP 9.13i) names each gate that had something to look at in this
	// slice and could not. The gates below it did not judge that part.
	NotRun      []NotRun     `json:"not_run,omitempty"`
	Gates       []GateResult `json:"gates"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	AssertSites *sites.Table `json:"assert_sites,omitempty"`
	// ComplianceReport (CP 3.11, D2): always set by check for the contract
	// and verify phases once the manifest loads.
	ComplianceReport *ComplianceReport `json:"compliance_report,omitempty"`
	// Claim (CP 4.4, Q6): top-level MISRA claim status (e.g. "none" for c23_strict and C++ tiers).
	Claim string `json:"claim,omitempty"`
	// LaneProfile (CP 7.13) names the test-only lane profile of a
	// check --lane-profile run: the profile directory and its os_decl
	// facts. Such a report is never cached as the lane's result.
	LaneProfile string `json:"lane_profile,omitempty"`
	// ClaimReason (CP 4.6d): human-readable reason when Claim is "none".
	ClaimReason string `json:"claim_reason,omitempty"`
	// Coverage (CP 4.3, Q6): per-dialect MISRA C:2025 floor summary.
	Coverage *FloorCoverage `json:"coverage,omitempty"`
	// GNUInventory (CP 4.5, U7): GNU extension counts and locations for Tier 3.
	GNUInventory []GNUInventoryEntry `json:"gnu_inventory,omitempty"`
	// Sandbox (CP 7.12a): the check container's resolved size.
	Sandbox *SandboxInfo `json:"sandbox,omitempty"`
	// LockOrder (CP 9.2): merged cross-TU lock acquisition graph for concurrent slices.
	LockOrder *LockOrderReport `json:"lock_order,omitempty"`
	// Stack (CP 9.10): merged cross-TU cumulative stack call graph per external entry.
	Stack *StackReport `json:"stack,omitempty"`
}

// LockOrderEdge records one directed lock-acquisition edge ("while holding From, acquire To").
type LockOrderEdge struct {
	From       string `json:"from"`
	To         string `json:"to"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Function   string `json:"function"`
	Unresolved bool   `json:"unresolved,omitempty"`
}

// LockOrderCycle records a cross-TU lock-order cycle detected by Tarjan SCC.
type LockOrderCycle struct {
	Nodes []string        `json:"nodes"`
	Edges []LockOrderEdge `json:"edges"`
}

// LockOrderReport is the merged cross-TU lock-order graph emitted on concurrent slices (CP 9.2).
type LockOrderReport struct {
	Edges  []LockOrderEdge  `json:"edges"`
	Cycles []LockOrderCycle `json:"cycles,omitempty"`
	Notes  []string         `json:"notes,omitempty"`
}

// StackPathFrame records one function along an entry point's worst-case call chain (CP 9.10).
type StackPathFrame struct {
	Function      string `json:"function"`
	File          string `json:"file"`
	Line          int    `json:"line"`
	FrameBytes    uint64 `json:"frame_bytes"`
	OverheadBytes uint64 `json:"overhead_bytes"`
}

// StackEntry records the worst-case cumulative stack usage from one external-linkage entry point (CP 9.10).
type StackEntry struct {
	Entry           string           `json:"entry"`
	File            string           `json:"file"`
	Line            int              `json:"line"`
	WorstBytes      uint64           `json:"worst_bytes"`
	Unbounded       bool             `json:"unbounded,omitempty"`
	UnboundedReason string           `json:"unbounded_reason,omitempty"`
	Path            []StackPathFrame `json:"path"`
}

// StackLaneBound records one applicable lane's real stack size checked by T-L1-STACK-CALLGRAPH (CP 9.10, A4).
type StackLaneBound struct {
	Lane       string `json:"lane"`
	StackBytes uint64 `json:"stack_bytes"`
	Source     string `json:"source"`
}

// StackReport is the merged cross-TU cumulative stack report emitted by L1-tartarus-lint (CP 9.10).
type StackReport struct {
	BudgetBytes       uint64           `json:"budget_bytes"`
	CeilingBytes      uint64           `json:"ceiling_bytes"`
	CallOverheadBytes uint64           `json:"call_overhead_bytes"`
	LaneBounds        []StackLaneBound `json:"lane_bounds,omitempty"`
	ByEntry           []StackEntry     `json:"by_entry"`
	Notes             []string         `json:"notes,omitempty"`
}

// SandboxInfo is the check container size (TARTARUS_SANDBOX_CPUS and
// TARTARUS_SANDBOX_MEMORY, clamped to the host) and the most L5 programs that
// run at once (TARTARUS_L5_JOBS or its default).
type SandboxInfo struct {
	CPUs        int   `json:"cpus"`
	MemoryBytes int64 `json:"memory_bytes"`
	L5JobsMax   int   `json:"l5_jobs_max"`
	// CP 7.15a: the CPU island the containers were pinned to, the bench CPU,
	// and the largest fraction of its deadline any sandbox container used.
	Island          string   `json:"island,omitempty"`
	BenchCPU        *int     `json:"bench_cpu,omitempty"`
	DeadlineUsedMax *float64 `json:"deadline_used_max,omitempty"`
}

// GNUInventoryEntry records one GNU extension kind counted by L1-gnu-inventory.
type GNUInventoryEntry struct {
	Kind      string   `json:"kind"`
	Count     int      `json:"count"`
	Locations []string `json:"locations,omitempty"`
}

// ComplianceReport makes non-portability loud: the slice's tier, its claim
// state, its portable_ratio (portable-stamped .c/.h sources over all of
// them, tests excluded), the non-portable files and the gates the tier skips.
type ComplianceReport struct {
	Slice              string               `json:"slice"`
	Tier               string               `json:"tier"`
	Portable           bool                 `json:"portable"`
	Reason             string               `json:"reason,omitempty"`
	Claim              string               `json:"claim,omitempty"`
	ExpectedConstructs string               `json:"expected_constructs,omitempty"`
	PortableRatio      float64              `json:"portable_ratio"`
	NonPortableFiles   []NonPortableFile    `json:"non_portable_files"`
	SkippedGates       []ComplianceSkipGate `json:"skipped_gates"`
}

// NonPortableFile is one source whose stamp is not compliance=portable.
type NonPortableFile struct {
	File    string `json:"file"`
	Profile string `json:"profile"`
	Reason  string `json:"reason,omitempty"`
}

// ComplianceSkipGate is one gate the tier x gate matrix skips for the tier.
type ComplianceSkipGate struct {
	Gate   string `json:"gate"`
	Reason string `json:"reason,omitempty"`
}

// Loud reports whether the NON-PORTABLE banner is printed.
func (c *ComplianceReport) Loud() bool {
	return c != nil && (!c.Portable || c.PortableRatio < 1)
}

// RatioPercent renders portable_ratio as a whole percent, rounded down so a
// slice short of 100% never prints 100%.
func (c *ComplianceReport) RatioPercent() int {
	return int(math.Floor(c.PortableRatio*100 + 1e-9))
}

// BannerLines is the human banner (empty for a fully portable slice); the
// CLI and export share it.
func (c *ComplianceReport) BannerLines() []string {
	if !c.Loud() {
		return nil
	}
	reason := c.Reason
	if reason == "" {
		reason = "no compliance_reason"
	}
	lines := []string{fmt.Sprintf("⚠ NON-PORTABLE COMPLIANT: %s is tier %s (%s); portable_ratio=%d%%", c.Slice, c.Tier, reason, c.RatioPercent())}
	if c.Claim != "" {
		lines = append(lines, "  claim: "+c.Claim)
	}
	if c.ExpectedConstructs != "" {
		lines = append(lines, "  expected for this tier: "+c.ExpectedConstructs)
	}
	if len(c.NonPortableFiles) > 0 {
		lines = append(lines, "  non-portable files:")
		for _, f := range c.NonPortableFiles {
			l := fmt.Sprintf("    %s (%s)", f.File, f.Profile)
			if f.Reason != "" {
				l += ": " + f.Reason
			}
			lines = append(lines, l)
		}
	}
	if len(c.SkippedGates) > 0 {
		lines = append(lines, "  gates skipped by the tier matrix:")
		for _, g := range c.SkippedGates {
			l := "    " + g.Gate
			if g.Reason != "" {
				l += ": " + g.Reason
			}
			lines = append(lines, l)
		}
	}
	return lines
}

// EnrichHints populates any empty diagnostic Hint from the centralized rule registry
// so every emitted L0-L5 diagnostic is self-teaching. It writes hints of
// diagnostics only.
//
// This and the other functions of a whole report that read the rules are no
// methods (CP 9.13e): the walk of internal/closure brings a type's methods to
// every gate that uses the type, and a new rule would then change the key of
// gates that read no rule.
//
//tartarus:closure prose-reader
func EnrichHints(r *Report) {
	for i := range r.Diagnostics {
		if strings.TrimSpace(r.Diagnostics[i].Hint) != "" {
			continue
		}
		if doc, ok := lookupRuleRaw(r.Diagnostics[i].RuleID); ok && strings.TrimSpace(doc.Hint) != "" {
			r.Diagnostics[i].Hint = doc.Hint
			continue
		}
		if r.Diagnostics[i].RuleID != "" {
			r.Diagnostics[i].Hint = fmt.Sprintf("Run 'tartarus explain %s' or 'tartarus guide' for remediation guidance.", r.Diagnostics[i].RuleID)
		} else {
			r.Diagnostics[i].Hint = "Run 'tartarus guide' for verification rules and remediation guidance for the slice's C standard."
		}
	}
}

var (
	fingerprintQuotedRe = regexp.MustCompile(`'[^']*'|"[^"]*"`)
	fingerprintDigitsRe = regexp.MustCompile(`[0-9]+`)
	// fingerprintHexRe matches a hexadecimal address such as 0x7bb393c00024.
	fingerprintHexRe = regexp.MustCompile(`0[xX][0-9a-fA-F]+`)
)

// sanitizerFingerprintRules are the run-time sanitizer findings whose
// headline carries memory addresses that ASLR changes on every run (CP 8.16).
var sanitizerFingerprintRules = map[string]bool{
	"T-L4-ASAN-UBSAN": true, "T-L4-MSAN": true, "T-L4-TSAN": true, "T-L4-TYSAN": true,
}

// fingerprintPath normalizes a slice-relative path: slash separators and no
// leading "./".
func fingerprintPath(file string) string {
	p := filepath.ToSlash(strings.TrimSpace(file))
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	return p
}

// fingerprintMessage strips the volatile parts of a message: quoted paths and
// digit runs, so fixes that only move or renumber code keep the fingerprint.
func fingerprintMessage(msg string) string {
	msg = fingerprintQuotedRe.ReplaceAllStringFunc(msg, func(quoted string) string {
		if strings.ContainsRune(quoted, '/') {
			return "<path>"
		}
		return quoted
	})
	return fingerprintDigitsRe.ReplaceAllString(msg, "#")
}

// computeFingerprint returns the first 16 hex characters of SHA-256 over
// rule_id|gate|file|normalized message. Line and column are deliberately
// excluded: the fingerprint must survive edits that only move code.
func computeFingerprint(d Diagnostic) string {
	msg := d.Message
	if sanitizerFingerprintRules[d.RuleID] {
		// Digit runs alone leave an address's hex letters behind, so the same
		// sanitizer failure fingerprinted differently on every run.
		msg = fingerprintHexRe.ReplaceAllString(msg, "0x#")
	}
	key := strings.Join([]string{
		d.RuleID,
		d.Gate,
		fingerprintPath(d.File),
		fingerprintMessage(msg),
	}, "|")
	// Rule 11.11 groups positive and negated tests of the same symbol.
	// The fix planner receives ungrouped ranges (cmdCheck --assert-fixes).
	if d.RuleID == "T-M25-R11-11" {
		symbol := strings.TrimPrefix(d.Message, "Implicit pointer test: ")
		key = strings.Join([]string{d.RuleID, fingerprintPath(d.File), symbol}, "|")
	}
	// Rule 17.7 groups discarded calls to the same callee in one file.
	if d.RuleID == "T-M25-R17-7" || d.RuleID == "T-L1-RESULT-IGNORED" {
		sym := fingerprintMessage(d.Message)
		if rest, ok := strings.CutPrefix(d.Message, "Discarded return value of '"); ok {
			if i := strings.IndexByte(rest, '\''); i > 0 {
				sym = rest[:i]
			}
		}
		key = strings.Join([]string{d.RuleID, fingerprintPath(d.File), sym}, "|")
	}
	// Rule 19.3 groups inactive-member reads of the same union object in one file.
	if d.RuleID == "T-M25-R19-3" {
		sym := fingerprintMessage(d.Message)
		if rest, ok := strings.CutPrefix(d.Message, "Union member read through inactive member in '"); ok {
			if i := strings.IndexByte(rest, '\''); i > 0 {
				sym = rest[:i]
			}
		}
		key = strings.Join([]string{d.RuleID, fingerprintPath(d.File), sym}, "|")
	}
	// CP 8.6: T-L1-TAGGED-UNION groups findings on the same union/variant symbol in one file.
	if d.RuleID == "T-L1-TAGGED-UNION" {
		sym := fingerprintMessage(d.Message)
		if start := strings.IndexByte(d.Message, '\''); start >= 0 {
			rest := d.Message[start+1:]
			if end := strings.IndexByte(rest, '\''); end > 0 {
				sym = rest[:end]
			}
		}
		key = strings.Join([]string{d.RuleID, fingerprintPath(d.File), sym}, "|")
	}
	// CP 8.44: T-L0-FEATURE-MACRO fingerprints by rule, file, and macro symbol.
	if d.RuleID == "T-L0-FEATURE-MACRO" {
		sym := fingerprintMessage(d.Message)
		if rest, ok := strings.CutPrefix(d.Message, "feature-test macro '"); ok {
			if i := strings.IndexByte(rest, '\''); i > 0 {
				sym = rest[:i]
			}
		}
		key = strings.Join([]string{d.RuleID, fingerprintPath(d.File), sym}, "|")
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])[:16]
}

// Stamp makes a report schema-2 complete without reordering it: it sets
// report_schema, turns nil gate/diagnostic lists into empty ones, fingerprints
// every diagnostic and gives every ungrouped finding occurrences: 1.
// Every --json emit path calls it.
func Stamp(r *Report) {
	r.StampShape()
	// CP 3.6: every report path stamps, so every diagnostic gets a class.
	FillFaultClasses(r.Diagnostics)
}

// StampShape is Stamp without the fault classes, which come from the rules. The
// runner's cache response uses it: its reports are stamped where they are
// built (SortAndDedupe), and the host stamps what it prints.
func (r *Report) StampShape() {
	// Always the current version: a report decoded from an older runner may
	// carry 0 or a stale value, but its diagnostics are re-fingerprinted here.
	r.ReportSchema = ReportSchemaVersion
	// Empty lists marshal as [] (not null): the schema requires arrays.
	if r.Gates == nil {
		r.Gates = []GateResult{}
	}
	if r.Diagnostics == nil {
		r.Diagnostics = []Diagnostic{}
	}
	// FingerprintAll also sets occurrences: 1 where it is still 0.
	FingerprintAll(r.Diagnostics)
}

// FingerprintAll sets Fingerprint on every diagnostic, for payloads that carry
// diagnostics outside a Report (the image report). It also fills in
// Occurrences = 1 for a finding that has not been grouped yet, so the wire
// document always satisfies the schema's `occurrences >= 1`.
func FingerprintAll(ds []Diagnostic) {
	for i := range ds {
		ds[i].Fingerprint = computeFingerprint(ds[i])
		if ds[i].Occurrences == 0 {
			ds[i].Occurrences = 1
		}
	}
}

// MarkRepeats (CP 1.3) compares diagnostics with the fingerprint set of the
// previous failed attempt. It returns the sorted, de-duplicated fingerprints of
// ds and how many of them were already in last; when lastAttempt > 0 every
// such diagnostic gets RepeatOfAttempt = lastAttempt.
func MarkRepeats(ds []Diagnostic, last []string, lastAttempt int) ([]string, int) {
	prev := make(map[string]struct{}, len(last))
	for _, fp := range last {
		if fp != "" {
			prev[fp] = struct{}{}
		}
	}
	seen := make(map[string]struct{}, len(ds))
	repeated := 0
	for i := range ds {
		if ds[i].Fingerprint == "" {
			ds[i].Fingerprint = computeFingerprint(ds[i])
		}
		fp := ds[i].Fingerprint
		_, wasPrev := prev[fp]
		if _, dup := seen[fp]; !dup {
			seen[fp] = struct{}{}
			if wasPrev {
				repeated++
			}
		}
		if wasPrev && lastAttempt > 0 {
			ds[i].RepeatOfAttempt = lastAttempt
		}
	}
	fps := make([]string, 0, len(seen))
	for fp := range seen {
		fps = append(fps, fp)
	}
	sort.Strings(fps)
	return fps, repeated
}

// RuleIDs maps each fingerprint in ds to the rule id of its first diagnostic.
func RuleIDs(ds []Diagnostic) map[string]string {
	m := make(map[string]string, len(ds))
	for i := range ds {
		if ds[i].Fingerprint == "" {
			ds[i].Fingerprint = computeFingerprint(ds[i])
		}
		if _, ok := m[ds[i].Fingerprint]; !ok {
			m[ds[i].Fingerprint] = ds[i].RuleID
		}
	}
	return m
}

// SortAndDedupe ensures deterministic ordering, enriches hints, stamps the
// schema version and fingerprints, and removes identical findings.
// Budgeting and fingerprint grouping are a separate step (ApplyBudget), so a
// caller that never budgets still sees the complete list.
func SortAndDedupe(r *Report) {
	EnrichHints(r)
	Stamp(r)
	sort.Slice(r.Gates, func(i, j int) bool {
		return r.Gates[i].Name < r.Gates[j].Name
	})

	sort.Slice(r.Diagnostics, func(i, j int) bool {
		a, b := r.Diagnostics[i], r.Diagnostics[j]
		if a.Gate != b.Gate {
			return a.Gate < b.Gate
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		if a.RuleID != b.RuleID {
			return a.RuleID < b.RuleID
		}
		return a.Message < b.Message
	})

	seen := make(map[string]struct{}, len(r.Diagnostics))
	out := make([]Diagnostic, 0, len(r.Diagnostics))
	// CP 8.1: collect (file, line, guideline) covered by native T-M25-* or
	// legacy-owner rules so duplicate Cppcheck T-MISRA-<g> findings at the
	// same location are dropped (one finding per defect).
	type locGuideKey struct {
		file      string
		line      int
		guideline string
	}
	nativeCovered := make(map[locGuideKey]struct{})
	for _, d := range r.Diagnostics {
		if strings.HasPrefix(strings.ToUpper(d.RuleID), "T-MISRA-") {
			continue
		}
		doc, ok := lookupRuleRaw(d.RuleID)
		if !ok || len(doc.Guidelines) == 0 {
			continue
		}
		f := CleanSlicePath(d.File)
		for _, g := range doc.Guidelines {
			ng := normalizeGuidelineKey(g)
			if ng != "" {
				nativeCovered[locGuideKey{file: f, line: d.Line, guideline: ng}] = struct{}{}
			}
		}
	}
	for _, d := range r.Diagnostics {
		if g, ok := cppcheckMisraGuideline(d.RuleID); ok {
			if _, dup := nativeCovered[locGuideKey{file: CleanSlicePath(d.File), line: d.Line, guideline: g}]; dup {
				continue
			}
		}
		key := fmt.Sprintf("%s|%s|%d|%d|%s|%s", d.Gate, d.File, d.Line, d.Column, d.RuleID, d.Message)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, d)
	}
	r.Diagnostics = out
}

func normalizeGuidelineKey(g string) string {
	s := strings.TrimSpace(g)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "rule ") {
		s = strings.TrimSpace(s[len("rule "):])
	} else if strings.HasPrefix(lower, "dir ") {
		s = "Dir " + strings.TrimSpace(s[len("dir "):])
	} else if strings.HasPrefix(lower, "dir.") {
		s = "Dir " + strings.TrimSpace(s[len("dir."):])
	}
	return s
}

func cppcheckMisraGuideline(ruleID string) (string, bool) {
	upper := strings.ToUpper(strings.TrimSpace(ruleID))
	if !strings.HasPrefix(upper, "T-MISRA-") {
		return "", false
	}
	if strings.HasPrefix(upper, "T-MISRA-DIR-") {
		rest := strings.TrimPrefix(upper, "T-MISRA-DIR-")
		if rest == "" {
			return "", false
		}
		return "Dir " + rest, true
	}
	rest := strings.TrimPrefix(upper, "T-MISRA-")
	if rest == "" {
		return "", false
	}
	if to, ok := legacyToC2025(strings.ToLower(rest)); ok {
		return normalizeGuidelineKey(to), true
	}
	return normalizeGuidelineKey(rest), true
}

// MisraCategoryForCompliance (CP 8.1) resolves the MISRA C:2025 category for a
// diagnostic's rule ID under the given compliance tier (Tier 0 GRP vs Tiers
// 1-3 original MISRA category). When a rule enforces multiple guidelines, the
// strictest category wins (Mandatory > Required > Advisory > Disapplied).
func MisraCategoryForCompliance(ruleID, compliance string) (string, bool) {
	var guidelines []string
	if g, ok := cppcheckMisraGuideline(ruleID); ok {
		guidelines = []string{g}
	} else if doc, ok := lookupRuleRaw(ruleID); ok && len(doc.Guidelines) > 0 {
		guidelines = doc.Guidelines
	}
	if len(guidelines) == 0 {
		return "", false
	}
	catRank := func(cat string) int {
		switch strings.ToLower(cat) {
		case "mandatory":
			return 0
		case "required":
			return 1
		case "advisory":
			return 2
		case "disapplied":
			return 3
		default:
			return 4
		}
	}
	best := ""
	bestRank := 99
	for _, g := range guidelines {
		id := normalizeGuidelineKey(g)
		if id == "" {
			continue
		}
		if !strings.HasPrefix(id, "Rule ") && !strings.HasPrefix(id, "Dir ") {
			id = "Rule " + id
		}
		cat, ok := misra.GuidelineSeverity(id, compliance)
		if !ok {
			continue
		}
		if r := catRank(cat); r < bestRank {
			bestRank = r
			best = cat
		}
	}
	if best == "" {
		return "", false
	}
	return best, true
}

// ApplyComplianceSeverity (CP 8.1) maps MISRA C:2025 guideline categories into
// report.v2.json diagnostic severities in Go (the lint binary itself only
// decides whether a rule runs, never its severity):
//   - Tier 0 (GRP): Mandatory and Required (incl. promoted Advisory) -> "error"
//   - Tiers 1-3:    Mandatory and Required -> "error"; Advisory -> "warning"
//   - Disapplied:   "note"
func ApplyComplianceSeverity(diags []Diagnostic, compliance string) {
	for i := range diags {
		// Rules replacing a Disapplied MISRA guideline (e.g. T-L1-TAGGED-UNION
		// replacing Rule 19.2) enforce Tartarus's own error policy and are
		// never downgraded via the replaced guideline's Disapplied/Advisory category.
		if doc, ok := lookupRuleRaw(diags[i].RuleID); ok && (doc.ReplacesDisapplied || doc.OwnSeverity) {
			continue
		}
		cat, ok := MisraCategoryForCompliance(diags[i].RuleID, compliance)
		if !ok {
			continue
		}
		switch strings.ToLower(cat) {
		case "mandatory", "required":
			diags[i].Severity = "error"
		case "advisory":
			diags[i].Severity = "warning"
		case "disapplied":
			diags[i].Severity = "note"
		}
	}
}

// severityRank orders grouped findings for display: error, warning, note, info
// and everything else last (D3: severity, then gate, then original order).
func severityRank(severity string) int {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "error":
		return 0
	case "warning":
		return 1
	case "note":
		return 2
	case "info":
		return 3
	default:
		return 4
	}
}

// occurrencesOf is the number of individual findings a diagnostic stands for.
func occurrencesOf(d Diagnostic) int {
	if d.Occurrences > 0 {
		return d.Occurrences
	}
	return 1
}

// diagGroup accumulates the members of one fingerprint group while ApplyBudget
// walks the report.
type diagGroup struct {
	diag    Diagnostic
	related []Location
	seen    map[Location]struct{}
}

// ApplyBudget applies the D3 diagnostic budget: diagnostics are grouped by
// fingerprint (so only findings with the same rule_id, gate, file and
// normalized message collapse together), the first of a group is kept and its
// Occurrences set to the group size, up to three further distinct locations of
// the group are appended to related[], and the groups are ordered by severity,
// then gate, then existing order. If max > 0 only the first max groups are
// kept; max <= 0 means unlimited.
//
// Summary always counts the pre-budget totals. Status is never changed: the
// exit code follows the full set, the budget only trims what is printed.
// ApplyBudget is idempotent: once Summary is set it returns immediately.
func (r *Report) ApplyBudget(max int) {
	r.applyBudget(max, maxRelatedPerGroup)
}

// ApplyBudgetAllRelated is ApplyBudget with every further distinct location of
// a group kept in related[]. `tartarus fix` uses it (CP 8.18) so a fix
// producer sees every occurrence of a grouped finding, not only four.
func (r *Report) ApplyBudgetAllRelated(max int) {
	r.applyBudget(max, -1)
}

// applyBudget is ApplyBudget with a cap on related[] per group; relatedCap < 0
// keeps them all.
func (r *Report) applyBudget(max, relatedCap int) {
	// Invariant: only ApplyBudget sets Summary (runners never budget), so a
	// non-nil Summary means this report has already been budgeted.
	if r.Summary != nil {
		return
	}

	summary := &Summary{
		ByRule: make(map[string]int, len(r.Diagnostics)),
		ByGate: make(map[string]int, len(r.Gates)+1),
		Total:  len(r.Diagnostics),
	}

	groups := make([]*diagGroup, 0, len(r.Diagnostics))
	byFingerprint := make(map[string]*diagGroup, len(r.Diagnostics))
	for i := range r.Diagnostics {
		d := r.Diagnostics[i]
		if d.Fingerprint == "" {
			// Stamp normally set it; recompute for payloads that skipped it.
			d.Fingerprint = computeFingerprint(d)
		}
		summary.ByRule[d.RuleID]++
		summary.ByGate[d.Gate]++

		g, ok := byFingerprint[d.Fingerprint]
		if !ok {
			g = &diagGroup{
				diag: d,
				seen: map[Location]struct{}{{File: d.File, Line: d.Line, Column: d.Column}: {}},
			}
			g.diag.Occurrences = 1
			byFingerprint[d.Fingerprint] = g
			groups = append(groups, g)
			continue
		}

		g.diag.Occurrences++
		loc := Location{File: d.File, Line: d.Line, Column: d.Column}
		if _, dup := g.seen[loc]; dup {
			continue
		}
		g.seen[loc] = struct{}{}
		if relatedCap < 0 || len(g.related) < relatedCap {
			loc.Message = "similar finding"
			g.related = append(g.related, loc)
		}
	}

	// Severity, then gate, then the order the groups first appeared in.
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i].diag, groups[j].diag
		if ra, rb := severityRank(a.Severity), severityRank(b.Severity); ra != rb {
			return ra < rb
		}
		return a.Gate < b.Gate
	})

	kept := groups
	if max > 0 && len(groups) > max {
		kept = groups[:max]
	}

	out := make([]Diagnostic, 0, len(kept))
	for _, g := range kept {
		d := g.diag
		if len(g.related) > 0 {
			related := make([]Location, 0, len(d.Related)+len(g.related))
			related = append(related, d.Related...)
			d.Related = append(related, g.related...)
		}
		out = append(out, d)
	}
	r.Diagnostics = out

	summary.Shown = len(out)
	summary.Truncated = len(groups) > len(out)
	r.Summary = summary
}

// FormatHuman renders a concise terminal summary of the verification report.
func (r *Report) FormatHuman() string {
	var b strings.Builder
	for _, l := range r.ComplianceReport.BannerLines() {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "Tartarus [%s] status=%s", r.Phase, strings.ToUpper(r.Status))
	if r.Slice != "" {
		fmt.Fprintf(&b, " slice=%s", r.Slice)
	}
	if r.MaxRetries > 0 {
		fmt.Fprintf(&b, " attempt=%d/%d amendments=%d/%d", r.Attempt, r.MaxRetries, r.Amendments, r.MaxAmendments)
	}
	b.WriteByte('\n')
	for _, n := range r.NotRun {
		fmt.Fprintf(&b, "  NOT RUN: %s: %s\n", n.Gate, n.Reason)
	}
	if c := r.ComplianceReport; c != nil && !c.Loud() {
		fmt.Fprintf(&b, "  portable_ratio=%d%%\n", c.RatioPercent())
	}
	if r.Sandbox != nil {
		fmt.Fprintf(&b, "  sandbox: %d CPUs, %d MiB, up to %d L5 programs at once\n",
			r.Sandbox.CPUs, r.Sandbox.MemoryBytes>>20, r.Sandbox.L5JobsMax)
	}
	if r.Ratchet != nil {
		fmt.Fprintf(&b, "  Ratchet: debt %d -> %d (shrunk_by=%d, suppressed=%d, cleared=%v)\n",
			r.Ratchet.BaselineBefore, r.Ratchet.BaselineAfter,
			r.Ratchet.ShrunkBy, r.Ratchet.Suppressed, r.Ratchet.DebtCleared)
	}

	for _, g := range r.Gates {
		fmt.Fprintf(&b, "  - %-20s %-7s (%dms)", g.Name, g.Status, g.DurationMs)
		if g.Summary != "" {
			fmt.Fprintf(&b, "  %s", g.Summary)
		}
		b.WriteByte('\n')
		if g.Repro != "" {
			fmt.Fprintf(&b, "      repro: %s\n", g.Repro)
		}
		for _, note := range g.Notes {
			fmt.Fprintf(&b, "      note: %s\n", note)
		}
		g.Functions.writeHuman(&b)
	}

	if len(r.Diagnostics) > 0 {
		b.WriteString("\nDiagnostics:\n")
		for _, d := range r.Diagnostics {
			loc := d.File
			if loc != "" && d.Line > 0 {
				loc = fmt.Sprintf("%s:%d", d.File, d.Line)
				if d.Column > 0 {
					loc = fmt.Sprintf("%s:%d", loc, d.Column)
				}
			}
			msg := d.Message
			if d.RepeatOfAttempt > 0 {
				msg += fmt.Sprintf(" (repeat of attempt %d)", d.RepeatOfAttempt)
			}
			if loc != "" {
				fmt.Fprintf(&b, "  [%s] %s (%s) %s: %s\n", d.Gate, d.RuleID, d.Severity, loc, msg)
			} else {
				fmt.Fprintf(&b, "  [%s] %s (%s): %s\n", d.Gate, d.RuleID, d.Severity, msg)
			}
			if d.Occurrences > 1 {
				fmt.Fprintf(&b, "    +%d similar\n", d.Occurrences-1)
			}
			if d.Hint != "" {
				fmt.Fprintf(&b, "      hint: %s\n", d.Hint)
			}
		}
	}

	// The budget only trims the printed list; say how much was withheld so the
	// agent knows the exit status still reflects every finding.
	if r.Summary != nil && r.Summary.Truncated {
		shown := 0
		for _, d := range r.Diagnostics {
			shown += occurrencesOf(d)
		}
		hidden := r.Summary.Total - shown
		if hidden > 0 {
			fmt.Fprintf(&b, "\n... %d more findings not shown (use --max-diagnostics 0)\n", hidden)
		}
	}
	return b.String()
}

var compilerDiagRe = regexp.MustCompile(`^(.+?):(\d+):(?:(\d+):)?\s*(fatal error|error|warning):\s*(.+)$`)
var tidyCheckRe = regexp.MustCompile(`\[([a-zA-Z0-9_.,-]+)\]\s*$`)

// CleanSlicePath strips container prefixes so paths remain slice-relative.
// stagedSliceRoot matches the private tree the assertion lowering compiles
// from (gates.stageAssertionMode: <tmp>/tartarus-assert-N/tree-0/<slice>/).
// Tree 0 is the slice under test, so its files map back to slice paths.
var stagedSliceRoot = regexp.MustCompile(`^/(?:[^/\s]+/)*tartarus-assert-(?:[0-9]+|x[0-9a-f]{16})/tree-0/[^/\s]+/`)

func CleanSlicePath(raw string) string {
	p := strings.TrimSpace(raw)
	p = stagedSliceRoot.ReplaceAllLiteralString(p, "")
	p = strings.TrimPrefix(p, "/workspace/src/")
	p = strings.TrimPrefix(p, "./")
	return p
}

// ParseCompilerDiagnostics parses GCC, Clang, or Clang-Tidy stderr/stdout output.
func ParseCompilerDiagnostics(gate, tool, output string) []Diagnostic {
	var diags []Diagnostic
	lines := strings.Split(output, "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		m := compilerDiagRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		sev := m[4]
		if sev == "fatal error" {
			sev = "error"
		}
		ln, _ := strconv.Atoi(m[2])
		col := 0
		if m[3] != "" {
			col, _ = strconv.Atoi(m[3])
		}
		msg := strings.TrimSpace(m[5])
		ruleID := fmt.Sprintf("T-%s", strings.ToUpper(tool))
		if cm := tidyCheckRe.FindStringSubmatch(msg); cm != nil {
			tag := strings.TrimSpace(cm[1])
			tag = strings.TrimSuffix(tag, ",-warnings-as-errors")
			if tag != "" {
				ruleID = fmt.Sprintf("T-%s-%s", strings.ToUpper(tool), tag)
			}
		}
		diags = append(diags, Diagnostic{
			Gate:     gate,
			Tool:     tool,
			RuleID:   ruleID,
			Severity: sev,
			File:     CleanSlicePath(m[1]),
			Line:     ln,
			Column:   col,
			Message:  msg,
		})
	}
	return diags
}

// ParseTartarusLintJSON parses the JSON array emitted by tartarus-lint.
func ParseTartarusLintJSON(gate, output string) ([]Diagnostic, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil, nil
	}
	type lintFixItem struct {
		ID            string `json:"id"`
		File          string `json:"file"`
		StartLine     int    `json:"start_line"`
		StartCol      int    `json:"start_col"`
		EndLine       int    `json:"end_line"`
		EndCol        int    `json:"end_col"`
		Replacement   string `json:"replacement"`
		Applicability string `json:"applicability"`
	}
	type lintItem struct {
		Related  []Location    `json:"related,omitempty"`
		RuleID   string        `json:"rule_id"`
		Severity string        `json:"severity"`
		File     string        `json:"file"`
		Line     int           `json:"line"`
		Column   int           `json:"column"`
		Message  string        `json:"message"`
		Hint     string        `json:"hint"`
		Fixes    []lintFixItem `json:"fixes,omitempty"`
	}
	var items []lintItem
	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("parse tartarus-lint json: %w", err)
	}
	if items == nil {
		return nil, fmt.Errorf("parse tartarus-lint json: %s is no list of findings", trimmed)
	}
	diags := make([]Diagnostic, 0, len(items))
	for _, it := range items {
		sev := it.Severity
		if sev == "" {
			sev = "error"
		}
		var fixes []Fix
		diagFile := CleanSlicePath(it.File)
		if len(it.Fixes) > 0 {
			fixes = make([]Fix, 0, len(it.Fixes))
			for idx, fx := range it.Fixes {
				// report.v2.json Fix carries no file field (it applies to the
				// diagnostic's file); drop any cross-file or inverted range so
				// a fix is never silently mis-homed.
				if fx.File != "" && diagFile != "" && CleanSlicePath(fx.File) != diagFile {
					continue
				}
				if fx.StartLine < 0 || fx.StartCol < 0 || fx.EndLine < fx.StartLine ||
					(fx.EndLine == fx.StartLine && fx.EndCol < fx.StartCol) {
					continue
				}
				id := strings.TrimSpace(fx.ID)
				if id == "" {
					id = fmt.Sprintf("%s-fix-%d", it.RuleID, idx+1)
				}
				app := strings.TrimSpace(fx.Applicability)
				switch app {
				case ApplicabilityMachine, ApplicabilitySuggested, ApplicabilityNone:
				default:
					app = ApplicabilitySuggested
				}
				fixes = append(fixes, Fix{
					ID: id,
					Range: Range{
						StartLine: fx.StartLine,
						StartCol:  fx.StartCol,
						EndLine:   fx.EndLine,
						EndCol:    fx.EndCol,
					},
					Replacement:   fx.Replacement,
					Applicability: app,
				})
			}
		}
		diags = append(diags, Diagnostic{
			Gate:     gate,
			Tool:     "tartarus-lint",
			RuleID:   it.RuleID,
			Severity: sev,
			File:     diagFile,
			Line:     it.Line,
			Column:   it.Column,
			Message:  it.Message,
			Hint:     it.Hint,
			Related:  it.Related,
			Fixes:    fixes,
		})
	}
	return diags, nil
}

type cppcheckResults struct {
	XMLName xml.Name        `xml:"results"`
	Errors  []cppcheckError `xml:"errors>error"`
}

type cppcheckError struct {
	ID        string             `xml:"id,attr"`
	Severity  string             `xml:"severity,attr"`
	Msg       string             `xml:"msg,attr"`
	Verbose   string             `xml:"verbose,attr"`
	Locations []cppcheckLocation `xml:"location"`
}

type cppcheckLocation struct {
	File   string `xml:"file,attr"`
	Line   int    `xml:"line,attr"`
	Column int    `xml:"column,attr"`
}

// ParseCppcheckXML parses Cppcheck XML v2 output and maps MISRA IDs to original Tartarus IDs.
func ParseCppcheckXML(gate, xmlData string) ([]Diagnostic, error) {
	return ParseCppcheckXMLInDir(gate, "", xmlData)
}

func isTautologicalAssertArg(arg string) bool {
	s := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, arg)
	s = strings.TrimPrefix(s, "(")
	s = strings.TrimSuffix(s, ")")
	switch s {
	case "", "1", "0", "1U", "0U", "T_TRUE", "T_FALSE":
		return true
	default:
		return false
	}
}

func isBenignTAssertPrecondition(e cppcheckError, sliceDir, relFile string, line int, fileLines map[string][]string) bool {
	switch {
	case e.ID == "knownConditionTrueFalse", e.ID == "oppositeInnerCondition",
		e.ID == "nullPointerRedundantCheck", isCppcheckMisraNumber(e.ID, "14.3"):
	default:
		return false
	}
	combinedMsg := strings.ToLower(e.Msg + " " + e.Verbose)
	if strings.Contains(combinedMsg, "dereference") {
		return false
	}
	if sliceDir == "" || relFile == "" || line <= 0 {
		return false
	}
	lines, ok := fileLines[relFile]
	if !ok {
		data, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(relFile)))
		if err != nil {
			fileLines[relFile] = nil
			return false
		}
		lines = strings.Split(string(data), "\n")
		fileLines[relFile] = lines
	}
	if len(lines) == 0 || line > len(lines) {
		return false
	}
	checkIdx := line - 1
	stmt := strings.TrimSpace(lines[checkIdx])
	if inner, ok := openCodedInvariant(lines, checkIdx); ok {
		return !isTautologicalAssertArg(inner)
	}
	if e.ID == "oppositeInnerCondition" {
		return false
	}
	prefix := assertCallPrefix.FindString(stmt)
	if prefix == "" && checkIdx > 0 {
		prev := strings.TrimSpace(lines[checkIdx-1])
		if prior := assertCallPrefix.FindString(prev); prior != "" && !strings.HasSuffix(prev, ";") {
			stmt, prefix = prev+" "+stmt, prior
		}
	}
	if prefix == "" {
		return false
	}
	inner := strings.TrimPrefix(stmt, prefix)
	if endIdx := strings.LastIndex(inner, ");"); endIdx >= 0 {
		inner = inner[:endIdx]
	} else if endIdx := strings.LastIndex(inner, ")"); endIdx >= 0 {
		inner = inner[:endIdx]
	}
	return !isTautologicalAssertArg(inner)
}

var assertCallPrefix = regexp.MustCompile(`^(?:t_assert|t_hot_assert)\s*\(`)

var openCodedTrap = regexp.MustCompile(`^t_assert_fail\(0x[0-9a-f]{8}UL\);(?: \}(?: \})?)?$`)

func openCodedInvariant(lines []string, index int) (string, bool) {
	const head = "if (!("
	const split = ")) {"
	stmt := strings.TrimPrefix(strings.TrimSpace(lines[index]), "{ ")
	if !strings.HasPrefix(stmt, head) {
		return "", false
	}
	inner := strings.TrimPrefix(stmt, head)
	end := strings.LastIndex(inner, split)
	if end < 0 {
		return "", false
	}
	trap := strings.TrimSpace(inner[end+len(split):])
	if trap == "" && index+1 < len(lines) {
		trap = strings.TrimSpace(lines[index+1])
	}
	return inner[:end], openCodedTrap.MatchString(trap)
}

// ParseCppcheckXMLInDir parses Cppcheck XML v2 output with slice-local
// t_assert precondition context. Without the slice header it cannot apply a
// scoped disapplication (8.7), so those findings are kept.
func ParseCppcheckXMLInDir(gate, sliceDir, xmlData string) ([]Diagnostic, error) {
	return ParseCppcheckXMLForSlice(gate, sliceDir, "", xmlData)
}

// ParseCppcheckXMLForSlice is ParseCppcheckXMLInDir with the slice's public
// header (manifest "header"), which scopes the 8.7 disapplication to the
// objects and functions that header exports (CP 2.11).
func ParseCppcheckXMLForSlice(gate, sliceDir, header, xmlData string, depDirs ...string) ([]Diagnostic, error) {
	// CP 9.13h: cppcheck closes its result also when it has nothing to report,
	// so an answer without one comes from a run that did not finish.
	start := strings.Index(xmlData, "<results")
	if start < 0 {
		return nil, fmt.Errorf("parse cppcheck xml: the answer holds no <results>")
	}
	if strings.Count(xmlData, "<results") > 1 {
		return nil, fmt.Errorf("parse cppcheck xml: the answer holds more than one <results>")
	}
	var parsed cppcheckResults
	if err := xml.Unmarshal([]byte(xmlData[start:]), &parsed); err != nil {
		return nil, fmt.Errorf("parse cppcheck xml: %w", err)
	}

	fileLines := make(map[string][]string)
	var diags []Diagnostic
	for _, e := range parsed.Errors {
		// Suppress informational setup/system-include notices and intentionally overridden rules.
		if e.ID == "missingIncludeSystem" || e.ID == "misra-config" ||
			e.ID == "unmatchedSuppression" || e.ID == "checkersReport" {
			continue
		}
		if IsMisraNotApplicable(e.ID) {
			continue
		}
		// CP 2.11: silenced only when the GRP Disapplies the guideline.
		scopedDisapplied := false
		if IsSuppressedMisraID(e.ID) {
			if MisraDisappliedScope(e.ID) == "" {
				continue
			}
			scopedDisapplied = true
		}

		// Ignore findings originating outside the slice headers/sources (e.g., runtime shim).
		file := ""
		line := 0
		col := 0
		if len(e.Locations) > 0 {
			rawFile := e.Locations[0].File
			// Cppcheck leaves the whole program unread at a syntax error,
			// whichever file holds it (CP 9.13h).
			if e.ID != "syntaxError" && (strings.HasPrefix(rawFile, "/opt/tartarus/include/") ||
				strings.HasPrefix(rawFile, "/deps/") || cppcheckDepPath(sliceDir, rawFile, depDirs)) {
				continue
			}
			file = CleanSlicePath(rawFile)
			if filepath.IsAbs(file) && filepath.IsAbs(sliceDir) {
				if rel, err := filepath.Rel(sliceDir, file); err == nil && filepath.IsLocal(rel) {
					file = filepath.ToSlash(rel)
				}
			}
			line = e.Locations[0].Line
			col = e.Locations[0].Column
		}

		if scopedDisapplied && isHeaderExport(sliceDir, header, file, line, col, fileLines) {
			continue
		}

		if isBenignTAssertPrecondition(e, sliceDir, file, line, fileLines) {
			continue
		}

		ruleID, msg, hint := TranslateCppcheckID(e.ID, e.Msg)
		sev := "error"
		// CP 9.13i: a note that a file was not analyzed to its end is a finding.
		if e.Severity == "information" && e.ID != "noValidConfiguration" && e.ID != "cppcheckLimit" &&
			e.ID != "toomanyconfigs" && e.ID != "normalCheckLevelMaxBranches" {
			continue
		}
		diags = append(diags, Diagnostic{
			Gate:     gate,
			Tool:     "cppcheck",
			RuleID:   ruleID,
			Severity: sev,
			File:     file,
			Line:     line,
			Column:   col,
			Message:  msg,
			Hint:     hint,
		})
	}
	return diags, nil
}

func cppcheckDepPath(sliceDir, path string, depDirs []string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(sliceDir, path)
	}
	for _, dir := range depDirs {
		if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// isHeaderExport reports whether the identifier Cppcheck flagged at
// file:line:col is declared in the slice's public header, which is the scope
// of the Tier 0 8.7 disapplication. Unknown header or unreadable source means
// no (the finding is kept).
func isHeaderExport(sliceDir, header, relFile string, line, col int, fileLines map[string][]string) bool {
	if sliceDir == "" || header == "" || relFile == "" || line <= 0 {
		return false
	}
	lines, ok := fileLines[relFile]
	if !ok {
		b, err := os.ReadFile(filepath.Join(sliceDir, relFile))
		if err != nil {
			return false
		}
		lines = strings.Split(string(b), "\n")
		fileLines[relFile] = lines
	}
	if line > len(lines) {
		return false
	}
	name := identifierAt(lines[line-1], col)
	if name == "" {
		return false
	}
	// header may list several public headers, comma-separated (CP 6.10c:
	// scripts/lint-runtimes.sh passes every header the runtimes implement).
	for _, h := range strings.Split(header, ",") {
		hb, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(h)))
		if err != nil {
			continue
		}
		if slices.Contains(declaredNames(string(hb)), name) {
			return true
		}
	}
	return false
}

var (
	headerNoiseRe = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'`)
	directiveRe   = regexp.MustCompile(`(?m)^[ \t]*#(?:[^\n]*\\\r?\n)*[^\n]*`)
	headerTokenRe = regexp.MustCompile(`[A-Za-z_]\w*|[^\s\w]`)
)

// declaredNames returns the functions and objects a C header declares: a name
// before "(" outside every brace and parenthesis, and a name an extern
// declaration gives (CP 9.13h). A parameter, a member, a type, a macro and a
// word in a comment are no export, so none of them widens the 8.7
// disapplication.
func declaredNames(header string) []string {
	code := directiveRe.ReplaceAllString(headerNoiseRe.ReplaceAllString(header, " "), " ")
	tokens := headerTokenRe.FindAllString(code, -1)
	isName := func(i int) bool {
		return i >= 0 && i < len(tokens) && (tokens[i][0] == '_' || tokens[i][0] >= 'A' && tokens[i][0] <= 'Z' || tokens[i][0] >= 'a' && tokens[i][0] <= 'z')
	}
	at := func(i int) string {
		if i < 0 || i >= len(tokens) {
			return ""
		}
		return tokens[i]
	}
	var names []string
	braces, parens := 0, 0
	start := 0    // of the present declaration
	body := false // inside a function's body
	extern := func(i int) bool { return slices.Contains(tokens[start:i], "extern") }
	for i, tok := range tokens {
		switch tok {
		case "{":
			if at(i-1) == "extern" { // extern "C" {: its string is gone
				start = i + 1
				continue
			}
			body = body || braces == 0 && at(i-1) == ")"
			braces++
		case "}":
			braces = max(0, braces-1)
			if body && braces == 0 {
				body, start = false, i+1
			}
		case "(":
			parens++
		case ")":
			parens = max(0, parens-1)
		case ";":
			if braces == 0 {
				start, parens = i+1, 0
			}
		}
		if !isName(i) || braces > 0 || at(start) == "typedef" {
			continue
		}
		switch next := at(i + 1); {
		case parens == 0 && next == "(" && i > start && tok != "__attribute__":
			names = append(names, tok)
		case parens == 0 && (next == ";" || next == "," || next == "[") && extern(i),
			parens == 1 && at(i-1) == "*" && (next == ")" || next == "[") && extern(i):
			names = append(names, tok)
		}
	}
	return names
}

// identifierAt returns the C identifier at 1-based column col of text, or,
// when col does not point into one, the identifier just before the first "(".
func identifierAt(text string, col int) string {
	isID := func(c byte) bool {
		return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
	i := col - 1
	if i < 0 || i >= len(text) || !isID(text[i]) {
		p := strings.IndexByte(text, '(')
		if p <= 0 {
			return ""
		}
		i = p - 1
		for i >= 0 && text[i] == ' ' {
			i--
		}
		if i < 0 || !isID(text[i]) {
			return ""
		}
	}
	start, end := i, i
	for start > 0 && isID(text[start-1]) {
		start--
	}
	for end < len(text) && isID(text[end]) {
		end++
	}
	if text[start] >= '0' && text[start] <= '9' {
		return ""
	}
	return text[start:end]
}

// FillFaultClasses (CP 3.6, D18) gives every diagnostic a fault class: a gate
// site's class from the run result stays; otherwise the rule's registry
// default applies. A rule outside the registry is a harness gap, classed
// infrastructure (TestFaultClassDefaults keeps the registry complete). Stamp
// calls it; so do payloads that carry diagnostics without a Report (image
// report, fix).
func FillFaultClasses(ds []Diagnostic) {
	for i := range ds {
		d := &ds[i]
		if d.FaultClass != "" {
			continue
		}
		if doc, ok := lookupRuleRaw(d.RuleID); ok && doc.FaultClass != "" {
			d.FaultClass = doc.FaultClass
		} else {
			d.FaultClass = FaultInfrastructure
		}
	}
}
