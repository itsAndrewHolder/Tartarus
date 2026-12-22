package upgrade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func copySlice(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == contract.StateFilename {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestBuildRefusesOtherTargets(t *testing.T) {
	if _, err := Build(t.TempDir(), "0.5.0", false); err == nil || !strings.Contains(err.Error(), "only to 0.4.0") {
		t.Fatalf("want refusal, got %v", err)
	}
}

// TestUpgradeRingbufUnit: plan, apply, idempotence, budget untouched, the
// migrated manifest keeps every other field and key order.
func TestUpgradeRingbufUnit(t *testing.T) {
	dir := copySlice(t, filepath.Join("..", "..", "examples", "ringbuf"))
	before, _ := os.ReadFile(filepath.Join(dir, contract.ManifestFilename))
	p, err := Build(dir, Target, false)
	if err != nil || p.NoChanges || len(p.Steps) != 6 {
		t.Fatalf("plan %+v %v", p, err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, contract.ManifestFilename))
	if string(before) != string(after) {
		t.Fatal("Build must not write")
	}
	if err := Apply(p); err != nil {
		t.Fatal(err)
	}
	m, err := contract.LoadManifest(dir)
	if err != nil || m.SchemaVersion != 2 || m.TartarusVersion != Target || m.Compliance != "portable" || m.Name != "ringbuf" {
		t.Fatalf("migrated manifest %+v %v", m, err)
	}
	if err := contract.VerifyLock(dir, m); err != nil {
		t.Fatalf("new lock must verify: %v", err)
	}
	bench, err := os.ReadFile(filepath.Join(dir, "bench_ringbuf.c"))
	if err != nil || !strings.HasPrefix(string(bench), "/* @tartarus-file version=0.4.0 schema=2 ") {
		t.Fatalf("upgraded bench stamp: %v\n%s", err, bench)
	}

	st, _ := contract.LoadState(dir)
	if len(st.Amendments) != 1 || !st.Amendments[0].Mechanical || st.BudgetedAmendments() != 0 {
		t.Fatalf("state %+v", st)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, contract.ManifestFilename))
	if !strings.HasPrefix(string(raw), "{\n  \"schema_version\": 2,\n  \"tartarus_version\": \"0.4.0\",\n  \"compliance\": \"portable\",\n  \"name\": \"ringbuf\",") {
		t.Fatalf("layout not kept:\n%s", raw)
	}
	p2, err := Build(dir, Target, false)
	if err != nil || !p2.NoChanges {
		t.Fatalf("second run must be a no-op: %+v %v", p2, err)
	}
}

func TestMigrateManifestShapes(t *testing.T) {
	cases := map[string]string{
		"no version": "{\n  \"schema_version\": 1,\n  \"name\": \"x\"\n}\n",
		"v-tag":      "{\n    \"schema_version\": 1,\n    \"tartarus_version\": \"v0.2.0\",\n    \"name\": \"x\"\n}\n",
		"v2 old":     "{\n  \"schema_version\": 2,\n  \"tartarus_version\": \"0.2.0\",\n  \"compliance\": \"c99_strict\",\n  \"name\": \"x\"\n}\n",
	}
	for name, in := range cases {
		out, err := migrateManifest([]byte(in))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var m map[string]any
		if err := json.Unmarshal(out, &m); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		if m["schema_version"] != 2.0 || m["tartarus_version"] != Target || m["compliance"] == nil || m["name"] != "x" {
			t.Fatalf("%s: %v", name, m)
		}
		if name == "v2 old" && m["compliance"] != "c99_strict" {
			t.Fatalf("a v2 tier must be kept: %v", m)
		}
	}
}

func TestRenamesTableParses(t *testing.T) {
	var table []Rename
	if err := json.Unmarshal(renamesJSON, &table); err != nil || len(table) != 0 {
		t.Fatalf("renames.json must be an empty list in 3.12: %v %v", table, err)
	}
}

// TestUpgradeUnlockedSlice: a slice with no lock still migrates (its changes
// are checked) and no lock is written; the contract phase locks it later.
func TestUpgradeUnlockedSlice(t *testing.T) {
	dir := copySlice(t, filepath.Join("..", "..", "examples", "ringbuf"))
	if err := os.Remove(filepath.Join(dir, contract.LockFilename)); err != nil {
		t.Fatal(err)
	}
	p, err := Build(dir, Target, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(p); err != nil || !p.Unlocked || p.NewDigest != "" {
		t.Fatalf("unlocked apply: %+v %v", p, err)
	}
	if _, err := os.Stat(filepath.Join(dir, contract.LockFilename)); !os.IsNotExist(err) {
		t.Fatal("no lock may be written for an unlocked slice")
	}
	if p2, _ := Build(dir, Target, false); !p2.NoChanges {
		t.Fatal("second run must be a no-op")
	}
}

// TestUpgradeKeepsOracleTrace: the re-pin keeps the locked oracle_diff_lines.
func TestUpgradeKeepsOracleTrace(t *testing.T) {
	dir := copySlice(t, filepath.Join("..", "..", "examples", "ringbuf"))
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	trace := []string{"T_DIFF case=1 out=2"}
	lf, err := contract.ComputeLockWithOracle(dir, m, trace)
	if err != nil {
		t.Fatal(err)
	}
	old, err := contract.LoadLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf.CarryAmendments(old)
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	p, err := Build(dir, Target, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(p); err != nil {
		t.Fatal(err)
	}
	nl, err := contract.LoadLock(dir)
	if err != nil || len(nl.OracleDiffLines) != 1 || nl.OracleDiffLines[0] != trace[0] {
		t.Fatalf("oracle trace lost: %+v %v", nl, err)
	}
}

// TestUpgradeRollsBack: when the lock cannot be written the migrated files
// are restored, so a second run still sees the original slice.
func TestUpgradeRollsBack(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file modes")
	}
	dir := copySlice(t, filepath.Join("..", "..", "examples", "ringbuf"))
	before := map[string]string{}
	for _, f := range []string{contract.ManifestFilename, "ringbuf.h", "ringbuf.c", "test_ringbuf.c"} {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		before[f] = string(b)
	}
	// A directory where the state file goes makes SaveState fail after the
	// files and the lock were written.
	if err := os.Mkdir(filepath.Join(dir, contract.StateFilename), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := Build(dir, Target, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(p); err == nil {
		t.Fatal("apply must fail")
	}
	for f, b := range before {
		got, _ := os.ReadFile(filepath.Join(dir, f))
		if string(got) != b {
			t.Fatalf("%s not rolled back", f)
		}
	}
	m, _ := contract.LoadManifest(dir)
	if err := contract.VerifyLock(dir, m); err != nil {
		t.Fatalf("old lock must still verify: %v", err)
	}
}

func TestMigrateManifestRefusesOddLayout(t *testing.T) {
	for _, in := range []string{
		`{"schema_version": 1, "tartarus_version": "0.2.0", "name": "x"}`,
		"{\n  \"name\": \"x\",\n  \"tartarus_version\": \"0.2.0\",\n  \"schema_version\": 1\n}\n",
	} {
		if _, err := migrateManifest([]byte(in)); err == nil {
			t.Errorf("must refuse, not half-migrate: %s", in)
		}
	}
}

// TestUpgradeLegacyMemory (CP 7.1): a locked slice that declares the removed
// explicit_allocator policy upgrades mechanically to static in the manifest
// and every stamp, re-pins without spending the budget, and is idempotent.
func TestUpgradeLegacyMemory(t *testing.T) {
	dir := copySlice(t, filepath.Join("..", "..", "examples", "ringbuf"))
	mp := filepath.Join(dir, contract.ManifestFilename)
	raw, err := os.ReadFile(mp)
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.Replace(string(raw), `"memory": "no_alloc"`, `"memory": "explicit_allocator"`, 1)
	if legacy == string(raw) {
		t.Fatal("fixture has no memory line to rewrite")
	}
	if err := os.WriteFile(mp, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := contract.LoadManifest(dir); err == nil {
		t.Fatal("explicit_allocator must be rejected by the normal loader")
	}
	m, err := contract.LoadManifestLegacy(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := append([]string{m.Header}, m.AllSources()...)
	files = append(files, m.Tests...)
	files = append(files, m.Benches...)
	for _, f := range files {
		p := filepath.Join(dir, f)
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(b), " mem=no_alloc ", " mem=explicit_allocator ", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lf, err := contract.ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	old, err := contract.LoadLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf.CarryAmendments(old)
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}

	p, err := Build(dir, Target, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(p); err != nil {
		t.Fatal(err)
	}
	nm, err := contract.LoadManifest(dir)
	if err != nil || nm.Memory != contract.MemoryStatic {
		t.Fatalf("upgraded manifest memory: %+v %v", nm, err)
	}
	if err := contract.VerifyLock(dir, nm); err != nil {
		t.Fatalf("re-pinned lock must verify: %v", err)
	}
	nl, err := contract.LoadLock(dir)
	if err != nil || nl.Memory != contract.MemoryStatic {
		t.Fatalf("lock memory pin: %+v %v", nl, err)
	}
	for _, f := range files {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		first, _, _ := strings.Cut(string(b), "\n")
		if err := contract.CheckStampMem(first, contract.MemoryStatic); err != nil || !strings.Contains(first, " mem=static ") {
			t.Fatalf("%s stamp not upgraded: %q %v", f, first, err)
		}
	}
	st, _ := contract.LoadState(dir)
	if st.BudgetedAmendments() != 0 {
		t.Fatalf("upgrade must not spend the budget: %+v", st)
	}
	p2, err := Build(dir, Target, false)
	if err != nil || !p2.NoChanges {
		t.Fatalf("second run must be a no-op: %+v %v", p2, err)
	}
}
