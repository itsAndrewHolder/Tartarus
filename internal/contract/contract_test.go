package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	// v0.1.0 manifest (without tartarus_version) still locks & verifies with RulebookRev=3.
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if CurrentRulebookRev != 3 || lf.RulebookRev != CurrentRulebookRev {
		t.Fatalf("expected RulebookRev=3, got %d", lf.RulebookRev)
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
	if lf2.TartarusVersion != "0.2.0" || lf2.RulebookRev != 3 {
		t.Fatalf("unexpected lock provenance: %+v", lf2)
	}
}

// memoryManifest is manifestJSON with the memory field replaced.
func memoryManifest(schema int, mode, mem string) string {
	return strings.Replace(manifestJSON(schema, mode, "tartarus_core", ""), `"memory": "no_alloc"`, `"memory": "`+mem+`"`, 1)
}

// TestMemoryPolicy covers CP 7.1: memory accepts exactly no_alloc, static and
// paged; the removed policies fail with the compliant mechanism and an
// upgrade hint; tartarus upgrade's mapping and the lock pin.
func TestMemoryPolicy(t *testing.T) {
	t.Run("static_paged_valid", func(t *testing.T) {
		for _, mem := range []string{MemoryNoAlloc, MemoryStatic, MemoryPaged} {
			for _, schema := range []int{1, 2} {
				dir := writeManifestSlice(t, memoryManifest(schema, "greenfield", mem))
				m, err := LoadManifest(dir)
				if err != nil {
					t.Fatalf("schema %d memory %q must validate: %v", schema, mem, err)
				}
				if m.Memory != mem {
					t.Fatalf("memory = %q, want %q", m.Memory, mem)
				}
			}
		}
	})
	t.Run("explicit_allocator_rejected", func(t *testing.T) {
		for _, mem := range []string{"explicit_allocator", "arena", "pool"} {
			dir := writeManifestSlice(t, memoryManifest(2, "greenfield", mem))
			_, err := LoadManifest(dir)
			if err == nil {
				t.Fatalf("memory %q must be rejected", mem)
			}
			for _, want := range []string{`memory "` + mem + `" was removed`, `use "static"`, "mech-static-containers", "tartarus upgrade"} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("memory %q: error %q lacks %q", mem, err, want)
				}
			}
		}
	})
	t.Run("unknown_rejected", func(t *testing.T) {
		dir := writeManifestSlice(t, memoryManifest(2, "greenfield", "heap"))
		_, err := LoadManifest(dir)
		if err == nil || !strings.Contains(err.Error(), "expected no_alloc, static or paged") {
			t.Fatalf("unknown memory: got %v", err)
		}
	})
	t.Run("upgrade_old_values", func(t *testing.T) {
		for _, mem := range []string{"explicit_allocator", "arena", "pool"} {
			if next, ok := UpgradeMemoryPolicy(mem); !ok || next != MemoryStatic {
				t.Fatalf("UpgradeMemoryPolicy(%q) = %q, %v; want static", mem, next, ok)
			}
		}
		for _, mem := range []string{MemoryNoAlloc, MemoryStatic, MemoryPaged} {
			if _, ok := UpgradeMemoryPolicy(mem); ok {
				t.Fatalf("UpgradeMemoryPolicy(%q) must keep a current value", mem)
			}
		}
		v1 := "/* @tartarus-file version=0.2.0 schema=1 env=hosted mem=explicit_allocator */"
		got, ok := UpgradeStampLine(v1, "0.4.0", CompliancePortable, "")
		if want := "/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */"; !ok || got != want {
			t.Fatalf("v1 stamp upgrade = %q, want %q", got, want)
		}
		v2 := "/* @tartarus-file version=0.2.0 schema=2 env=hosted mem=pool compliance=non_portable profile=gnu11_linux reason=epoll */"
		got, ok = UpgradeStampLine(v2, "0.4.0", ComplianceGNU11Linux, "epoll")
		if want := "/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=non_portable profile=gnu11_linux reason=epoll */"; !ok || got != want {
			t.Fatalf("v2 stamp upgrade = %q, want %q", got, want)
		}
		crlf := "/* @tartarus-file version=0.2.0 schema=2 env=hosted mem=arena compliance=portable */\r"
		got, ok = UpgradeStampLine(crlf, "0.4.0", CompliancePortable, "")
		if want := "/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */\r"; !ok || got != want {
			t.Fatalf("CRLF v2 stamp upgrade = %q, %v; want %q", got, ok, want)
		}
		keep := "/* @tartarus-file version=0.2.0 schema=2 env=hosted mem=paged compliance=portable */"
		if got, _ = UpgradeStampLine(keep, "0.4.0", CompliancePortable, ""); got != strings.Replace(keep, "0.2.0", "0.4.0", 1) {
			t.Fatalf("a current mem= must be kept: %q", got)
		}
		// The legacy loader validates what upgrade will write but keeps the
		// declared value, so the old lock still verifies.
		dir := writeManifestSlice(t, memoryManifest(2, "greenfield", "explicit_allocator"))
		m, err := LoadManifestLegacy(dir)
		if err != nil {
			t.Fatalf("legacy load: %v", err)
		}
		if m.Memory != "explicit_allocator" {
			t.Fatalf("legacy load must keep the declared memory, got %q", m.Memory)
		}
		// A re-pin may turn a removed policy into its replacement, nothing else.
		cur := []byte(memoryManifest(2, "greenfield", "explicit_allocator"))
		if err := mechanicalManifestChange(cur, []byte(memoryManifest(2, "greenfield", "static"))); err != nil {
			t.Fatalf("explicit_allocator -> static must be mechanical: %v", err)
		}
		if err := mechanicalManifestChange(cur, []byte(memoryManifest(2, "greenfield", "paged"))); err == nil {
			t.Fatal("explicit_allocator -> paged must not be mechanical")
		}
		if err := mechanicalManifestChange([]byte(memoryManifest(2, "greenfield", "no_alloc")), []byte(memoryManifest(2, "greenfield", "static"))); err == nil {
			t.Fatal("no_alloc -> static must not be mechanical")
		}
	})
	t.Run("adopted_keeps_explicit_allocator", func(t *testing.T) {
		dir := filepath.Join("..", "..", "testdata", "adopted_kv")
		lm, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("adopted manifest with explicit_allocator must still load: %v", err)
		}
		if lm.Memory != MemoryExplicitAllocator {
			t.Fatalf("adopted memory = %q", lm.Memory)
		}
	})
	t.Run("lock_pins_memory", func(t *testing.T) {
		dir := writeManifestSlice(t, memoryManifest(2, "greenfield", MemoryStatic))
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		lf, err := ComputeLock(dir, m)
		if err != nil {
			t.Fatal(err)
		}
		if lf.Memory != MemoryStatic {
			t.Fatalf("lock memory = %q, want static", lf.Memory)
		}
		if err := WriteLock(dir, lf); err != nil {
			t.Fatal(err)
		}
		if err := VerifyLock(dir, m); err != nil {
			t.Fatalf("unchanged lock must verify: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, ManifestFilename), []byte(memoryManifest(2, "greenfield", MemoryPaged)), 0644); err != nil {
			t.Fatal(err)
		}
		m2, err := LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		err = VerifyLock(dir, m2)
		if err == nil || !strings.Contains(err.Error(), "memory static -> paged") {
			t.Fatalf("memory drift must name both policies, got %v", err)
		}
		// A v1 lock stays byte-identical: no memory key.
		v1 := writeManifestSlice(t, memoryManifest(1, "greenfield", MemoryNoAlloc))
		v1m, err := LoadManifest(v1)
		if err != nil {
			t.Fatal(err)
		}
		lf1, err := ComputeLock(v1, v1m)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(lf1)
		if strings.Contains(string(raw), `"memory"`) {
			t.Fatalf("v1 lock must not pin memory: %s", raw)
		}
	})
	t.Run("no_alloc_may_not_depend_on_static", func(t *testing.T) {
		for _, depMem := range []string{MemoryStatic, MemoryPaged} {
			root := t.TempDir()
			dep := makeTestSlice(t, root, "vec", nil, true)
			setMemory(t, dep, depMem)
			app := makeTestSlice(t, root, "app", []string{"../vec"}, false)
			am, err := LoadManifest(app)
			if err != nil {
				t.Fatal(err)
			}
			_, err = ResolveDeps(app, am)
			var tc *TierContagionError
			if !errors.As(err, &tc) || len(tc.Edges) != 1 {
				t.Fatalf("dep memory %s: want one edge, got %v", depMem, err)
			}
			e := tc.Edges[0]
			if e.RuleID() != "T-L0-MEMORY-POLICY" || !strings.Contains(e.Message(), "memory no_alloc") ||
				!strings.Contains(e.Message(), "memory "+depMem) || !strings.Contains(e.Hint(), "mech-static-containers") {
				t.Fatalf("dep memory %s: edge %q / %q / %q", depMem, e.RuleID(), e.Message(), e.Hint())
			}
			// The dependent declaring a container policy itself is fine.
			setMemory(t, app, depMem)
			am, err = LoadManifest(app)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ResolveDeps(app, am); err != nil {
				t.Fatalf("%s app on %s dep must resolve: %v", depMem, depMem, err)
			}
		}
		// static on no_alloc, and paged on static, are fine.
		root := t.TempDir()
		base := makeTestSlice(t, root, "base", nil, true)
		mid := makeTestSlice(t, root, "mid", []string{"../base"}, false)
		setMemory(t, mid, MemoryStatic)
		relock(t, mid)
		top := makeTestSlice(t, root, "top", []string{"../mid"}, false)
		setMemory(t, top, MemoryPaged)
		tm, err := LoadManifest(top)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ResolveDeps(top, tm); err != nil {
			t.Fatalf("paged -> static -> no_alloc must resolve: %v", err)
		}
		_ = base
	})
}

