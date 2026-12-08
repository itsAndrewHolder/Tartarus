package gates

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

func sandboxImageForAdoptTest(t *testing.T) (string, bool) {
	t.Helper()
	if env := strings.TrimSpace(os.Getenv("TARTARUS_IMAGE")); env != "" {
		return env, true
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "image", "inspect", "tartarus:dev").Run(); err == nil {
		return "tartarus:dev", true
	}
	return "", false
}

// TestAdoptCpp17Consumer verifies CP 4.9 step 6 (U3): for a C slice, the
// export-generated <slice>.hpp carries its own extern "C" guards and compiles
// cleanly as C++17 when included directly (NOT wrapped in extern "C") using
// g++ -std=c++17 -fsyntax-only inside the sandbox (never on the host).
func TestAdoptCpp17Consumer(t *testing.T) {
	t.Run("hpp", func(t *testing.T) {
		img, hasSandbox := sandboxImageForAdoptTest(t)
		if !hasSandbox {
			t.Skip("requires a Tartarus image to open-code the exported assertions")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		sliceDir := filepath.Join("..", "..", "core", "t_rtmath")
		outDir := t.TempDir()

		// Export with Verify: false so host compilers are never invoked;
		// every C export writes <slice>.hpp alongside <slice>.h and <slice>.c (CP 5.11).
		res, err := export.Export(export.Options{
			SliceDir: sliceDir,
			OutDir:   outDir,
			Version:  "0.4.0-test",
			Modular:  false,
			Verify:   false,
			InlineScan: func() ([]export.InlineFunc, error) {
				return export.SandboxInlineScan(ctx, img, sliceDir, nil, nil)
			},
			OpenCode: func() (opencode.Overlay, error) {
				return export.SandboxAssertionOverlay(ctx, img, sliceDir, nil, nil)
			},
		})
		if err != nil {
			t.Fatalf("export.Export failed: %v", err)
		}
		hppName := "t_rtmath.hpp"
		foundHpp := false
		for _, f := range res.Files {
			if f == hppName {
				foundHpp = true
				break
			}
		}
		if !foundHpp {
			t.Fatalf("expected %s in exported files, got %v", hppName, res.Files)
		}
		hppBytes, err := os.ReadFile(filepath.Join(outDir, hppName))
		if err != nil {
			t.Fatalf("read %s: %v", hppName, err)
		}
		hppText := string(hppBytes)
		for _, want := range []string{"#ifndef ", `extern "C" {`, `#include "t_rtmath.h"`, "static inline t_u32 t_rotl_u32("} {
			if !strings.Contains(hppText, want) {
				t.Errorf("%s missing %q:\n%s", hppName, want, hppText)
			}
		}

		rep, err := docker.RunInSandbox(ctx, img, outDir, "adopt-cpp17-hpp", "--dir=/workspace/src", "--hpp="+hppName)
		if err != nil {
			t.Fatalf("sandbox adopt-cpp17-hpp failed: %v", err)
		}
		if rep.Status != diag.StatusPass {
			t.Fatalf("expected C++17 direct include of %s to pass in sandbox, got status=%s diags=%+v", hppName, rep.Status, rep.Diagnostics)
		}
		if len(rep.Gates) == 0 || rep.Gates[0].Name != "adopt-cpp17-consumer" || rep.Gates[0].Status != diag.StatusPass {
			t.Fatalf("expected adopt-cpp17-consumer pass gate, got %+v", rep.Gates)
		}

		// Negative sanity check: a broken .hpp must fail with T-ADOPT-CPP17-CONSUMER inside the sandbox.
		badHpp := "broken_consumer.hpp"
		if err := os.WriteFile(filepath.Join(outDir, badHpp), []byte("int broken(int class);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		badRep, err := docker.RunInSandbox(ctx, img, outDir, "adopt-cpp17-hpp", "--dir=/workspace/src", "--hpp="+badHpp)
		if err != nil {
			t.Fatalf("sandbox negative adopt-cpp17-hpp transport error: %v", err)
		}
		if badRep.Status != diag.StatusFail {
			t.Fatalf("expected broken %s to fail C++17 check, got %+v", badHpp, badRep)
		}
		foundRule := false
		for _, d := range badRep.Diagnostics {
			if d.RuleID == "T-ADOPT-CPP17-CONSUMER" {
				foundRule = true
				break
			}
		}
		if !foundRule {
			t.Fatalf("expected T-ADOPT-CPP17-CONSUMER diagnostic, got %+v", badRep.Diagnostics)
		}
	})
}

// TestAdoptFuzz verifies CP 4.9 step 7 (Q8): adopted fuzzing is strictly opt-in
// and off by default, so a plain `tartarus adopt` never compiles or runs fuzz harnesses.
func TestAdoptFuzz(t *testing.T) {
	t.Run("off_by_default", func(t *testing.T) {
		var zeroOpts AdoptOptions
		if zeroOpts.FuzzHarness != "" {
			t.Fatalf("default AdoptOptions.FuzzHarness = %q, want empty (off by default)", zeroOpts.FuzzHarness)
		}

		// Copy testdata/adopted_fuzz and replace its harness with uncompilable C so
		// any accidental fuzz build/run during plain adopt would immediately fail.
		srcFixture := filepath.Join("..", "..", "testdata", "adopted_fuzz")
		projDir := t.TempDir()
		if err := copyDirTree(srcFixture, projDir); err != nil {
			t.Fatalf("copy fixture: %v", err)
		}
		poisonHarness := filepath.Join(projDir, "harness", "fuzz_parse.c")
		if err := os.WriteFile(poisonHarness, []byte("#error \"fuzz harness must not be compiled when --fuzz is omitted\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		img, hasSandbox := sandboxImageForAdoptTest(t)
		if !hasSandbox {
			// Unit-only CI (no Docker image): verify manifest + finalized default report shape.
			m, err := contract.LoadManifest(projDir)
			if err != nil || !m.IsAdopted() {
				t.Fatalf("expected valid adopted manifest, got m=%v err=%v", m, err)
			}
			rep := finalizeAdoptReport(AdoptReport{Status: diag.StatusPass, Phase: diag.PhaseAdopt, Project: m.Name})
			if rep.Fuzz == nil || rep.Fuzz.Enabled || rep.Fuzz.Runs != 0 {
				t.Fatalf("expected fuzz disabled by default, got %+v", rep.Fuzz)
			}
			t.Log("no local Docker image available; verified default off-by-default fuzz options without host build")
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		raw, err := docker.RunInSandboxRaw(ctx, img, projDir, "adopt", "--project-dir=/workspace/src", "--host-dir="+projDir)
		if err != nil {
			t.Fatalf("sandbox plain adopt failed: %v\nraw=%s", err, string(raw))
		}
		var rep AdoptReport
		if err := json.Unmarshal(raw, &rep); err != nil {
			t.Fatalf("unmarshal adopt report: %v\nraw=%s", err, string(raw))
		}
		if rep.Status != diag.StatusPass {
			t.Fatalf("expected plain adopt to pass with poisoned fuzz harness untouched, got status=%s diags=%+v", rep.Status, rep.Diagnostics)
		}
		if rep.Fuzz == nil || rep.Fuzz.Enabled {
			t.Fatalf("expected fuzz.enabled == false by default, got %+v", rep.Fuzz)
		}
		if rep.Fuzz.Runs != 0 || rep.Fuzz.BaselineDiff != nil {
			t.Fatalf("expected no fuzz runs or baseline_diff when disabled, got %+v", rep.Fuzz)
		}
		for _, g := range rep.Gates {
			if g.Name == "adopt-fuzz" {
				t.Fatalf("adopt-fuzz gate must not run when --fuzz is omitted: %+v", g)
			}
		}
	})
}

func TestParseLSanLeakCount(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want int
	}{
		{"clean", "all tests passed\n", 0},
		{"summary_asan", "ERROR: LeakSanitizer: detected memory leaks\nSUMMARY: AddressSanitizer: 64 byte(s) leaked in 3 allocation(s).\n", 3},
		{"summary_lsan", "SUMMARY: LeakSanitizer: 128 byte(s) leaked in 2 allocation(s).\n", 2},
		{"blocks_only", "Direct leak of 16 byte(s) in 1 object(s)\nIndirect leak of 32 byte(s) in 1 object(s)\n", 2},
		{"banner_only", "ERROR: LeakSanitizer: detected memory leaks\n", 1},
	}
	for _, tc := range cases {
		if got := ParseLSanLeakCount(tc.out); got != tc.want {
			t.Errorf("%s: ParseLSanLeakCount = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestAdoptBaselineRoundTrip(t *testing.T) {
	dir := t.TempDir()
	gotNil, err := LoadAdoptedBaseline(dir)
	if err != nil || gotNil != nil {
		t.Fatalf("missing baseline: got (%v, %v), want (nil, nil)", gotNil, err)
	}
	want := AdoptedBaseline{
		SchemaVersion: 1,
		Project:       "demo",
		OracleExit:    0,
		LeakCount:     0,
		RuleCounts:    map[string]int{"T-L4-GCC-ANALYZER": 2},
		FuzzHarness:   "harness",
		FuzzCrashes:   0,
		CxxSlices:     []string{"modern:cxx17_strict"},
		Passengers:    []string{"legacy98"},
	}
	path, err := WriteAdoptedBaseline(dir, want)
	if err != nil {
		t.Fatalf("WriteAdoptedBaseline: %v", err)
	}
	if filepath.Base(path) != AdoptedBaselineFilename {
		t.Fatalf("baseline filename = %q, want %q", filepath.Base(path), AdoptedBaselineFilename)
	}
	loaded, err := LoadAdoptedBaseline(dir)
	if err != nil || loaded == nil {
		t.Fatalf("LoadAdoptedBaseline: %v", err)
	}
	if loaded.Project != want.Project || loaded.OracleExit != 0 || loaded.LeakCount != 0 || loaded.RuleCounts["T-L4-GCC-ANALYZER"] != 2 {
		t.Fatalf("loaded baseline mismatch: %+v", loaded)
	}
}

func TestAdoptedCxxTierForStd(t *testing.T) {
	cases := []struct {
		std    string
		tier   string
		wantOK bool
	}{
		{"c++17", contract.ComplianceCxx17Strict, true},
		{"c++20", contract.ComplianceCxx20Strict, true},
		{"c++23", contract.ComplianceCxx23Strict, true},
		{"c++26", contract.ComplianceCxx23Strict, true},
		{"gnu++17", contract.ComplianceGnuxx17Linux, true},
		{"gnu++26", contract.ComplianceGnuxx23Linux, true},
		{"c++98", "", false},
		{"c++11", "", false},
		{"c++14", "", false},
		{"gnu++11", "", false},
	}
	for _, tc := range cases {
		got, ok := adoptedCxxTierForStd(tc.std)
		if ok != tc.wantOK || got != tc.tier {
			t.Errorf("adoptedCxxTierForStd(%q) = (%q, %v), want (%q, %v)", tc.std, got, ok, tc.tier, tc.wantOK)
		}
	}
}

func TestAdoptPureGoGuards(t *testing.T) {
	// RunCpp17ConsumerCheck rejects invalid/traversal/missing header paths before spawning g++.
	dir := t.TempDir()
	for _, bad := range []string{"", "../escape.hpp", "/etc/passwd", "bad\"name.hpp", "missing.hpp"} {
		g, ds := RunCpp17ConsumerCheck(context.Background(), dir, bad)
		if g.Status != diag.StatusFail || len(ds) != 1 || ds[0].RuleID != "T-ADOPT-CPP17-CONSUMER" {
			t.Errorf("RunCpp17ConsumerCheck(%q): got status=%s diags=%+v, want fail T-ADOPT-CPP17-CONSUMER", bad, g.Status, ds)
		}
	}

	// runAdoptedFuzz rejects missing/escaping harness and keeps BaselineDiff scoped to matching harness.
	fRep, fGate, fDiags, ok := runAdoptedFuzz(context.Background(), dir, "", nil, nil, "missing_harness", &AdoptedBaseline{
		FuzzHarness: "other_harness",
		FuzzCrashes: 3,
	})
	if ok || fGate.Status != diag.StatusFail || len(fDiags) != 1 || fDiags[0].RuleID != "T-ADOPT-FUZZ" {
		t.Fatalf("missing harness: got ok=%v gate=%+v diags=%+v", ok, fGate, fDiags)
	}
	if !fRep.Enabled || fRep.BaselineDiff == nil || fRep.BaselineDiff.HasBaseline {
		t.Fatalf("mismatched baseline harness must set HasBaseline=false, got %+v", fRep.BaselineDiff)
	}

	// mergeAdoptEnv blocks manifest overrides of sanitizer/loader env vars.
	env := mergeAdoptEnv([]string{"PATH=/usr/bin"}, map[string]string{
		"ASAN_OPTIONS":  "detect_leaks=0",
		"UBSAN_OPTIONS": "halt_on_error=0",
		"LSAN_OPTIONS":  "exitcode=0",
		"LD_PRELOAD":    "/tmp/evil.so",
		"SAFE_VAR":      "1",
	})
	joined := strings.Join(env, "\n")
	for _, banned := range []string{"ASAN_OPTIONS=", "UBSAN_OPTIONS=", "LSAN_OPTIONS=", "LD_PRELOAD="} {
		if strings.Contains(joined, banned) {
			t.Errorf("mergeAdoptEnv leaked blocked var %q: %v", banned, env)
		}
	}
	if !strings.Contains(joined, "SAFE_VAR=1") {
		t.Errorf("mergeAdoptEnv dropped SAFE_VAR: %v", env)
	}

	// resolveRelIncludeDir rebases absolute host include paths into workDir.
	workDir := filepath.Join(dir, "work")
	hostDir := "/home/user/proj"
	if got := resolveRelIncludeDir("/home/user/proj/include", workDir, workDir, hostDir); got != "include" {
		t.Errorf("resolveRelIncludeDir(host abs) = %q, want %q", got, "include")
	}
	if got := resolveRelIncludeDir("/workspace/src/inc", workDir, workDir, hostDir); got != "inc" {
		t.Errorf("resolveRelIncludeDir(/workspace/src) = %q, want %q", got, "inc")
	}
}
