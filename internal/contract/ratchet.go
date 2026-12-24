package contract

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const RatchetFilename = ".tartarus-ratchet.json"

// RatchetFile records the shrink-only brownfield L1 style/MISRA/AST debt baseline.
type RatchetFile struct {
	SchemaVersion int            `json:"schema_version"`
	Slice         string         `json:"slice"`
	CreatedAt     string         `json:"created_at"`
	UpdatedAt     string         `json:"updated_at"`
	TotalDebt     int            `json:"total_debt"`
	Buckets       map[string]int `json:"buckets"`
}

// RatchetEval summarizes evaluating a verification Report against a RatchetFile.
type RatchetEval struct {
	Passed          bool
	UnsafeFailures  []diag.Diagnostic
	Regressions     []diag.Diagnostic
	KeptDiags       []diag.Diagnostic
	SuppressedCount int
	BaselineBefore  int
	BaselineAfter   int
	ShrunkBy        int
	DebtCleared     bool
	NextBuckets     map[string]int
}

// IsRatchetableGate returns true strictly for Layer 1 style/MISRA/AST gates.
// Compiler errors, runtime sanitizers, DOS/SPARC/Diff-Exec, and CBMC are NEVER ratchetable.
func IsRatchetableGate(gate string) bool {
	switch gate {
	case "L1-tartarus-lint", "L1-cppcheck-misra", "L1-clang-tidy":
		return true
	default:
		return false
	}
}

// RatchetBucketKey returns the canonical bucket key for one ratchetable diagnostic.
func RatchetBucketKey(d diag.Diagnostic) string {
	return d.Gate + "|" + d.RuleID + "|" + d.File
}

// RatchetExists reports whether .tartarus-ratchet.json exists inside sliceDir.
func RatchetExists(sliceDir string) bool {
	_, err := os.Stat(filepath.Join(sliceDir, RatchetFilename))
	return err == nil
}

// LoadRatchet reads .tartarus-ratchet.json inside sliceDir.
func LoadRatchet(sliceDir string) (*RatchetFile, error) {
	data, err := os.ReadFile(filepath.Join(sliceDir, RatchetFilename))
	if err != nil {
		return nil, err
	}
	var rf RatchetFile
	if err := json.Unmarshal(data, &rf); err != nil {
		return nil, fmt.Errorf("parse %s: %w", RatchetFilename, err)
	}
	if rf.SchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported ratchet schema_version %d", rf.SchemaVersion)
	}
	if rf.Buckets == nil {
		rf.Buckets = make(map[string]int)
	}
	return &rf, nil
}

// WriteRatchet persists .tartarus-ratchet.json deterministically inside sliceDir.
func WriteRatchet(sliceDir string, rf *RatchetFile) error {
	if rf.Buckets == nil {
		rf.Buckets = make(map[string]int)
	}
	data, err := json.MarshalIndent(rf, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(sliceDir, RatchetFilename), data, 0644)
}

// ratchetable reports whether a finding is style debt of the code. A tool that
// failed or ran out of time found nothing out, so its finding is no debt, new or
// stored (CP 9.13h).
func ratchetable(d diag.Diagnostic) bool {
	one := []diag.Diagnostic{d}
	diag.FillFaultClasses(one)
	class := one[0].FaultClass
	return IsRatchetableGate(d.Gate) && d.RuleID != "T-L1-STATIC-CHECK" &&
		class != diag.FaultInfrastructure && class != diag.FaultTimeout
}

// lookedAway reports a ratchetable gate that failed without having looked at
// every file (CP 9.13i): what it found is no measure of the debt.
func lookedAway(g diag.GateResult) (diag.Diagnostic, bool) {
	if g.Status != diag.StatusFail || !IsRatchetableGate(g.Name) || g.Account != nil {
		return diag.Diagnostic{}, false
	}
	return diag.Diagnostic{
		Gate: g.Name, Tool: "tartarus-ratchet", RuleID: "T-RATCHET-HARD-FLOOR", Severity: "error",
		Message: fmt.Sprintf("Gate %s failed before it had looked at every file (%s), so its findings are no measure of the debt.", g.Name, g.Summary),
		Hint:    "Fix what stopped the tool, then run the check again.",
	}, true
}

