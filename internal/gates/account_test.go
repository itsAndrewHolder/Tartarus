package gates

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gates/standin"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// layer1Gate runs one wrapper as runLayer1Checks does.
func layer1Gate(gate, dir string, m *contract.Manifest, run func(*account) verdict) gateOutput {
	return newAccount(gate, dir, layer1Plans(dir, m, false, false)[gate]).result(run)
}

// fakeTools puts a shell script in the place of every Layer 1 tool.
func fakeTools(t *testing.T, script func(tool string) string) {
	t.Helper()
	standin.Tools(t, script)
}

// failing names the gates that failed.
func failing(gs []diag.GateResult) []string {
	var names []string
	for _, g := range gs {
		if g.Status == diag.StatusFail {
			names = append(names, g.Name)
		}
	}
	slices.Sort(names)
	return names
}

// accountSlice writes a slice that gives every Layer 1 gate of its tier
// something to look at.
func accountSlice(t *testing.T, m *contract.Manifest) string {
	t.Helper()
	dir := t.TempDir()
	src := "s.c"
	if m.ForeignDialect == "c++17" {
		src = "s.cpp"
	}
	m.Name, m.Header, m.Sources, m.Tests = "s", "s.h", []string{src}, []string{"test_s.c"}
	stampLine := ""
	if m.SchemaVersion >= contract.ManifestSchemaV2 && m.Compliance != "" && m.Compliance != contract.CompliancePortable {
		stampLine = `/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=` + m.Compliance + ` reason="account test" */` + "\n"
	}
	for name, text := range map[string]string{"s.h": "int s_one(void);\n", src: "int s_one(void)\n{\n    return 1;\n}\n", "test_s.c": "int main(void)\n{\n    return 0;\n}\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(stampLine+text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// accountTiers are slices that together give every Layer 1 gate work.
func accountTiers() map[string]*contract.Manifest {
	return map[string]*contract.Manifest{
		"portable": {SchemaVersion: 2, Compliance: contract.CompliancePortable, Triage: "tartarus_core", Env: "hosted", Concurrency: "concurrent",
			StaticChecks: []contract.StaticCheck{{Expr: "sizeof(int) >= 2", Why: "int"}}},
		"c99":        {SchemaVersion: 2, Compliance: contract.ComplianceC99Strict, Triage: "tartarus_core", Env: "hosted"},
		"gnu11":      {SchemaVersion: 2, Compliance: contract.ComplianceGNU11Linux, Triage: "tartarus_core", Env: "hosted"},
		"quarantine": {SchemaVersion: 2, Triage: "foreign_quarantine", Env: "hosted", ForeignDialect: "gnu11"},
	}
}

// TestLayer1ToolsMustAnswer (CP 9.13h): no Layer 1 gate that starts a tool
// passes when the tool exits 0 and prints nothing, is killed, or prints rubbish.
func TestLayer1ToolsMustAnswer(t *testing.T) {
	for _, answer := range []struct{ name, script string }{
		{"silent", "exit 0"},
		{"killed", "kill -KILL $$"},
		{"rubbish", "echo 'qwz 17 ]] <x'; echo '%% 0x ;; {' >&2; exit 0"},
	} {
		for tier, m := range accountTiers() {
			t.Run(answer.name+"/"+tier, func(t *testing.T) {
				fakeTools(t, func(string) string { return answer.script })
				dir := accountSlice(t, m)
				gs, ds, _, _ := runLayer1WithReports(context.Background(), dir, m, nil)
				tools := 0
				for _, g := range gs {
					switch g.Name {
					case "L1-no-suppress", asmGate:
						continue // these start no tool
					}
					if g.Status == diag.StatusSkipped {
						continue
					}
					tools++
					if g.Status != diag.StatusFail {
						t.Errorf("%s: %s, want %s", g.Name, g.Status, diag.StatusFail)
					}
					if !slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Gate == g.Name && d.Message != "" }) {
						t.Errorf("%s fails without a finding", g.Name)
					}
				}
				if tools == 0 {
					t.Fatal("no gate started a tool")
				}
			})
		}
	}
}

const answering = standin.Answering

