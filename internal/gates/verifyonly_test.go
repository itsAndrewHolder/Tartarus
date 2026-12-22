package gates

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestVerifyPart (CP 9.13b): the gates L4-size and L4-diff-exec are built
// from. No Layer 1 and no proof is among them, and every Layer 4 gate that
// measures a binary, or records a trace, is.
func TestVerifyPart(t *testing.T) {
	m := &contract.Manifest{Compliance: contract.CompliancePortable}
	size, diff := verifyPartFor(sizeGate, m), verifyPartFor("L4-diff-exec", m)
	for name, p := range map[string]*verifyPart{"L4-size": size, "L4-diff-exec": diff} {
		for _, i := range []int{cacheLayer2, cacheLayer3, cacheLayer3SPARC64, cacheLayer4} {
			if !p.wants(i) {
				t.Errorf("%s must run %s", name, verifyInvocationNames[i])
			}
		}
		for _, i := range []int{cacheCoreLock, cacheExecOracle, cacheLayer1, cacheLayer5} {
			if p.wants(i) {
				t.Errorf("%s must not run %s", name, verifyInvocationNames[i])
			}
		}
	}
	if !diff.wants(cacheLayer3Kernel) || size.wants(cacheLayer3Kernel) {
		t.Error("L3-kernel records a trace and no size")
	}
	pick := func(p *verifyPart) []string {
		var out []string
		for _, g := range AllGateNames() {
			if strings.HasPrefix(g, "L4-") && p.layer4.wants(g) {
				out = append(out, g)
			}
		}
		slices.Sort(out)
		return out
	}
	if got := pick(size); !slices.Equal(got, []string{"L4-clang-O2", "L4-gcc-O2", "L4-musl", "L4-win-llp64"}) {
		t.Errorf("L4-size runs %v", got)
	}
	if got := pick(diff); !slices.Equal(got, []string{"L4-clang-O2", "L4-gcc-O2"}) {
		t.Errorf("L4-diff-exec runs %v", got)
	}
	// A probe built with a measured gate's profile adds a size row of its own.
	m.NegativeProbes = []contract.NegativeProbe{{ID: "x", File: "x.c", Gate: "L4-ubsan"}}
	if verifyPartFor(sizeGate, m).layer4.wants(NegProbeGate) {
		t.Error("L4-size runs a probe that is not measured")
	}
	m.NegativeProbes[0].Gate = "L4-gcc-O2"
	if !verifyPartFor(sizeGate, m).layer4.wants(NegProbeGate) {
		t.Error("L4-size drops the row of a probe on a measured gate")
	}
	var full *verifyPart
	if !full.wants(cacheLayer1) || !gateFilter(nil).wants("L4-tsan") {
		t.Error("a full verify runs everything")
	}
}

