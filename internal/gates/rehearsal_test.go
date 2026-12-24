package gates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// TestDogfoodRehearsalInputs (CP 7.17a, Q6): the make dogfood red-phase
// rehearsals of t_cscan and t_json keep the red-phase contract run and a
// green run of the lock and contract gates (check --only
// L0-core-lock-verify) under the stub-derived lock; L1-L5 run on those
// sources only in the slice loop. That drops nothing because the gates L1-L5
// on the green copy would read no input the loop's run does not verify:
//   - the green copy is the slice's tree with the implementation restored,
//     so it equals the loop's copy except for the lock and state files;
//   - the lock does not depend on the implementation (the stub-derived lock
//     equals the lock of the real tree), so the kept lock gates check the
//     same pins the loop's slice carries;
//   - no verify gate except the kept lock gate reads the lock, apart from a
//     brownfield oracle trace (OracleDiffLines), which these slices have none of.
func TestDogfoodRehearsalInputs(t *testing.T) {
	repo := filepath.Join("..", "..")
	t.Run("green_copy_matches_loop", func(t *testing.T) {
		makefile, err := os.ReadFile(filepath.Join(repo, "Makefile"))
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range []struct{ slice, impl, copy string }{
			{"t_cscan", "t_cscan_lex.c", "$$TMPD/red_cscan"},
			{"t_json", "t_json.c", "$$TMPD/core/red_tjson"},
		} {
			green := `./bin/tartarus check "` + r.copy + `" --phase verify --only L0-core-lock-verify --image $(IMAGE) --json | jq -e '.status == "pass" and any(.gates[]; .name == "L0-core-lock-verify" and .status == "pass")'`
			if !strings.Contains(string(makefile), green) {
				t.Errorf("Makefile: the %s rehearsal's green run is not the lock-gate run %q", r.slice, green)
			}
			if strings.Contains(string(makefile), `./bin/tartarus check "`+r.copy+`" --phase verify --image`) {
				t.Errorf("Makefile: the %s rehearsal still runs every gate on the green copy", r.slice)
			}

			src := filepath.Join(repo, "core", r.slice)
			loop, stubbed := filepath.Join(t.TempDir(), r.slice), filepath.Join(t.TempDir(), r.slice)
			for _, d := range []string{loop, stubbed} {
				if err := copyTree(src, d); err != nil {
					t.Fatal(err)
				}
				for _, f := range []string{contract.LockFilename, contract.StateFilename} {
					_ = os.Remove(filepath.Join(d, f))
				}
			}
			stub := "/* stub */\n#include \"" + r.slice + ".h\"\n"
			if err := os.WriteFile(filepath.Join(stubbed, r.impl), []byte(stub), 0o600); err != nil {
				t.Fatal(err)
			}
			m, err := contract.LoadManifest(stubbed)
			if err != nil {
				t.Fatal(err)
			}
			stubLock, err := contract.ComputeLock(stubbed, m)
			if err != nil {
				t.Fatal(err)
			}
			m2, err := contract.LoadManifest(loop)
			if err != nil {
				t.Fatal(err)
			}
			realLock, err := contract.ComputeLock(loop, m2)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := lockPins(t, stubLock), lockPins(t, realLock); got != want {
				t.Errorf("%s: the stub-derived lock differs from the real tree's lock:\nstub %s\nreal %s", r.slice, got, want)
			}
			if len(stubLock.OracleDiffLines) != 0 || len(realLock.OracleDiffLines) != 0 {
				t.Errorf("%s: an oracle trace is read by L4-diff-exec from the lock", r.slice)
			}
			// Restore the implementation: the green copy is the loop's tree.
			impl, err := os.ReadFile(filepath.Join(src, r.impl))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(stubbed, r.impl), impl, 0o600); err != nil {
				t.Fatal(err)
			}
			a, errA := CacheTreeDigest(stubbed)
			b, errB := CacheTreeDigest(loop)
			if errA != nil || errB != nil || a != b {
				t.Errorf("%s: green copy and loop copy differ outside the lock (%v, %v)", r.slice, errA, errB)
			}
		}

		// Readers of the lock in the verify gates: only the kept lock gate
		// (layer0.go) and the oracle trace (verify.go), and what those two have
		// to look at (laneplan.go); doctor and migrate are not verify gates.
		reader := regexp.MustCompile(`contract\.(LoadLock|LockFilename)\b`)
		files, _ := filepath.Glob("*.go")
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if reader.Match(raw) && !slices.Contains([]string{"layer0.go", "verify.go", "laneplan.go", "doctor.go", "migrate.go"}, f) {
				t.Errorf("%s reads the lock: decide whether the dogfood rehearsal must run it on the green copy", f)
			}
		}
	})
}

// lockPins is the lock without the time it was taken.
func lockPins(t *testing.T, l *contract.Lockfile) string {
	t.Helper()
	c := *l
	c.LockedAt = ""
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
