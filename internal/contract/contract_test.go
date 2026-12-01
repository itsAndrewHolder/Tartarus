package contract

import (
	"os"
	"path/filepath"
	"testing"
)

func setupTestSlice(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"tartarus.json": `{
  "schema_version": 1,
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
  "unverified_boundary": "Caller buffer"
}`,
		"demo.h":      "#ifndef DEMO_H\n#define DEMO_H\nint demo_fn(int x);\n#endif\n",
		"demo.c":      "#include \"demo.h\"\nint demo_fn(int x) { return x + 1; }\n",
		"test_demo.c": "#include \"demo.h\"\nint main(void) { return demo_fn(1) == 2 ? 0 : 1; }\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func TestLockVerifyAndDriftDetection(t *testing.T) {
	dir := setupTestSlice(t)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.MaxRetries != DefaultMaxRetries || m.MaxAmendments != DefaultMaxAmendments {
		t.Fatalf("unexpected defaults: retries=%d amendments=%d", m.MaxRetries, m.MaxAmendments)
	}
	if err := VerifyLock(dir, m); err == nil {
		t.Fatalf("expected error when lockfile is missing")
	}

	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatalf("compute lock: %v", err)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("verify lock failed: %v", err)
	}

	// Modifying source implementation does NOT violate contract lock.
	if err := os.WriteFile(filepath.Join(dir, "demo.c"), []byte("#include \"demo.h\"\nint demo_fn(int x) { return x + 2; }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("modifying implementation should not break contract lock: %v", err)
	}

	// Modifying locked test file MUST trigger drift error.
	if err := os.WriteFile(filepath.Join(dir, "test_demo.c"), []byte("int main(void) { return 0; }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err == nil {
		t.Fatalf("expected contract drift error after mutating locked test")
	}
}

func TestPathTraversalRejected(t *testing.T) {
	dir := setupTestSlice(t)
	bad := `{
  "schema_version": 1,
  "name": "demo",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "Demo slice",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "../outside.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "unverified_boundary": "Caller buffer"
}`
	if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(bad), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(dir); err == nil {
		t.Fatalf("expected path traversal rejection")
	}
}

func TestLegacyOracleAndQuarantineValidation(t *testing.T) {
	// 1. LegacyOracle cflag injection rejected
	dir := setupTestSlice(t)
	if err := os.WriteFile(filepath.Join(dir, "old.c"), []byte("int demo_fn(int x) { return x + 1; }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	badOracle := `{
  "schema_version": 1,
  "name": "demo",
  "mode": "brownfield",
  "triage": "extract_core",
  "purpose": "Brownfield demo",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "legacy_oracle": {
    "dialect": "c99",
    "sources": ["old.c"],
    "cflags": ["-include", "/etc/passwd"]
  },
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "unverified_boundary": "Caller buffer"
}`
	if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(badOracle), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(dir); err == nil {
		t.Fatalf("expected non-allowlisted oracle cflag to be rejected")
	}

	// 2. Valid LegacyOracle + OracleDiffLines lock tamper check
	goodOracle := `{
  "schema_version": 1,
  "name": "demo",
  "mode": "brownfield",
  "triage": "extract_core",
  "purpose": "Brownfield demo",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "legacy_oracle": {
    "dialect": "gnu11",
    "sources": ["old.c"],
    "cflags": ["-DUSE_FAST=1", "-Wno-unused-parameter"]
  },
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "unverified_boundary": "Caller buffer"
}`
	if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(goodOracle), 0644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("expected valid brownfield manifest: %v", err)
	}
	lf, err := ComputeLockWithOracle(dir, m, []string{"T_DIFF:v=42"})
	if err != nil {
		t.Fatalf("compute oracle lock: %v", err)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("verify oracle lock: %v", err)
	}
	// Mutating legacy_oracle source MUST fail lock check
	if err := os.WriteFile(filepath.Join(dir, "old.c"), []byte("int demo_fn(int x) { return 99; }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err == nil {
		t.Fatalf("expected error when legacy oracle source modified")
	}

	// 3. Quarantine hard ceilings rejected
	qDir := setupTestSlice(t)
	badCaps := `{
  "schema_version": 1,
  "name": "demo",
  "mode": "brownfield",
  "triage": "foreign_quarantine",
  "purpose": "Quarantine demo",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "foreign_dialect": "gnu11",
  "quarantine_caps": { "max_shell_loc": 500 },
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "unverified_boundary": "OS boundary"
}`
	if err := os.WriteFile(filepath.Join(qDir, "tartarus.json"), []byte(badCaps), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(qDir); err == nil {
		t.Fatalf("expected quarantine ceiling breach to be rejected")
	}
}

func TestProvenanceFieldsAndV010Compat(t *testing.T) {
	dir := setupTestSlice(t)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	// v0.1.0 manifest (without tartarus_version) still locks & verifies with RulebookRev=2.
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if CurrentRulebookRev != 2 || lf.RulebookRev != CurrentRulebookRev {
		t.Fatalf("expected RulebookRev=2, got %d", lf.RulebookRev)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("v0.1.0 manifest compatibility check failed: %v", err)
	}

	// v0.2.0 manifest with tartarus_version round-trips cleanly.
	v2 := `{
  "schema_version": 1,
  "tartarus_version": "0.2.0",
  "name": "demo",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "Demo v0.2.0 slice",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "unverified_boundary": "Caller buffer"
}`
	if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(v2), 0644); err != nil {
		t.Fatal(err)
	}
	m2, err := LoadManifest(dir)
	if err != nil || m2.TartarusVersion != "0.2.0" {
		t.Fatalf("expected tartarus_version=0.2.0, got m=%+v err=%v", m2, err)
	}
	lf2, err := ComputeLock(dir, m2)
	if err != nil {
		t.Fatal(err)
	}
	if lf2.TartarusVersion != "0.2.0" || lf2.RulebookRev != 2 {
		t.Fatalf("unexpected lock provenance: %+v", lf2)
	}
}
