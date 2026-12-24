package gates

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gen"
)

// CP 7.19: the L4-spill verdict on hand-made runs.
func TestJudgeSpillRun(t *testing.T) {
	base := []string{"T_DIFF:a=1", "T_DIFF:b=2", "T_DIFF:done=1", "T_DIFF:check=1"}
	run := func(name string, permanent bool, exit int, paging string, lines ...string) spillRun {
		return spillRun{Name: name, Permanent: permanent, Exit: exit, Paging: paging, Lines: lines}
	}
	cases := []struct {
		name string
		r    spillRun
		want string // "" = pass, else a substring of the message
	}{
		{"equal", run("the minimum-cache run", false, 0, "SPILL_ALLOWED", base...), ""},
		{"changed line", run("the minimum-cache run", false, 0, "SPILL_ALLOWED", "T_DIFF:a=1", "T_DIFF:b=3", "T_DIFF:done=1", "T_DIFF:check=1"),
			"at T_DIFF line 2: all-resident `T_DIFF:b=2`, the minimum-cache run `T_DIFF:b=3`."},
		{"short", run("the minimum-cache run", false, 0, "SPILL_ALLOWED", "T_DIFF:a=1"), "at T_DIFF line 2: all-resident `T_DIFF:b=2`, the minimum-cache run (end of trace)."},
		{"crash after divergence", run("the minimum-cache run", false, 132, "SPILL_ALLOWED", "T_DIFF:a=1", "T_DIFF:b=9"), "at T_DIFF line 2"},
		{"crash on equal trace", run("the transient read-fail run", false, 1, "SPILL_ALLOWED", base...), "matches the all-resident trace. It then exited 1"},
		{"permanent ok", run("the permanent write-fail run", true, 0, "DEGRADED_RESIDENT_ONLY", "T_DIFF:a=1", "T_DIFF:fault=5", "T_DIFF:check=1"), ""},
		{"permanent no fault", run("the permanent write-fail run", true, 0, "DEGRADED_RESIDENT_ONLY", base...), "never returned T_PAGE_BACKEND_FAULT (no T_DIFF:fault=5 line)"},
		{"permanent bad prefix", run("the permanent write-fail run", true, 0, "DEGRADED_RESIDENT_ONLY", "T_DIFF:a=7", "T_DIFF:fault=5", "T_DIFF:check=1"),
			"before its fault, at T_DIFF line 1"},
		{"permanent inconsistent", run("the permanent write-fail run", true, 1, "DEGRADED_RESIDENT_ONLY", "T_DIFF:a=1", "T_DIFF:fault=5", "T_DIFF:check=0"),
			"left the container inconsistent"},
		{"permanent not degraded", run("the permanent write-fail run", true, 0, "SPILL_ALLOWED", "T_DIFF:fault=5", "T_DIFF:check=1"), `paging state "SPILL_ALLOWED"`},
	}
	for _, c := range cases {
		rule, msg := judgeSpillRun(base, c.r)
		if c.want == "" {
			if rule != "" {
				t.Errorf("%s: want pass, got %s: %s", c.name, rule, msg)
			}
			continue
		}
		if rule != spillRuleDiverge || !strings.Contains(msg, c.want) {
			t.Errorf("%s: got %q %q, want %s containing %q", c.name, rule, msg, spillRuleDiverge, c.want)
		}
	}
}

// CP 9.9: a ThreadSanitizer thread run passes only without a finding, with
// the model check as its last line, and with the fault outcome its plan asks
// for.
func TestJudgeSpillThreadRun(t *testing.T) {
	run := func(permanent bool, exit int, paging, output string, lines ...string) spillRun {
		return spillRun{Name: "the thread run", Permanent: permanent, Exit: exit, Paging: paging, Output: output, Lines: lines}
	}
	cases := []struct {
		name string
		r    spillRun
		want string
	}{
		{"done", run(false, 0, "SPILL_ALLOWED", "", "T_DIFF:done=1", "T_DIFF:check=1"), ""},
		{"stress then done", run(false, 0, "SPILL_ALLOWED", "", "T_DIFF:shared_records=4096", "T_DIFF:done=1", "T_DIFF:check=1"), ""},
		{"tsan report", run(false, 0, "SPILL_ALLOWED", "WARNING: ThreadSanitizer: data race", "T_DIFF:done=1", "T_DIFF:check=1"), "ThreadSanitizer finding"},
		{"model mismatch", run(false, 1, "SPILL_ALLOWED", "", "T_DIFF:done=1", "T_DIFF:check=0"), "sequential model"},
		{"crash", run(false, 132, "SPILL_ALLOWED", "", "T_DIFF:done=1"), "sequential model"},
		{"transient gave up", run(false, 0, "DEGRADED_RESIDENT_ONLY", "", "T_DIFF:fault=5", "T_DIFF:check=1"), "no T_DIFF:done=1"},
		{"worker error", run(false, 0, "SPILL_ALLOWED", "", "T_DIFF:error=100", "T_DIFF:check=1"), "no T_DIFF:done=1"},
		{"permanent ok", run(true, 0, "DEGRADED_RESIDENT_ONLY", "", "T_DIFF:fault=5", "T_DIFF:check=1"), ""},
		{"permanent never faulted", run(true, 0, "SPILL_ALLOWED", "", "T_DIFF:done=1", "T_DIFF:check=1"), "never returned T_PAGE_BACKEND_FAULT"},
		{"permanent not degraded", run(true, 0, "SPILL_ALLOWED", "", "T_DIFF:fault=5", "T_DIFF:check=1"), `paging state "SPILL_ALLOWED"`},
	}
	for _, c := range cases {
		rule, msg := judgeSpillThreadRun(c.r)
		if c.want == "" {
			if rule != "" {
				t.Errorf("%s: want pass, got %s: %s", c.name, rule, msg)
			}
			continue
		}
		if rule != spillRuleDiverge || !strings.Contains(msg, c.want) {
			t.Errorf("%s: got %q %q, want %s containing %q", c.name, rule, msg, spillRuleDiverge, c.want)
		}
	}
}

