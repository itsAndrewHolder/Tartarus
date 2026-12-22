package export

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/timing"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// reRestrictQual matches a restrict qualifier on a pointer declarator.
var reRestrictQual = regexp.MustCompile(`[*][[:space:]]*restrict[[:space:]]`)

func TestApplyRestrict(t *testing.T) {
	src := "/* @tartarus-export version=x */\n" +
		"/* see /* @tartarus-restrict */\n" +
		"static const char *s = \"/* @tartarus-restrict */\";\n" +
		"void f(t_u32 * /* @tartarus-restrict */ dst,\n" +
		"       const t_u32 */* @tartarus-restrict */ src, t_u32 n);\n" +
		"void g(t_u32 *p)\n{\n}\n"
	got, sites, err := applyRestrict(src)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(reRestrictQual.FindAllString(got, -1)); n != 2 {
		t.Fatalf("%d restrict qualifiers, want 2:\n%s", n, got)
	}
	want := []RestrictedParam{{Function: "f", Param: "dst"}, {Function: "f", Param: "src"}}
	if !slices.Equal(sites, want) {
		t.Fatalf("sites %v, want %v", sites, want)
	}
	if !strings.Contains(got, "\"/* @tartarus-restrict */\"") || !strings.Contains(got, "/* see /* @tartarus-restrict */") {
		t.Fatalf("a marker inside a literal or another comment was rewritten:\n%s", got)
	}
	if lines := strings.SplitN(got, "\n", 3); lines[1] != "/* "+RestrictLabel+" */" {
		t.Fatalf("label not under the provenance line: %q", lines[1])
	}
	if _, _, err := applyRestrict("void h(t_u32 /* @tartarus-restrict */ n);\n"); err == nil {
		t.Fatal("a marker on a non-pointer parameter was accepted")
	}
	if _, _, err := applyRestrict("void h(t_u32 */*@tartarus-restrict*/ p);\n"); err == nil {
		t.Fatal("a misspelt marker was skipped silently")
	}
	if _, err := Export(Options{SliceDir: filepath.Join("..", "..", "core", "t_rtmath"), OutDir: t.TempDir(),
		Version: version.Number, Std: "c89", Restrict: true}); err == nil {
		t.Fatal("--restrict without --std c99 was accepted")
	} else {
		var ee *ExportError
		if !errors.As(err, &ee) || ee.RuleID != "T-EXPORT-STD" {
			t.Fatalf("--restrict with c89: %v, want T-EXPORT-STD", err)
		}
	}
}

// exportVariant exports core/<slice> like exportStd, with Restrict set.
func exportVariant(t *testing.T, slice, std string, restrict bool) string {
	t.Helper()
	sliceDir := filepath.Join("..", "..", "core", slice)
	out := t.TempDir()
	res, err := Export(Options{
		SliceDir:   sliceDir,
		OutDir:     out,
		Version:    version.Number,
		Std:        std,
		Restrict:   restrict,
		Verify:     true,
		OpenCode:   exportTestOverlay(t, sliceDir),
		InlineScan: exportTestInline(t, sliceDir),
	})
	if err != nil {
		t.Fatalf("export %s --std %s restrict=%v: %v (%s)", slice, std, restrict, err, res.VerifyLog)
	}
	if !res.Verified || res.Restrict != restrict {
		t.Fatalf("export %s: verified=%v restrict=%v", slice, res.Verified, res.Restrict)
	}
	return out
}