// BuildRatchetBaseline validates the hard safety floor on rep and snapshots ratchetable L1 debt.
func BuildRatchetBaseline(slice string, rep diag.Report) (*RatchetFile, []diag.Diagnostic, error) {
	var unsafe []diag.Diagnostic
	for _, g := range rep.Gates {
		if d, bad := lookedAway(g); bad {
			unsafe = append(unsafe, d)
		}
		if g.Status == diag.StatusFail && !IsRatchetableGate(g.Name) {
			unsafe = append(unsafe, diag.Diagnostic{
				Gate:     g.Name,
				Tool:     "tartarus-ratchet",
				RuleID:   "T-RATCHET-UNSAFE-BASELINE",
				Severity: "error",
				Message:  fmt.Sprintf("Cannot baseline failing non-ratchetable gate %s (%s).", g.Name, g.Summary),
				Hint:     "Fix all compiler errors, sanitizers, cross-arch gates, and CBMC proofs before initializing a brownfield ratchet.",
			})
		}
	}
	for _, d := range rep.Diagnostics {
		if isNonBlockingThreadInfo(d) {
			continue
		}
		if !ratchetable(d) {
			unsafe = append(unsafe, diag.Diagnostic{
				Gate:     d.Gate,
				Tool:     "tartarus-ratchet",
				RuleID:   "T-RATCHET-UNSAFE-BASELINE",
				Severity: "error",
				File:     d.File,
				Line:     d.Line,
				Column:   d.Column,
				Message:  fmt.Sprintf("Non-ratchetable finding %s in %s blocks ratchet baseline: %s", d.RuleID, d.Gate, d.Message),
				Hint:     "Only L1-tartarus-lint, L1-cppcheck-misra, and L1-clang-tidy debt may be baselined.",
			})
		}
	}
	if len(unsafe) > 0 {
		return nil, unsafe, fmt.Errorf("hard safety floor violated: %d non-ratchetable failure(s)", len(unsafe))
	}

	buckets := make(map[string]int)
	total := 0
	for _, d := range rep.Diagnostics {
		if isNonBlockingThreadInfo(d) {
			continue
		}
		k := RatchetBucketKey(d)
		buckets[k]++
		total++
	}

	now := time.Now().UTC().Format(time.RFC3339)
	return &RatchetFile{
		SchemaVersion: 1,
		Slice:         slice,
		CreatedAt:     now,
		UpdatedAt:     now,
		TotalDebt:     total,
		Buckets:       buckets,
	}, nil, nil
}

// isNonBlockingThreadInfo identifies the informational Dir 5.3 thread-creation
// notice emitted on foreign_quarantine shells (CP 9.13). All other findings
// keep their existing hard-floor and ratchet debt semantics.
func isNonBlockingThreadInfo(d diag.Diagnostic) bool {
	return d.Severity == "info" && d.RuleID == "T-L1-THREAD-CREATE" && d.Gate == "L1-quarantine-shell"
}

