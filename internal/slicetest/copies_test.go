package slicetest

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// Copies of internal/gates declarations the moved tests use (CP 8.21i).
// TestSliceTestCopiesMatch in internal/gates compares each one with its
// original, so an edit to either side fails there until both agree.

// cStdArgs is internal/gates/executil.go's cStdArgs.
func cStdArgs(m *contract.Manifest) []string {
	flag, pedantic := contract.StdFlag(m)
	args := []string{flag}
	if pedantic {
		args = append(args, "-pedantic-errors")
	}
	return args
}

// fpContractOff is internal/gates/executil.go's fpContractOff.
const fpContractOff = "-ffp-contract=off"

// i386FloatArgs is internal/gates/executil.go's i386FloatArgs.
var i386FloatArgs = []string{"-msse2", "-mfpmath=sse"}

// copyDirForMigrateTest is internal/gates/migrate_test.go's helper.
func copyDirForMigrateTest(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatalf("copyDir(%s -> %s): %v", src, dst, err)
	}
}

// writeFixtureFile is internal/gates/compdb_test.go's helper.
func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// osHostFlags is internal/gates/os_test.go's helper.
func osHostFlags(std string) []string {
	return []string{"-std=" + std, "-pedantic-errors", "-O1", "-Wall", "-Wextra", "-Werror",
		"-I" + filepath.Join(f64Repo, "include", "lanes", lanes.LaneX8664GCC),
		"-I" + filepath.Join(f64Repo, "include"),
		"-I" + filepath.Join(f64Repo, "core", "t_os"),
		"-pthread",
		"-I" + filepath.Join(f64Repo, "core", "t_u64"),
		"-I" + filepath.Join(f64Repo, "core", "t_f64")}
}
