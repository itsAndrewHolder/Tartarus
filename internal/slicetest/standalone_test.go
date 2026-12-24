package slicetest

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// TestStandaloneImageChecks (CP 9.13c): the checks of finished cards that are
// scripts on the image. Only the cards' own Verify blocks started them.
func TestStandaloneImageChecks(t *testing.T) {
	if os.Getenv("TARTARUS_IMAGE") == "" {
		t.Skip("set TARTARUS_IMAGE (make test-image)")
	}
	scripttest.NeverReplay(t)
	for _, tc := range []struct {
		name string
		argv []string
		fail bool
		want string
	}{
		{"atomic_twins", []string{"scripts/check-atomic-twins.sh"}, false, "atomic twins: "},                                          // CP 9.6
		{"thread_twins", []string{"scripts/check-thread-twins.sh"}, false, "thread twins: "},                                          // CP 9.7
		{"runtime_recursion", []string{"scripts/lint-runtimes.sh", "--dir", "testdata/runtime_recursion"}, true, "T-L1-NO-RECURSION"}, // CP 0.13
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(tc.argv[0], tc.argv[1:]...)
			cmd.Dir = "../.."
			out, err := cmd.CombinedOutput()
			if _, exited := err.(*exec.ExitError); err != nil && !exited {
				t.Fatal(err)
			}
			if (err != nil) != tc.fail || !strings.Contains(string(out), tc.want) {
				t.Fatalf("%v: %v, want failure %v and %q:\n%s", tc.argv, err, tc.fail, tc.want, out)
			}
		})
	}
}

// TestFuzzModels (CP 7.2, 7.8, 9.13k): the fuzz harnesses of these slices
// agree with their reference models over 10,000 random operations, under ASan
// and UBSan. Only the cards' own Verify blocks started them. The "-wide" rows
// are the pool and the list with handles of two words.
func TestFuzzModels(t *testing.T) {
	for _, tool := range []string{"make", "cc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH", tool)
		}
	}
	for _, name := range []string{"t_arena", "t_map", "t_page", "t_vec", "t_pool", "t_pool-wide", "t_list", "t_list-wide"} {
		t.Run(name, func(t *testing.T) {
			slice, wide := strings.CutSuffix(name, "-wide")
			target := "fuzz-model"
			if wide {
				target = "fuzz-model-wide"
			}
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			out, err := exec.CommandContext(ctx, "make", "--no-print-directory", "-C", "../../core/"+slice, target, "STEPS=10000").CombinedOutput()
			if err != nil || !strings.Contains(string(out), target+": 10000 steps, seed 1, 0 mismatches") {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}

// TestWatcomFloatLibraries (CP 2.10a): the four 16-bit floating-point
// libraries are in the image.
func TestWatcomFloatLibraries(t *testing.T) {
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE (make test-image)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	stdout, stderr, err := docker.RunToolInSandbox(ctx, image, t.TempDir(), "sh", "-c", "cd /opt/watcom/lib286 && test -s math87l.lib && test -s mathl.lib && test -s emu87.lib && test -s noemu87.lib")
	if err != nil {
		t.Fatalf("%v\n%s%s", err, stdout, stderr)
	}
}