// TestLayer1Account (CP 9.13h): with tools that answer, every gate passes and
// shows its plan; the same tools fail a gate when they leave a file out, take
// another one, or the slice has a file that no gate reads.
func TestLayer1Account(t *testing.T) {
	for tier, m := range accountTiers() {
		t.Run(tier, func(t *testing.T) {
			fakeTools(t, func(string) string { return answering })
			dir := accountSlice(t, m)
			plans := layer1Plans(dir, m, false, false)
			gs, ds, _, _ := runLayer1WithReports(context.Background(), dir, m, nil)
			for _, g := range gs {
				if plan := plans[g.Name]; !plan.keptBy(g) || !plan.idle && g.Account == nil {
					t.Errorf("%s: %s with account %+v, its plan is %+v", g.Name, g.Status, g.Account, plan)
				}
			}
			if len(ds) != 0 {
				t.Errorf("findings %+v", ds)
			}
		})
	}

	// Each stand-in now does its work on all files but the test, or on a copy.
	m := accountTiers()["portable"]
	dir := accountSlice(t, m)
	for name, twist := range map[string]string{
		"left_out": `*test_s.c) ;; `,
		"another":  `*test_s.c) printf '%s\n' "${a%/*}/other.c" ;; *s.c) printf '%s\n' "${a%/*}/other.c" ;; `,
	} {
		t.Run(name, func(t *testing.T) {
			fakeTools(t, func(string) string { return strings.Replace(answering, "*.c|*.cpp)", twist+"*.c|*.cpp)", 1) })
			gs, ds, _, _ := runLayer1WithReports(context.Background(), dir, m, nil)
			want := []string{"L1-c23-forward", "L1-clang", "L1-gcc", "L1-tartarus-lint"} // clang-tidy and cppcheck are given no test
			if name == "another" {
				want = []string{"L1-c23-forward", "L1-clang", "L1-clang-tidy", "L1-cppcheck-misra", "L1-gcc", "L1-tartarus-lint"}
			}
			if got := failing(gs); !slices.Equal(got, want) {
				t.Fatalf("failing gates %v, want %v; %+v", got, want, ds)
			}
			for _, gate := range want {
				if !slices.ContainsFunc(ds, func(d diag.Diagnostic) bool {
					// The lint's own files are missed first (missingUnitFiles).
					return d.Gate == gate && (d.RuleID == accountRule || d.RuleID == "T-LINT-ERROR") && strings.Contains(d.Message, "s.c")
				}) {
					t.Errorf("%s: no finding that names the file: %+v", gate, ds)
				}
			}
		})
	}

	t.Run("unreadable", func(t *testing.T) {
		fakeTools(t, func(string) string { return answering })
		if err := os.Remove(filepath.Join(dir, "s.h")); err != nil {
			t.Fatal(err)
		}
		gs, _, _, _ := runLayer1WithReports(context.Background(), dir, m, nil)
		for _, gate := range []string{"L1-no-suppress", asmGate, "L1-tartarus-lint"} {
			if !slices.Contains(failing(gs), gate) {
				t.Errorf("%s passes without the header it scans", gate)
			}
		}
		c99 := accountTiers()["c99"]
		dir := accountSlice(t, c99)
		if err := os.Remove(filepath.Join(dir, "s.h")); err != nil {
			t.Fatal(err)
		}
		if gs, _, _, _ := runLayer1WithReports(context.Background(), dir, c99, nil); !slices.Contains(failing(gs), StampJustifiedGate) {
			t.Error("the stamp gate passes without the header, whose first line nobody knows")
		}
	})
}