// EvaluateRatchet enforces the hard safety floor, no-regression invariant, and computes the tightened baseline.
func EvaluateRatchet(base *RatchetFile, rep diag.Report) RatchetEval {
	eval := RatchetEval{
		Passed:         true,
		BaselineBefore: base.TotalDebt,
		NextBuckets:    make(map[string]int),
	}

	// 1. Hard safety floor: any non-ratchetable gate failure or diagnostic always fails.
	for _, g := range rep.Gates {
		if d, bad := lookedAway(g); bad {
			eval.Passed = false
			eval.UnsafeFailures = append(eval.UnsafeFailures, d)
		}
		if g.Status == diag.StatusFail && !IsRatchetableGate(g.Name) {
			eval.Passed = false
			eval.UnsafeFailures = append(eval.UnsafeFailures, diag.Diagnostic{
				Gate:     g.Name,
				Tool:     "tartarus-ratchet",
				RuleID:   "T-RATCHET-HARD-FLOOR",
				Severity: "error",
				Message:  fmt.Sprintf("Hard safety floor: non-ratchetable gate %s failed.", g.Name),
				Hint:     "Compiler errors, runtime sanitizers, DOS/SPARC/Diff-Exec, and CBMC cannot be baselined.",
			})
		}
	}

	curCounts := make(map[string]int)
	curFirstDiag := make(map[string]diag.Diagnostic)
	for _, d := range rep.Diagnostics {
		if isNonBlockingThreadInfo(d) {
			eval.KeptDiags = append(eval.KeptDiags, d)
			continue
		}
		if !ratchetable(d) {
			eval.Passed = false
			eval.KeptDiags = append(eval.KeptDiags, d)
			continue
		}
		k := RatchetBucketKey(d)
		curCounts[k]++
		if _, exists := curFirstDiag[k]; !exists {
			curFirstDiag[k] = d
		}
	}

	// 2. Compare each current ratchetable bucket against baseline in deterministic order.
	keys := make([]string, 0, len(curCounts))
	for k := range curCounts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	curTotal := 0
	for _, k := range keys {
		cur := curCounts[k]
		allowed := base.Buckets[k]
		if cur > allowed {
			eval.Passed = false
			sample := curFirstDiag[k]
			parts := strings.SplitN(k, "|", 3)
			rule := sample.RuleID
			file := sample.File
			if len(parts) == 3 {
				rule = parts[1]
				file = parts[2]
			}
			eval.Regressions = append(eval.Regressions, diag.Diagnostic{
				Gate:     sample.Gate,
				Tool:     "tartarus-ratchet",
				RuleID:   "T-RATCHET-REGRESSION",
				Severity: "error",
				File:     file,
				Line:     sample.Line,
				Column:   sample.Column,
				Message:  fmt.Sprintf("Brownfield ratchet regression for %s in %s: %d > baselined %d (%s).", rule, file, cur, allowed, sample.Message),
				Hint:     "Fix newly introduced L1 debt so counts stay <= the shrink-only baseline.",
			})
		} else {
			eval.SuppressedCount += cur
		}
		eval.NextBuckets[k] = cur
		curTotal += cur
	}

	if eval.Passed {
		// Auto-shrink: keep min(cur, allowed), which equals cur since cur <= allowed for every key.
		eval.BaselineAfter = curTotal
		if base.TotalDebt > curTotal {
			eval.ShrunkBy = base.TotalDebt - curTotal
		}
		eval.DebtCleared = curTotal == 0
	} else {
		eval.BaselineAfter = base.TotalDebt
	}
	return eval
}

// ---------------------------------------------------------------------------
// CP 4.10 (Q9): per-rule, per-leak shrink-only adopted ratchet.
//
// internal/gates owns the .tartarus-adopted.json producer for `tartarus adopt`
// (CP 4.9). CP 4.10 adds the load/evaluate/rewrite half here so the ratchet
// logic sits beside the brownfield ratchet above and stays free of
// sandbox/gates dependencies.
// ---------------------------------------------------------------------------

// AdoptedBaselineFilename is the adopted-project baseline file written by
// `tartarus adopt` and consumed by CP 4.10's shrink-only adopted ratchet.
const AdoptedBaselineFilename = ".tartarus-adopted.json"

// AdoptedBaselineSchema is the only supported .tartarus-adopted.json schema.
const AdoptedBaselineSchema = 1

// AdoptedBaseline mirrors gates.AdoptedBaseline (internal/gates/adopted.go)
// field for field so the on-disk JSON stays byte-compatible across packages.
type AdoptedBaseline struct {
	SchemaVersion int            `json:"schema_version"`
	Project       string         `json:"project"`
	OracleExit    int            `json:"oracle_exit"`
	LeakCount     int            `json:"leak_count"`
	RuleCounts    map[string]int `json:"rule_counts"`
	FuzzHarness   string         `json:"fuzz_harness,omitempty"`
	FuzzCrashes   int            `json:"fuzz_crashes,omitempty"`
	CxxSlices     []string       `json:"cxx_slices,omitempty"`
	Passengers    []string       `json:"passengers,omitempty"`
}

// AdoptedRuleDelta records one per-rule (or per-leak) count movement between
// the stored baseline and the current run. Delta is After-Before, so a
// negative Delta is an improvement and a positive Delta is a regression.
type AdoptedRuleDelta struct {
	RuleID string `json:"rule_id"`
	Before int    `json:"before"`
	After  int    `json:"after"`
	Delta  int    `json:"delta"`
}

// AdoptedRatchetEval summarizes comparing a fresh adopted run against
// .tartarus-adopted.json. NextBaseline is always a deep copy of the stored
// baseline, tightened to the current run when (and only when) nothing
// regressed: the adopted baseline can shrink but never grow.
type AdoptedRatchetEval struct {
	Passed           bool
	Improved         bool
	LeakBefore       int
	LeakAfter        int
	LeakDelta        int
	TotalRulesBefore int
	TotalRulesAfter  int
	BaselineBefore   int
	BaselineAfter    int
	ShrunkBy         int
	DebtCleared      bool
	Deltas           []AdoptedRuleDelta
	Regressions      []diag.Diagnostic
	NextBaseline     AdoptedBaseline
}

