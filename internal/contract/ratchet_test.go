package contract

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// sawAll is the account of a gate that looked at everything (CP 9.13i).
var sawAll = &diag.Account{Items: 1}

func TestRatchetHardSafetyFloorAndShrinkOnly(t *testing.T) {
	// 1. Non-ratchetable failures (e.g. ASan or GCC) MUST block baseline creation.
	unsafeRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusFail, Summary: "compile error"},
			{Name: "L1-tartarus-lint", Status: diag.StatusFail, Account: sawAll},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-gcc", Tool: "gcc", RuleID: "T-GCC", Severity: "error", File: "a.c", Message: "err"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Message: "m"},
		},
	}
	if _, unsafeDiags, err := BuildRatchetBaseline("demo", unsafeRep); err == nil || len(unsafeDiags) == 0 {
		t.Fatalf("expected non-ratchetable failure to block ratchet baseline")
	}

	// 2. Ratchetable-only debt builds baseline cleanly.
	debtRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusPass},
			{Name: "L1-tartarus-lint", Status: diag.StatusFail, Account: sawAll},
			{Name: "L1-cppcheck-misra", Status: diag.StatusFail, Account: sawAll},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Line: 5, Message: "m1"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Line: 20, Message: "m2"},
			{Gate: "L1-cppcheck-misra", Tool: "cppcheck", RuleID: "T-MISRA-15.7", Severity: "error", File: "a.c", Line: 30, Message: "m3"},
		},
	}
	rf, unsafeDiags, err := BuildRatchetBaseline("demo", debtRep)
	if err != nil || len(unsafeDiags) != 0 {
		t.Fatalf("unexpected error building baseline: %v (%v)", err, unsafeDiags)
	}
	if rf.TotalDebt != 3 {
		t.Fatalf("expected TotalDebt=3, got %d", rf.TotalDebt)
	}

	// 3. Same debt passes with zero shrink.
	sameEval := EvaluateRatchet(rf, debtRep)
	if !sameEval.Passed || sameEval.ShrunkBy != 0 || sameEval.BaselineAfter != 3 {
		t.Fatalf("unexpected same-debt eval: %+v", sameEval)
	}

	// 4. Shrinking debt lowers BaselineAfter and reports ShrunkBy.
	smallerRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusPass},
			{Name: "L1-tartarus-lint", Status: diag.StatusFail, Account: sawAll},
			{Name: "L1-cppcheck-misra", Status: diag.StatusPass},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Line: 5, Message: "m1"},
		},
	}
	shrinkEval := EvaluateRatchet(rf, smallerRep)
	if !shrinkEval.Passed || shrinkEval.ShrunkBy != 2 || shrinkEval.BaselineAfter != 1 {
		t.Fatalf("unexpected shrink eval: %+v", shrinkEval)
	}

	// 5. Adding new debt fails with T-RATCHET-REGRESSION.
	worseRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L1-gcc", Status: diag.StatusPass},
			{Name: "L1-tartarus-lint", Status: diag.StatusFail, Account: sawAll},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Line: 5, Message: "m1"},
			{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-NO-FN-MACRO", Severity: "error", File: "a.c", Line: 2, Message: "new macro"},
		},
	}
	worseEval := EvaluateRatchet(rf, worseRep)
	if worseEval.Passed || len(worseEval.Regressions) == 0 || worseEval.Regressions[0].RuleID != "T-RATCHET-REGRESSION" {
		t.Fatalf("expected regression failure, got %+v", worseEval)
	}

	// 6. Hard safety floor: non-ratchetable runtime ASan failure NEVER gets suppressed.
	asanRep := diag.Report{
		Status: diag.StatusFail,
		Gates: []diag.GateResult{
			{Name: "L4-asan-ubsan", Status: diag.StatusFail, Account: sawAll},
		},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L4-asan-ubsan", Tool: "asan", RuleID: "T-L4-ASAN-UBSAN", Severity: "error", Message: "heap overflow"},
		},
	}
	asanEval := EvaluateRatchet(rf, asanRep)
	if asanEval.Passed || len(asanEval.UnsafeFailures) == 0 {
		t.Fatalf("expected hard floor failure for ASan, got %+v", asanEval)
	}
}

