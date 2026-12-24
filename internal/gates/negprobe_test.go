package gates

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestNegProbeGatesMatchProfiles: the gates a manifest may name in
// negative_probes are exactly the native L4 profiles (plus L4-tsan, added for
// concurrent slices), so a probe can never name a gate that does not run.
func TestNegProbeGatesMatchProfiles(t *testing.T) {
	var want []string
	for _, p := range layer4Profiles() {
		want = append(want, p.Gate)
	}
	want = append(want, "L4-tsan")
	got := append([]string{}, contract.NegativeProbeGates...)
	sort.Strings(want)
	sort.Strings(got)
	if len(got) != len(want) {
		t.Fatalf("NegativeProbeGates = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("NegativeProbeGates = %v, want %v", got, want)
		}
	}
}

// TestNegProbeCannotRunFails: a probe whose gate is not built, or that the
// tier matrix skips, fails verify with T-L4-NEGPROBE-SKIPPED instead of
// passing quietly.
func TestNegProbeCannotRunFails(t *testing.T) {
	const compliance, gate = "gnu11_kernel", "L4-musl"
	m := &contract.Manifest{
		SchemaVersion: contract.ManifestSchemaV2,
		Compliance:    compliance,
		NegativeProbes: []contract.NegativeProbe{
			{ID: "missing", File: "p1.c", Gate: "L4-asan-ubsan", ExpectFaultClass: diag.FaultSanitizer},
			{ID: "tier-skip", File: "p2.c", Gate: gate, ExpectFaultClass: diag.FaultSanitizer},
		},
	}
	// Until CP 9.13c this test named a cell the matrix had stopped skipping
	// and skipped itself in every run.
	if Classify(gate, compliance).Mode != ModeSkip {
		t.Fatalf("the tier matrix no longer skips %s for %s: name another skipped gate", gate, compliance)
	}
	profiles := []buildProfile{{Gate: gate}}
	out := runNegativeProbes(context.Background(), t.TempDir(), t.TempDir(), nil, nil, profiles, m)
	if out.Gate.Status != diag.StatusFail {
		t.Fatalf("gate status = %s, want fail", out.Gate.Status)
	}
	if len(out.Diags) != 2 {
		t.Fatalf("want 2 diagnostics, got %+v", out.Diags)
	}
	for _, d := range out.Diags {
		if d.RuleID != "T-L4-NEGPROBE-SKIPPED" || d.Severity != "error" {
			t.Fatalf("want T-L4-NEGPROBE-SKIPPED error, got %+v", d)
		}
	}
	if len(out.Gate.NegativeProbes) != 2 {
		t.Fatalf("want both probes in the report, got %+v", out.Gate.NegativeProbes)
	}
	for _, r := range out.Gate.NegativeProbes {
		if r.Outcome != diag.ProbeSkipped {
			t.Fatalf("want skipped outcome, got %+v", r)
		}
	}
}

// TestNegProbeNeedsMoreThanWords (CP 9.13i): a probe that prints what a
// sanitizer or an assertion prints, and ends with a status of its own, is not
// caught by either.
func TestNegProbeNeedsMoreThanWords(t *testing.T) {
	const asan = "echo 'ERROR: AddressSanitizer: stack-buffer-overflow' >&2; "
	const marker = "echo 'TARTARUS_ASSERT site=0000002a'; "
	for name, tc := range map[string]struct {
		program, class string
		caught         bool
	}{
		"words of a sanitizer":   {asan + "exit 1", diag.FaultSanitizer, false},
		"words of UBSan":         {"echo 'x.c:1:1: runtime error: overflow' >&2; exit 1", diag.FaultSanitizer, false},
		"the sanitizer's end":    {asan + `exit "${ASAN_OPTIONS##*exitcode=}"`, diag.FaultSanitizer, true},
		"words of an assertion":  {marker + "exit 1", diag.FaultAssert, false},
		"the assertion's signal": {marker + "kill -ILL $$", diag.FaultAssert, true},
	} {
		dir := t.TempDir()
		program := filepath.Join(dir, "program")
		cc := filepath.Join(dir, "cc")
		for file, text := range map[string]string{
			program:                   "#!/bin/sh\n" + tc.program + "\n",
			cc:                        "#!/bin/sh\nfor o; do :; done\ncp " + program + " \"$o\"\n",
			filepath.Join(dir, "p.c"): "int main(void)\n{\n    return 1;\n}\n",
		} {
			if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		m := &contract.Manifest{NegativeProbes: []contract.NegativeProbe{{ID: "bad", File: "p.c", Gate: "L4-asan-ubsan", ExpectFaultClass: tc.class}}}
		profile := buildProfile{Gate: "L4-asan-ubsan", Compiler: cc, RuleID: "T-L4-ASAN-UBSAN", Sanitizer: "asan_ubsan", RunEnv: []string{"ASAN_OPTIONS=exitcode=1"}}
		out := runNegativeProbes(context.Background(), dir, t.TempDir(), nil, nil, []buildProfile{profile}, m)
		if caught := len(out.seen) == 1; caught != tc.caught || caught == (out.Gate.Status == diag.StatusFail) {
			t.Errorf("%s: caught %v, want %v: %+v", name, caught, tc.caught, out.Diags)
		}
	}
}
