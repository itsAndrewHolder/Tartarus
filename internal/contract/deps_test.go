package contract

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTestSlice(t *testing.T, root, name string, deps []string, lockIt bool) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	hdr := name + ".h"
	src := name + ".c"
	tst := "test_" + name + ".c"
	_ = os.WriteFile(filepath.Join(dir, hdr), []byte("#ifndef "+strings.ToUpper(name)+"_H\n#define "+strings.ToUpper(name)+"_H\nint "+name+"_fn(void);\n#endif\n"), 0644)
	_ = os.WriteFile(filepath.Join(dir, src), []byte("#include \""+hdr+"\"\nint "+name+"_fn(void) { return 1; }\n"), 0644)
	_ = os.WriteFile(filepath.Join(dir, tst), []byte("#include \""+hdr+"\"\nint main(void) { return "+name+"_fn() == 1 ? 0 : 1; }\n"), 0644)

	m := Manifest{
		SchemaVersion:      1,
		TartarusVersion:    "0.2.0",
		Name:               name,
		Mode:               "greenfield",
		Triage:             "tartarus_core",
		Purpose:            "test slice " + name,
		Env:                "freestanding",
		Concurrency:        "pure",
		Memory:             "no_alloc",
		Header:             hdr,
		Sources:            []string{src},
		Tests:              []string{tst},
		Deps:               deps,
		UnverifiedBoundary: "none",
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestFilename), data, 0644); err != nil {
		t.Fatal(err)
	}
	if lockIt {
		loaded, err := LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		lf, err := ComputeLock(dir, loaded)
		if err != nil {
			t.Fatal(err)
		}
		if err := WriteLock(dir, lf); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestResolveDepsTransitiveAndLockPinning(t *testing.T) {
	tmp := t.TempDir()
	_ = makeTestSlice(t, tmp, "dep_c", nil, true)
	_ = makeTestSlice(t, tmp, "dep_b", []string{"../dep_c"}, true)
	dirA := makeTestSlice(t, tmp, "slice_a", []string{"../dep_b"}, true)

	mA, err := LoadManifest(dirA)
	if err != nil {
		t.Fatalf("LoadManifest A: %v", err)
	}
	deps, err := ResolveDeps(dirA, mA)
	if err != nil {
		t.Fatalf("ResolveDeps A: %v", err)
	}
	if len(deps) != 2 || deps[0].Name != "dep_c" || deps[1].Name != "dep_b" {
		t.Fatalf("unexpected topological order: %+v", deps)
	}
	if err := VerifyDepsLocked(deps); err != nil {
		t.Fatalf("VerifyDepsLocked: %v", err)
	}
	if err := VerifyLock(dirA, mA); err != nil {
		t.Fatalf("VerifyLock A: %v", err)
	}

	// Tamper dep_c header and ensure VerifyLock A detects T-L0-DEP-DRIFT
	if err := os.WriteFile(filepath.Join(tmp, "dep_c", "dep_c.h"), []byte("/* tampered */\n"), 0644); err != nil {
		t.Fatal(err)
	}
	err = VerifyLock(dirA, mA)
	var dl *DepLockError
	if !errors.As(err, &dl) || dl.RuleID != "T-L0-DEP-DRIFT" {
		t.Fatalf("expected T-L0-DEP-DRIFT, got: %v", err)
	}
}

func TestResolveDepsUnlocked(t *testing.T) {
	tmp := t.TempDir()
	_ = makeTestSlice(t, tmp, "dep_u", nil, false)
	dirA := makeTestSlice(t, tmp, "slice_u", []string{"../dep_u"}, false)

	mA, err := LoadManifest(dirA)
	if err != nil {
		t.Fatal(err)
	}
	deps, err := ResolveDeps(dirA, mA)
	if err != nil {
		t.Fatal(err)
	}
	err = VerifyDepsLocked(deps)
	var dl *DepLockError
	if !errors.As(err, &dl) || dl.RuleID != "T-L0-DEP-UNLOCKED" {
		t.Fatalf("expected T-L0-DEP-UNLOCKED, got: %v", err)
	}
}

func TestResolveDepsCycleAndDuplicateName(t *testing.T) {
	tmp := t.TempDir()
	dirX := makeTestSlice(t, tmp, "cyc_x", []string{"../cyc_y"}, false)
	_ = makeTestSlice(t, tmp, "cyc_y", []string{"../cyc_x"}, false)

	mX, err := LoadManifest(dirX)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveDeps(dirX, mX); err == nil || !strings.Contains(err.Error(), "dependency cycle") {
		t.Fatalf("expected dependency cycle error, got: %v", err)
	}

	// Duplicate name collision
	dupRoot := t.TempDir()
	_ = makeTestSlice(t, filepath.Join(dupRoot, "d1"), "same_name", nil, true)
	_ = makeTestSlice(t, filepath.Join(dupRoot, "d2"), "same_name", nil, true)
	parentDir := makeTestSlice(t, dupRoot, "parent", []string{"../d1/same_name", "../d2/same_name"}, false)
	mP, err := LoadManifest(parentDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveDeps(parentDir, mP); err == nil || !strings.Contains(err.Error(), "duplicate dependency name") {
		t.Fatalf("expected duplicate dependency name error, got: %v", err)
	}
}
