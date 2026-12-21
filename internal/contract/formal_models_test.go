package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func TestFormalModelsValidationAndLockDrift(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("a.h", "int a_get(void);\n")
	write("a.c", "#include \"a.h\"\nint a_get(void) { return 1; }\n")
	write("test_a.c", "#include \"a.h\"\nint main(void) { return a_get() - 1; }\n")
	write("formal_a.c", "#include \"a.h\"\nint main(void) { return a_get() - 1; }\n")
	write("a_cbmc.c", "#include \"a.h\"\nint a_model(void) { return 1; }\n")

	base := func() *Manifest {
		return &Manifest{
			SchemaVersion:      ManifestSchemaV2,
			TartarusVersion:    version.Number,
			Name:               "a",
			Mode:               ModeGreenfield,
			Triage:             "tartarus_core",
			Purpose:            "test formal_models",
			Env:                "freestanding",
			Concurrency:        "pure",
			Memory:             "no_alloc",
			Header:             "a.h",
			Sources:            []string{"a.c"},
			Tests:              []string{"test_a.c"},
			FormalHarnesses:    []string{"formal_a.c"},
			FormalModels:       []string{"a_cbmc.c"},
			UnverifiedBoundary: "none",
			MaxRetries:         3,
			MaxAmendments:      1,
		}
	}

	m := base()
	if err := m.Validate(dir); err != nil {
		t.Fatalf("valid formal_models rejected: %v", err)
	}

	// Reject schema v1.
	v1 := base()
	v1.SchemaVersion = ManifestSchemaV1
	if err := v1.Validate(dir); err == nil || !strings.Contains(err.Error(), "formal_models") {
		t.Fatalf("expected v1 rejection for formal_models, got %v", err)
	}

	// Reject non-.c extension.
	write("a_cbmc.S", "/* asm */\n")
	badExt := base()
	badExt.FormalModels = []string{"a_cbmc.S"}
	if err := badExt.Validate(dir); err == nil || !strings.Contains(err.Error(), ".c extension") {
		t.Fatalf("expected .c extension error, got %v", err)
	}

	// Reject duplicate entries.
	dup := base()
	dup.FormalModels = []string{"a_cbmc.c", "a_cbmc.c"}
	if err := dup.Validate(dir); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate error, got %v", err)
	}

	// Reject overlap with sources.
	overlap := base()
	overlap.FormalModels = []string{"a.c"}
	if err := overlap.Validate(dir); err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Fatalf("expected overlap error, got %v", err)
	}

	// Lock detects edits to a formal_models file.
	lock, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatalf("ComputeLock: %v", err)
	}
	if _, ok := lock.FormalModelHashes["a_cbmc.c"]; !ok {
		t.Fatalf("expected formal_model_hashes entry for a_cbmc.c, got %+v", lock.FormalModelHashes)
	}
	if err := WriteLock(dir, lock); err != nil {
		t.Fatalf("WriteLock: %v", err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("VerifyLock clean: %v", err)
	}
	write("a_cbmc.c", "#include \"a.h\"\nint a_model(void) { return 2; }\n")
	if err := VerifyLock(dir, m); err == nil || !strings.Contains(err.Error(), "a_cbmc.c") {
		t.Fatalf("expected VerifyLock drift error for a_cbmc.c, got %v", err)
	}
}