// TestLayer1AccountOfTheRepository (CP 9.13h): for every core, example and
// fixture, what the gates hand to their tools is what the plan names.
func TestLayer1AccountOfTheRepository(t *testing.T) {
	fakeTools(t, func(string) string { return answering })
	var manifests []string
	for _, dir := range []string{"core", "examples", "testdata", "testdata/negative"} {
		found, err := filepath.Glob(filepath.Join("..", "..", dir, "*", "tartarus.json"))
		if err != nil || len(found) == 0 {
			t.Fatalf("no slice in %s: %v", dir, err)
		}
		manifests = append(manifests, found...)
	}
	judged := 0
	for _, path := range manifests {
		dir, err := filepath.Abs(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		m, err := contract.LoadManifest(dir)
		if err != nil || m.IsAdopted() {
			continue // a fixture of a broken manifest; RunAdopted has no Layer 1
		}
		judged++
		gs, ds, _, _ := runLayer1WithReports(context.Background(), dir, m, nil)
		for gate := range layer1Plans(dir, m, false, false) {
			if gate != gnuInventoryGate && !slices.ContainsFunc(gs, func(g diag.GateResult) bool { return g.Name == gate }) {
				t.Errorf("%s: %s has a plan and did not run", m.Name, gate)
			}
		}
		for _, d := range ds {
			if d.RuleID == accountRule {
				t.Errorf("%s: %s: %s", m.Name, d.Gate, d.Message)
			}
		}
	}
	if judged < 100 {
		t.Errorf("only %d slices were judged", judged)
	}
}

// TestAccountIsExact (CP 9.13h): only the planned items settle a gate, and a
// plan of nothing needs a reason.
func TestAccountIsExact(t *testing.T) {
	plan := planOf([]string{"b.c", "a.c", "a.c"}, "nothing")
	for name, tc := range map[string]struct {
		plan gatePlan
		saw  []string
		v    verdict
		want string
	}{
		"all":            {plan, []string{"/s/a.c", "b.c"}, verdict{}, diag.StatusPass},
		"one_missing":    {plan, []string{"a.c"}, verdict{}, diag.StatusFail},
		"right_count":    {plan, []string{"a.c", "c.c"}, verdict{}, diag.StatusFail},
		"one_more":       {plan, []string{"a.c", "b.c", "c.c"}, verdict{}, diag.StatusFail},
		"finding":        {plan, []string{"a.c", "b.c"}, verdict{diags: []diag.Diagnostic{{Severity: "error"}}}, diag.StatusFail},
		"ended_badly":    {plan, []string{"a.c", "b.c"}, verdict{failed: true}, diag.StatusFail},
		"nothing_to_do":  {planOf(nil, "no C source"), nil, verdict{}, diag.StatusPass},
		"no_reason":      {planOf(nil, ""), nil, verdict{}, diag.StatusFail},
		"no_plan_at_all": {gatePlan{}, nil, verdict{}, diag.StatusFail},
	} {
		a := newAccount("L1-x", "/s", tc.plan)
		for _, f := range tc.saw {
			a.saw(a.file(f))
		}
		out := a.settle(tc.v)
		if out.Gate.Status != tc.want || (out.Gate.Account != nil) != (tc.want == diag.StatusPass || name == "finding") {
			t.Errorf("%s: %+v, want %s", name, out.Gate, tc.want)
		}
	}
	if a, b := planOf([]string{"a.c", "b.c"}, "").record(), planOf([]string{"a.c", "c.c"}, "").record(); *a == *b {
		t.Error("the record does not tell two plans of one length apart")
	}
	a := newAccount("L1-x", "/s", planOf([]string{"a.c"}, ""))
	a.saw("a.c")
	a.missed("the tool left something out")
	if out := a.settle(verdict{}); out.Gate.Status != diag.StatusFail {
		t.Errorf("a miss beside a full account: %+v", out.Gate)
	}
}

// shownWhereMade are the gates that no check of a slice has: the command that
// makes one says what it read (Shown), and RequireAccounts holds the report.
var shownWhereMade = map[string]string{
	"L0-fast-mode": "check --fast", "L4-bench": "bench", "L1-ratchet": "ratchet status", "L1-ratchet-init": "ratchet init",
	"L0-cleanroom-spec": "audit --clean-room", "L0-cleanroom-similarity": "audit --clean-room",
}

// testPass is a gate that passed and shows that it looked at one thing, and
// testPlans are the plans that such a result answers.
func testPass(gate string) diag.GateResult {
	g, _ := Shown(diag.GateResult{Name: gate}, []string{"a.c"}, []string{"a.c"}, "")
	return g
}

func testPlans(gates ...string) map[string]gatePlan {
	plans := map[string]gatePlan{}
	for _, gate := range gates {
		plans[gate] = planOf([]string{"a.c"}, "")
	}
	return plans
}

// TestEveryGateHasAPlan (CP 9.13i): a gate of the catalogue has a plan for some
// slice, is made by another command that shows what it read, or can only fail.
func TestEveryGateHasAPlan(t *testing.T) {
	planned := map[string]bool{}
	enter := func(plans map[string]gatePlan) {
		for gate := range plans {
			planned[gate] = true
		}
	}
	for _, m := range accountTiers() {
		dir := accountSlice(t, m)
		m.ExecOracle, m.NegativeProbes = &contract.ExecOracle{}, []contract.NegativeProbe{{ID: "p"}}
		for _, env := range []string{"hosted", "freestanding"} {
			m.Env = env
			enter(PlansFor(dir, m, false))
		}
		m.Mode = contract.ModeGreenfield
		enter(contractPlans(dir, m, false))
		enter(contractPlans(dir, m, true))
		m.Mode = contract.ModeBrownfield
		enter(contractPlans(dir, m, false))
		m.LegacyOracle = &contract.LegacyOracle{}
		enter(contractPlans(dir, m, false))
	}
	for _, gate := range AllGateNames() {
		has := 0
		for _, is := range []bool{planned[gate], shownWhereMade[gate] != "", onlyFails[gate]} {
			if is {
				has++
			}
		}
		if has != 1 {
			t.Errorf("%s: planned %v, made by %q, never passes %v; want one of the three", gate, planned[gate], shownWhereMade[gate], onlyFails[gate])
		}
	}
	plan := planOf([]string{"a.c"}, "")
	other := &diag.Account{Items: 5, Digest: "beef"}
	for name, tc := range map[string]struct {
		gate  diag.GateResult
		plans map[string]gatePlan
		want  bool
	}{
		"no_account":         {diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass}, nil, false},
		"new_gate":           {diag.GateResult{Name: "L1-new", Status: diag.StatusPass}, nil, false},
		"new_gate_own_word":  {diag.GateResult{Name: "L1-new", Status: diag.StatusPass, Account: other}, map[string]gatePlan{}, false},
		"only_fails":         {diag.GateResult{Name: "L4-setup", Status: diag.StatusPass}, nil, false},
		"a_part_only":        {diag.GateResult{Name: "L1-gcc", Status: statusRan}, nil, false},
		"as_planned":         {diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass, Account: plan.record()}, map[string]gatePlan{"L1-gcc": plan}, true},
		"other_account":      {diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass, Account: other}, map[string]gatePlan{"L1-gcc": plan}, false},
		"nothing_to_look_at": {diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass, Account: &diag.Account{None: "nothing to see"}}, map[string]gatePlan{"L1-gcc": plan}, false},
		"skipped":            {diag.GateResult{Name: "L1-gcc", Status: diag.StatusSkipped, Summary: "gcc is not installed"}, map[string]gatePlan{"L1-gcc": plan}, false},
		"no_status":          {diag.GateResult{Name: "L1-gcc"}, map[string]gatePlan{"L1-gcc": plan}, false},
		"idle":               {diag.GateResult{Name: "L1-gcc", Status: diag.StatusSkipped}, map[string]gatePlan{"L1-gcc": {none: "no C", idle: true}}, true},
	} {
		rep := diag.Report{Gates: []diag.GateResult{tc.gate}}
		requireAccounts(&rep, tc.plans)
		if got := rep.Gates[0].Status != diag.StatusFail && len(rep.Diagnostics) == 0; got != tc.want {
			t.Errorf("%s: accepted %v, want %v: %+v", name, got, tc.want, rep)
		}
	}
	rep := diag.Report{}
	if requireAccounts(&rep, map[string]gatePlan{"L1-gcc": plan}); len(rep.Gates) != 1 || rep.Gates[0].Status != diag.StatusFail || len(rep.Diagnostics) != 1 {
		t.Errorf("a planned gate that did not run is not missed: %+v", rep)
	}
}