// TestMemoryEdgeRules: an edge broken only by the storage rule is
// T-L0-MEMORY-POLICY; one that also breaks the tier ladder stays
// T-L0-TIER-CONTAGION and its hint names both fixes.
func TestMemoryEdgeRules(t *testing.T) {
	app := &Manifest{Name: "app", Mode: "greenfield", Memory: MemoryNoAlloc, Compliance: CompliancePortable}
	vec := &Manifest{Name: "vec", Mode: "greenfield", Memory: MemoryStatic, Compliance: CompliancePortable}
	gnu := &Manifest{Name: "gnu", Mode: "greenfield", Memory: MemoryPaged, Compliance: ComplianceGNU11Linux}
	only := CheckDepEdge(app, vec)
	if len(only) != 1 || only[0].RuleID() != "T-L0-MEMORY-POLICY" {
		t.Fatalf("memory-only edge: %+v", only)
	}
	mixed := CheckDepEdge(app, gnu)
	if len(mixed) != 1 || mixed[0].RuleID() != "T-L0-TIER-CONTAGION" ||
		!strings.Contains(mixed[0].Why, "no_alloc slice may not depend on a paged slice") ||
		!strings.Contains(mixed[0].Hint(), "Raise the dependent's compliance tier") ||
		!strings.Contains(mixed[0].Hint(), "storage policies conflict too") {
		t.Fatalf("mixed edge: %+v / %q", mixed, mixed[0].Hint())
	}
	adopted := &Manifest{Name: "ad", Mode: ModeAdopted, Memory: MemoryNoAlloc}
	if e := CheckDepEdge(adopted, vec); len(e) != 0 {
		t.Fatalf("adopted projects make no storage claim: %+v", e)
	}
}

