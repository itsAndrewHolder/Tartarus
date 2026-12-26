package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/timing"
)

// objConstBaseline is docs/bench/obj-constants-baseline.json, recorded on the
// object-like #define form before CP 5.12a converted the constants. Since
// CP 8.21c (schema /2) its text_size rows are slice code only: linked .text
// minus the runtime-only probe's on the same lane (objConstRuntimeProbe). Since
// CP 9.13j only examples/ringbuf has rows: a core's own size is in
// docs/core-size.json, and TestConstantsCostNothingE2E checks the claim itself.
type objConstBaseline struct {
	Schema string `json:"schema"`
	Cores  map[string]struct {
		Dir   string `json:"dir"`
		Bench *struct {
			Median float64 `json:"median"`
		} `json:"bench"`
		AABand *struct {
			RatioMin float64 `json:"ratio_min"`
			RatioMax float64 `json:"ratio_max"`
		} `json:"aa_band"`
	} `json:"cores"`
	TextSize      map[string]map[string]int64    `json:"text_size"`
	AsmCheckCalls map[string]map[string][]string `json:"asm_check_calls"`
}

// objConstPreConversion is the last commit before CP 5.12a converted the
// constants (step 0 only retired findings); the paired bench times it. The
// full id lets a shallow clone (the nightly checkout) fetch exactly it.
const objConstPreConversion = "4d27dde860fb2b6fca1313d589f4d6d22d309091"

// objConstSafetyCheck is a condition that t_json got after the pre-conversion
// commit (CP 9.13j): a resumed parse has to stay in the mode it began in. The
// bench asks what typed constants cost, so the old side gets the same condition
// before it is timed (CP 9.14, Andrew 2026-12-25); without it the test timed the
// safety check, about 0.7 % of a parse of 67 bytes. The old side of t_lock links
// t_json and gets it too, but its bench parses nothing. The limit is as it was.
var objConstSafetyCheck = struct{ file, without, with string }{
	file:    "core/t_json/t_json.c",
	without: "        ok = (p->next <= max) ? T_TRUE : T_FALSE;\n",
	with:    "        ok = ((p->next <= max) && ((p->next == 0U) || (p->sup != T_JSON_NONE))) ? T_TRUE : T_FALSE;\n",
}

// addObjConstSafetyCheck puts that condition into the old tree.
func addObjConstSafetyCheck(old string) error {
	file := filepath.Join(old, filepath.FromSlash(objConstSafetyCheck.file))
	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if n := bytes.Count(src, []byte(objConstSafetyCheck.without)); n != 1 {
		return fmt.Errorf("%s of %s: the line to replace occurs %d times, want 1", objConstSafetyCheck.file, objConstPreConversion, n)
	}
	return os.WriteFile(file, bytes.Replace(src, []byte(objConstSafetyCheck.without), []byte(objConstSafetyCheck.with), 1), 0o666)
}

// objConstRuntimeProbe is the runtime-only probe (CP 8.21c): its L4-size text
// is the lane runtime, subtracted from each core's before the baseline
// compare, as TestSiteAssertGate does.
const objConstRuntimeProbe = "testdata/site_assert_bench/t_rtonly"

// objConstRounds is the number of alternating old/new bench pairs per core.
const objConstRounds = 5

// objConstGates is the part of a check report this test reads.
type objConstGates struct {
	Status string `json:"status"`
	Gates  []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Sizes  []struct {
			Lane string
			Text int64
		} `json:"sizes"`
		AsmCalls map[string][]string `json:"asm_calls"`
	} `json:"gates"`
	Diagnostics []struct {
		RuleID string `json:"rule_id"`
		File   string `json:"file"`
		Line   int    `json:"line"`
	} `json:"diagnostics"`
}

func runObjConstJSON(t *testing.T, bin, image string, v any, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "TARTARUS_IMAGE="+image)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	if err := json.Unmarshal(stdout.Bytes(), v); err != nil {
		t.Fatalf("tartarus %v: %v\nstdout:\n%.2000s\nstderr:\n%.2000s", args, err, stdout.String(), stderr.String())
	}
}

// objConstDocker runs one bounded, network-less command in the image with dir
// mounted read-write at /w.
func objConstDocker(t *testing.T, image, dir, script string) string {
	t.Helper()
	defer acquireSlot(t)() // CP 7.19b: the run's sandbox cap
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	// CP 7.15a: ContainerRunArgs adds the cleanup label (a timed-out run used
	// to leak this container), the CPU island and the core ulimit.
	args := append(docker.ContainerRunArgs(), "--network=none",
		"--memory=1g", "--cpus=2", "--pids-limit=128",
		"-v", dir+":/w", "-w", "/w", "--entrypoint", "/bin/sh", image, "-c", script)
	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("docker %q: %v\n%s", script, err, out)
	}
	return string(out)
}

