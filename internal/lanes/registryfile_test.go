package lanes

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestRegistryFileInSync keeps arch/lanes.json equal to the Go registry
// (CP 6.5): shell checks read the file, the build reads the registry.
func TestRegistryFileInSync(t *testing.T) {
	want, err := JSON()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", filepath.FromSlash(RegistryFile))
	if os.Getenv("TARTARUS_UPDATE_LANES") == "1" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (regenerate with TARTARUS_UPDATE_LANES=1 go test ./internal/lanes)", RegistryFile, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is stale: regenerate with TARTARUS_UPDATE_LANES=1 go test ./internal/lanes", RegistryFile)
	}
}

// TestU64BackendRecord: every lane names a backend, and native only on a
// 64-bit unsigned long LP64 lane (the profile cross-check lives in
// internal/gates TestU64BackendProfile).
func TestU64BackendRecord(t *testing.T) {
	native := 0
	for _, l := range All() {
		switch l.U64Backend {
		case U64Pair:
		case U64Native:
			native++
			if l.UnsignedLongBits != 64 || l.DataModel != DataModelLP64 {
				t.Errorf("lane %s claims native t_u64 with %d-bit unsigned long (%s)", l.Name, l.UnsignedLongBits, l.DataModel)
			}
		default:
			t.Errorf("lane %s has unknown u64_backend %q", l.Name, l.U64Backend)
		}
		wantBits := 32
		if l.DataModel == DataModelLP64 {
			wantBits = 64
		}
		if l.UnsignedLongBits != wantBits {
			t.Errorf("lane %s: unsigned_long_bits %d, data model %s says %d", l.Name, l.UnsignedLongBits, l.DataModel, wantBits)
		}
		if got, _ := l.Field("u64_backend"); got != l.U64Backend {
			t.Errorf("lane %s: Field(u64_backend) = %q, record %q", l.Name, got, l.U64Backend)
		}
	}
	if native == 0 {
		t.Error("no lane selects the native t_u64 backend")
	}
}