// maxAdoptedBaselineBytes bounds .tartarus-adopted.json reads against DoS
// (e.g. a symlink or giant file in an untrusted adopted project).
const maxAdoptedBaselineBytes = 1 << 20

// AdoptedBaselineExists reports whether .tartarus-adopted.json exists as a
// regular file in projectDir (symlinks and directories are excluded).
func AdoptedBaselineExists(projectDir string) bool {
	info, err := os.Lstat(filepath.Join(projectDir, AdoptedBaselineFilename))
	return err == nil && info.Mode().IsRegular()
}

// LoadAdoptedBaseline reads .tartarus-adopted.json from projectDir.
// It returns (nil, nil) when the baseline has not been created yet.
func LoadAdoptedBaseline(projectDir string) (*AdoptedBaseline, error) {
	path := filepath.Join(projectDir, AdoptedBaselineFilename)
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid %s: must be a regular file", AdoptedBaselineFilename)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxAdoptedBaselineBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAdoptedBaselineBytes {
		return nil, fmt.Errorf("invalid %s: file exceeds %d byte limit", AdoptedBaselineFilename, maxAdoptedBaselineBytes)
	}
	var b AdoptedBaseline
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("parse %s: %w", AdoptedBaselineFilename, err)
	}
	if b.SchemaVersion != AdoptedBaselineSchema {
		return nil, fmt.Errorf("unsupported adopted baseline schema_version %d (want %d)", b.SchemaVersion, AdoptedBaselineSchema)
	}
	if b.LeakCount < 0 {
		return nil, fmt.Errorf("invalid %s: leak_count %d must be >= 0", AdoptedBaselineFilename, b.LeakCount)
	}
	if b.FuzzCrashes < 0 {
		return nil, fmt.Errorf("invalid %s: fuzz_crashes %d must be >= 0", AdoptedBaselineFilename, b.FuzzCrashes)
	}
	if b.RuleCounts == nil {
		b.RuleCounts = map[string]int{}
	}
	for rule, n := range b.RuleCounts {
		if n < 0 {
			return nil, fmt.Errorf("invalid %s: rule %q count %d must be >= 0", AdoptedBaselineFilename, rule, n)
		}
	}
	return &b, nil
}

