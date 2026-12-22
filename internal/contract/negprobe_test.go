package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checkShippedLocksVerify (CP 3.7, run by TestOldLocksStillVerify): every
// lock shipped before negative probes existed still verifies, so the new lock
// field and digest input change nothing for a slice without probes.
func checkShippedLocksVerify(t *testing.T) {
	t.Helper()
	locks, err := filepath.Glob(filepath.Join("..", "..", "core", "*", LockFilename))
	if err != nil {
		t.Fatal(err)
	}
	// CP 3.1: the examples' locks too.
	examples, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", LockFilename))
	if err != nil || len(examples) < 4 {
		t.Fatalf("%d example locks (%v), want at least 4", len(examples), err)
	}
	locks = append(locks, examples...)
	// The committed positive probe fixture lock must verify as well.
	probeOK := filepath.Join("..", "..", "testdata", "negprobe_ok", LockFilename)
	if len(locks) == 0 {
		t.Fatal("no shipped core locks found")
	}
	for _, lp := range locks {
		dir := filepath.Dir(lp)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			m, err := LoadManifest(dir)
			if err != nil {
				t.Fatalf("load manifest: %v", err)
			}
			if err := VerifyLock(dir, m); err != nil {
				t.Fatalf("shipped lock no longer verifies: %v", err)
			}
			raw, err := os.ReadFile(lp)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "negative_probe_hashes") {
				t.Fatal("old lock unexpectedly carries negative_probe_hashes")
			}
		})
	}
	t.Run("negprobe_ok", func(t *testing.T) {
		dir := filepath.Dir(probeOK)
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("load manifest: %v", err)
		}
		if err := VerifyLock(dir, m); err != nil {
			t.Fatalf("committed negprobe_ok lock does not verify: %v", err)
		}
		lf, err := LoadLock(dir)
		if err != nil || lf.NegativeProbeHashes["stack-oob"] == "" {
			t.Fatalf("negprobe_ok lock must pin stack-oob: %+v (%v)", lf, err)
		}
	})
}

const probeManifest = `{
  "schema_version": 2,
  "name": "demo",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "Demo slice",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "negative_probes": [PROBES],
  "unverified_boundary": "Caller buffer"
}`

const goodProbe = `{"id": "stack-oob", "file": "probe_oob.c", "gate": "L4-asan-ubsan", "expect_fault_class": "sanitizer"}`

func writeProbeSlice(t *testing.T, probes string) string {
	t.Helper()
	dir := setupTestSlice(t)
	files := map[string]string{
		"tartarus.json": strings.Replace(probeManifest, "PROBES", probes, 1),
		"probe_oob.c":   "#include \"demo.h\"\nint main(void) { volatile char b[4]; b[demo_fn(3)] = 1; return (int)b[0]; }\n",
		"probe_two.c":   "int main(void) { return 0; }\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestNegativeProbeValidation(t *testing.T) {
	if _, err := LoadManifest(writeProbeSlice(t, goodProbe)); err != nil {
		t.Fatalf("valid probe rejected: %v", err)
	}
	bad := []struct{ probes, want string }{
		{`{"id": "a", "file": "test_demo.c", "gate": "L4-asan-ubsan", "expect_fault_class": "sanitizer"}`, "must not be listed"},
		{`{"id": "a", "file": "demo.c", "gate": "L4-asan-ubsan", "expect_fault_class": "sanitizer"}`, "must not be listed"},
		{`{"id": "a", "file": "missing.c", "gate": "L4-asan-ubsan", "expect_fault_class": "sanitizer"}`, "missing.c"},
		{`{"id": "a", "file": "probe_oob.c", "gate": "L2-dos", "expect_fault_class": "sanitizer"}`, "not a native L4 gate"},
		{`{"id": "a", "file": "probe_oob.c", "gate": "L4-tsan", "expect_fault_class": "sanitizer"}`, "concurrent"},
		{`{"id": "a", "file": "probe_oob.c", "gate": "L4-asan-ubsan", "expect_fault_class": "correctness"}`, "not a fault class"},
		{goodProbe + `, {"id": "stack-oob", "file": "probe_two.c", "gate": "L4-msan", "expect_fault_class": "sanitizer"}`, "duplicate id"},
		{`{"id": "", "file": "probe_oob.c", "gate": "L4-asan-ubsan", "expect_fault_class": "sanitizer"}`, "id"},
		{`{"id": "a", "file": "./test_demo.c", "gate": "L4-asan-ubsan", "expect_fault_class": "sanitizer"}`, "must not be listed"},
		{goodProbe + `, {"id": "b", "file": "./probe_oob.c", "gate": "L4-msan", "expect_fault_class": "sanitizer"}`, "already used"},
	}
	for _, tc := range bad {
		_, err := LoadManifest(writeProbeSlice(t, tc.probes))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("probes %s: want error containing %q, got %v", tc.probes, tc.want, err)
		}
	}
	// v1 manifests may not declare probes.
	dir := writeProbeSlice(t, goodProbe)
	raw, _ := os.ReadFile(filepath.Join(dir, "tartarus.json"))
	v1 := strings.Replace(string(raw), `"schema_version": 2`, `"schema_version": 1`, 1)
	if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(v1), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "requires schema_version 2") {
		t.Fatalf("v1 manifest with negative_probes: got %v", err)
	}
}

func lockProbeSlice(t *testing.T, probes string) (string, *Manifest) {
	t.Helper()
	dir := writeProbeSlice(t, probes)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(lf.NegativeProbeHashes) != len(m.NegativeProbes) {
		t.Fatalf("lock pins %d probes, manifest has %d", len(lf.NegativeProbeHashes), len(m.NegativeProbes))
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("fresh lock: %v", err)
	}
	return dir, m
}

func TestNegativeProbeLockDrift(t *testing.T) {
	// Editing the probe file names the probe.
	dir, m := lockProbeSlice(t, goodProbe)
	if err := os.WriteFile(filepath.Join(dir, "probe_oob.c"), []byte("int main(void) { return 0; }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err == nil || !strings.Contains(err.Error(), `negative_probe "stack-oob" modified`) {
		t.Fatalf("edited probe file: got %v", err)
	}

	// Changing the expected class (the probe list) names the probe.
	reload := func(dir, probes string) *Manifest {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(strings.Replace(probeManifest, "PROBES", probes, 1)), 0644); err != nil {
			t.Fatal(err)
		}
		m2, err := LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		return m2
	}
	dir, _ = lockProbeSlice(t, goodProbe)
	m2 := reload(dir, strings.Replace(goodProbe, `"sanitizer"`, `"signal_segv"`, 1))
	if err := VerifyLock(dir, m2); err == nil || !strings.Contains(err.Error(), `negative_probe "stack-oob" modified`) {
		t.Fatalf("edited expect_fault_class: got %v", err)
	}

	// Removing a probe, or adding one without an amendment, is drift.
	dir, _ = lockProbeSlice(t, goodProbe)
	noProbes := reload(dir, ``)
	if err := VerifyLock(dir, noProbes); err == nil || !strings.Contains(err.Error(), `"stack-oob" removed`) {
		t.Fatalf("removed probe: got %v", err)
	}
	dir, _ = lockProbeSlice(t, goodProbe)
	added := reload(dir, goodProbe+`, {"id": "two", "file": "probe_two.c", "gate": "L4-gcc-O0", "expect_fault_class": "test_failure"}`)
	if err := VerifyLock(dir, added); err == nil || !strings.Contains(err.Error(), `"two" added`) {
		t.Fatalf("added probe: got %v", err)
	}
}
