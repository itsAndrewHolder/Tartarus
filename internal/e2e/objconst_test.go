package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

// objConstBaseline is docs/bench/obj-constants-baseline.json, recorded on the
// object-like #define form before CP 5.12a converted the constants.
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--init", "--network=none",
		"--memory=1g", "--cpus=2", "--pids-limit=128", "--ulimit", "core=1:1",
		"-v", dir+":/w", "-w", "/w", "--entrypoint", "/bin/sh", image, "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("docker %q: %v\n%s", script, err, out)
	}
	return string(out)
}

// TestObjConstZeroCostE2E (CP 5.12a) proves the move from object-like macros
// to enums and typed const objects costs nothing: per-lane literal folding
// leaves Open Watcom an immediate operand, every core keeps its L4-size and
// L4-asm-check shape against the recorded baseline, no Rule 8.9 or
// unused-object finding appears, the benches stay at >= 1.00x within their
// A/A band, and the export ships the same tartarus_types.h as include/.
// Timing subtests belong on a quiet host (keep other work off the bench CPU).
func TestObjConstZeroCostE2E(t *testing.T) {
	bin, image, root := requireE2E(t)
	raw, err := os.ReadFile(filepath.Join(root, "docs", "bench", "obj-constants-baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	var base objConstBaseline
	if err := json.Unmarshal(raw, &base); err != nil || base.Schema != "obj-constants-baseline/1" {
		t.Fatalf("baseline: %v (schema %q)", err, base.Schema)
	}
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
		for _, n := range names {
			dir := filepath.Join(root, base.Cores[n].Dir)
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
						if b, ok := base.TextSize[s.Lane][n]; ok && s.Text > b {
							t.Errorf("%s %s: text %d > baseline %d", n, s.Lane, s.Text, b)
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
	})

	// Speed: baseline median / current median stays at or above the low edge
	// of the baseline's own A/A band (1.00x within noise).
	t.Run("bench", func(t *testing.T) {
		for _, n := range names {
			c := base.Cores[n]
			if c.Bench == nil || c.AABand == nil {
				continue
			}
			var rep struct {
				Benches []struct {
					Median float64 `json:"median"`
				} `json:"benches"`
			}
			runObjConstJSON(t, bin, image, &rep, "bench", filepath.Join(root, c.Dir), "--json", "--image", image)
			if len(rep.Benches) == 0 || rep.Benches[0].Median <= 0 {
				t.Errorf("%s: no bench median", n)
				continue
			}
			ratio := c.Bench.Median / rep.Benches[0].Median
			t.Logf("%s: %.0f -> %.0f cycles, %.3fx (A/A band %.3f..%.3f)", n, c.Bench.Median,
				rep.Benches[0].Median, ratio, c.AABand.RatioMin, c.AABand.RatioMax)
			if ratio < c.AABand.RatioMin {
				t.Errorf("%s: %.3fx is below the A/A band floor %.3f", n, ratio, c.AABand.RatioMin)
			}
		}
	})

	// The export ships the generated host header unchanged.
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
		want, err := os.ReadFile(filepath.Join(root, "include", "tartarus_types.h"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("exported tartarus_types.h differs from include/tartarus_types.h")
		}
		if bytes.Contains(got, []byte("#define T_FALSE")) || !bytes.Contains(got, []byte("enum { T_FALSE = 0, T_TRUE = 1 };")) {
			t.Fatal("exported tartarus_types.h does not carry the boolean enum")
		}
	})
}
