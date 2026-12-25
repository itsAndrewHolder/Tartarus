package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/audit"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// lockSlice copies testdata/<rel> into a temp dir and writes its contract lock.
func lockSlice(t *testing.T, root, rel string) string {
	t.Helper()
	dir := t.TempDir()
	copyDir(t, filepath.Join(root, "testdata", rel), dir)
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	lf, err := contract.ComputeLock(dir, m)
	if err != nil {
		t.Fatalf("compute lock: %v", err)
	}
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	return dir
}

// TestAsmFixtures (CP 3.4): asm_ok passes with the .S assembled and linked on
// the native lanes and a skip reason on SPARC and DOS; fixtures 82-84 fail
// with the three T-L1-ASM-* rules.
func TestAsmFixtures(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)

	t.Run("asm_ok", func(t *testing.T) {
		dir := lockSlice(t, root, "asm_ok")
		code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
		if code != 0 || rep.Status != diag.StatusPass {
			t.Fatalf("asm_ok verify failed (exit=%d):\n%s", code, raw)
		}
		byName := map[string]diag.GateResult{}
		for _, g := range rep.Gates {
			byName[g.Name] = g
		}
		if g := byName["L1-asm-isolation"]; g.Status != diag.StatusPass {
			t.Errorf("L1-asm-isolation status %q, want pass", g.Status)
		}
		for _, name := range []string{"L4-gcc-O2", "L4-clang-O2"} {
			if g := byName[name]; g.Status != diag.StatusPass || !strings.Contains(g.Summary, "assembled") {
				t.Errorf("%s = %q %q, want pass with the assemble step in its summary", name, g.Status, g.Summary)
			}
		}
		for _, w := range []struct{ gate, reason string }{
			{"L3-sparc-leon3", "skipped (no sparc variant)"},
			{"L2-dos", "skipped (no dos variant)"},
		} {
			if g := byName[w.gate]; g.Status != diag.StatusSkipped || g.Summary != w.reason {
				t.Errorf("%s = %q %q, want skipped %q", w.gate, g.Status, g.Summary, w.reason)
			}
		}
	})

	// CP 9.13m: a function that is assembly on one backend and C on another is
	// proved on one of them only. The prover's stand-in for the assembly is no
	// proof of it, so the function needs its entry, and the entry is true.
	for name, listed := range map[string]bool{"C on one backend": true, "C on one backend, no entry": false} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			copyDir(t, filepath.Join(root, "testdata", "asm_ok"), dir)
			twin := `/* @tartarus-file version=` + version.Number + ` schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "asm_ok.h"
t_u32 t_asm_add32(t_u32 a, t_u32 b)
{
    t_assert(t_wrap_sub_u32(t_wrap_add_u32(a, b), b) == a);
    return t_wrap_add_u32(a, b);
}
`
			if err := os.WriteFile(filepath.Join(dir, "asm_add_c.c"), []byte(twin), 0o644); err != nil {
				t.Fatal(err)
			}
			mp := filepath.Join(dir, contract.ManifestFilename)
			raw, err := os.ReadFile(mp)
			if err != nil {
				t.Fatal(err)
			}
			s := strings.Replace(string(raw), `"asm_add.x86_64.S"
  ],`, `"asm_add.x86_64.S",
    "asm_add_c.c"
  ],
  "source_when": {
    "asm_add.x86_64.S": {"u64_backend": "native"},
    "asm_add_c.c": {"u64_backend": "pair"}
  },`, 1)
			if !listed {
				from, to := strings.Index(s, `  "proof_gaps"`), strings.Index(s, `  "max_retries"`)
				s = s[:from] + s[to:]
			}
			if err := os.WriteFile(mp, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
			lockSliceDir(t, dir)
			code, rep, out := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", "L5-cbmc", "--image", image, "--json")
			var rules []string
			for _, d := range rep.Diagnostics {
				rules = append(rules, d.RuleID)
			}
			if want := map[bool]string{true: "", false: "T-L5-UNREACHED"}[listed]; strings.Join(rules, " ") != want || (code == 0) != listed {
				t.Errorf("exit %d, rules %q, want %q:\n%s", code, rules, want, out)
			}
		})
	}

	for _, tc := range negativeFixtures {
		if !strings.Contains(tc.dir, "_asm_") {
			continue
		}
		t.Run(tc.dir, func(t *testing.T) {
			dir := lockFixture(t, root, tc.dir)
			code, rep, _ := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--image", image, "--json")
			if code == 0 || rep.Status == diag.StatusPass {
				t.Fatalf("expected failure for %s", tc.dir)
			}
			assertFinding(t, rep, plantedSites[tc.dir]...)
		})
	}
}