// TestVerifyOnlyRunsItsGate (CP 9.13b): with stand-ins on PATH that log their
// name and fail, `--only <gate>` starts the gate's own tools and no others.
func TestVerifyOnlyRunsItsGate(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	tools := t.TempDir()
	for _, n := range []string{
		"gcc", "g++", "clang-20", "clang++-20", "clang-tidy-20", "clang-tidy", "cppcheck", "tartarus-lint",
		"musl-gcc", "x86_64-w64-mingw32-gcc", "clang-cl-20", "clang-cl", "wcl", "wcc", "wcl386", "wcc386", "owcc",
		"sparc-linux-gnu-gcc", "sparc64-linux-gnu-gcc", "sparc-gaisler-elf-gcc", "goto-cc", "cbmc",
		"qemu-sparc32plus", "qemu-sparc64", "qemu-system-sparc", "gcov", "gcov-14", "llvm-cov-20", "objdump",
	} {
		if err := os.WriteFile(filepath.Join(tools, n), []byte("#!/bin/sh\necho "+n+" \"$@\" >>'"+log+"'\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", tools)

	slice := func(env string) (string, *contract.Manifest) {
		dir := t.TempDir()
		for name, body := range map[string]string{
			"p.h": "#ifndef P_H\n#define P_H\nint p(void);\n#endif\n", "p.c": "#include \"p.h\"\nint p(void)\n{\n    return 0;\n}\n",
			"test_p.c": "#include \"p.h\"\nint main(void)\n{\n    return p();\n}\n",
			"tartarus.json": `{"schema_version": 2, "name": "p", "mode": "greenfield", "triage": "tartarus_core", "purpose": "fixture slice",
 "env": "` + env + `", "concurrency": "pure", "memory": "static", "compliance": "portable", "header": "p.h", "sources": ["p.c"],
 "tests": ["test_p.c"], "unverified_boundary": "none", "max_retries": 3, "max_amendments": 5}`,
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		return dir, m
	}
	run := func(env, gate string) (diag.Report, []string) {
		dir, m := slice(env)
		_ = os.Remove(log)
		rep := RunVerifyOnly(context.Background(), dir, m, gate)
		raw, err := os.ReadFile(log)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		var ran []string
		for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if n, args, _ := strings.Cut(l, " "); n != "" && !strings.Contains(args, "print-resource-dir") && !strings.Contains(args, "--version") {
				ran = append(ran, n)
			}
		}
		slices.Sort(ran)
		return rep, slices.Compact(ran)
	}
	for _, c := range []struct {
		gate string
		want []string
	}{
		{"L1-gcc", []string{"gcc"}},
		{"L1-clang", []string{"clang-20"}},
		{"L1-cppcheck-misra", []string{"cppcheck"}},
		{"L1-tartarus-lint", []string{"tartarus-lint"}},
		{"L1-no-suppress", nil},
		{"L1-quarantine-shell", nil},
		{"L4-gcc-O2", []string{"gcc"}},
		{"L4-tsan", nil},
	} {
		rep, ran := run("freestanding", c.gate)
		t.Logf("%s: %v", c.gate, ran)
		if !slices.Equal(ran, c.want) {
			t.Errorf("--only %s started %v, want %v", c.gate, ran, c.want)
		}
		if len(rep.Gates) != 1 || rep.Gates[0].Name != c.gate {
			t.Errorf("--only %s reports %+v", c.gate, rep.Gates)
		}
	}
	for _, gate := range []string{sizeGate, "L4-diff-exec"} {
		_, ran := run("freestanding", gate)
		t.Logf("%s: %v", gate, ran)
		for _, no := range []string{"cppcheck", "clang-tidy-20", "clang-tidy", "tartarus-lint", "goto-cc", "cbmc"} {
			if slices.Contains(ran, no) {
				t.Errorf("--only %s started %s", gate, no)
			}
		}
		for _, yes := range []string{"gcc", "clang-20"} {
			if !slices.Contains(ran, yes) {
				t.Errorf("--only %s did not start %s: %v", gate, yes, ran)
			}
		}
	}
	// The SPARC lane the slice does not have starts nothing and says so.
	for env, gate := range map[string]string{"freestanding": "L3-sparc-user", "hosted": "L3-sparc-leon3"} {
		rep, ran := run(env, gate)
		if len(ran) != 0 || len(rep.Gates) != 1 || rep.Gates[0].Status != diag.StatusSkipped ||
			rep.Gates[0].Summary != gateNotForSliceReason {
			t.Errorf("%s slice, --only %s: started %v, report %+v", env, gate, ran, rep.Gates)
		}
	}
	for env, gate := range map[string]string{"freestanding": "L3-sparc-leon3", "hosted": "L3-sparc-user"} {
		if rep, ran := run(env, gate); len(rep.Gates) != 1 || rep.Gates[0].Name != gate || rep.Gates[0].Status != diag.StatusFail {
			t.Errorf("%s slice, --only %s: started %v, report %+v", env, gate, ran, rep.Gates)
		}
	}
}

// TestTierSkipKeepsItsGate (CP 9.13b): the full verify names the 32-bit SPARC
// lane it skips for a tier as it always did, for each env.
func TestTierSkipKeepsItsGate(t *testing.T) {
	for env, want := range map[string]string{"kernel": "L3-sparc-leon3", "freestanding": "L3-sparc-leon3", "hosted": "L3-sparc-user"} {
		v := invokeLayer3(context.Background(), invocationArgs{m: &contract.Manifest{Env: env}, compliance: contract.ComplianceGNU11Kernel}, nil)
		if len(v.Gates) != 1 || v.Gates[0].Name != want || v.Gates[0].Status != diag.StatusSkipped {
			t.Errorf("env %s: %+v, want %s skipped", env, v.Gates, want)
		}
	}
}