// TestStoredResultNeedsItsAccount (CP 9.13h): a stored pass is reused only
// while its account is the one that today's plan asks for.
func TestStoredResultNeedsItsAccount(t *testing.T) {
	plan := planOf([]string{"a.c"}, "")
	idle := gatePlan{none: "no stamp", idle: true}
	for name, tc := range map[string]struct {
		gate diag.GateResult
		want bool
	}{
		"same_plan":    {diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass, Account: plan.record()}, true},
		"other_plan":   {diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass, Account: planOf([]string{"b.c"}, "").record()}, false},
		"no_account":   {diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass}, false},
		"stored_skip":  {diag.GateResult{Name: "L1-gcc", Status: diag.StatusSkipped}, false},
		"idle":         {diag.GateResult{Name: StampJustifiedGate, Status: diag.StatusSkipped}, true},
		"idle_passed":  {diag.GateResult{Name: StampJustifiedGate, Status: diag.StatusPass, Account: idle.record()}, false},
		"unknown_gate": {diag.GateResult{Name: "L1-new", Status: diag.StatusPass, Account: plan.record()}, false},
		"other_lane":   {diag.GateResult{Name: "L2-dos", Status: diag.StatusPass}, false},
	} {
		if got := accountsHold([]diag.GateResult{tc.gate}, map[string]gatePlan{"L1-gcc": plan, StampJustifiedGate: idle}); got != tc.want {
			t.Errorf("%s: reused %v, want %v", name, got, tc.want)
		}
	}
	// Through the cache itself: the same key, but the plan names another file.
	in := CacheInput{Tree: "t", Image: "sha256:one", Plans: map[string]gatePlan{"L1-gcc": plan}}
	c := GateCache{Dir: t.TempDir()}
	c.write(Key(in, "layer1-tools"), VerifyInvocation{Gates: []diag.GateResult{{Name: "L1-gcc", Status: diag.StatusPass, Account: plan.record()}}})
	if _, _, ok := c.invocation(in, "layer1-tools"); !ok {
		t.Error("a stored pass with the right account is not reused")
	}
	in.Plans = map[string]gatePlan{"L1-gcc": planOf([]string{"a.c", "b.c"}, "")}
	if _, _, ok := c.invocation(in, "layer1-tools"); ok {
		t.Error("a stored pass is reused although the plan now names one more file")
	}
	in.Plans = map[string]gatePlan{"L1-gcc": plan, "L1-clang": plan, "L1-tartarus-lint": plan}
	if _, _, ok := c.invocation(in, "layer1-tools"); ok {
		t.Error("a stored half is reused although it lacks L1-clang")
	}
	c.write(Key(in, "layer1"), VerifyInvocation{Gates: []diag.GateResult{{Name: "L1-tartarus-lint", Status: diag.StatusPass, Account: plan.record()}}})
	if _, _, ok := c.invocation(in, "layer1"); !ok {
		t.Error("the other half is not reused although it has all its gates")
	}
}

// TestPlanIsTheSameOnTheHostAndInTheSandbox (CP 9.13h): the host holds a stored
// result against a plan it makes itself, from the slice in its own folder and
// before the dependencies are resolved. A difference would run Layer 1 again
// on every check.
func TestPlanIsTheSameOnTheHostAndInTheSandbox(t *testing.T) {
	found, err := filepath.Glob(filepath.Join("..", "..", "core", "*", "tartarus.json"))
	if err != nil || len(found) < 32 {
		t.Fatalf("%d cores: %v", len(found), err)
	}
	several := 0
	for _, path := range found {
		dir := filepath.Dir(path)
		host, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		inside, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		// The sandbox has each dependency in a folder of its own, elsewhere.
		if host.ResolvedDeps, err = contract.ResolveDeps(dir, host); err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		move := func(from, to string) string {
			to = filepath.Join(root, to)
			if err := os.CopyFS(to, os.DirFS(from)); err != nil {
				t.Fatal(err)
			}
			return to
		}
		in := move(dir, "src")
		for _, d := range host.ResolvedDeps {
			d.Dir = move(d.Dir, "deps/"+d.Name)
			inside.ResolvedDeps = append(inside.ResolvedDeps, d)
		}
		want := PlansFor(dir, host, true)
		for gate, got := range PlansFor(in, inside, true) {
			if !reflect.DeepEqual(got, want[gate]) {
				t.Errorf("%s: %s: the sandbox plans %+v, the host %+v", host.Name, gate, got, want[gate])
			}
			if strings.HasPrefix(strings.Join(got.items, ""), "backend ") {
				several++
			}
		}
	}
	if several == 0 {
		t.Error("no core has several backends: the test proves nothing")
	}
}