// CP 7.19a: every paged container kind (pool, vec, map, sb) without a
// workload fails; the committed t_map and t_sb declare theirs.
func TestSpillApplies(t *testing.T) {
	gen := func(kind string) []contract.GeneratedEntry {
		return []contract.GeneratedEntry{{Command: "tartarus gen container --kind " + kind + " --type t_u32 --name x --resident-cap 2 --codec none --out ."}}
	}
	cases := []struct {
		name   string
		m      contract.Manifest
		ok     bool
		status string
		want   string
	}{
		{"fixed", contract.Manifest{Memory: "no_alloc"}, false, diag.StatusSkipped, "no page space can spill"},
		{"paged plain", contract.Manifest{Memory: contract.MemoryPaged}, false, diag.StatusSkipped, "no paged container"},
		{"map without workload", contract.Manifest{Memory: contract.MemoryPaged, Generated: append(gen("map"), gen("map")...)}, false, diag.StatusFail, "no spill workload"},
		{"sb without workload", contract.Manifest{Memory: contract.MemoryPaged, Generated: gen("sb")}, false, diag.StatusFail, "no spill workload"},
		{"pool without workload", contract.Manifest{Memory: contract.MemoryPaged, Generated: gen("pool")}, false, diag.StatusFail, "no spill workload"},
		{"list without workload", contract.Manifest{Memory: contract.MemoryPaged, Generated: gen("list")}, false, diag.StatusFail, "no spill workload"},
		{"stub only", contract.Manifest{Memory: contract.MemoryPaged, Generated: gen("stub")}, false, diag.StatusSkipped, "no paged container"},
		{"vec with workload", contract.Manifest{Memory: contract.MemoryPaged, Generated: gen("vec"), Spill: &contract.SpillConfig{Workload: "spill_x.c"}}, true, "", ""},
		{"quarantine", contract.Manifest{Memory: contract.MemoryPaged, Triage: "foreign_quarantine"}, false, diag.StatusSkipped, "foreign_quarantine"},
	}
	for _, c := range cases {
		out, ok := spillApplies(&c.m)
		if ok != c.ok {
			t.Errorf("%s: ok = %v, want %v", c.name, ok, c.ok)
			continue
		}
		if ok {
			continue
		}
		if out.Gate.Name != spillGate || out.Gate.Status != c.status || !strings.Contains(out.Gate.Summary, c.want) {
			t.Errorf("%s: gate %+v, want %s containing %q", c.name, out.Gate, c.status, c.want)
		}
		if c.status == diag.StatusFail && (len(out.Diags) != 1 || out.Diags[0].RuleID != spillRuleNoLoad) {
			t.Errorf("%s: diags %+v, want one %s", c.name, out.Diags, spillRuleNoLoad)
		}
	}
	for _, s := range []string{"t_map", "t_sb"} {
		m, err := contract.LoadManifest(filepath.Join(f64Repo, "core", s))
		if err != nil {
			t.Fatal(err)
		}
		if out, ok := spillApplies(m); !ok {
			t.Errorf("%s: %+v, want its workload to run", s, out.Gate)
		}
	}
}

// spillHostManifest loads a slice with its deps and spill deps resolved, as
// the runner sees it.
func spillHostManifest(t *testing.T, dir string) *contract.Manifest {
	t.Helper()
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.ResolvedDeps, err = contract.ResolveDeps(dir, m); err != nil {
		t.Fatal(err)
	}
	if m.SpillDeps, err = contract.ResolveSpillDeps(dir, m); err != nil {
		t.Fatal(err)
	}
	return m
}

