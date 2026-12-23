package gates

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestLayer1Halves (CP 9.13e): the two invocations of Layer 1 share no gate,
// and only "layer1" holds the gates that read tartarus-lint or a rule.
func TestLayer1Halves(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for slice, want := range map[string][2][]string{
		"core/t_u64": {
			{"L1-gcc", "L1-clang", "L1-clang-tidy", "L1-cppcheck-misra", "L1-c23-forward"},
			{"L1-tartarus-lint", "L1-no-suppress", asmGate, StampJustifiedGate}},
		"testdata/threads_quarantine": {
			{"L1-gcc", "L1-clang"},
			{"L1-quarantine-shell"}},
	} {
		dir := filepath.Join(repo, slice)
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		in := newLayer1Input(context.Background(), dir, m)
		for i, checks := range [][]layer1Check{layer1ToolChecks(context.Background(), in), layer1LintChecks(context.Background(), in, false)} {
			var got []string
			for _, c := range checks {
				got = append(got, c.gate)
			}
			if !slices.Equal(got, want[i]) {
				t.Errorf("%s: half %d runs %v, want %v", slice, i, got, want[i])
			}
		}
	}
}

// TestFastReusesHalf (CP 9.13e): check --fast replays the half it was given and
// stores nothing for it.
func TestFastReusesHalf(t *testing.T) {
	m := &contract.Manifest{SchemaVersion: 2, Compliance: contract.CompliancePortable, Triage: "tartarus_core", Env: "hosted"}
	dir := accountSlice(t, m)
	stored := map[string]VerifyInvocation{"layer1-tools": {}, "layer1": {Stack: &diag.StackReport{}}}
	want := []string{"L0-fast-mode"}
	for gate, plan := range layer1Plans(dir, m, sdkPresent(), false) {
		half := "layer1"
		if layer1ToolGates[gate] {
			half = "layer1-tools"
		}
		v := stored[half]
		result := newAccount(gate, dir, plan)
		result.saw(plan.items...)
		v.Gates = append(v.Gates, result.result(func(*account) verdict { return verdict{} }).Gate)
		stored[half] = v
		want = append(want, gate)
	}
	before := map[string][]diag.GateResult{}
	for half, v := range stored {
		before[half] = slices.Clone(v.Gates)
	}
	response := RunVerifyFastWith(context.Background(), dir, m, stored, "")
	var names []string
	for _, g := range response.Report.Gates {
		names = append(names, g.Name)
	}
	slices.Sort(names)
	if slices.Sort(want); !slices.Equal(names, want) {
		t.Errorf("gates %v, want %v", names, want)
	}
	if len(response.Invocations) != 0 || response.Report.Stack == nil || response.Report.Status != diag.StatusPass || !response.Uncacheable {
		t.Errorf("replayed halves: %+v", response)
	}
	for half, v := range stored {
		if !reflect.DeepEqual(v.Gates, before[half]) {
			t.Errorf("the replay changed the stored half %s: %+v", half, v.Gates)
		}
	}
}