// TestAsmRejectedForNativeTargets (CP 3.4): a .asm source is accepted only
// when every target is a DOS lane.
func TestAsmRejectedForNativeTargets(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, _, root := requireE2E(t)
	for _, tc := range []struct {
		targets string
		ok      bool
	}{
		{`["x86_64-gcc"]`, false},
		{`["dos16", "x86_64-gcc"]`, false},
		{``, false},
		{`["dos16", "dos32"]`, true},
	} {
		dir := t.TempDir()
		copyDir(t, filepath.Join(root, "testdata", "asm_ok"), dir)
		if err := os.WriteFile(filepath.Join(dir, "asm_add.asm"), []byte("; @tartarus-asm arch=dos reason=fixture symbols=t_asm_add32\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mp := filepath.Join(dir, contract.ManifestFilename)
		raw, err := os.ReadFile(mp)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.Replace(string(raw), `"asm_add.x86_64.S"`, `"asm_add.x86_64.S", "asm_add.asm"`, 1)
		if tc.targets != "" {
			s = strings.Replace(s, `"compliance": "portable",`, `"compliance": "portable",`+"\n  \"targets\": "+tc.targets+",", 1)
		}
		if err := os.WriteFile(mp, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = contract.LoadManifest(dir)
		if tc.ok {
			if err != nil {
				t.Errorf("targets %s: .asm rejected: %v", tc.targets, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), ".asm file is allowed only") {
			t.Errorf("targets %q: want the .asm rejection, got %v", tc.targets, err)
		}
		if code, out := runTartarus(t, bin, "check", dir, "--phase", "contract", "--json"); code == 0 || !strings.Contains(out, "T-L0-MANIFEST") {
			t.Errorf("targets %q: check exit %d, want T-L0-MANIFEST:\n%s", tc.targets, code, out)
		}
	}
}

// TestAsmAuditDirs (CP 3.4): on asm_ok, audit --gcs shows Dir 4.3 compliant
// through L1-asm-isolation and Dir 4.2 evidence-missing until review attests
// it, then compliant.
func TestAsmAuditDirs(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	dir := lockSlice(t, root, "asm_ok")

	_, out := runTartarus(t, bin, "audit", dir, "--gcs", "--image", image, "--json")
	g := decodeGCS(t, out)
	if r := requireGCSRow(t, g, "Dir 4.3"); r.Status != audit.StatusCompliant {
		t.Errorf("Dir 4.3 status %s (%v), want %s", r.Status, r.Evidence, audit.StatusCompliant)
	}
	if r := requireGCSRow(t, g, "Dir 4.2"); r.Status != audit.StatusEvidenceMissing {
		t.Errorf("Dir 4.2 status %s before review, want %s", r.Status, audit.StatusEvidenceMissing)
	}

	if code, rout := runTartarus(t, bin, "review", dir, "--directive", "4.2", "--evidence", "asm_add.x86_64.S documented by its @tartarus-asm header"); code != 0 {
		t.Fatalf("review failed (exit=%d):\n%s", code, rout)
	}
	_, out = runTartarus(t, bin, "audit", dir, "--gcs", "--image", image, "--json")
	if r := requireGCSRow(t, decodeGCS(t, out), "Dir 4.2"); r.Status != audit.StatusCompliant {
		t.Errorf("Dir 4.2 status %s after review (%v), want %s", r.Status, r.Evidence, audit.StatusCompliant)
	}
}
