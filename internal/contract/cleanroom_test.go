package contract

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func TestCleanRoomLockDrift(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v := version.Number
	write("demo.h", fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=freestanding mem=no_alloc compliance=portable */\n#ifndef DEMO_H\n#define DEMO_H\nint demo_f(void);\n#endif\n", v))
	write("demo.c", fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=freestanding mem=no_alloc compliance=portable */\n#include \"demo.h\"\nint demo_f(void) { return 0; }\n", v))
	write("test_demo.c", fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=freestanding mem=no_alloc compliance=portable */\n#include \"demo.h\"\nint main(void) { return demo_f(); }\n", v))
	write("spec.md", "# Demo Spec\n\n## Purpose\nDemo.\n")
	write("tartarus.json", fmt.Sprintf(`{
  "schema_version": 2,
  "tartarus_version": %q,
  "name": "demo",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "Lock drift test for clean_room.spec",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "clean_room": {
    "spec": "spec.md",
    "upstream": {
      "name": "ref",
      "url": "https://example.invalid/ref",
      "commit": "abcdef0",
      "license": "MIT"
    },
    "evidence_log": "evidence.json"
  },
  "unverified_boundary": "none",
  "max_retries": 3,
  "max_amendments": 1
}`, v))

	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatalf("ComputeLock: %v", err)
	}
	if lf.CleanRoomSpecHash == "" {
		t.Fatalf("expected CleanRoomSpecHash to be populated")
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatalf("WriteLock: %v", err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("VerifyLock on clean tree: %v", err)
	}

	// Mutate the locked spec and verify drift names clean_room spec.
	write("spec.md", "# Demo Spec\n\n## Purpose\nTampered.\n")
	err = VerifyLock(dir, m)
	if err == nil || !strings.Contains(err.Error(), "clean_room spec") {
		t.Fatalf("expected clean_room spec drift error, got: %v", err)
	}

	// Schema v1 must reject clean_room.
	write("tartarus.json", fmt.Sprintf(`{
  "schema_version": 1,
  "tartarus_version": %q,
  "name": "demo",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "v1 reject test",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "clean_room": {
    "spec": "spec.md",
    "upstream": {"name": "r", "url": "u", "commit": "c", "license": "MIT"},
    "evidence_log": "evidence.json"
  },
  "unverified_boundary": "none",
  "max_retries": 3,
  "max_amendments": 1
}`, v))
	if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "schema_version 2") {
		t.Fatalf("expected v1 rejection of clean_room, got: %v", err)
	}

	// Path traversal escaping the slice/repo boundary must be rejected.
	write("tartarus.json", fmt.Sprintf(`{
  "schema_version": 2,
  "tartarus_version": %q,
  "name": "demo",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "traversal reject test",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "clean_room": {
    "spec": "../../../../../../etc/passwd",
    "upstream": {"name": "r", "url": "u", "commit": "c", "license": "MIT"},
    "evidence_log": "evidence.json"
  },
  "unverified_boundary": "none",
  "max_retries": 3,
  "max_amendments": 1
}`, v))
	if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "escapes repository boundary") {
		t.Fatalf("expected traversal rejection, got: %v", err)
	}
}

// CP 4.0b: inside the sandbox only the slice is mounted, so a repository-level
// clean_room.spec (../../docs/specs/x.md) cannot resolve there. The runner's
// loader checks shape only; the host loader still enforces the boundary.
func TestCleanRoomSandboxLoaderSkipsResolution(t *testing.T) {
	dir := t.TempDir()
	// Give this fixture its own boundary even if the parent temporary
	// directory belongs to another checkout.
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	v := version.Number
	files := map[string]string{
		"demo.h":      fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=freestanding mem=no_alloc compliance=portable */\n#ifndef DEMO_H\n#define DEMO_H\nint demo_f(void);\n#endif\n", v),
		"demo.c":      fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=freestanding mem=no_alloc compliance=portable */\n#include \"demo.h\"\nint demo_f(void) { return 0; }\n", v),
		"test_demo.c": fmt.Sprintf("/* @tartarus-file version=%s schema=2 env=freestanding mem=no_alloc compliance=portable */\n#include \"demo.h\"\nint main(void) { return demo_f(); }\n", v),
	}
	manifest := func(spec string) string {
		return fmt.Sprintf(`{"schema_version": 2, "tartarus_version": %q, "name": "demo",
  "mode": "greenfield", "triage": "tartarus_core", "purpose": "sandbox loader test",
  "env": "freestanding", "concurrency": "pure", "memory": "no_alloc", "compliance": "portable",
  "header": "demo.h", "sources": ["demo.c"], "tests": ["test_demo.c"],
  "clean_room": {"spec": %q, "upstream": {"name": "ref", "url": "https://example.invalid/ref",
    "commit": "abcdef0", "license": "MIT"}, "evidence_log": "../../docs/cleanroom/demo.json"},
  "unverified_boundary": "none", "max_retries": 3, "max_amendments": 1}`, v, spec)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(spec string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(manifest(spec)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("../../docs/specs/demo.md")
	if _, err := LoadManifestInSandbox(dir); err != nil {
		t.Fatalf("LoadManifestInSandbox rejected a repo-level spec path: %v", err)
	}
	if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "escapes repository boundary") {
		t.Fatalf("LoadManifest must still enforce the boundary, got %v", err)
	}
	for _, dirLike := range []string{".", "../../docs/", ".."} {
		write(dirLike)
		if _, err := LoadManifestInSandbox(dir); err == nil || !strings.Contains(err.Error(), "must name a file") {
			t.Fatalf("LoadManifestInSandbox must reject directory-shaped spec %q, got %v", dirLike, err)
		}
	}
	write("/abs/spec.md")
	if _, err := LoadManifestInSandbox(dir); err == nil || !strings.Contains(err.Error(), "must be a relative path") {
		t.Fatalf("LoadManifestInSandbox must still reject an absolute path, got %v", err)
	}
}