func countRestrict(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		n += len(reRestrictQual.FindAll(raw, -1))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRestrictExportC99(t *testing.T) {
	t.Run("compiles_with_restrict", func(t *testing.T) {
		requireImage(t)
		src, err := os.ReadFile(filepath.Join("..", "..", "core", "t_rtmath", "t_rtmath.c"))
		if err != nil {
			t.Fatal(err)
		}
		annotated := strings.Count(string(src), RestrictMarker)
		if annotated != 2 {
			t.Fatalf("core/t_rtmath/t_rtmath.c has %d @tartarus-restrict parameters, want the 2 of the demo", annotated)
		}
		// Export verification compiles every variant standalone (C99 for the
		// --restrict .c, and the .hpp as C++).
		out := exportVariant(t, "t_rtmath", "c99", true)
		c, err := os.ReadFile(filepath.Join(out, "t_rtmath.c"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"void t_rtmath_vec_add_u32(t_u32 * restrict dst,",
			"const t_u32 * restrict src,",
			"/* " + RestrictLabel + " */",
		} {
			if !strings.Contains(string(c), want) {
				t.Fatalf("--restrict t_rtmath.c lacks %q", want)
			}
		}
		if n := countRestrict(t, out); n != annotated {
			t.Fatalf("--restrict export carries %d restrict qualifiers, want exactly the %d annotated", n, annotated)
		}
		for _, f := range []string{"t_rtmath.h", "t_rtmath.hpp"} {
			raw, err := os.ReadFile(filepath.Join(out, f))
			if err != nil {
				t.Fatal(err)
			}
			if reRestrictQual.Match(raw) {
				t.Fatalf("%s carries restrict; only the .c definitions may", f)
			}
		}
		raw, err := os.ReadFile(filepath.Join(out, "evidence", RestrictEvidenceFile))
		if err != nil {
			t.Fatal(err)
		}
		var ev restrictEvidence
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatal(err)
		}
		want := []RestrictedParam{{Function: "t_rtmath_vec_add_u32", Param: "dst"}, {Function: "t_rtmath_vec_add_u32", Param: "src"}}
		if ev.Label != RestrictLabel || !slices.Equal(ev.Qualified, want) {
			t.Fatalf("restrict evidence %+v", ev)
		}
		// Source, the default export and both plain exports carry none.
		for _, std := range []string{"c89", "c99"} {
			plain := exportVariant(t, "t_rtmath", std, false)
			if n := countRestrict(t, plain); n != 0 {
				t.Fatalf("--std %s export carries %d restrict qualifiers", std, n)
			}
			if _, err := os.Stat(filepath.Join(plain, "evidence", RestrictEvidenceFile)); err == nil {
				t.Fatalf("--std %s export has restrict evidence", std)
			}
		}
	})
}

// restrictDrivers are the consumer programs TestRestrictParity builds against
// the --std c89 and --std c99 --restrict exports of core/t_rtmath.
var restrictDrivers = map[string]string{
	"vectors.c": `#include <stdio.h>
#include "t_rtmath.h"

static t_u32 seed = 12345U;

static t_u32 next(void)
{
    seed = seed * 1103515245U + 12345U;
    return seed >> 3;
}

static t_u32 digest(const t_u32 *p, t_u32 n)
{
    t_u32 h = 2166136261U;
    t_u32 i;
    for (i = 0U; i < n; ++i) {
        h = (h ^ p[i]) * 16777619U;
    }
    return h;
}

int main(void)
{
    static t_u32 buf[64];
    static t_u32 a[33];
    static t_u32 b[33];
    t_u32 k;
    t_u32 i;
    t_u32 calls = 0U;
    for (k = 0U; k < 400U; ++k) {
        t_u32 n = next() % 17U;
        t_u32 d = next() % (64U - n + 1U);
        t_u32 s = next() % (64U - n + 1U);
        for (i = 0U; i < 64U; ++i) {
            buf[i] = next() * 7U;
        }
        if (t_ranges_disjoint(d, n, s, n) == T_TRUE) {
            t_rtmath_vec_add_u32(&buf[d], &buf[s], d, s, n);
            calls++;
            printf("one %lu %lu %lu %08lx\n", (unsigned long)n, (unsigned long)d,
                   (unsigned long)s, (unsigned long)digest(buf, 64U));
        }
    }
    for (k = 0U; k <= 33U; ++k) {
        for (i = 0U; i < 33U; ++i) {
            a[i] = next();
            b[i] = 0xFFFFFFFFU - next();
        }
        t_rtmath_vec_add_u32(a, b, 0U, k, k);
        printf("two %lu %08lx\n", (unsigned long)k, (unsigned long)digest(a, 33U));
    }
    printf("calls %lu\n", (unsigned long)calls);
    return 0;
}
`,
	"bench.c": `#define _POSIX_C_SOURCE 199309L
#include <stdio.h>
#include <time.h>
#include "t_rtmath.h"

static t_u32 dst[4096];
static t_u32 src[4096];

static unsigned long now_ns(void)
{
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (unsigned long)ts.tv_sec * 1000000000UL + (unsigned long)ts.tv_nsec;
}

int main(void)
{
    unsigned long s[21];
    unsigned long t;
    int i;
    int j;
    int r;
    for (i = 0; i < 4096; ++i) {
        dst[i] = (t_u32)i * 2654435761U;
        src[i] = (t_u32)i ^ 0x5A5A5A5AU;
    }
    /* CP 8.21k: one warm-up sample, untimed, in every process. */
    for (r = 0; r < 2000; ++r) {
        t_rtmath_vec_add_u32(dst, src, 0U, 4096U, 4096U);
    }
    for (i = 0; i < 21; ++i) {
        unsigned long t0 = now_ns();
        for (r = 0; r < 2000; ++r) {
            t_rtmath_vec_add_u32(dst, src, 0U, 4096U, 4096U);
        }
        s[i] = now_ns() - t0;
    }
    for (i = 1; i < 21; ++i) {
        for (j = i; j > 0 && s[j - 1] > s[j]; --j) {
            t = s[j];
            s[j] = s[j - 1];
            s[j - 1] = t;
        }
    }
    printf("%lu %08lx\n", s[10], (unsigned long)dst[4095]);
    return 0;
}
`,
}

// restrictBuildScript builds both consumers against both exports with gcc
// -O2 (the L4-gcc-O2 profile's optimizer), writes the assembly of
// t_rtmath_vec_add_u32, and runs the vectors.
const restrictBuildScript = `set -eu
for v in e89 e99; do
  std=c89; [ "$v" = e99 ] && std=c99
  mkdir -p /tmp/$v
  gcc -std=$std -pedantic-errors -Wall -Wextra -Werror -O2 -I $v -S $v/t_rtmath.c -o /tmp/$v/rt.s
  gcc -std=$std -pedantic-errors -Wall -Wextra -Werror -O2 -I $v -c $v/t_rtmath.c -o /tmp/$v/rt.o
  gcc -std=c99 -O2 -I $v vectors.c /tmp/$v/rt.o -o /tmp/$v/vectors
  gcc -std=c99 -O2 -I $v bench.c /tmp/$v/rt.o -o /tmp/$v/bench
  echo "== $v asm"
  awk '/^t_rtmath_vec_add_u32:/{on=1;next} on&&/^\t\.size\tt_rtmath_vec_add_u32,/{exit} on' /tmp/$v/rt.s
  echo "== $v vectors"
  /tmp/$v/vectors
done
`

// restrictWakeScript defines timed: it runs one program on the highest CPU the
// sandbox may use, once that CPU's clock is up. On a power-saving profile an
// idle CPU climbs for seconds, and a program of 0.1 s was timed on the climb:
// ten measurements out of ten had an A/A spread of 20% to 37% (CP 9.13c). The
// same wait as runOnBenchCPU's: a busy loop until the clock read 80% of its
// limit twice in a row, 20 s at most; then the A/A ceiling judges.
const restrictWakeScript = `cpu=$(taskset -cp $$ | sed 's/.*[ ,-]//')
freq=/sys/devices/system/cpu/cpu$cpu/cpufreq
timed() {
  taskset -c "$cpu" sh -c 'while :; do :; done' &
  busy=$! steady=0 n=0
  while [ "$steady" -lt 2 ] && [ "$n" -lt 40 ]; do
    sleep 0.5
    n=$((n + 1))
    cur=$(cat "$freq/scaling_cur_freq" 2>/dev/null || echo 1) max=$(cat "$freq/scaling_max_freq" 2>/dev/null || echo 1)
    if [ "$((cur * 5))" -ge "$((max * 4))" ]; then steady=$((steady + 1)); else steady=0; fi
  done
  kill "$busy"
  wait "$busy" 2>/dev/null || true
  taskset -c "$cpu" "$@"
}
`

// prepareRestrictPair exports both variants into one work directory with the
// consumer drivers beside them.
func prepareRestrictPair(t *testing.T) string {
	t.Helper()
	work := t.TempDir()
	for v, restrict := range map[string]bool{"e89": false, "e99": true} {
		std := "c89"
		if restrict {
			std = "c99"
		}
		out := exportVariant(t, "t_rtmath", std, restrict)
		if err := os.Rename(out, filepath.Join(work, v)); err != nil {
			copyTree(t, out, filepath.Join(work, v))
		}
		if err := os.Chmod(filepath.Join(work, v), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{"build.sh": restrictBuildScript}
	for k, v := range restrictDrivers {
		files[k] = v
	}
	writeFiles(t, work, files)
	return work
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		return os.WriteFile(target, raw, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// splitSections cuts build.sh output at its "== <name>" lines.
func splitSections(out string) map[string]string {
	sec := map[string]string{}
	name := ""
	for _, l := range strings.SplitAfter(out, "\n") {
		if strings.HasPrefix(l, "== ") {
			name = strings.TrimSpace(strings.TrimPrefix(l, "== "))
			continue
		}
		sec[name] += l
	}
	return sec
}

// reAsmCall matches a call or tail jump to a named function.
var reAsmCall = regexp.MustCompile(`(?m)^\s*(call|jmp)\w*\s+([A-Za-z_][\w.]*)`)

func restrictTimingSelected() bool {
	f := flag.Lookup("test.run")
	return f != nil && strings.Contains(f.Value.String(), "c99_not_slower")
}

// TestRestrictParity checks CP 6.7's parity promise on the demo
// t_rtmath_vec_add_u32: the --std c99 --restrict export computes exactly
// what the --std c89 export computes, neither build calls a helper out of
// line, and the C99 build is not slower (paired rounds, CP 5.10 noise rule).
func TestRestrictParity(t *testing.T) {
	t.Run("identical_output", func(t *testing.T) {
		image := requireImage(t)
		work := prepareRestrictPair(t)
		sec := splitSections(sandboxTool(t, image, work, "sh", "build.sh"))
		v89, v99 := sec["e89 vectors"], sec["e99 vectors"]
		if !strings.Contains(v89, "calls ") || strings.Count(v89, "\n") < 100 {
			t.Fatalf("vector run too small:\n%s", v89)
		}
		if v89 != v99 {
			t.Fatalf("--std c99 --restrict output differs from --std c89")
		}
		for _, v := range []string{"e89", "e99"} {
			asm := sec[v+" asm"]
			if strings.TrimSpace(asm) == "" {
				t.Fatalf("%s: t_rtmath_vec_add_u32 not found in the assembly", v)
			}
			t.Logf("%s: t_rtmath_vec_add_u32 is %d asm lines, %d calls or jumps, vector ops %v",
				v, strings.Count(asm, "\n"), len(reAsmCall.FindAllString(asm, -1)), strings.Contains(asm, "xmm"))
			for _, m := range reAsmCall.FindAllStringSubmatch(asm, -1) {
				if target := m[2]; !strings.HasPrefix(target, ".L") && !strings.HasPrefix(target, "t_assert_fail") &&
					!strings.HasPrefix(target, "t_rtmath_vec_add_u32.") {
					t.Fatalf("%s: t_rtmath_vec_add_u32 calls %s out of line", v, target)
				}
			}
		}
	})

	t.Run("c99_not_slower", func(t *testing.T) {
		image := requireImage(t)
		if !restrictTimingSelected() {
			t.Skip("timing runs only when selected alone: -run '^TestRestrictParity/c99_not_slower$'")
		}
		work := prepareRestrictPair(t)
		var script strings.Builder
		script.WriteString(restrictBuildScript + restrictWakeScript)
		for round := 0; round < inlinePairRounds; round++ {
			order := []string{"e89", "e99"}
			if round%2 == 1 {
				order = []string{"e99", "e89"}
			}
			for _, v := range order {
				script.WriteString("echo \"== bench " + v + " " + strconv.Itoa(round) + "\"\ntimed /tmp/" + v + "/bench\n")
			}
		}
		writeFiles(t, work, map[string]string{"timed.sh": script.String()})
		// One measurement: the whole timed script, every round a process of
		// its own, in a fresh sandbox.
		var samples map[string][]float64
		measure := func() ([]float64, []float64) {
			sec := splitSections(sandboxTool(t, image, work, "sh", "timed.sh"))
			samples = map[string][]float64{}
			check := map[string]string{}
			for name, body := range sec {
				f := strings.Fields(name)
				if len(f) != 3 || f[0] != "bench" {
					continue
				}
				fields := strings.Fields(body)
				if len(fields) != 2 {
					t.Fatalf("bench %s output %q", name, body)
				}
				ns, err := strconv.ParseFloat(fields[0], 64)
				if err != nil || ns <= 0 {
					t.Fatalf("bench %s output %q", name, body)
				}
				samples[f[1]] = append(samples[f[1]], ns)
				if prev, ok := check[f[1]]; ok && prev != fields[1] {
					t.Fatalf("bench %s result changed between runs", name)
				}
				check[f[1]] = fields[1]
			}
			if len(samples["e89"]) != inlinePairRounds || len(samples["e99"]) != inlinePairRounds {
				t.Fatalf("bench samples %v", samples)
			}
			if check["e89"] != check["e99"] {
				t.Fatalf("bench results differ: c89 %s, c99 %s", check["e89"], check["e99"])
			}
			return samples["e89"], samples["e99"]
		}
		// CP 8.21l: timing.Judge's rule (old/new >= 1 - A/A spread, with the
		// 5% ceiling on the spread), one more measurement above the ceiling,
		// then "timing inconclusive": a failure, never a pass or a skip, as in
		// TestObjConstZeroCostE2E.
		r, tries := timing.JudgeWithRetry(measure)
		t.Logf("t_rtmath_vec_add_u32 4096 x 2000: c89 %.0f ns, c99 --restrict %.0f ns (medians of %d paired rounds, measurement %d): %s",
			timing.Median(samples["e89"]), timing.Median(samples["e99"]), inlinePairRounds, tries, r)
		switch r.Verdict {
		case timing.Fail:
			t.Fatalf("the C99 --restrict build is slower: %.4fx is below 1.00x by more than the A/A spread %.2f%%", r.Ratio, 100*r.Noise)
		case timing.Inconclusive:
			t.Fatalf("%s (%s)", timing.InconclusiveMessage, r)
		}
	})
}