// TestRatchetNeedsTheWholeLook (CP 9.13i): a gate that failed before it had
// looked at every file gives no baseline, and no comparison with one.
func TestRatchetNeedsTheWholeLook(t *testing.T) {
	seen := diag.Report{Status: diag.StatusFail,
		Gates: []diag.GateResult{{Name: "L1-tartarus-lint", Status: diag.StatusFail, Account: sawAll}},
		Diagnostics: []diag.Diagnostic{
			{Gate: "L1-tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "a.c", Message: "m1"},
		}}
	base, unsafe, err := BuildRatchetBaseline("demo", seen)
	if err != nil || len(unsafe) != 0 || !EvaluateRatchet(base, seen).Passed {
		t.Fatalf("the whole look: %v %v", err, unsafe)
	}
	cut := seen
	cut.Gates = []diag.GateResult{{Name: "L1-tartarus-lint", Status: diag.StatusFail, Summary: "killed"}}
	if _, unsafe, err := BuildRatchetBaseline("demo", cut); err == nil || len(unsafe) != 1 || unsafe[0].RuleID != "T-RATCHET-HARD-FLOOR" {
		t.Errorf("a killed tool gave a baseline: %v %v", err, unsafe)
	}
	if eval := EvaluateRatchet(base, cut); eval.Passed || len(eval.UnsafeFailures) != 1 {
		t.Errorf("a killed tool is within the baseline: %+v", eval)
	}
}

// cp410Base builds a schema-valid adopted baseline for table cases.
func cp410Base(leak int, rules map[string]int) *AdoptedBaseline {
	if rules == nil {
		rules = map[string]int{}
	}
	return &AdoptedBaseline{
		SchemaVersion: AdoptedBaselineSchema,
		Project:       "demo",
		LeakCount:     leak,
		RuleCounts:    rules,
	}
}

// cp410Clone is a test-local deep copy used to prove nothing mutates the input.
func cp410Clone(b AdoptedBaseline) AdoptedBaseline {
	out := b
	out.RuleCounts = make(map[string]int, len(b.RuleCounts))
	for k, v := range b.RuleCounts {
		out.RuleCounts[k] = v
	}
	out.CxxSlices = append([]string(nil), b.CxxSlices...)
	out.Passengers = append([]string(nil), b.Passengers...)
	return out
}

// cp410TempFiles lists leftover atomic-write temp files inside dir.
func cp410TempFiles(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if err != nil {
		t.Fatalf("glob temp files: %v", err)
	}
	return matches
}

// cp410MustLoad reloads .tartarus-adopted.json or fails the test.
func cp410MustLoad(t *testing.T, dir string) AdoptedBaseline {
	t.Helper()
	got, err := LoadAdoptedBaseline(dir)
	if err != nil || got == nil {
		t.Fatalf("LoadAdoptedBaseline(%q): got (%v, %v), want a baseline", dir, got, err)
	}
	return *got
}

func TestAdoptedRatchet(t *testing.T) {
	t.Run("equal_lower_higher_new_rule", func(t *testing.T) {
		cases := []struct {
			name                 string
			base                 *AdoptedBaseline
			cur                  AdoptedBaseline
			diags                []diag.Diagnostic
			wantPassed           bool
			wantImproved         bool
			wantShrunkBy         int
			wantDebtCleared      bool
			wantLeakCount        int
			wantRuleCounts       map[string]int
			wantDeltaRuleIDs     []string
			wantRegressionRuleID string
			wantRegressionFile   string
			wantRegressionLine   int
			wantMsgContains      []string
		}{
			{
				name:           "equal",
				base:           cp410Base(0, map[string]int{"T-L1-ASSERT-DENSITY": 2}),
				cur:            AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", RuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 2}},
				wantPassed:     true,
				wantImproved:   false,
				wantLeakCount:  0,
				wantRuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 2},
			},
			{
				name:             "lower_rule",
				base:             cp410Base(0, map[string]int{"T-L1-ASSERT-DENSITY": 3}),
				cur:              AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", RuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 1}},
				wantPassed:       true,
				wantImproved:     true,
				wantShrunkBy:     2,
				wantLeakCount:    0,
				wantRuleCounts:   map[string]int{"T-L1-ASSERT-DENSITY": 1},
				wantDeltaRuleIDs: []string{"T-L1-ASSERT-DENSITY"},
			},
			{
				name:             "lower_leak",
				base:             cp410Base(2, nil),
				cur:              AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", LeakCount: 0},
				wantPassed:       true,
				wantImproved:     true,
				wantShrunkBy:     2,
				wantDebtCleared:  true,
				wantLeakCount:    0,
				wantRuleCounts:   map[string]int{},
				wantDeltaRuleIDs: []string{"leak_count"},
			},
			{
				name:       "higher_rule",
				base:       cp410Base(0, map[string]int{"T-L1-ASSERT-DENSITY": 1}),
				cur:        AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", RuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 3}},
				wantPassed: false,
				diags: []diag.Diagnostic{
					{Gate: "adopt-findings", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", Message: "no location"},
					{Gate: "adopt-findings", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "src/a.c", Line: 12, Column: 7, Message: "assert density"},
				},
				wantLeakCount:        0,
				wantRuleCounts:       map[string]int{"T-L1-ASSERT-DENSITY": 1},
				wantDeltaRuleIDs:     []string{"T-L1-ASSERT-DENSITY"},
				wantRegressionRuleID: "T-ADOPT-RATCHET-REGRESSION",
				wantRegressionFile:   "src/a.c",
				wantRegressionLine:   12,
				wantMsgContains:      []string{"T-L1-ASSERT-DENSITY", "1 -> 3 at src/a.c:12"},
			},
			{
				name:       "higher_leak",
				base:       cp410Base(1, map[string]int{"T-L1-ASSERT-DENSITY": 1}),
				cur:        AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", LeakCount: 3, RuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 1}},
				wantPassed: false,
				diags: []diag.Diagnostic{
					{Gate: "adopt-sanitizers", Tool: "lsan", RuleID: "T-ADOPT-LSAN", Severity: "error", File: "leak.c", Line: 7, Message: "Direct leak of 16 byte(s)"},
				},
				wantLeakCount:        1,
				wantRuleCounts:       map[string]int{"T-L1-ASSERT-DENSITY": 1},
				wantDeltaRuleIDs:     []string{"leak_count"},
				wantRegressionRuleID: "T-ADOPT-RATCHET-REGRESSION",
				wantRegressionFile:   "leak.c",
				wantRegressionLine:   7,
				wantMsgContains:      []string{"leak_count", "1 -> 3 at leak.c:7"},
			},
			{
				name:       "new_rule",
				base:       cp410Base(0, nil),
				cur:        AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", RuleCounts: map[string]int{"T-L4-GCC-ANALYZER": 2}},
				wantPassed: false,
				diags: []diag.Diagnostic{
					{Gate: "adopt-findings", Tool: "gcc-analyzer", RuleID: "T-L4-GCC-ANALYZER", Severity: "error", Message: "no location"},
					{Gate: "adopt-findings", Tool: "gcc-analyzer", RuleID: "T-L4-GCC-ANALYZER", Severity: "error", File: "src/b.c", Line: 4, Column: 2, Message: "double free"},
				},
				wantLeakCount:        0,
				wantRuleCounts:       map[string]int{},
				wantDeltaRuleIDs:     []string{"T-L4-GCC-ANALYZER"},
				wantRegressionRuleID: "T-ADOPT-RATCHET-REGRESSION",
				wantRegressionFile:   "src/b.c",
				wantRegressionLine:   4,
				wantMsgContains:      []string{"T-L4-GCC-ANALYZER", "0 -> 2 at src/b.c:4"},
			},
			{
				name:       "mixed_improve_and_regress",
				base:       cp410Base(2, map[string]int{"T-L1-ASSERT-DENSITY": 2, "T-L1-NO-FN-MACRO": 5}),
				cur:        AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", LeakCount: 2, RuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 1, "T-L1-NO-FN-MACRO": 7}},
				wantPassed: false,
				diags: []diag.Diagnostic{
					{Gate: "adopt-findings", Tool: "tartarus-lint", RuleID: "T-L1-NO-FN-MACRO", Severity: "error", File: "src/c.c", Line: 9, Message: "fn macro"},
				},
				wantLeakCount:        2,
				wantRuleCounts:       map[string]int{"T-L1-ASSERT-DENSITY": 2, "T-L1-NO-FN-MACRO": 5},
				wantDeltaRuleIDs:     []string{"T-L1-ASSERT-DENSITY", "T-L1-NO-FN-MACRO"},
				wantRegressionRuleID: "T-ADOPT-RATCHET-REGRESSION",
				wantRegressionFile:   "src/c.c",
				wantRegressionLine:   9,
				wantMsgContains:      []string{"T-L1-NO-FN-MACRO", "5 -> 7 at src/c.c:9"},
			},
			{
				// LSan counts are governed by leak_count; a baselined leak count
				// must not make a shrinking run look like an LSan regression.
				name:             "baselined_leak_shrink_no_lsan_false_regression",
				base:             cp410Base(3, map[string]int{"T-L1-ASSERT-DENSITY": 2}),
				cur:              AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", LeakCount: 1, RuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 2, "T-ADOPT-LSAN": 1}},
				diags:            []diag.Diagnostic{{Gate: "adopt-sanitizers", Tool: "lsan", RuleID: "T-ADOPT-LSAN", Severity: "error", File: "leak.c", Line: 3, Message: "Direct leak of 8 byte(s)"}},
				wantPassed:       true,
				wantImproved:     true,
				wantShrunkBy:     2,
				wantLeakCount:    1,
				wantRuleCounts:   map[string]int{"T-L1-ASSERT-DENSITY": 2},
				wantDeltaRuleIDs: []string{"leak_count"},
			},
			{
				// When leak_count increases and T-ADOPT-LSAN also rises 0->1,
				// emit exactly one leak_count regression (not a duplicate T-ADOPT-LSAN one).
				name:                 "leak_regression_with_lsan_rule_no_duplicate",
				base:                 cp410Base(0, nil),
				cur:                  AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", LeakCount: 1, RuleCounts: map[string]int{"T-ADOPT-LSAN": 1}},
				diags:                []diag.Diagnostic{{Gate: "adopt-sanitizers", Tool: "lsan", RuleID: "T-ADOPT-LSAN", Severity: "error", File: "test_kv.c", Line: 33, Message: "Direct leak of 128 byte(s)"}},
				wantPassed:           false,
				wantLeakCount:        0,
				wantRuleCounts:       map[string]int{},
				wantDeltaRuleIDs:     []string{"leak_count"},
				wantRegressionRuleID: "T-ADOPT-RATCHET-REGRESSION",
				wantRegressionFile:   "test_kv.c",
				wantRegressionLine:   33,
				wantMsgContains:      []string{"leak_count", "0 -> 1 at test_kv.c:33"},
			},
			{
				// A base-only rule omitted completely from cur.RuleCounts shrinks to 0 and is pruned.
				name:             "absent_rule_shrinks_and_prunes",
				base:             cp410Base(0, map[string]int{"T-L4-GCC-ANALYZER": 2}),
				cur:              AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", RuleCounts: map[string]int{}},
				wantPassed:       true,
				wantImproved:     true,
				wantShrunkBy:     2,
				wantDebtCleared:  true,
				wantLeakCount:    0,
				wantRuleCounts:   map[string]int{},
				wantDeltaRuleIDs: []string{"T-L4-GCC-ANALYZER"},
			},
			{
				// Fuzz crash increase fails with T-ADOPT-RATCHET-REGRESSION.
				name: "fuzz_crash_regression",
				base: &AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", FuzzHarness: "harness", FuzzCrashes: 0, RuleCounts: map[string]int{}},
				cur:  AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", FuzzHarness: "harness", FuzzCrashes: 2, RuleCounts: map[string]int{}},
				diags: []diag.Diagnostic{
					{Gate: "adopt-fuzz", Tool: "libfuzzer", RuleID: "T-ADOPT-FUZZ", Severity: "error", File: "fuzz.c", Line: 11, Message: "crash"},
				},
				wantPassed:           false,
				wantLeakCount:        0,
				wantRuleCounts:       map[string]int{},
				wantDeltaRuleIDs:     []string{"fuzz_crashes"},
				wantRegressionRuleID: "T-ADOPT-RATCHET-REGRESSION",
				wantRegressionFile:   "fuzz.c",
				wantRegressionLine:   11,
				wantMsgContains:      []string{"fuzz_crashes", "0 -> 2 at fuzz.c:11"},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				before := cp410Clone(*tc.base)
				eval := EvaluateAdoptedRatchet(tc.base, tc.cur, tc.diags)

				if eval.Passed != tc.wantPassed {
					t.Fatalf("Passed = %v, want %v (%+v)", eval.Passed, tc.wantPassed, eval)
				}
				if eval.Improved != tc.wantImproved {
					t.Fatalf("Improved = %v, want %v", eval.Improved, tc.wantImproved)
				}
				if eval.ShrunkBy != tc.wantShrunkBy {
					t.Fatalf("ShrunkBy = %d, want %d", eval.ShrunkBy, tc.wantShrunkBy)
				}
				if eval.DebtCleared != tc.wantDebtCleared {
					t.Fatalf("DebtCleared = %v, want %v", eval.DebtCleared, tc.wantDebtCleared)
				}
				if eval.LeakBefore != before.LeakCount || eval.LeakAfter != tc.cur.LeakCount {
					t.Fatalf("leak before/after = %d/%d, want %d/%d", eval.LeakBefore, eval.LeakAfter, before.LeakCount, tc.cur.LeakCount)
				}
				if eval.LeakDelta != tc.cur.LeakCount-before.LeakCount {
					t.Fatalf("LeakDelta = %d, want %d", eval.LeakDelta, tc.cur.LeakCount-before.LeakCount)
				}
				if eval.NextBaseline.LeakCount != tc.wantLeakCount {
					t.Fatalf("NextBaseline.LeakCount = %d, want %d", eval.NextBaseline.LeakCount, tc.wantLeakCount)
				}
				if !reflect.DeepEqual(eval.NextBaseline.RuleCounts, tc.wantRuleCounts) {
					t.Fatalf("NextBaseline.RuleCounts = %v, want %v", eval.NextBaseline.RuleCounts, tc.wantRuleCounts)
				}
				if eval.NextBaseline.SchemaVersion != AdoptedBaselineSchema {
					t.Fatalf("NextBaseline.SchemaVersion = %d, want %d", eval.NextBaseline.SchemaVersion, AdoptedBaselineSchema)
				}

				// BaselineBefore / BaselineAfter / ShrunkBy invariant.
				if eval.BaselineBefore != AdoptedTotalDebt(&before) {
					t.Fatalf("BaselineBefore = %d, want %d", eval.BaselineBefore, AdoptedTotalDebt(&before))
				}
				if eval.Passed {
					if eval.BaselineAfter != AdoptedTotalDebt(&eval.NextBaseline) {
						t.Fatalf("BaselineAfter = %d, want %d", eval.BaselineAfter, AdoptedTotalDebt(&eval.NextBaseline))
					}
					if eval.BaselineBefore-eval.BaselineAfter != eval.ShrunkBy {
						t.Fatalf("BaselineBefore-BaselineAfter = %d, want ShrunkBy %d", eval.BaselineBefore-eval.BaselineAfter, eval.ShrunkBy)
					}
				} else if eval.BaselineAfter != eval.BaselineBefore {
					t.Fatalf("failed eval changed BaselineAfter: %d != %d", eval.BaselineAfter, eval.BaselineBefore)
				}

				// The adopted baseline may never grow.
				if eval.NextBaseline.LeakCount > before.LeakCount {
					t.Fatalf("NextBaseline grew leak_count: %d > %d", eval.NextBaseline.LeakCount, before.LeakCount)
				}
				for rule, n := range eval.NextBaseline.RuleCounts {
					if n > before.RuleCounts[rule] {
						t.Fatalf("NextBaseline grew rule %s: %d > %d", rule, n, before.RuleCounts[rule])
					}
				}

				// The caller's baseline is never mutated.
				if !reflect.DeepEqual(*tc.base, before) {
					t.Fatalf("base mutated: %+v -> %+v", before, *tc.base)
				}

				var deltaIDs []string
				for _, d := range eval.Deltas {
					deltaIDs = append(deltaIDs, d.RuleID)
					if d.Delta != d.After-d.Before {
						t.Fatalf("delta %+v: Delta != After-Before", d)
					}
				}
				sort.Strings(deltaIDs)
				wantDeltaIDs := append([]string(nil), tc.wantDeltaRuleIDs...)
				sort.Strings(wantDeltaIDs)
				if !reflect.DeepEqual(deltaIDs, wantDeltaIDs) && !(len(deltaIDs) == 0 && len(wantDeltaIDs) == 0) {
					t.Fatalf("delta rule ids = %v, want %v", deltaIDs, wantDeltaIDs)
				}

				if tc.wantRegressionRuleID == "" {
					if len(eval.Regressions) != 0 {
						t.Fatalf("unexpected regressions: %+v", eval.Regressions)
					}
					return
				}
				if len(eval.Regressions) != 1 {
					t.Fatalf("regressions = %d, want 1: %+v", len(eval.Regressions), eval.Regressions)
				}
				reg := eval.Regressions[0]
				if reg.RuleID != tc.wantRegressionRuleID || reg.Gate != "adopt-ratchet" || reg.Tool != "tartarus-ratchet" || reg.Severity != "error" {
					t.Fatalf("unexpected regression header: %+v", reg)
				}
				if reg.File != tc.wantRegressionFile || reg.Line != tc.wantRegressionLine {
					t.Fatalf("regression location = %s:%d, want %s:%d", reg.File, reg.Line, tc.wantRegressionFile, tc.wantRegressionLine)
				}
				for _, want := range tc.wantMsgContains {
					if !strings.Contains(reg.Message, want) {
						t.Fatalf("regression message %q missing %q", reg.Message, want)
					}
				}
			})
		}
	})

	t.Run("nil_base_is_zero_baseline", func(t *testing.T) {
		eval := EvaluateAdoptedRatchet(nil, AdoptedBaseline{
			Project:    "demo",
			LeakCount:  1,
			RuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 2},
		}, nil)
		if eval.Passed || eval.Improved || eval.ShrunkBy != 0 {
			t.Fatalf("unexpected eval against a nil baseline: %+v", eval)
		}
		if len(eval.Regressions) != 2 {
			t.Fatalf("regressions = %d, want 2 (leak_count + rule): %+v", len(eval.Regressions), eval.Regressions)
		}
		if eval.NextBaseline.SchemaVersion != AdoptedBaselineSchema {
			t.Fatalf("NextBaseline.SchemaVersion = %d, want %d", eval.NextBaseline.SchemaVersion, AdoptedBaselineSchema)
		}
		if eval.NextBaseline.LeakCount != 0 || len(eval.NextBaseline.RuleCounts) != 0 {
			t.Fatalf("nil baseline must stay empty on failure: %+v", eval.NextBaseline)
		}
	})

	t.Run("improvement_lowers_baseline", func(t *testing.T) {
		dir := t.TempDir()
		start := AdoptedBaseline{
			SchemaVersion: AdoptedBaselineSchema,
			Project:       "demo",
			OracleExit:    0,
			LeakCount:     2,
			RuleCounts:    map[string]int{"T-L1-ASSERT-DENSITY": 3, "T-MISRA-15.7": 2},
			FuzzHarness:   "harness",
			CxxSlices:     []string{"modern:cxx17_strict"},
			Passengers:    []string{"legacy98"},
		}
		if _, err := WriteAdoptedBaseline(dir, start); err != nil {
			t.Fatalf("WriteAdoptedBaseline: %v", err)
		}
		if !AdoptedBaselineExists(dir) {
			t.Fatalf("AdoptedBaselineExists = false after write")
		}
		base := cp410MustLoad(t, dir)
		if got := AdoptedTotalDebt(&base); got != 7 {
			t.Fatalf("AdoptedTotalDebt(start) = %d, want 7", got)
		}

		// One fewer rule finding and one fewer leak: must pass and lower the baseline.
		cur := AdoptedBaseline{
			SchemaVersion: AdoptedBaselineSchema,
			Project:       "demo",
			LeakCount:     1,
			RuleCounts:    map[string]int{"T-L1-ASSERT-DENSITY": 2, "T-MISRA-15.7": 2},
			CxxSlices:     []string{"modern:cxx17_strict"},
			Passengers:    []string{"legacy98"},
		}
		diags := []diag.Diagnostic{
			{Gate: "adopt-findings", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "kv_scan.c", Line: 42, Message: "assert density"},
		}
		eval, path, err := ApplyAdoptedRatchet(dir, &base, cur, diags)
		if err != nil {
			t.Fatalf("ApplyAdoptedRatchet: %v", err)
		}
		if !eval.Passed || !eval.Improved || eval.ShrunkBy <= 0 {
			t.Fatalf("expected passing improvement with ShrunkBy > 0, got %+v", eval)
		}
		if eval.ShrunkBy != 2 {
			t.Fatalf("ShrunkBy = %d, want 2 (1 leak + 1 rule)", eval.ShrunkBy)
		}
		if path != filepath.Join(dir, AdoptedBaselineFilename) || filepath.Base(path) != AdoptedBaselineFilename {
			t.Fatalf("baseline path = %q, want %q", path, filepath.Join(dir, AdoptedBaselineFilename))
		}
		lowered := cp410MustLoad(t, dir)
		if lowered.LeakCount != 1 {
			t.Fatalf("stored leak_count = %d, want 1", lowered.LeakCount)
		}
		if lowered.RuleCounts["T-L1-ASSERT-DENSITY"] != 2 || lowered.RuleCounts["T-MISRA-15.7"] != 2 {
			t.Fatalf("stored rule counts = %v, want ASSERT=2 MISRA=2", lowered.RuleCounts)
		}
		if lowered.Project != "demo" || len(lowered.CxxSlices) != 1 || len(lowered.Passengers) != 1 || lowered.FuzzHarness != "harness" {
			t.Fatalf("metadata lost on rewrite: %+v", lowered)
		}
		if leftovers := cp410TempFiles(t, dir); len(leftovers) != 0 {
			t.Fatalf("leftover temp files after atomic write: %v", leftovers)
		}

		// Shrink a rule to zero: it must be pruned from the stored map.
		base2 := cp410MustLoad(t, dir)
		cur2 := AdoptedBaseline{
			SchemaVersion: AdoptedBaselineSchema,
			Project:       "demo",
			LeakCount:     1,
			RuleCounts:    map[string]int{"T-L1-ASSERT-DENSITY": 0, "T-MISRA-15.7": 2},
		}
		eval2, _, err := ApplyAdoptedRatchet(dir, &base2, cur2, nil)
		if err != nil {
			t.Fatalf("ApplyAdoptedRatchet (prune): %v", err)
		}
		if !eval2.Passed || !eval2.Improved || eval2.ShrunkBy != 2 {
			t.Fatalf("unexpected prune eval: %+v", eval2)
		}
		pruned := cp410MustLoad(t, dir)
		if _, ok := pruned.RuleCounts["T-L1-ASSERT-DENSITY"]; ok {
			t.Fatalf("zero-count rule not pruned: %v", pruned.RuleCounts)
		}
		if pruned.RuleCounts["T-MISRA-15.7"] != 2 || pruned.LeakCount != 1 {
			t.Fatalf("unexpected pruned baseline: %+v", pruned)
		}
		if leftovers := cp410TempFiles(t, dir); len(leftovers) != 0 {
			t.Fatalf("leftover temp files after prune: %v", leftovers)
		}

		// A regression must fail and leave the on-disk bytes untouched.
		onDisk := filepath.Join(dir, AdoptedBaselineFilename)
		beforeBytes, err := os.ReadFile(onDisk)
		if err != nil {
			t.Fatalf("read baseline: %v", err)
		}
		base3 := cp410MustLoad(t, dir)
		worse := AdoptedBaseline{
			SchemaVersion: AdoptedBaselineSchema,
			Project:       "demo",
			LeakCount:     1,
			RuleCounts:    map[string]int{"T-L1-ASSERT-DENSITY": 3, "T-MISRA-15.7": 2},
		}
		worseDiags := []diag.Diagnostic{
			{Gate: "adopt-findings", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY", Severity: "error", File: "kv_scan.c", Line: 88, Message: "assert density"},
		}
		eval3, path3, err := ApplyAdoptedRatchet(dir, &base3, worse, worseDiags)
		if err != nil {
			t.Fatalf("ApplyAdoptedRatchet (regression): %v", err)
		}
		if eval3.Passed || eval3.Improved || eval3.ShrunkBy != 0 {
			t.Fatalf("expected clean failure, got %+v", eval3)
		}
		if len(eval3.Regressions) != 1 || eval3.Regressions[0].RuleID != "T-ADOPT-RATCHET-REGRESSION" {
			t.Fatalf("unexpected regressions: %+v", eval3.Regressions)
		}
		if path3 != filepath.Join(dir, AdoptedBaselineFilename) {
			t.Fatalf("regression returned path %q", path3)
		}
		afterBytes, err := os.ReadFile(onDisk)
		if err != nil {
			t.Fatalf("re-read baseline: %v", err)
		}
		if string(beforeBytes) != string(afterBytes) {
			t.Fatalf("baseline bytes changed on a failing run:\nbefore=%s\nafter=%s", beforeBytes, afterBytes)
		}
		if leftovers := cp410TempFiles(t, dir); len(leftovers) != 0 {
			t.Fatalf("leftover temp files after failing run: %v", leftovers)
		}
	})

	t.Run("load_rejects_bad_schema_and_negative", func(t *testing.T) {
		cases := []struct {
			name   string
			body   string
			errHas string
		}{
			{
				name:   "schema_v2",
				body:   `{"schema_version": 2, "project": "demo", "leak_count": 0, "rule_counts": {}}`,
				errHas: "schema_version",
			},
			{
				name:   "schema_missing",
				body:   `{"project": "demo", "leak_count": 0, "rule_counts": {}}`,
				errHas: "schema_version",
			},
			{
				name:   "negative_leak_count",
				body:   `{"schema_version": 1, "project": "demo", "leak_count": -1, "rule_counts": {}}`,
				errHas: "leak_count",
			},
			{
				name:   "negative_rule_count",
				body:   `{"schema_version": 1, "project": "demo", "leak_count": 0, "rule_counts": {"T-L1-ASSERT-DENSITY": -2}}`,
				errHas: "T-L1-ASSERT-DENSITY",
			},
			{
				name:   "malformed_json",
				body:   `{"schema_version": 1,`,
				errHas: "parse",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), tc.name)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				if err := os.WriteFile(filepath.Join(dir, AdoptedBaselineFilename), []byte(tc.body), 0o644); err != nil {
					t.Fatalf("write baseline: %v", err)
				}
				got, err := LoadAdoptedBaseline(dir)
				if err == nil || got != nil {
					t.Fatalf("LoadAdoptedBaseline(%s) = (%v, %v), want an error", tc.name, got, err)
				}
				if !strings.Contains(err.Error(), tc.errHas) {
					t.Fatalf("error %q does not mention %q", err.Error(), tc.errHas)
				}
			})
		}

		// A missing baseline is not an error.
		empty := t.TempDir()
		got, err := LoadAdoptedBaseline(empty)
		if err != nil || got != nil {
			t.Fatalf("missing baseline = (%v, %v), want (nil, nil)", got, err)
		}
		if AdoptedBaselineExists(empty) {
			t.Fatalf("AdoptedBaselineExists = true for an empty dir")
		}
	})

	t.Run("write_rejects_negative_and_prunes_zero", func(t *testing.T) {
		dir := t.TempDir()
		if _, err := WriteAdoptedBaseline(dir, AdoptedBaseline{LeakCount: -1}); err == nil {
			t.Fatalf("expected negative leak_count to be rejected")
		}
		if _, err := WriteAdoptedBaseline(dir, AdoptedBaseline{RuleCounts: map[string]int{"T-ADOPT-ASAN": -1}}); err == nil {
			t.Fatalf("expected negative rule count to be rejected")
		}
		if AdoptedBaselineExists(dir) {
			t.Fatalf("rejected writes must not create the baseline")
		}

		path, err := WriteAdoptedBaseline(dir, AdoptedBaseline{
			RuleCounts: map[string]int{"T-L1-ASSERT-DENSITY": 0, "T-MISRA-15.7": 1},
		})
		if err != nil {
			t.Fatalf("WriteAdoptedBaseline: %v", err)
		}
		if filepath.Base(path) != AdoptedBaselineFilename {
			t.Fatalf("baseline filename = %q, want %q", filepath.Base(path), AdoptedBaselineFilename)
		}
		loaded := cp410MustLoad(t, dir)
		if loaded.SchemaVersion != AdoptedBaselineSchema {
			t.Fatalf("schema_version = %d, want %d", loaded.SchemaVersion, AdoptedBaselineSchema)
		}
		if _, ok := loaded.RuleCounts["T-L1-ASSERT-DENSITY"]; ok {
			t.Fatalf("zero-count rule not pruned: %v", loaded.RuleCounts)
		}
		if loaded.RuleCounts["T-MISRA-15.7"] != 1 {
			t.Fatalf("rule counts = %v, want MISRA=1", loaded.RuleCounts)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read baseline: %v", err)
		}
		if strings.Contains(string(raw), `"rule_counts": null`) {
			t.Fatalf("rule_counts serialized as null: %s", raw)
		}
		if !strings.HasSuffix(string(raw), "\n") {
			t.Fatalf("baseline missing trailing newline: %q", raw)
		}
		if leftovers := cp410TempFiles(t, dir); len(leftovers) != 0 {
			t.Fatalf("leftover temp files: %v", leftovers)
		}
	})

	t.Run("apply_does_not_write_when_unchanged", func(t *testing.T) {
		dir := t.TempDir()
		start := AdoptedBaseline{
			SchemaVersion: AdoptedBaselineSchema,
			Project:       "demo",
			LeakCount:     1,
			RuleCounts:    map[string]int{"T-L1-ASSERT-DENSITY": 2},
		}
		if _, err := WriteAdoptedBaseline(dir, start); err != nil {
			t.Fatalf("WriteAdoptedBaseline: %v", err)
		}
		onDisk := filepath.Join(dir, AdoptedBaselineFilename)
		beforeBytes, err := os.ReadFile(onDisk)
		if err != nil {
			t.Fatalf("read baseline: %v", err)
		}
		base := cp410MustLoad(t, dir)
		eval, path, err := ApplyAdoptedRatchet(dir, &base, start, nil)
		if err != nil {
			t.Fatalf("ApplyAdoptedRatchet: %v", err)
		}
		if !eval.Passed || eval.Improved || eval.ShrunkBy != 0 {
			t.Fatalf("unexpected unchanged eval: %+v", eval)
		}
		if path != onDisk {
			t.Fatalf("path = %q, want %q", path, onDisk)
		}
		afterBytes, err := os.ReadFile(onDisk)
		if err != nil {
			t.Fatalf("re-read baseline: %v", err)
		}
		if string(beforeBytes) != string(afterBytes) {
			t.Fatalf("unchanged run rewrote the baseline:\nbefore=%s\nafter=%s", beforeBytes, afterBytes)
		}
		if leftovers := cp410TempFiles(t, dir); len(leftovers) != 0 {
			t.Fatalf("leftover temp files: %v", leftovers)
		}
	})

	t.Run("total_debt_counts_leaks_and_rules", func(t *testing.T) {
		cases := []struct {
			name string
			b    *AdoptedBaseline
			want int
		}{
			{"nil", nil, 0},
			{"empty", &AdoptedBaseline{}, 0},
			{"leaks_only", &AdoptedBaseline{LeakCount: 3}, 3},
			{"leaks_no_lsan_double_count", &AdoptedBaseline{LeakCount: 3, RuleCounts: map[string]int{"T-ADOPT-LSAN": 1, "T-L4-GCC-ANALYZER": 2}}, 5},
			{"mixed", &AdoptedBaseline{LeakCount: 1, RuleCounts: map[string]int{"A": 2, "B": 0, "C": 4}}, 7},
			{"non_positive_counts", &AdoptedBaseline{LeakCount: -5, RuleCounts: map[string]int{"A": -2}}, 0},
		}
		for _, tc := range cases {
			if got := AdoptedTotalDebt(tc.b); got != tc.want {
				t.Fatalf("%s: AdoptedTotalDebt = %d, want %d", tc.name, got, tc.want)
			}
		}
	})

	t.Run("load_rejects_symlink_and_apply_handles_write_error", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "real.json")
		if err := os.WriteFile(target, []byte(`{"schema_version":1,"project":"demo","leak_count":0,"rule_counts":{}}`), 0o644); err != nil {
			t.Fatalf("write target: %v", err)
		}
		if err := os.Symlink(target, filepath.Join(dir, AdoptedBaselineFilename)); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		if AdoptedBaselineExists(dir) {
			t.Fatalf("AdoptedBaselineExists must be false for symlink")
		}
		if got, err := LoadAdoptedBaseline(dir); err == nil || got != nil {
			t.Fatalf("LoadAdoptedBaseline must reject symlink, got (%v, %v)", got, err)
		}

		missingDir := filepath.Join(t.TempDir(), "does-not-exist")
		base := cp410Base(1, nil)
		cur := AdoptedBaseline{SchemaVersion: AdoptedBaselineSchema, Project: "demo", LeakCount: 0}
		eval, path, err := ApplyAdoptedRatchet(missingDir, base, cur, nil)
		if err == nil {
			t.Fatalf("expected error writing into nonexistent directory")
		}
		if eval.Improved || eval.ShrunkBy != 0 || eval.BaselineAfter != eval.BaselineBefore {
			t.Fatalf("failed write must not report shrunk improvement: %+v", eval)
		}
		if path != filepath.Join(missingDir, AdoptedBaselineFilename) {
			t.Fatalf("path = %q, want %q", path, filepath.Join(missingDir, AdoptedBaselineFilename))
		}
	})
}