func setMemory(t *testing.T, dir, mem string) {
	t.Helper()
	p := filepath.Join(dir, ManifestFilename)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["memory"] = mem
	out, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(p, out, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, LockFilename)); err == nil {
		relock(t, dir)
	}
}

func relock(t *testing.T, dir string) {
	t.Helper()
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
}

// TestStampMemMismatch: a stamp whose mem= differs from the manifest's memory
// fails T-L1-PROVENANCE-STAMP (CP 7.1); a matching or unparsable stamp is not
// this check's business.
func TestStampMemMismatch(t *testing.T) {
	v2 := StampLineV2("0.4.0", "freestanding", MemoryNoAlloc, CompliancePortable, "")
	if err := CheckStampMem(v2, MemoryNoAlloc); err != nil {
		t.Fatalf("matching stamp: %v", err)
	}
	err := CheckStampMem(v2, MemoryStatic)
	if err == nil || !strings.Contains(err.Error(), "T-L1-PROVENANCE-STAMP") ||
		!strings.Contains(err.Error(), "mem=no_alloc") || !strings.Contains(err.Error(), "memory static") {
		t.Fatalf("mismatch must fail T-L1-PROVENANCE-STAMP naming both values, got %v", err)
	}
	np := StampLineV2("0.4.0", "hosted", MemoryPaged, ComplianceGNU11Linux, "uses epoll")
	if err := CheckStampMem(np, MemoryNoAlloc); err == nil {
		t.Fatal("non-portable stamp mismatch must fail")
	}
	if err := CheckStampMem(StampLineV1("0.2.0", "freestanding", MemoryStatic), MemoryNoAlloc); err == nil {
		t.Fatal("v1 stamp mismatch must fail")
	}
	if err := CheckStampMem("int x;", MemoryNoAlloc); err != nil {
		t.Fatalf("a missing stamp is reported elsewhere: %v", err)
	}
	// The lint mirrors this comparison (tools/tartarus-lint checkStampV2).
	src, err := os.ReadFile(filepath.Join("..", "..", "tools", "tartarus-lint", "src", "checks_pp.cpp"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "spanText(content, st.mem) != Cfg_.memory") {
		t.Fatal("tartarus-lint checkStampV2 must compare the stamp's mem= with --memory")
	}
}

// TestFeatureTestMacrosHeaderInSync (CP 8.44): the Go canonical list
// (FeatureTestMacros + FeatureTestMacroPrefixes) and the generated C++ header
// read by tools/tartarus-lint/src/checks_misra25.cpp must never diverge.
func TestFeatureTestMacrosHeaderInSync(t *testing.T) {
	if len(FeatureTestMacros) == 0 || len(FeatureTestMacroPrefixes) == 0 {
		t.Fatal("FeatureTestMacros and FeatureTestMacroPrefixes must be non-empty")
	}
	if !sort.StringsAreSorted(FeatureTestMacros) {
		t.Fatalf("FeatureTestMacros must stay sorted: %v", FeatureTestMacros)
	}
	if !sort.StringsAreSorted(FeatureTestMacroPrefixes) {
		t.Fatalf("FeatureTestMacroPrefixes must stay sorted: %v", FeatureTestMacroPrefixes)
	}
	seen := make(map[string]bool, len(FeatureTestMacros))
	for _, m := range FeatureTestMacros {
		if seen[m] {
			t.Fatalf("duplicate entry %q in FeatureTestMacros", m)
		}
		seen[m] = true
	}
	for _, must := range []string{"_POSIX_C_SOURCE", "_GNU_SOURCE", "_XOPEN_SOURCE", "_DEFAULT_SOURCE", "_BSD_SOURCE", "__STDC_WANT_LIB_EXT1__", "_ISOC11_SOURCE"} {
		if !IsFeatureTestMacro(must) {
			t.Fatalf("IsFeatureTestMacro(%q) = false, want true", must)
		}
	}

	hdrPath := filepath.Join("..", "..", "tools", "tartarus-lint", "src", "feature_macros_gen.h")
	want := RenderFeatureMacrosHeader()
	if os.Getenv("TARTARUS_UPDATE_FEATURE_MACROS") == "1" {
		if err := os.WriteFile(hdrPath, []byte(want), 0644); err != nil {
			t.Fatalf("write %s: %v", hdrPath, err)
		}
	}
	gotBytes, err := os.ReadFile(hdrPath)
	if err != nil {
		t.Fatalf("read %s: %v", hdrPath, err)
	}
	if string(gotBytes) != want {
		t.Fatalf("%s is out of sync with internal/contract/features.go; regenerate with TARTARUS_UPDATE_FEATURE_MACROS=1 go test ./internal/contract -run '^TestFeatureTestMacrosHeaderInSync$'", hdrPath)
	}
	// Verify checks_misra25.cpp reads the generated header instead of keeping a private copy.
	cppPath := filepath.Join("..", "..", "tools", "tartarus-lint", "src", "checks_misra25.cpp")
	cppBytes, err := os.ReadFile(cppPath)
	if err != nil {
		t.Fatalf("read %s: %v", cppPath, err)
	}
	cpp := string(cppBytes)
	for _, needle := range []string{
		`#include "feature_macros_gen.h"`,
		"tartarus::kFeatureTestMacroPrefixes",
		"tartarus::kFeatureTestMacros",
	} {
		if !strings.Contains(cpp, needle) {
			t.Fatalf("%s missing %q", cppPath, needle)
		}
	}
}

// TestFeatureMacroRejectedTier0Defines (CP 8.44, Q39b): Tier 0 manifests reject
// every feature-test macro in defines (NAME and NAME=value) with T-L0-FEATURE-MACRO,
// while non-feature-test Tier 0 defines still report T-L0-MANIFEST (CP 5.12a).
func TestFeatureMacroRejectedTier0Defines(t *testing.T) {
	names := append([]string(nil), FeatureTestMacros...)
	names = append(names, "_ISOC99_SOURCE", "_ISOC11_SOURCE", "_ISOC23_SOURCE", "__STDC_WANT_LIB_EXT1__")

	for _, name := range names {
		for _, def := range []string{name, name + "=200809L"} {
			body := manifestJSON(2, "greenfield", "tartarus_core", fmt.Sprintf(`,
  "defines": [%q]`, def))
			dir := writeManifestSlice(t, body)
			_, err := LoadManifest(dir)
			if err == nil {
				t.Fatalf("Tier 0 manifest accepted feature-test define %q", def)
			}
			if got := ManifestRuleID(err); got != FeatureMacroRuleID {
				t.Fatalf("Tier 0 feature-test define %q rule = %q, want %q (err=%v)", def, got, FeatureMacroRuleID, err)
			}
			var fmErr *FeatureMacroError
			if !errors.As(err, &fmErr) || fmErr.Macro != name {
				t.Fatalf("Tier 0 feature-test define %q FeatureMacroError = %+v, want Macro=%q", def, fmErr, name)
			}
		}
	}

	// Non-feature-test define on Tier 0 is still refused by CP 5.12a under T-L0-MANIFEST.
	nonFeatureDir := writeManifestSlice(t, manifestJSON(2, "greenfield", "tartarus_core", `,
  "defines": ["FEATURE_X=1"]`))
	_, err := LoadManifest(nonFeatureDir)
	if err == nil {
		t.Fatal("Tier 0 manifest must reject FEATURE_X=1")
	}
	if got := ManifestRuleID(err); got != "T-L0-MANIFEST" {
		t.Fatalf("non-feature-test Tier 0 define rule = %q, want T-L0-MANIFEST (err=%v)", got, err)
	}
}

// TestFeatureMacroRejectedTier0CFlags (CP 8.44, Q39b): Tier 0 manifests reject
// feature-test macros in legacy_oracle.cflags and in any extra-flag field, and
// both negative fixtures on disk fail with T-L0-FEATURE-MACRO.
func TestFeatureMacroRejectedTier0CFlags(t *testing.T) {
	cflagCases := []struct {
		name      string
		extraJSON string
		wantMacro string
	}{
		{
			name:      "oracle_attached_D",
			extraJSON: `, "legacy_oracle": {"dialect": "c11", "sources": ["old.c"], "cflags": ["-D_GNU_SOURCE"]}`,
			wantMacro: "_GNU_SOURCE",
		},
		{
			name:      "oracle_attached_D_val",
			extraJSON: `, "legacy_oracle": {"dialect": "c11", "sources": ["old.c"], "cflags": ["-D_POSIX_C_SOURCE=200809L"]}`,
			wantMacro: "_POSIX_C_SOURCE",
		},
		{
			name:      "oracle_split_D",
			extraJSON: `, "legacy_oracle": {"dialect": "c11", "sources": ["old.c"], "cflags": ["-D", "_BSD_SOURCE"]}`,
			wantMacro: "_BSD_SOURCE",
		},
		{
			name:      "oracle_U",
			extraJSON: `, "legacy_oracle": {"dialect": "c11", "sources": ["old.c"], "cflags": ["-U_DEFAULT_SOURCE"]}`,
			wantMacro: "_DEFAULT_SOURCE",
		},
		{
			name:      "oracle_Wp",
			extraJSON: `, "legacy_oracle": {"dialect": "c11", "sources": ["old.c"], "cflags": ["-Wp,-D_XOPEN_SOURCE=700"]}`,
			wantMacro: "_XOPEN_SOURCE",
		},
		{
			name:      "oracle_Xpreprocessor",
			extraJSON: `, "legacy_oracle": {"dialect": "c11", "sources": ["old.c"], "cflags": ["-Xpreprocessor", "-D__STDC_WANT_LIB_EXT1__=1"]}`,
			wantMacro: "__STDC_WANT_LIB_EXT1__",
		},
		{
			name:      "top_level_cflags",
			extraJSON: `, "cflags": ["-D_GNU_SOURCE"]`,
			wantMacro: "_GNU_SOURCE",
		},
		{
			name:      "top_level_extra_flags",
			extraJSON: `, "extra_flags": ["-D", "_POSIX_C_SOURCE=200809L"]`,
			wantMacro: "_POSIX_C_SOURCE",
		},
	}

	for _, tc := range cflagCases {
		t.Run(tc.name, func(t *testing.T) {
			mode, triage := "greenfield", "tartarus_core"
			if strings.Contains(tc.extraJSON, "legacy_oracle") {
				mode, triage = "brownfield", "extract_core"
			}
			dir := writeManifestSlice(t, manifestJSON(2, mode, triage, tc.extraJSON))
			_, err := LoadManifest(dir)
			if err == nil {
				t.Fatalf("Tier 0 manifest accepted %s", tc.name)
			}
			if got := ManifestRuleID(err); got != FeatureMacroRuleID {
				t.Fatalf("%s rule = %q, want %q (err=%v)", tc.name, got, FeatureMacroRuleID, err)
			}
			var fmErr *FeatureMacroError
			if !errors.As(err, &fmErr) || fmErr.Macro != tc.wantMacro {
				t.Fatalf("%s FeatureMacroError = %+v, want Macro=%q", tc.name, fmErr, tc.wantMacro)
			}
		})
	}

	// Verify both checked-in negative fixtures fail LoadManifest with T-L0-FEATURE-MACRO.
	for _, fx := range []struct {
		dir       string
		wantMacro string
	}{
		{"106_feature_macro_define", "_POSIX_C_SOURCE"},
		{"107_feature_macro_cflag", "_GNU_SOURCE"},
	} {
		_, err := LoadManifest(filepath.Join("..", "..", "testdata", "negative", fx.dir))
		if err == nil {
			t.Fatalf("fixture %s unexpectedly loaded", fx.dir)
		}
		if got := ManifestRuleID(err); got != FeatureMacroRuleID {
			t.Fatalf("fixture %s rule = %q, want %q (err=%v)", fx.dir, got, FeatureMacroRuleID, err)
		}
		if !strings.Contains(err.Error(), fx.wantMacro) {
			t.Fatalf("fixture %s error %q does not name %q", fx.dir, err, fx.wantMacro)
		}
	}
}

// TestFeatureMacroAllowedTier1To3 (CP 8.44, Q39b): Tiers 1-3 keep their
// feature-test macros in defines and the oracle's cflags.
func TestFeatureMacroAllowedTier1To3(t *testing.T) {
	tiers := []string{ComplianceC89LP64, ComplianceC11Strict, ComplianceGNU11Linux}
	for _, tier := range tiers {
		t.Run(tier, func(t *testing.T) {
			body := manifestJSON(2, "brownfield", "extract_core", fmt.Sprintf(`,
  "compliance": %q,
  "compliance_reason": "Tier 1-3 slice intentionally keeps platform feature-test macros",
  "defines": ["_POSIX_C_SOURCE=200809L", "__STDC_WANT_LIB_EXT1__=1"],
  "legacy_oracle": {"dialect": "c11", "sources": ["old.c"], "cflags": ["-D_GNU_SOURCE"]}`, tier))
			dir := writeManifestSlice(t, body)
			m, err := LoadManifest(dir)
			if err != nil {
				t.Fatalf("tier %s manifest with feature-test macros rejected: %v", tier, err)
			}
			if len(m.Defines) != 2 || m.LegacyOracle == nil || len(m.LegacyOracle.CFlags) != 1 {
				t.Fatalf("tier %s manifest dropped defines/cflags: defines=%v oracle=%+v", tier, m.Defines, m.LegacyOracle)
			}
			// There is no top-level cflags: it was accepted and ignored until
			// CP 9.13c, so a macro set there never reached a compiler.
			dead := strings.Replace(body, `"defines":`, `"cflags": ["-D_GNU_SOURCE"], "defines":`, 1)
			if _, err := LoadManifest(writeManifestSlice(t, dead)); err == nil || !strings.Contains(err.Error(), `unknown field "cflags"`) {
				t.Fatalf("tier %s: err = %v, want the unused top-level cflags refused", tier, err)
			}
		})
	}
}