// TestEveryReportNeedsAccounts (CP 9.13h): a pass without an account fails the
// report, whichever way it is made: a full check or --only (judge), a fast
// check, and a stored report.
func TestEveryReportNeedsAccounts(t *testing.T) {
	bare := diag.GateResult{Name: "L1-gcc", Status: diag.StatusPass}
	refused := func(rep diag.Report) bool {
		return rep.Status == diag.StatusFail && slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.Gate == "L1-gcc" && d.RuleID == accountRule })
	}
	for _, tier := range []string{contract.CompliancePortable, contract.ComplianceC99Strict} {
		rep := diag.Report{Status: diag.StatusPass, Gates: []diag.GateResult{bare}}
		if judge(&rep, tier, nil); !refused(rep) {
			t.Errorf("%s: judge passes it: %+v", tier, rep)
		}
	}

	m := &contract.Manifest{SchemaVersion: 2, Compliance: contract.CompliancePortable, Triage: "tartarus_core", Env: "hosted"}
	dir := accountSlice(t, m)
	half := VerifyInvocation{Gates: []diag.GateResult{bare}}
	if rep := RunVerifyFastWith(context.Background(), dir, m, VerifyInvocations{"layer1-tools": half, "layer1": half}, "").Report; !refused(rep) {
		t.Errorf("a fast check passes it: %+v", rep)
	}

	plan := planOf([]string{"a.c"}, "")
	in := CacheInput{Tree: "t", Image: "sha256:one", Plans: map[string]gatePlan{"L1-gcc": plan}}
	c := GateCache{Dir: t.TempDir()}
	c.Put(Key(in, "verify"), diag.Report{Status: diag.StatusPass, Phase: diag.PhaseVerify, Gates: []diag.GateResult{{Name: "L1-gcc", Status: diag.StatusPass, Account: plan.record()}}})
	runs := 0
	ask := func() {
		if _, err := RunVerifyCachedWith(context.Background(), c, func() (CacheInput, error) { return in, nil }, "verify",
			func(VerifyInvocations) (VerifyCacheResponse, error) {
				runs++
				return VerifyCacheResponse{Uncacheable: true}, nil
			}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if ask(); runs != 0 {
		t.Error("a stored report with today's account is not reused")
	}
	in.Plans = map[string]gatePlan{"L1-gcc": planOf([]string{"a.c", "b.c"}, "")}
	if ask(); runs != 1 {
		t.Error("a stored report is reused although the plan names one more file")
	}
}

// TestLayer1ReadsEveryTextOfTheSlice (CP 9.13h): the checks that read the
// slice's text also read a file that only another file names, and each file that
// the manifest names in a list of its own. Tier 0 allows none of the lines.
func TestLayer1ReadsEveryTextOfTheSlice(t *testing.T) {
	const bad = "/* NOLINTBEGIN */\n#include \"tartarus_u64opt.h\"\nstatic void hide(void) { __asm__ volatile (\"nop\"); }\n"
	private := []string{asmGate, "L1-no-suppress", "L1-tartarus-lint"}
	fakeTools(t, func(string) string { return answering })
	for name, tc := range map[string]struct {
		files map[string]string
		set   func(*contract.Manifest)
		want  []string
	}{
		"private_header": {map[string]string{"inc/priv.h": bad, "s.c": "#include \"s.h\"\n#include \"inc/priv.h\"\n"}, nil, private},
		"include_dir":    {map[string]string{"inc/priv.h": bad, "s.c": "#include \"priv.h\"\n"}, func(m *contract.Manifest) { m.IncludeDirs = []string{"inc"} }, private},
		"of_a_header":    {map[string]string{"a.h": bad, "b.h": "#include \"a.h\"\n", "s.c": "#include \"b.h\"\n"}, nil, private},
		"other_of_name":  {map[string]string{"a/o.h": "#include <p.h>\n", "a/p.h": "int p;\n", "p.h": bad, "s.c": "#include \"a/o.h\"\n"}, func(m *contract.Manifest) { m.IncludeDirs = []string{"."} }, private},
		"included_c":     {map[string]string{"part.c": bad, "s.c": "#include \"part.c\"\n"}, nil, private},
		"harness":        {map[string]string{"formal_s.c": bad}, func(m *contract.Manifest) { m.FormalHarnesses = []string{"formal_s.c"} }, []string{asmGate, "L1-no-suppress"}},
		"bench":          {map[string]string{"bench_s.c": bad}, func(m *contract.Manifest) { m.Benches = []string{"bench_s.c"} }, []string{asmGate, "L1-no-suppress"}},
		"spill":          {map[string]string{"fault.c": bad, "fault.h": "int f;\n"}, func(m *contract.Manifest) { m.Spill = &contract.SpillConfig{Fault: "fault.c"} }, []string{asmGate, "L1-no-suppress"}},
		"generated": {map[string]string{"gen.h": bad, "in.txt": "x"}, func(m *contract.Manifest) {
			m.Generated = []contract.GeneratedEntry{{Tool: "x", Version: "1", Inputs: []string{"in.txt"}, Outputs: []string{"gen.h"}, Command: "x"}}
		}, private},
		"macro":   {map[string]string{"p.h": bad, "s.c": "#define P \"p.h\"\n#include P\n"}, nil, []string{"L1-no-suppress"}},
		"nothing": {nil, nil, nil},
	} {
		m := &contract.Manifest{SchemaVersion: 2, Compliance: contract.CompliancePortable, Triage: "tartarus_core", Env: "hosted"}
		if tc.set != nil {
			tc.set(m)
		}
		dir := accountSlice(t, m)
		for f, text := range tc.files {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, f), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		gs, ds, _, _ := runLayer1WithReports(context.Background(), dir, m, nil)
		if got := failing(gs); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v fail, want %v: %+v", name, failing(gs), tc.want, ds)
		}
	}
}

