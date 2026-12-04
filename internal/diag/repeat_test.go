package diag

import (
	"sort"
	"testing"
)

// TestRepeatOfAttempt (CP 1.3) pins diag.MarkRepeats: a fingerprint set that is
// unchanged between two failed attempts is reported back sorted and deduped and
// every matching diagnostic is stamped with the attempt it repeated from; a
// fresh set repeats nothing and stays unstamped.
func TestRepeatOfAttempt(t *testing.T) {
	base := func() []Diagnostic {
		return []Diagnostic{
			{
				Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-ASSERT-DENSITY",
				Severity: "error", File: "noassert.c", Line: 2, Message: "function lacks assertions",
			},
			{
				Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-LINE-LEN",
				Severity: "warning", File: "noassert.c", Line: 7, Message: "line exceeds 100 columns",
			},
		}
	}

	first := base()
	FingerprintAll(first)
	prev := make([]string, 0, len(first))
	for _, d := range first {
		prev = append(prev, d.Fingerprint)
	}

	// Same finding set, moved lines: fingerprints must survive the move.
	same := base()
	same[0].Line = 4
	same[1].Line = 11
	FingerprintAll(same)
	fps, repeated := MarkRepeats(same, prev, 1)
	if repeated != 2 {
		t.Fatalf("same set: repeated = %d, want 2", repeated)
	}
	if len(fps) != 2 {
		t.Fatalf("same set: %d fingerprints returned, want 2", len(fps))
	}
	if !sort.StringsAreSorted(fps) {
		t.Fatalf("fingerprints not sorted: %v", fps)
	}
	for _, d := range same {
		if d.RepeatOfAttempt != 1 {
			t.Fatalf("same set: %s RepeatOfAttempt = %d, want 1", d.RuleID, d.RepeatOfAttempt)
		}
	}
	if _, ok := RuleIDs(same)[fps[0]]; !ok {
		t.Fatalf("RuleIDs missing fingerprint %s", fps[0])
	}

	// Duplicate findings collapse to one distinct fingerprint.
	dupes := append(base(), base()...)
	FingerprintAll(dupes)
	if got, _ := MarkRepeats(dupes, prev, 1); len(got) != 2 {
		t.Fatalf("duplicate set: %d fingerprints returned, want 2 (deduped)", len(got))
	}

	// A different finding set repeats nothing.
	fresh := []Diagnostic{{
		Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-PURE-GLOBALS",
		Severity: "error", File: "other.c", Line: 1, Message: "mutable global",
	}}
	FingerprintAll(fresh)
	fps, repeated = MarkRepeats(fresh, prev, 1)
	if repeated != 0 {
		t.Fatalf("different set: repeated = %d, want 0", repeated)
	}
	if len(fps) != 1 {
		t.Fatalf("different set: %d fingerprints returned, want 1", len(fps))
	}
	if fresh[0].RepeatOfAttempt != 0 {
		t.Fatalf("different set: RepeatOfAttempt = %d, want 0", fresh[0].RepeatOfAttempt)
	}

	// No earlier failed attempt (lastAttempt == 0): nothing may be stamped.
	same = base()
	FingerprintAll(same)
	_, repeated = MarkRepeats(same, prev, 0)
	if repeated != 2 {
		t.Fatalf("lastAttempt 0: repeated = %d, want 2", repeated)
	}
	for _, d := range same {
		if d.RepeatOfAttempt != 0 {
			t.Fatalf("lastAttempt 0: RepeatOfAttempt = %d, want 0", d.RepeatOfAttempt)
		}
	}
}
