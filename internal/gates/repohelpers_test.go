package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These two helpers lived in f64mul_test.go, which moved to internal/slicetest
// in CP 8.21i; the gate tests here still use them, and
// TestSliceTestCopiesMatch keeps this copy equal to the one there.

// f64Repo is the repository root seen from this package's tests.
var f64Repo = filepath.Join("..", "..")

// skipIfHostLacksM32 skips the test when a failed host `gcc -m32` build
// failed only because the 32-bit multilib is not installed: the linker cannot
// find the 32-bit libraries, or the preprocessor cannot find the 32-bit libc
// headers. Under CI (CI=true, as GitHub Actions sets) it fails instead: ci.yml installs gcc-multilib,
// so the runner must prove these claims, not skip them. Any other build
// error stays a failure for the caller.
func skipIfHostLacksM32(t *testing.T, out []byte) {
	t.Helper()
	s := string(out)
	if !strings.Contains(s, "cannot find") &&
		!strings.Contains(s, "fatal error: bits/libc-header-start.h: No such file or directory") &&
		!strings.Contains(s, "fatal error: gnu/stubs-32.h: No such file or directory") {
		return
	}
	if os.Getenv("CI") == "true" {
		t.Fatalf("CI host gcc cannot build -m32 (is gcc-multilib installed?): %s", out)
	}
	t.Skipf("host gcc cannot build -m32: %s", out)
}