// objConstSlice checks one core against the recorded baseline: L4-size,
// L4-asm-check and the MISRA pass, in that order. runtime is each lane's
// runtime-only .text.
func objConstSlice(t *testing.T, bin, image, dir, n string, base objConstBaseline, runtime map[string]int64) {
	t.Helper()
	for _, gate := range []string{"L4-size", "L4-asm-check", "L1-cppcheck-misra"} {
		var rep objConstGates
		runObjConstJSON(t, bin, image, &rep, "check", dir, "--only", gate, "--json", "--image", image)
		var found bool
		for _, g := range rep.Gates {
			if g.Name != gate {
				continue
			}
			found = true
			if g.Status != "pass" {
				t.Errorf("%s %s: status %s", n, gate, g.Status)
			}
			for _, s := range g.Sizes {
				b, ok := base.TextSize[s.Lane][n]
				if !ok {
					continue
				}
				rt, measured := runtime[s.Lane]
				if !measured {
					t.Errorf("%s %s: no runtime probe size for the lane", n, s.Lane)
				} else if s.Text-rt > b {
					t.Errorf("%s %s: slice text %d (%d - runtime %d) > baseline %d", n, s.Lane, s.Text-rt, s.Text, rt, b)
				}
			}
			if gate == "L4-asm-check" {
				for lane, calls := range base.AsmCheckCalls {
					want := calls[n]
					if want == nil {
						want = []string{}
					}
					got := g.AsmCalls[lane]
					if got == nil {
						got = []string{}
					}
					if !slices.Equal(got, want) {
						t.Errorf("%s %s: asm calls %v, baseline %v", n, lane, got, want)
					}
				}
			}
		}
		if !found {
			t.Errorf("%s: gate %s missing from the report", n, gate)
		}
		for _, d := range rep.Diagnostics {
			if d.RuleID == "T-MISRA-8.9" || strings.Contains(strings.ToLower(d.RuleID), "unused") {
				t.Errorf("%s: %s at %s:%d", n, d.RuleID, d.File, d.Line)
			}
		}
	}
}