// WriteAdoptedBaseline atomically rewrites .tartarus-adopted.json inside
// projectDir and returns the destination path. Zero-count rules are pruned so
// the stored baseline only ever carries live debt.
func WriteAdoptedBaseline(projectDir string, b AdoptedBaseline) (string, error) {
	if b.SchemaVersion == 0 {
		b.SchemaVersion = AdoptedBaselineSchema
	}
	if b.SchemaVersion != AdoptedBaselineSchema {
		return "", fmt.Errorf("refusing to write %s with unsupported schema_version %d (want %d)",
			AdoptedBaselineFilename, b.SchemaVersion, AdoptedBaselineSchema)
	}
	if b.LeakCount < 0 {
		return "", fmt.Errorf("invalid %s: leak_count %d must be >= 0", AdoptedBaselineFilename, b.LeakCount)
	}
	if b.FuzzCrashes < 0 {
		return "", fmt.Errorf("invalid %s: fuzz_crashes %d must be >= 0", AdoptedBaselineFilename, b.FuzzCrashes)
	}
	counts := make(map[string]int, len(b.RuleCounts))
	for rule, n := range b.RuleCounts {
		if n < 0 {
			return "", fmt.Errorf("invalid %s: rule %q count %d must be >= 0", AdoptedBaselineFilename, rule, n)
		}
		if n > 0 {
			counts[rule] = n
		}
	}
	b.RuleCounts = counts

	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')

	dest := filepath.Join(projectDir, AdoptedBaselineFilename)
	tmp, err := os.CreateTemp(projectDir, ".tartarus-adopted-*.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return dest, nil
}

// AdoptedTotalDebt is the total adopted debt: leak_count plus the sum of all
// positive per-rule counts. When leak_count > 0, T-ADOPT-LSAN is excluded from
// the rule sum so leaks are not double-counted. A nil baseline has no debt.
func AdoptedTotalDebt(b *AdoptedBaseline) int {
	if b == nil {
		return 0
	}
	leaks := b.LeakCount
	if leaks < 0 {
		leaks = 0
	}
	total := leaks
	for rule, n := range b.RuleCounts {
		if rule == "T-ADOPT-LSAN" && leaks > 0 {
			continue
		}
		if n > 0 {
			total += n
		}
	}
	return total
}

// EvaluateAdoptedRatchet compares the stored adopted baseline against a fresh
// run: every per-rule count and leak_count may only stay equal or go down.
// Any increase fails with T-ADOPT-RATCHET-REGRESSION naming the offending rule
// or leak; a strict decrease tightens NextBaseline. EvaluateAdoptedRatchet
// never mutates base.
func EvaluateAdoptedRatchet(base *AdoptedBaseline, cur AdoptedBaseline, curDiags []diag.Diagnostic) AdoptedRatchetEval {
	if base == nil {
		base = &AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, RuleCounts: map[string]int{}}
	}
	eval := AdoptedRatchetEval{
		Passed:         true,
		BaselineBefore: AdoptedTotalDebt(base),
	}
	samples := adoptedRatchetSamples(curDiags)

	baseLeak := base.LeakCount
	if baseLeak < 0 {
		baseLeak = 0
	}
	curLeak := cur.LeakCount
	if curLeak < 0 {
		curLeak = 0
	}
	eval.LeakBefore = baseLeak
	eval.LeakAfter = curLeak
	eval.LeakDelta = curLeak - baseLeak

	leakRegressed := false
	if curLeak > baseLeak {
		leakRegressed = true
		eval.Passed = false
		eval.Deltas = append(eval.Deltas, AdoptedRuleDelta{
			RuleID: "leak_count",
			Before: baseLeak,
			After:  curLeak,
			Delta:  curLeak - baseLeak,
		})
		reg := diag.Diagnostic{
			Gate:     "adopt-ratchet",
			Tool:     "tartarus-ratchet",
			RuleID:   "T-ADOPT-RATCHET-REGRESSION",
			Severity: "error",
			Message: fmt.Sprintf("Adopted ratchet regression for leak_count: %d -> %d%s.",
				baseLeak, curLeak, adoptedRatchetLoc(samples["T-ADOPT-LSAN"])),
			Hint: "Free the newly leaked allocations so leak_count stays <= the shrink-only adopted baseline; the baseline never grows.",
		}
		if s, ok := samples["T-ADOPT-LSAN"]; ok {
			reg.File, reg.Line, reg.Column = s.File, s.Line, s.Column
		}
		eval.Regressions = append(eval.Regressions, reg)
	} else if curLeak < baseLeak {
		eval.Improved = true
		eval.ShrunkBy += baseLeak - curLeak
		eval.Deltas = append(eval.Deltas, AdoptedRuleDelta{
			RuleID: "leak_count",
			Before: baseLeak,
			After:  curLeak,
			Delta:  curLeak - baseLeak,
		})
	}

	for _, rule := range adoptedRatchetRuleKeys(base.RuleCounts, cur.RuleCounts) {
		baseCount := base.RuleCounts[rule]
		if baseCount < 0 {
			baseCount = 0
		}
		curCount := cur.RuleCounts[rule]
		if curCount < 0 {
			curCount = 0
		}
		lsanGovernedBase := rule == "T-ADOPT-LSAN" && baseLeak > 0
		lsanGovernedCur := rule == "T-ADOPT-LSAN" && curLeak > 0
		if baseCount > 0 && !lsanGovernedBase {
			eval.TotalRulesBefore += baseCount
		}
		if curCount > 0 && !lsanGovernedCur {
			eval.TotalRulesAfter += curCount
		}
		// leak_count already governs LeakSanitizer leaks: when leak_count
		// regressed, skip duplicate T-ADOPT-LSAN regression; when leaks were
		// already baselined (baseLeak > 0), a single T-ADOPT-LSAN marker
		// (curCount <= 1) is expected and not a separate rule regression.
		switch {
		case curCount > baseCount:
			if rule == "T-ADOPT-LSAN" && (leakRegressed || (baseLeak > 0 && curCount <= 1)) {
				continue
			}
			eval.Passed = false
			eval.Deltas = append(eval.Deltas, AdoptedRuleDelta{
				RuleID: rule,
				Before: baseCount,
				After:  curCount,
				Delta:  curCount - baseCount,
			})
			sample := samples[rule]
			eval.Regressions = append(eval.Regressions, diag.Diagnostic{
				Gate:     "adopt-ratchet",
				Tool:     "tartarus-ratchet",
				RuleID:   "T-ADOPT-RATCHET-REGRESSION",
				Severity: "error",
				File:     sample.File,
				Line:     sample.Line,
				Column:   sample.Column,
				Message: fmt.Sprintf("Adopted ratchet regression for %s: %d -> %d%s.",
					rule, baseCount, curCount, adoptedRatchetLoc(sample)),
				Hint: "Fix the newly introduced adopted finding so per-rule counts stay <= the shrink-only adopted baseline.",
			})
		case curCount < baseCount:
			if lsanGovernedBase {
				// Already accounted for via leak_count; still tightened in NextBaseline.
				continue
			}
			eval.Improved = true
			eval.ShrunkBy += baseCount - curCount
			eval.Deltas = append(eval.Deltas, AdoptedRuleDelta{
				RuleID: rule,
				Before: baseCount,
				After:  curCount,
				Delta:  curCount - baseCount,
			})
		}
	}

	// Enforce shrink-only fuzz crash counts when a fuzz harness ran.
	baseFuzzCrashes := base.FuzzCrashes
	if baseFuzzCrashes < 0 {
		baseFuzzCrashes = 0
	}
	curFuzzCrashes := cur.FuzzCrashes
	if curFuzzCrashes < 0 {
		curFuzzCrashes = 0
	}
	fuzzChecked := cur.FuzzHarness != "" && (base.FuzzHarness == "" || cur.FuzzHarness == base.FuzzHarness)
	if fuzzChecked && curFuzzCrashes > baseFuzzCrashes {
		eval.Passed = false
		eval.Deltas = append(eval.Deltas, AdoptedRuleDelta{
			RuleID: "fuzz_crashes",
			Before: baseFuzzCrashes,
			After:  curFuzzCrashes,
			Delta:  curFuzzCrashes - baseFuzzCrashes,
		})
		sample := samples["T-ADOPT-FUZZ"]
		eval.Regressions = append(eval.Regressions, diag.Diagnostic{
			Gate:     "adopt-ratchet",
			Tool:     "tartarus-ratchet",
			RuleID:   "T-ADOPT-RATCHET-REGRESSION",
			Severity: "error",
			File:     sample.File,
			Line:     sample.Line,
			Column:   sample.Column,
			Message: fmt.Sprintf("Adopted ratchet regression for fuzz_crashes: %d -> %d%s.",
				baseFuzzCrashes, curFuzzCrashes, adoptedRatchetLoc(sample)),
			Hint: "Fix the newly discovered fuzz crash so fuzz_crashes stays <= the shrink-only adopted baseline.",
		})
	} else if cur.FuzzHarness != "" && cur.FuzzHarness == base.FuzzHarness && curFuzzCrashes < baseFuzzCrashes {
		eval.Improved = true
		eval.Deltas = append(eval.Deltas, AdoptedRuleDelta{
			RuleID: "fuzz_crashes",
			Before: baseFuzzCrashes,
			After:  curFuzzCrashes,
			Delta:  curFuzzCrashes - baseFuzzCrashes,
		})
	}

	if !eval.Passed {
		eval.Improved = false
		eval.ShrunkBy = 0
		eval.BaselineAfter = eval.BaselineBefore
		next := cloneAdoptedBaseline(*base)
		if next.SchemaVersion == 0 {
			next.SchemaVersion = AdoptedBaselineSchema
		}
		eval.NextBaseline = next
		return eval
	}

	next := cloneAdoptedBaseline(*base)
	if next.SchemaVersion == 0 {
		next.SchemaVersion = AdoptedBaselineSchema
	}
	next.OracleExit = cur.OracleExit
	next.LeakCount = curLeak
	counts := make(map[string]int, len(base.RuleCounts))
	for rule, baseCount := range base.RuleCounts {
		if baseCount < 0 {
			baseCount = 0
		}
		curCount := cur.RuleCounts[rule]
		if curCount < 0 {
			curCount = 0
		}
		v := baseCount
		if curCount < v {
			v = curCount
		}
		if v > 0 {
			counts[rule] = v
		}
	}
	next.RuleCounts = counts
	if next.Project == "" {
		next.Project = cur.Project
	}
	if cur.CxxSlices != nil {
		next.CxxSlices = cloneAdoptedStrings(cur.CxxSlices)
	}
	if cur.Passengers != nil {
		next.Passengers = cloneAdoptedStrings(cur.Passengers)
	}
	if cur.FuzzHarness != "" {
		if base.FuzzHarness == "" {
			next.FuzzHarness = cur.FuzzHarness
			next.FuzzCrashes = curFuzzCrashes // guaranteed == 0 when base had no harness
		} else if cur.FuzzHarness == base.FuzzHarness && curFuzzCrashes < baseFuzzCrashes {
			next.FuzzCrashes = curFuzzCrashes
		}
	}
	eval.NextBaseline = next
	eval.BaselineAfter = AdoptedTotalDebt(&next)
	if eval.BaselineBefore > eval.BaselineAfter {
		eval.ShrunkBy = eval.BaselineBefore - eval.BaselineAfter
	} else {
		eval.ShrunkBy = 0
	}
	eval.DebtCleared = next.LeakCount == 0 && len(next.RuleCounts) == 0 && next.FuzzCrashes == 0
	return eval
}

