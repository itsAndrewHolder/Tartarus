package contract

import (
	"encoding/json"
	"fmt"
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

// BuildRatchetBaseline validates the hard safety floor on rep and snapshots ratchetable L1 debt.
func BuildRatchetBaseline(slice string, rep diag.Report) (*RatchetFile, []diag.Diagnostic, error) {
	var unsafe []diag.Diagnostic
	for _, g := range rep.Gates {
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
		if !IsRatchetableGate(d.Gate) {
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

// EvaluateRatchet enforces the hard safety floor, no-regression invariant, and computes the tightened baseline.
func EvaluateRatchet(base *RatchetFile, rep diag.Report) RatchetEval {
	eval := RatchetEval{
		Passed:         true,
		BaselineBefore: base.TotalDebt,
		NextBuckets:    make(map[string]int),
	}

	// 1. Hard safety floor: any non-ratchetable gate failure or diagnostic always fails.
	for _, g := range rep.Gates {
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
		if !IsRatchetableGate(d.Gate) {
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
