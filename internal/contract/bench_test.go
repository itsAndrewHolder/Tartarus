package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBenchLockDrift(t *testing.T) {
	dir, m := reviewTestSlice(t)
	m.Benches = []string{"bench.c"}
	if err := m.Validate(dir); err == nil || !strings.Contains(err.Error(), "requires schema_version 2") {
		t.Fatalf("v1 benchmark validation: %v", err)
	}
	m.SchemaVersion = ManifestSchemaV2
	program := filepath.Join(dir, m.Benches[0])
	if err := os.WriteFile(program, []byte("int main(void) { return 0; }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.Validate(dir); err != nil {
		t.Fatal(err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(lf.BenchHashes) != 1 || lf.BenchHashes["bench.c"] == "" {
		t.Fatalf("missing benchmark hash: %+v", lf.BenchHashes)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, []byte("int main(void) { return 1; }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err == nil || !strings.Contains(err.Error(), "bench.c") {
		t.Fatalf("benchmark drift: %v", err)
	}
}