// TestIncludesOf (CP 9.13h): an include is found in every spelling that the
// compilers read as one.
func TestIncludesOf(t *testing.T) {
	for _, src := range []string{
		"#include \"p.h\"", "  #  include\t<p.h>", "#include /* x */ \"p.h\"", "# /* x */ include \"p.h\"", "/* a\n b */ #include \"p.h\"",
		"\v#include \"p.h\"", "\ufeff#include \"p.h\"", "#include_next <p.h>", "#include ??/\n\"p.h\"", "#incl\\\nude \"p.h\"", "#include \\\r\n\"p.h\"", "int a;\r#include \"p.h\"", "%:include \"p.h\"", "??=include \"p.h\"", "#include\"p.h\" /* x */",
	} {
		if names, computed := includesOf(src + "\n"); !slices.Equal(names, []string{"p.h"}) || len(computed) != 0 {
			t.Errorf("%q: names %q, computed %q", src, names, computed)
		}
	}
	for src, want := range map[string]string{`#include "p>q.h"`: "p>q.h", `#include <p"q.h>`: `p"q.h`} {
		if names, _ := includesOf(src); !slices.Equal(names, []string{want}) {
			t.Errorf("%s: names %q", src, names)
		}
	}
	// CP 9.15: what an assembler includes by itself, .include or Open Watcom's include.
	for src, want := range map[string][]string{".include \"p.inc\"\n": {"p.inc"}, "\tnop; .include \"p.inc\" # x\n": {"p.inc"}, "\tINCLUDE p.inc\n": {"p.inc"},
		"include p.inc ; x\n\t.include \"q.inc\"\n": {"p.inc", "q.inc"}, "l1:\t.include \"p.inc\"\n": {"p.inc"},
		"\t.included \"p.inc\"\n/* .include \"p.inc\" */\nchar *s = \"a; include p.inc; .include \\\"p.inc\\\"\";\nint include;\n": nil} {
		if names, computed := includesOf(src); !slices.Equal(names, want) || len(computed) != 0 {
			t.Errorf("%q: names %q, computed %q, want %q", src, names, computed, want)
		}
	}
	for src, want := range map[string][]string{"#include P_H\n": {"P_H"}, "/* #include \"p.h\" */\n": nil, "#included \"p.h\"\nchar *s = \"#include\";\n": nil} {
		if names, computed := includesOf(src); len(names) != 0 || !slices.Equal(computed, want) {
			t.Errorf("%q: names %q, computed %q, want %q", src, names, computed, want)
		}
	}
}