// TestObjConstZeroCostE2E (CP 5.12a) proves the move from object-like macros
// to enums and typed const objects costs nothing: per-lane literal folding
// leaves Open Watcom an immediate operand, every slice keeps its L4-asm-check
// shape and ringbuf its L4-size against the recorded baseline, no Rule 8.9 or
// unused-object finding appears, the benches stay at >= 1.00x within noise
// against the pre-conversion tree benched in the same session, and the export ships the same tartarus_types.h as include/.
// Timing subtests belong on a quiet host (keep other work off the bench CPU).
func TestObjConstZeroCostE2E(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	raw, err := os.ReadFile(filepath.Join(root, "docs", "bench", "obj-constants-baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	var base objConstBaseline
	if err := json.Unmarshal(raw, &base); err != nil || base.Schema != "obj-constants-baseline/2" {
		t.Fatalf("baseline: %v (schema %q)", err, base.Schema)
	}
	for _, lane := range []string{"dos16", "leon3-bare", "win-llp64-clang-cl", "win-llp64-mingw", "x86_64-clang", "x86_64-gcc", "x86_64-musl"} {
		if base.TextSize[lane]["ringbuf"] <= 0 {
			t.Fatalf("baseline: no size of ringbuf on %s", lane)
		}
	}
	// CP 7.15a: check and bench write state next to the slice, so they run on
	// a copy of the tree (locks and ratchets kept, state dropped), never in
	// the repo.
	work := objConstTree(t, root)
	names := make([]string, 0, len(base.Cores))
	for n := range base.Cores {
		names = append(names, n)
	}
	slices.Sort(names)

	// The 2026-12-04 reference: wcc -ox reads an extern const from memory
	// (xor ax,ss:_K_SENT) but folds a literal into the instruction. The
	// unfolded compile is the control that shows the probe can see the load.
	t.Run("dos16_immediate", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		hdr := "#ifndef PROBE_H\n#define PROBE_H\n#include \"tartarus.h\"\nextern const t_u32 K_SENT;\n" +
			"t_u32 probe_mark(t_u32 a);\n#endif\n"
		src := "#include \"probe.h\"\nconst t_u32 K_SENT = 0x1234U;\n" +
			"t_u32 probe_mark(t_u32 a)\n{\n    return a ^ K_SENT;\n}\n"
		for name, body := range map[string]string{"probe.h": hdr, "probe.c": src} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o666); err != nil {
				t.Fatal(err)
			}
		}
		out := objConstDocker(t, image, dir, "tartarus-lint --opencode-consts /w/probe.c -- -std=c89 -I/w "+
			"-I/opt/tartarus/include/lanes/x86_64-gcc -I/opt/tartarus/include")
		var rep opencode.ConstReport
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("scan: %v\n%s", err, out)
		}
		folded, err := opencode.FoldConstants([]opencode.ConstFile{{Key: "probe.c", Body: []byte(src), Report: rep.Split("/w/probe.c")}})
		if err != nil || folded["probe.c"] == nil {
			t.Fatalf("fold: %v (changed %d files)", err, len(folded))
		}
		if err := os.WriteFile(filepath.Join(dir, "folded.c"), folded["probe.c"], 0o666); err != nil {
			t.Fatal(err)
		}
		wcc := "wcc -za -zq -ox -bt=dos -ml -i=/opt/watcom/h -i=/opt/tartarus/include/lanes/dos16 " +
			"-i=/opt/tartarus/include -i=/w -fo=/tmp/%s.o /w/%s.c >&2 && wdis /tmp/%s.o"
		dis := func(n string) string {
			return objConstDocker(t, image, dir, strings.ReplaceAll(wcc, "%s", n))
		}
		load := regexp.MustCompile(`(?m)^\s*[[:xdigit:]]+\s.*\bxor\s+\w+,\S*_K_SENT`)
		imm := regexp.MustCompile(`(?m)\bxor\s+ax,0x1234\b`)
		if plain := dis("probe"); !load.MatchString(plain) {
			t.Fatalf("control: the unfolded probe shows no memory load of _K_SENT:\n%s", plain)
		}
		got := dis("folded")
		if !imm.MatchString(got) || load.MatchString(got) {
			t.Fatalf("folded probe: want xor ax,0x1234 and no _K_SENT load:\n%s", got)
		}
	})

	// L4-size never grows, L4-asm-check calls are unchanged, and the MISRA
	// pass reports no Rule 8.9 (a typed const in the wrong scope).
	t.Run("size_calls_misra", func(t *testing.T) {
		// The lane runtime's .text, measured now; its own exact budget is
		// docs/runtime-size-budget.json (TestSiteAssertGate).
		var probe objConstGates
		runObjConstJSON(t, bin, image, &probe, "check", filepath.Join(work, filepath.FromSlash(objConstRuntimeProbe)), "--only", "L4-size", "--json", "--image", image)
		runtime := map[string]int64{}
		for _, g := range probe.Gates {
			if g.Name != "L4-size" {
				continue
			}
			if g.Status != "pass" {
				t.Fatalf("runtime probe L4-size: status %s", g.Status)
			}
			for _, s := range g.Sizes {
				runtime[s.Lane] = s.Text
			}
		}
		// CP 8.27b: the slices run side by side, each with its gates in order.
		// One after another, their 24 checks were the suite's longest chain,
		// and its last two minutes had one sandbox busy. Each gets its own
		// copy of the tree, so no check reads a dependency another one is
		// writing state into.
		for _, n := range names {
			t.Run(n, func(t *testing.T) {
				t.Parallel()
				objConstSlice(t, bin, image, filepath.Join(objConstTree(t, root), base.Cores[n].Dir), n, base, runtime)
			})
		}
	})

	// Speed, paired in one session (Andrew, 2026-12-08): a single run against
	// the recorded 20-run medians swung several percent with no code change,
	// so the pre-conversion tree is benched beside the current one. Rounds
	// alternate old,new then new,old so drift lands on both sides equally.
	// Pass (the CP 5.10 noise-aware rule): old/new median ratio >= 1.00x, or
	// below 1.00x by no more than the larger A/A spread of the two sides.
	// Both sides use the image runtime, so this times the cores' own sources;
	// TestSiteAssertGate times the runtime. The recorded baseline still serves
	// L4-size and L4-asm-check above.
	t.Run("bench", func(t *testing.T) {
		// CP 7.15a: a timing test runs in its own invocation (make
		// test-timing, the last step of make test-e2e), never beside the
		// rest of the suite's containers.
		if !timing.Selected("TestObjConstZeroCostE2E", "bench") {
			t.Skip("timing test: runs alone in make test-timing (-run '^TestObjConstZeroCostE2E$/^bench$')")
		}
		ensureObjConstPreConversion(t, root)
		old := t.TempDir()
		archive := exec.Command("git", "-C", root, "archive", objConstPreConversion)
		untar := exec.Command("tar", "-x", "-C", old)
		pipe, err := archive.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		untar.Stdin = pipe
		if err := untar.Start(); err != nil {
			t.Fatal(err)
		}
		if err := archive.Run(); err != nil {
			t.Fatalf("git archive %s: %v", objConstPreConversion, err)
		}
		if err := untar.Wait(); err != nil {
			t.Fatalf("untar %s: %v", objConstPreConversion, err)
		}
		if err := addObjConstSafetyCheck(old); err != nil {
			t.Fatal(err)
		}
		median := func(dir string) float64 {
			var rep struct {
				Benches []struct {
					Median float64 `json:"median"`
				} `json:"benches"`
			}
			runObjConstJSON(t, bin, image, &rep, "bench", dir, "--json", "--image", image)
			if len(rep.Benches) == 0 || rep.Benches[0].Median <= 0 {
				t.Fatalf("%s: no bench median", dir)
			}
			return rep.Benches[0].Median
		}
		for _, n := range names {
			c := base.Cores[n]
			if c.Bench == nil {
				continue
			}
			dirs := [2]string{filepath.Join(old, c.Dir), filepath.Join(work, c.Dir)}
			var samples [2][]float64
			measure := func() ([]float64, []float64) {
				samples = [2][]float64{}
				for round := 0; round < objConstRounds; round++ {
					for offset := 0; offset < 2; offset++ {
						side := (round + offset) % 2
						samples[side] = append(samples[side], median(dirs[side]))
					}
				}
				return samples[0], samples[1]
			}
			// CP 7.15a: the CP 5.10 rule (old/new >= 1 - A/A spread) plus a
			// 5% ceiling on the spread; above it, one more measurement, then
			// "timing inconclusive" (a failure, never a pass or a skip).
			r, tries := timing.JudgeWithRetry(measure)
			t.Logf("%s: old %.0f, new %.0f cycles (medians of %d paired rounds, measurement %d): %s",
				n, timing.Median(samples[0]), timing.Median(samples[1]), objConstRounds, tries, r)
			switch r.Verdict {
			case timing.Fail:
				t.Errorf("%s: %.4fx is below 1.00x by more than the A/A spread %.2f%%", n, r.Ratio, 100*r.Noise)
			case timing.Inconclusive:
				t.Errorf("%s: %s (%s)", n, timing.InconclusiveMessage, r)
			}
		}
	})

	// The export ships the host lane's generated header unchanged (CP 8.13: the
	// lane copy, which on an LP64 host also carries t_u64n; include/'s fallback
	// copy omits it so 32-bit harness builds stay valid).
	t.Run("export_types_parity", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "x")
		var rep struct {
			Files []string `json:"files"`
		}
		runObjConstJSON(t, bin, image, &rep, "export", filepath.Join(root, "core", "t_sha256"),
			"--out", out, "--modular", "--no-verify", "--json")
		got, err := os.ReadFile(filepath.Join(out, "tartarus_types.h"))
		if err != nil {
			t.Fatalf("export files %v: %v", rep.Files, err)
		}
		want, err := os.ReadFile(filepath.Join(root, "include", "lanes", lanes.HostLane, "tartarus_types.h"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("exported tartarus_types.h differs from the host lane's include/lanes copy")
		}
		if bytes.Contains(got, []byte("#define T_FALSE")) || !bytes.Contains(got, []byte("enum { T_FALSE = 0, T_TRUE = 1 };")) {
			t.Fatal("exported tartarus_types.h does not carry the boolean enum")
		}
	})
}