func requireSpillHost(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"gcc", "objcopy"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s on this host: L4-spill is checked in the image (E2E)", tool)
		}
	}
	repo, err := filepath.Abs(f64Repo)
	if err != nil {
		t.Fatal(err)
	}
	// The image's include directory also holds t_rtmath (docker/Dockerfile).
	inc := filepath.Join(t.TempDir(), "include")
	if err := os.CopyFS(inc, os.DirFS(filepath.Join(repo, "include"))); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"t_rtmath.c", "t_rtmath_f64.c", "t_rtmath.h"} {
		b, err := os.ReadFile(filepath.Join(repo, "core", "t_rtmath", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(inc, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TARTARUS_INCLUDE_DIR", inc)
	t.Setenv("TARTARUS_ARCH_DIR", filepath.Join(repo, "arch"))
}

// CP 7.19 and 7.19a: the committed pool, vec, map and sb workloads pass
// the whole matrix on the host's gcc, and the negative fixture's mutated
// eviction diverges.
func TestRunSpillHost(t *testing.T) {
	requireSpillHost(t)
	for _, s := range []string{"t_pool", "t_vec", "t_map", "t_sb", "t_list"} {
		t.Run(s, func(t *testing.T) {
			dir, err := filepath.Abs(filepath.Join(f64Repo, "core", s))
			if err != nil {
				t.Fatal(err)
			}
			m := spillHostManifest(t, dir)
			// CP 9.9: a concurrent slice also gets the TSan thread runs,
			// which need the image's clang; without it the host checks the
			// sequential runs only.
			threads := m.Concurrency == "concurrent"
			if cc := driverForCompliance("clang", m.EffectiveCompliance()); threads {
				if _, err := exec.LookPath(cc); err != nil {
					t.Logf("no %s on this host: the TSan thread runs are checked in the image (E2E)", cc)
					m.Concurrency, threads = "single", false
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			out := RunSpill(ctx, dir, t.TempDir(), m)
			if out.Gate.Status != statusRan || len(out.seen) == 0 || len(out.lost) != 0 {
				t.Fatalf("%s: %+v\n%+v, seen %v, lost %v", s, out.Gate, out.Diags, out.seen, out.lost)
			}
			if !strings.HasPrefix(out.Gate.Summary, "11 runs match the all-resident trace") {
				t.Errorf("summary %q", out.Gate.Summary)
			}
			if threads && !strings.Contains(out.Gate.Summary, "12 TSan thread runs") {
				t.Errorf("summary %q lacks the TSan thread runs", out.Gate.Summary)
			}
		})
	}
	t.Run("40_spill_divergence", func(t *testing.T) {
		tmp := t.TempDir()
		dir := filepath.Join(tmp, "testdata", "negative", "40_spill_divergence")
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(f64Repo, "testdata", "negative", "40_spill_divergence"))); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"t_u64", "t_f64", "t_os", "t_page", "t_atomic", "t_page_policy", "t_spill"} {
			if err := os.CopyFS(filepath.Join(tmp, "core", s), os.DirFS(filepath.Join(f64Repo, "core", s))); err != nil {
				t.Fatal(err)
			}
		}
		m := spillHostManifest(t, dir)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		out := RunSpill(ctx, dir, t.TempDir(), m)
		if out.Gate.Status != diag.StatusFail || len(out.Diags) == 0 || out.Diags[0].RuleID != spillRuleDiverge ||
			!strings.HasPrefix(out.Diags[0].Message, "the minimum-cache run diverges from the all-resident run at T_DIFF line ") {
			t.Fatalf("want %s on the minimum-cache run first: %+v\n%+v", spillRuleDiverge, out.Gate, out.Diags)
		}
	})
}

// CP 7.19: doc-spill builds its probe from the embedded core slices and
// round-trips one page through an anonymous temporary file.
func TestDoctorSpillHost(t *testing.T) {
	requireSpillHost(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rep := diag.Report{Status: diag.StatusPass}
	g := runDoctorSpill(ctx, t.TempDir(), &rep)
	if g.Name != spillDoctorGate || g.Status != diag.StatusPass || rep.Status != diag.StatusPass {
		t.Fatalf("%+v\n%+v", g, rep.Diagnostics)
	}
	if !strings.Contains(g.Summary, "probe state SPILL_ALLOWED") {
		t.Errorf("summary %q", g.Summary)
	}
}

// TestSpillPagedKindsCoverGenerator ties the hand-kept spillPagedKinds list
// to the generator's registry (CP 7.19a adversarial review): every container
// kind the generator can emit pages through t_page, so a kind added to the
// registry without a row here would let a paged slice skip L4-spill. Only the
// stub kind, which emits no container, is exempt.
func TestSpillPagedKindsCoverGenerator(t *testing.T) {
	for _, kind := range gen.DefaultRegistry.Kinds() {
		if kind == "stub" {
			continue
		}
		if !slices.Contains(spillPagedKinds, kind) {
			t.Errorf("generator kind %q is missing from spillPagedKinds: add it, with a spill workload rule", kind)
		}
	}
}
