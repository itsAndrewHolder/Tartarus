package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/stamp"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

const (
	portableStamp = "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=portable */\n"
	c99Stamp      = "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=needs C99 */\n"
	lp64Stamp     = "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c89_lp64 reason=needs 64-bit */\n"
)

func writeFiles(t *testing.T, files map[string]string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	return dir, paths
}

func fakeScanner(t *testing.T, ev stamp.Evidence, calls *int) {
	t.Helper()
	old := scanEvidence
	scanEvidence = func(_ context.Context, _, _ string) (stamp.Evidence, error) {
		*calls++
		return ev, nil
	}
	t.Cleanup(func() { scanEvidence = old })
}

// TestStampJustifiedPortableNeverScanned: a slice with only portable stamps
// skips the gate with the reason and never calls the scanner.
func TestStampJustifiedPortableNeverScanned(t *testing.T) {
	calls := 0
	fakeScanner(t, stamp.Evidence{Class: stamp.ClassModernC}, &calls)
	dir, paths := writeFiles(t, map[string]string{"a.c": portableStamp + "int a;\n", "a.h": portableStamp})
	m := &contract.Manifest{SchemaVersion: 2, Compliance: "portable"}
	out := runL1StampJustified(context.Background(), dir, m, paths)
	if out.Gate.Status != diag.StatusSkipped || !strings.Contains(out.Gate.Summary, "no non-portable") || calls != 0 {
		t.Fatalf("want skipped with no scanner call, got %+v (calls=%d)", out.Gate, calls)
	}
	v1 := runL1StampJustified(context.Background(), dir, &contract.Manifest{SchemaVersion: 1}, paths)
	if v1.Gate.Status != diag.StatusSkipped {
		t.Fatalf("schema_version 1 must skip, got %+v", v1.Gate)
	}
}

// TestStampJustifiedVerdicts: one scanner call per non-portable file; a
// CORE file stamped c99_strict is unjustified, MODERN_C is justified, and
// c89_lp64 uses only the named markers (no scanner).
func TestStampJustifiedVerdicts(t *testing.T) {
	m := &contract.Manifest{SchemaVersion: 2, Compliance: "c99_strict"}

	calls := 0
	fakeScanner(t, stamp.Evidence{Class: stamp.ClassCore}, &calls)
	dir, paths := writeFiles(t, map[string]string{"lazy.c": c99Stamp + "int a;\n", "p.h": portableStamp})
	out := runL1StampJustified(context.Background(), dir, m, paths)
	if out.Gate.Status != diag.StatusFail || len(out.Diags) != 1 || calls != 1 {
		t.Fatalf("want one unjustified finding and one scanner call, got %+v %+v (calls=%d)", out.Gate, out.Diags, calls)
	}
	d := out.Diags[0]
	if d.RuleID != "T-STAMP-UNJUSTIFIED" || d.File != "lazy.c" || !strings.Contains(d.Message, "class CORE: nothing here needs c99_strict") {
		t.Fatalf("unexpected diagnostic %+v", d)
	}

	calls = 0
	fakeScanner(t, stamp.Evidence{Class: stamp.ClassModernC, Flags: 1}, &calls)
	if out := runL1StampJustified(context.Background(), dir, m, paths); out.Gate.Status != diag.StatusPass || calls != 1 {
		t.Fatalf("MODERN_C must justify c99_strict, got %+v (calls=%d)", out.Gate, calls)
	}

	calls = 0
	fakeScanner(t, stamp.Evidence{Class: stamp.ClassModernC}, &calls)
	dir, paths = writeFiles(t, map[string]string{"w.c": lp64Stamp + "#include \"tartarus_u64opt.h\"\n", "n.c": lp64Stamp + "unsigned long x;\n"})
	out = runL1StampJustified(context.Background(), dir, &contract.Manifest{SchemaVersion: 2, Compliance: "c89_lp64"}, paths)
	if calls != 0 || len(out.Diags) != 1 || out.Diags[0].File != "n.c" {
		t.Fatalf("c89_lp64: want n.c unjustified with no scanner call, got %+v (calls=%d)", out.Diags, calls)
	}
}