// objConstTree copies what the objconst cores need into a fresh git tree:
// core/ (dependencies resolve as ../<slice>), examples/ringbuf and the specs
// the gates read, with locks and ratchets kept and run state dropped.
func objConstTree(t *testing.T, root string) string {
	t.Helper()
	dst := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dst).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	for _, rel := range []string{"core", filepath.Join("examples", "ringbuf"), filepath.Join("docs", "specs"), filepath.Join("docs", "cleanroom"), filepath.FromSlash(objConstRuntimeProbe)} {
		src := filepath.Join(root, rel)
		if _, err := os.Stat(src); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			r, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if d.IsDir() {
				return os.MkdirAll(filepath.Join(dst, r), 0o755)
			}
			if d.Name() == contract.StateFilename || !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(dst, r), data, info.Mode().Perm())
		})
		if err != nil {
			t.Fatalf("copy %s: %v", rel, err)
		}
	}
	return dst
}

// ensureObjConstPreConversion makes the pre-conversion commit available to
// git archive. A shallow clone (the nightly's actions/checkout) lacks it, so
// fetch exactly that commit from origin; if that fails the bench fails, it is
// never skipped.
func ensureObjConstPreConversion(t *testing.T, root string) {
	t.Helper()
	if exec.Command("git", "-C", root, "cat-file", "-e", objConstPreConversion+"^{commit}").Run() == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", root, "fetch", "--no-tags", "--depth=1", "origin", objConstPreConversion).CombinedOutput()
	if err != nil {
		t.Fatalf("pre-conversion commit %s is not in this clone and fetching it failed: %v\n%s", objConstPreConversion, err, out)
	}
}