// ApplyAdoptedRatchet evaluates the adopted ratchet and, when the run strictly
// improved, rewrites .tartarus-adopted.json atomically. A failing or unchanged
// run never touches the baseline on disk.
func ApplyAdoptedRatchet(projectDir string, base *AdoptedBaseline, cur AdoptedBaseline, curDiags []diag.Diagnostic) (AdoptedRatchetEval, string, error) {
	dest := filepath.Join(projectDir, AdoptedBaselineFilename)
	eval := EvaluateAdoptedRatchet(base, cur, curDiags)
	if eval.Passed && eval.Improved {
		path, err := WriteAdoptedBaseline(projectDir, eval.NextBaseline)
		if err != nil {
			eval.Improved = false
			eval.ShrunkBy = 0
			eval.BaselineAfter = eval.BaselineBefore
			return eval, dest, err
		}
		return eval, path, nil
	}
	return eval, dest, nil
}

// cloneAdoptedBaseline deep-copies b so no caller-visible baseline is mutated.
func cloneAdoptedBaseline(b AdoptedBaseline) AdoptedBaseline {
	out := b
	out.RuleCounts = make(map[string]int, len(b.RuleCounts))
	for rule, n := range b.RuleCounts {
		out.RuleCounts[rule] = n
	}
	out.CxxSlices = cloneAdoptedStrings(b.CxxSlices)
	out.Passengers = cloneAdoptedStrings(b.Passengers)
	return out
}