// TestCleanSliceOfEveryTier (CP 9.13h): the plans ask no tier for a gate it
// does not have. A fast check of a clean slice passes, and its full report is
// reused, but not when a planned gate is missing or was skipped.
func TestCleanSliceOfEveryTier(t *testing.T) {
	fakeTools(t, func(string) string { return answering })
	for _, tier := range contract.ComplianceNames {
		m := &contract.Manifest{SchemaVersion: 2, Compliance: tier, ComplianceReason: "test", Triage: "tartarus_core", Env: "hosted"}
		if tier == contract.ComplianceGNU11Kernel {
			m.Env = "kernel"
		}
		dir := accountSlice(t, m)
		for _, f := range []string{"s.h", "s.c", "test_s.c"} { // no tier's own evidence is needed for a portable stamp
			raw, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				t.Fatal(err)
			}
			_, body, _ := strings.Cut(string(raw), "\n")
			if err := os.WriteFile(filepath.Join(dir, f), []byte("/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */\n"+body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		rep := RunVerifyFastWith(context.Background(), dir, m, nil, "").Report
		if rep.Status != diag.StatusPass {
			t.Errorf("%s: a fast check of a clean slice fails: %+v", tier, rep.Diagnostics)
		}
		full := diag.Report{Status: diag.StatusPass, Phase: diag.PhaseVerify, Gates: slices.Clone(rep.Gates)}
		if isGNUTier(tier) {
			addGNUInventory(&full, dir, m)
		}
		full.Gates = slices.DeleteFunc(full.Gates, func(g diag.GateResult) bool { return g.Name == "L0-fast-mode" })
		plans := layer1Plans(dir, m, sdkPresent(), false) // the lanes: lanes_account_test.go
		judge(&full, tier, plans)
		if !reportHolds(full.Gates, plans, tier) {
			t.Errorf("%s: an equal full report is not reused", tier)
		}
		for i, g := range full.Gates {
			plan, planned := plans[g.Name]
			if !planned {
				continue
			}
			if reportHolds(slices.Delete(slices.Clone(full.Gates), i, i+1), plans, tier) {
				t.Errorf("%s: a stored report without %s is reused", tier, g.Name)
			}
			skipped := slices.Clone(full.Gates)
			skipped[i] = diag.GateResult{Name: g.Name, Status: diag.StatusSkipped}
			if !plan.idle && Classify(g.Name, tier).Mode != ModeSkip && reportHolds(skipped, plans, tier) {
				t.Errorf("%s: a stored report that skipped %s is reused", tier, g.Name)
			}
		}
	}
}

// TestSliceOfAssemblyOnly (CP 9.13h): no analyzer starts without a file, and
// the plan says why the gate passes.
func TestSliceOfAssemblyOnly(t *testing.T) {
	fakeTools(t, func(string) string { return "exit 3" })
	m := &contract.Manifest{SchemaVersion: 2, Compliance: contract.CompliancePortable, Triage: "tartarus_core", Env: "hosted"}
	dir := accountSlice(t, m)
	m.Sources = []string{"s.x86_64.S"}
	gs, _, _, _ := runLayer1WithReports(context.Background(), dir, m, onlyGate("L1-clang-tidy"))
	more, _, _, _ := runLayer1WithReports(context.Background(), dir, m, onlyGate("L1-cppcheck-misra"))
	for _, g := range append(gs, more...) {
		if g.Status != diag.StatusPass || g.Account == nil || g.Account.None == "" {
			t.Errorf("%+v", g)
		}
	}
	m.Sources, m.SourceWhen = []string{"s.c", "s.x86_64.S"}, map[string]map[string]string{"s.c": {"asm_arch": "dos16|dos32"}}
	for _, run := range cppcheckRuns(dir, m, []string{filepath.Join(dir, "s.c")}) {
		if len(run.files) == 0 {
			t.Errorf("Cppcheck runs %q without a file", run.label)
		}
	}
}

// TestStaticCheckNeedsALane (CP 9.13h): a static check that no lane of the
// slice compiles says nothing, and so does not pass. One that waits for the
// Windows SDK is not eligible here, which is no fault of the slice.
func TestStaticCheckNeedsALane(t *testing.T) {
	fakeTools(t, func(string) string { return answering })
	for name, want := range map[string]bool{"no-such-lane": false, lanes.LaneX8664GCC: true, lanes.LaneWinLLP64ClangCL: true} {
		m := &contract.Manifest{SchemaVersion: 2, Compliance: contract.CompliancePortable, Triage: "tartarus_core", Env: "hosted",
			StaticChecks: []contract.StaticCheck{{Expr: "1 == 1", Why: "w", When: map[string]string{"name": name}}}}
		gs, ds, _, _ := runLayer1WithReports(context.Background(), accountSlice(t, m), m, nil)
		if got := !slices.Contains(failing(gs), "L1-tartarus-lint"); got != want {
			t.Errorf("%s: passes %v, want %v: %+v", name, got, want, ds)
		}
	}
}

// TestAsmOnlyTexts (CP 9.15): a file that only assembly includes, directly or
// through another, is searched as assembly. One that a C text includes too is
// not, and neither is a header.
func TestAsmOnlyTexts(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"s.h": "", "s.c": "#include \"s.h\"\n#include \"both.inc\"\n", "both.inc": "", "deep.inc": "", "regs.h": "",
		"s.x86_64.S": "#include \"s.h\"\n#include \"both.inc\"\n#include \"macros.inc\"\n", "macros.inc": "\t.include \"deep.inc\"\n#include \"regs.h\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	m := &contract.Manifest{SchemaVersion: 2, Header: "s.h", Sources: []string{"s.c", "s.x86_64.S"}}
	all, asm := hiddenTextFiles(dir, m), asmOnlyTexts(dir, m)
	slices.Sort(all)
	slices.Sort(asm)
	if !slices.Equal(all, []string{"both.inc", "deep.inc", "macros.inc", "regs.h", "s.c", "s.h", "s.x86_64.S"}) || !slices.Equal(asm, []string{"deep.inc", "macros.inc"}) {
		t.Errorf("texts %q, of assembly alone %q", all, asm)
	}
}

// TestLayer1PlansEveryKindOfFile (CP 9.13h): what each gate has to read, by
// kind of file, written out by hand. A kind that the plan and the gate both
// forget would leave no gap in any account.
func TestLayer1PlansEveryKindOfFile(t *testing.T) {
	m := &contract.Manifest{SchemaVersion: 2, Compliance: contract.CompliancePortable, Triage: "tartarus_core", Env: "hosted", Header: "s.h",
		Sources: []string{"s.c", "sub/t.c", "s.x86_64.S"}, Tests: []string{"test_s.c"}, FormalModels: []string{"model.c"},
		FormalHarnesses: []string{"formal.c"}, Benches: []string{"bench.c"}, StaticChecks: []contract.StaticCheck{{Expr: "1", Why: "w"}},
		BenchOracle: &contract.BenchOracle{Sources: []string{"oracle.c"}}, LegacyOracle: &contract.LegacyOracle{Sources: []string{"legacy/old.c"}},
		NegativeProbes: []contract.NegativeProbe{{File: "probe.c"}}}
	compiled := []string{"model.c", "s.c", "sub/t.c", "test_s.c"}
	named := []string{"bench.c", "formal.c", "s.h", "s.x86_64.S"}
	want := map[string][]string{
		"L1-gcc": compiled, "L1-clang": compiled, "L1-c23-forward": compiled, "L1-tartarus-lint": append(slices.Clone(compiled), "formal.c"),
		"L1-clang-tidy": {"s.c", "sub/t.c"}, "L1-cppcheck-misra": {"formal.c", "s.c", "sub/t.c"},
		"L1-no-suppress": slices.Concat(compiled, named),
		asmGate:          slices.Concat(compiled, named),
	}
	plans := layer1Plans(t.TempDir(), m, false, false)
	for gate, files := range want {
		got := slices.DeleteFunc(slices.Clone(plans[gate].items), func(item string) bool {
			return strings.HasPrefix(item, "text:") || strings.HasPrefix(item, hiddenItem) || strings.HasPrefix(item, "static_checks:")
		})
		if slices.Sort(files); !slices.Equal(got, files) {
			t.Errorf("%s plans %v, want %v", gate, got, files)
		}
	}
	lint := strings.Join(plans["L1-tartarus-lint"].items, " ")
	for _, item := range []string{"text:bench.c", "text:formal.c", "text:s.h", "static_checks:x86_64-gcc", "static_checks:x86_64-clang"} {
		if !strings.Contains(lint, item) {
			t.Errorf("the lint plans no %s: %s", item, lint)
		}
	}
	// CP 9.15: hidden characters are searched for in every text, whoever compiles it.
	var searched []string
	for _, item := range plans["L1-tartarus-lint"].items {
		if f, ok := strings.CutPrefix(item, hiddenItem); ok {
			searched = append(searched, f)
		}
	}
	texts := slices.Concat(compiled, named, []string{"oracle.c", "legacy/old.c", "probe.c"})
	if slices.Sort(texts); !slices.Equal(searched, texts) {
		t.Errorf("the lint plans to search %v for hidden characters, want %v", searched, texts)
	}
	quarantine := &contract.Manifest{SchemaVersion: 2, Triage: "foreign_quarantine", ForeignDialect: "gnu11", Header: "s.h", Sources: []string{"s.c", "s.x86_64.S"}, Tests: []string{"test_s.c"}}
	if got := layer1Plans(t.TempDir(), quarantine, false, false)["L1-quarantine-shell"].items; !slices.Equal(got, []string{hiddenItem + "s.c", hiddenItem + "s.h", hiddenItem + "s.x86_64.S", hiddenItem + "test_s.c", "s.c", "test_s.c"}) {
		t.Errorf("the quarantine shell plans %v", got)
	}
}

// TestHarnessFindings (CP 9.13l): a finding in a proof harness counts unless its
// rule is one that a harness need not keep, and what the run says of the slice's
// own files is left to their run. What a text may hold is asked of every file.
func TestHarnessFindings(t *testing.T) {
	dir, _ := writeFiles(t, map[string]string{"s.h": "", "s.c": "#include \"s.h\"\n", "formal.c": "#include \"s.h\"\n#include \"help.h\"\n", "help.h": "", "test_s.c": ""})
	m := &contract.Manifest{SchemaVersion: 2, Header: "s.h", Sources: []string{"s.c"}, Tests: []string{"test_s.c"}, FormalHarnesses: []string{"formal.c"}}
	var kept []string
	for _, d := range ofProofs(dir, m, []diag.Diagnostic{
		{RuleID: "T-MISRA-14.4", File: "formal.c"}, {RuleID: "T-MISRA-8.9", File: "formal.c"}, {RuleID: "T-MISRA-14.4", File: "help.h"},
		{RuleID: "T-MISRA-14.4", File: "s.h"}, {RuleID: "T-MISRA-14.4", File: "s.c"}, {RuleID: "T-CPPCHECK-uninitvar", File: "formal.c"}, {RuleID: "T-CPPCHECK-ERROR"},
		{RuleID: "T-L1-UNICODE-BIDI", File: "computed.h"}, {RuleID: "T-L1-TEXT-UTF8", File: "computed.h"}, {RuleID: "T-L1-TEXT-ASCII", File: "computed.h"},
	}) {
		kept = append(kept, d.RuleID+" "+d.File)
	}
	if want := []string{"T-MISRA-14.4 formal.c", "T-MISRA-14.4 help.h", "T-CPPCHECK-ERROR ",
		"T-L1-UNICODE-BIDI computed.h", "T-L1-TEXT-UTF8 computed.h", "T-L1-TEXT-ASCII computed.h"}; !slices.Equal(kept, want) {
		t.Errorf("kept %q, want %q", kept, want)
	}
}

// TestAnalyzerRecordsAreRead (CP 9.13h): a file counts only with a record that
// says something: the MISRA addon's summary, or one timed clang-tidy check.
func TestAnalyzerRecordsAreRead(t *testing.T) {
	dir, _ := writeFiles(t, map[string]string{"files.txt": "a.a1::a.c\nb.a1::b.c\nc.a1::c.c\n", "a.a1.ctu-info": "{}\n", "b.a1.ctu-info": ""})
	if got, err := cppcheckAnalyzed(dir); err != nil || !slices.Equal(got, []string{"a.c"}) {
		t.Errorf("cppcheck: %v %v", got, err)
	}
	dir, _ = writeFiles(t, map[string]string{"1.json": `{"file":"a.c","profile":{"time.clang-tidy.x.wall":1.0}}`, "2.json": `{"file":"b.c","profile":{}}`, "3.json": `{"profile":{"time.clang-tidy.x.wall":1.0}}`})
	if got, err := tidyProfiled(dir); err != nil || !slices.Equal(got, []string{"a.c"}) {
		t.Errorf("clang-tidy: %v %v", got, err)
	}
}

// TestLayer1ToolThatAnswersAndFails (CP 9.13h): a whole answer does not help a
// tool that is then killed, ends with an error code or, a compiler, says
// something that nobody knows.
func TestLayer1ToolThatAnswersAndFails(t *testing.T) {
	for name, after := range map[string]string{"killed": "kill -KILL $$", "exit 3": "exit 3"} {
		for tier, m := range accountTiers() {
			t.Run(name+"/"+tier, func(t *testing.T) {
				fakeTools(t, func(string) string { return answering + after })
				gs, _, _, _ := runLayer1WithReports(context.Background(), accountSlice(t, m), m, nil)
				for _, g := range gs {
					if g.Name != "L1-no-suppress" && g.Name != asmGate && g.Status == diag.StatusPass {
						t.Errorf("%s passes", g.Name)
					}
				}
			})
		}
	}
	m := accountTiers()["portable"]
	fakeTools(t, func(tool string) string {
		if slices.Contains([]string{"clang-tidy-20", "cppcheck", "tartarus-lint", "tartarus-core"}, tool) {
			return answering
		}
		return "echo hm"
	})
	_, ds, _, _ := runLayer1WithReports(context.Background(), accountSlice(t, m), m, nil)
	if !slices.ContainsFunc(ds, func(d diag.Diagnostic) bool {
		return d.Gate == "L1-tartarus-lint" && d.RuleID == staticCheckRule && strings.Contains(d.Message, "said: hm")
	}) {
		t.Errorf("a static check is accepted from a compiler that says something: %+v", ds)
	}
}

// TestPlansForNeedsTheSDK (CP 9.13h): with the Windows SDK there is one more
// lane for the static checks, on the host as in the sandbox.
func TestPlansForNeedsTheSDK(t *testing.T) {
	m := accountTiers()["portable"]
	dir := accountSlice(t, m)
	with, without := PlansFor(dir, m, true)["L1-tartarus-lint"].items, PlansFor(dir, m, false)["L1-tartarus-lint"].items
	if want := "static_checks:" + lanes.LaneWinLLP64ClangCL; !slices.Contains(with, want) || slices.Contains(without, want) {
		t.Errorf("with the SDK %v, without %v", with, without)
	}
}
