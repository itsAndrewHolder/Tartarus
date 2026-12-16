package slicetest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

// overlapDriver calls the CP 6.7 demonstration t_rtmath_vec_add_u32 once within the
// promise (disjoint offsets in one buffer) and once breaking it (overlapping
// offsets). The t_assert stub stands in for the lane trap: it reports and
// exits 3, so the overlapping call must never return.
const overlapDriver = `#include <stdio.h>
#include <stdlib.h>
#include "t_rtmath.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        puts("ENTRY_ASSERT");
        exit(3);
    }
}

void t_emit_u32(const char *tag, t_u32 val)
{
    printf("%s %lu\n", tag, (unsigned long)val);
}

int main(void)
{
    t_u32 buf[8] = {1U, 2U, 3U, 4U, 5U, 6U, 7U, 8U};
    t_rtmath_vec_add_u32(&buf[4], &buf[0], 4U, 0U, 4U);
    printf("disjoint_ok %lu\n", (unsigned long)buf[7]);
    t_rtmath_vec_add_u32(&buf[1], &buf[0], 1U, 0U, 4U);
    puts("OVERLAP_RETURNED");
    return 0;
}
`

// overlapHarness is the negative CBMC harness: an overlapping call within one
// buffer. CBMC must find the entry assert failing. overlapHarnessOK is the
// control: the same harness with disjoint offsets proves.
const overlapHarness = `#include "t_rtmath.h"

int main(void)
{
    t_u32 buf[6];
    t_u32 i;
    for (i = 0U; i < 6U; ++i) {
        buf[i] = t_nondet_u32();
    }
    t_rtmath_vec_add_u32(&buf[DST], &buf[0], DST, 0U, 3U);
    return 0;
}
`

// overlapAssertShim gives t_assert its open-coded meaning for the direct
// CBMC run (L5 rewrites t_assert sites itself).
const overlapAssertShim = `#include "tartarus.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail(0U);
    }
}
`

// TestOverlapEntryAssert checks the CP 6.7 non-aliasing entry assert: an
// overlapping call into core/t_rtmath's t_rtmath_vec_add_u32 trips it at run time
// (host build, strict C89) and CBMC finds the failure in a negative harness,
// while the disjoint control proves.
func TestOverlapEntryAssert(t *testing.T) {
	t.Run("overlap_trips_assert", func(t *testing.T) {
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("gcc not on PATH")
		}
		dir := t.TempDir()
		driver := filepath.Join(dir, "overlap.c")
		writeFixtureFile(t, driver, overlapDriver)
		bin := filepath.Join(dir, "overlap")
		args := []string{"-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
			"-I" + filepath.Join(root, "include", "lanes", "x86_64-gcc"),
			"-I" + filepath.Join(root, "include"),
			"-I" + filepath.Join(root, "core", "t_rtmath"),
			filepath.Join(root, "core", "t_rtmath", "t_rtmath.c"), driver, "-o", bin}
		hostCtx, hostCancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer hostCancel()
		if out, err := exec.CommandContext(hostCtx, gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, out)
		}
		out, err := exec.CommandContext(hostCtx, bin).CombinedOutput()
		var exit *exec.ExitError
		if err == nil || !errors.As(err, &exit) || exit.ExitCode() != 3 {
			t.Fatalf("overlapping call: want exit 3 from the entry assert, got %v\n%s", err, out)
		}
		if string(out) != "disjoint_ok 12\nENTRY_ASSERT\n" {
			t.Fatalf("driver output:\n%s\nwant the disjoint call to pass and the overlapping one to trap", out)
		}

		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" {
			image = "tartarus:dev"
		}
		if err := exec.Command("docker", "image", "inspect", image).Run(); err != nil {
			t.Skipf("image %s not present for the CBMC half: %v", image, err)
		}
		work := t.TempDir()
		copyDirForMigrateTest(t, filepath.Join(root, "include"), filepath.Join(work, "include"))
		copyDirForMigrateTest(t, filepath.Join(root, "core", "t_rtmath"), filepath.Join(work, "t_rtmath"))
		inject := "#include \"tartarus_cprover.h\"\n"
		verify, err := os.ReadFile(filepath.Join(root, "include", "tartarus_runtime_verify.c"))
		if err != nil {
			t.Fatal(err)
		}
		writeFixtureFile(t, filepath.Join(work, "verify.c"), inject+string(verify))
		writeFixtureFile(t, filepath.Join(work, "shim.c"), overlapAssertShim)
		// DST 1 overlaps [0, 3); DST 3 is the disjoint control.
		writeFixtureFile(t, filepath.Join(work, "neg.c"), inject+strings.ReplaceAll(overlapHarness, "DST", "1U"))
		writeFixtureFile(t, filepath.Join(work, "ok.c"), inject+strings.ReplaceAll(overlapHarness, "DST", "3U"))
		cbmc := "cbmc -I include/lanes/analysis -I include -I t_rtmath --object-bits 12 " +
			"--bounds-check --pointer-check --unsigned-overflow-check --unwind 10 --unwinding-assertions"
		script := "set -u\n" +
			cbmc + " neg.c t_rtmath/t_rtmath.c verify.c shim.c > /tmp/neg.log 2>&1; echo \"neg_exit=$?\"\n" +
			"grep -E 't_assert_fail reached.*FAILURE|VERIFICATION FAILED' /tmp/neg.log\n" +
			cbmc + " ok.c t_rtmath/t_rtmath.c verify.c shim.c > /tmp/ok.log 2>&1; echo \"ok_exit=$?\"\n" +
			"grep -E 'VERIFICATION (SUCCESSFUL|FAILED)' /tmp/ok.log\n" +
			"tail -n 30 /tmp/neg.log /tmp/ok.log >&2\n"
		writeFixtureFile(t, filepath.Join(work, "run.sh"), script)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		stdout, stderr, err := docker.RunToolInSandbox(ctx, image, work, "sh", "run.sh")
		if err != nil {
			t.Fatalf("cbmc run: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		t.Logf("CBMC:\n%s", stdout)
		for _, want := range []string{"neg_exit=10", "VERIFICATION FAILED", "ok_exit=0", "VERIFICATION SUCCESSFUL"} {
			if !strings.Contains(stdout, want) {
				t.Fatalf("CBMC: missing %q\nstdout:\n%s\nstderr:\n%s", want, stdout, stderr)
			}
		}
		if !strings.Contains(stdout, "t_assert_fail reached") {
			t.Fatalf("CBMC negative harness failed for another reason than the entry assert:\n%s\n%s", stdout, stderr)
		}
	})
}
