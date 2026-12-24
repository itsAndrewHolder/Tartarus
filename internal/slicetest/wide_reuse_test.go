package slicetest

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
)

// TestWideReuseProofsE2E (CP 9.13k): the proofs that no wide handle is given
// out twice fail when one is. The faults are slips in one place that the unit
// tests miss: a generation that is handed out again, at a value nobody
// thinks of, or taken from the neighbour. L5-cbmc cannot run them, since the
// lock refuses generated code that was edited, so the prover runs here with
// the gate's checks. The code as it is passes, so a setup that cannot build
// is no find.
func TestWideReuseProofsE2E(t *testing.T) {
	if os.Getenv("TARTARUS_E2E") == "" {
		t.Skip("set TARTARUS_E2E=1: five proofs take about a minute")
	}
	pool := "gen_next(p->frames[f][i].gen)"
	for _, tc := range []struct {
		name, core, harness string
		// In the function that starts at in, old becomes planted; "" plants nothing.
		in, old, planted string
	}{
		{"pool", "t_pool", "formal_t_pool_wide_gen.c", "", "", ""},
		{"list", "t_list", "formal_t_list_wide_leave.c", "", "", ""},
		{"pool_free_at_255", "t_pool", "formal_t_pool_wide_gen.c", "t_pool_wide_status_t t_pool_wide_free(", pool, "gen_next((p->frames[f][i].gen == 255U) ? 254U : p->frames[f][i].gen)"},
		{"list_pop_front_at_255", "t_list", "formal_t_list_wide_leave.c", "t_list_wide_status_t t_list_wide_pop_front(", "free_slot(l, s, gen)", "free_slot(l, s, (gen == 255U) ? 254U : gen)"},
		{"list_remove_takes_the_neighbour", "t_list", "formal_t_list_wide_leave.c", "t_list_wide_status_t t_list_wide_remove(", "free_slot(l, lnk.slot, lnk.gen)", "free_slot(l, lnk.slot, (lnk.next.gen != 0U) ? lnk.next.gen : lnk.gen)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			work := t.TempDir()
			read := func(parts ...string) string {
				raw, err := os.ReadFile(filepath.Join(append([]string{f64Repo}, parts...)...))
				if err != nil {
					t.Fatal(err)
				}
				return string(raw)
			}
			copyDirForMigrateTest(t, filepath.Join(f64Repo, "include"), filepath.Join(work, "include"))
			cbmc := "cbmc --c89 -D__CPROVER__ -Iinclude/lanes/analysis -Iinclude --object-bits 12 --bounds-check --pointer-check " +
				"--div-by-zero-check --signed-overflow-check --unsigned-overflow-check --pointer-overflow-check --unwind 6 --unwinding-assertions"
			if tc.planted != "" {
				cbmc += " --stop-on-fail"
			}
			for _, d := range []string{"t_page", "t_page_shared", "t_spinlock", "t_atomic", "t_rtmath", tc.core} {
				copyDirForMigrateTest(t, filepath.Join(f64Repo, "core", d), filepath.Join(work, d))
				cbmc += " -I" + d
			}
			body := read("core", tc.core, tc.core+"_wide.c")
			if tc.planted != "" {
				from := strings.Index(body, "\n"+tc.in)
				if from < 0 || strings.Count(body[from:], tc.old) < 1 {
					t.Fatalf("%s: nothing to plant in %s", tc.old, tc.in)
				}
				at := from + strings.Index(body[from:], tc.old)
				if end := from + strings.Index(body[from:], "\n}\n"); at > end {
					t.Fatalf("%s is not in %s", tc.old, tc.in)
				}
				body = body[:at] + tc.planted + body[at+len(tc.old):]
			}
			inject := "#include \"tartarus_cprover.h\"\n"
			writeFixtureFile(t, filepath.Join(work, "container.c"), body)
			writeFixtureFile(t, filepath.Join(work, "h.c"), inject+read("core", tc.core, tc.harness))
			writeFixtureFile(t, filepath.Join(work, "verify.c"), inject+read("include", "tartarus_runtime_verify.c"))
			writeFixtureFile(t, filepath.Join(work, "shim.c"), overlapAssertShim)
			cbmc += " h.c container.c verify.c shim.c t_page/t_page.c t_page/t_page_release.c t_page/t_page_lane.c t_rtmath/t_rtmath.c"
			if tc.core == "t_pool" {
				cbmc += " t_page_shared/t_page_shared.c t_spinlock/t_spinlock.c t_atomic/t_atomic.c"
			}
			writeFixtureFile(t, filepath.Join(work, "run.sh"), cbmc+" > /tmp/log 2>&1; echo \"exit=$?\"; grep -E 'error|VERIFICATION|Violated|t_assert_fail' /tmp/log | tail -n 8\n")
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()
			stdout, stderr, err := docker.RunToolInSandbox(ctx, os.Getenv("TARTARUS_IMAGE"), work, "sh", "run.sh")
			if err != nil {
				t.Fatalf("%v\n%s\n%s", err, stdout, stderr)
			}
			want := `(?s)^exit=0\n.*VERIFICATION SUCCESSFUL`
			if tc.planted != "" {
				want = `(?s)^exit=10\n.*Violated property:.*VERIFICATION FAILED`
			}
			if !regexp.MustCompile(want).MatchString(stdout) {
				t.Fatalf("want %s, got:\n%s", want, stdout)
			}
		})
	}
}