// cloneAdoptedStrings copies a string slice, preserving nil.
func cloneAdoptedStrings(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

// adoptedRatchetRuleKeys returns the sorted union of baseline and current rule ids.
func adoptedRatchetRuleKeys(base, cur map[string]int) []string {
	seen := make(map[string]struct{}, len(base)+len(cur))
	for rule := range base {
		seen[rule] = struct{}{}
	}
	for rule := range cur {
		seen[rule] = struct{}{}
	}
	keys := make([]string, 0, len(seen))
	for rule := range seen {
		keys = append(keys, rule)
	}
	sort.Strings(keys)
	return keys
}

// adoptedRatchetSamples maps rule id -> the diagnostic to cite. The first
// located diagnostic (File != "" && Line > 0) wins over a location-less one.
func adoptedRatchetSamples(diags []diag.Diagnostic) map[string]diag.Diagnostic {
	out := make(map[string]diag.Diagnostic, len(diags))
	for _, d := range diags {
		if d.RuleID == "" {
			continue
		}
		existing, ok := out[d.RuleID]
		if !ok {
			out[d.RuleID] = d
			continue
		}
		if d.File != "" && d.Line > 0 && (existing.File == "" || existing.Line <= 0) {
			out[d.RuleID] = d
		}
	}
	return out
}

// adoptedRatchetLoc renders " at file:line" / " at file" for messages.
func adoptedRatchetLoc(d diag.Diagnostic) string {
	if d.File == "" {
		return ""
	}
	if d.Line > 0 {
		return fmt.Sprintf(" at %s:%d", d.File, d.Line)
	}
	return " at " + d.File
}
