package export

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/timing"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// inlineBaseline is docs/bench/inline-baseline.json, recorded on the
// dual-mode inline switch before CP 5.11 changed any header.
type inlineBaseline struct {
	Schema string `json:"schema"`
	Cores  map[string]struct {
		Bench struct {
			Median uint64 `json:"median"`
		} `json:"bench"`
		AABand struct {
			RatioMin float64 `json:"ratio_min"`
			RatioMax float64 `json:"ratio_max"`
			Runs     int     `json:"runs"`
		} `json:"aa_band"`
	} `json:"cores"`
	ConsumerAsm struct {
		Source string   `json:"source"`
		C99    []string `json:"c99"`
		Cxx17  []string `json:"cxx17"`
	} `json:"consumer_asm"`
}

var rtmathFuncs = []string{"t_wrap_add_u32", "t_wrap_sub_u32", "t_wrap_mul_u32", "t_rotl_u32", "t_rotr_u32"}

func loadInlineBaseline(t *testing.T) inlineBaseline {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "bench", "inline-baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	var b inlineBaseline
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if b.Schema != "inline-baseline/1" || len(b.ConsumerAsm.C99) == 0 || len(b.ConsumerAsm.Cxx17) == 0 {
		t.Fatalf("unexpected inline baseline: schema %q", b.Schema)
	}
	return b
}

// timingSelected reports whether the timing half of c99_matches_baseline was
// selected on its own (-run naming it). A timed bench inside a parallel
// `go test ./...` shares the CPUs with every other package's sandbox
// containers, which dockerd starts outside the host's taskset, so its ratio
// measures contention, not the code. The gate itself (ratio >= 1.00 and
// inside the A/A band) is unchanged.
// inlineSwitchCommit is the tree inline-baseline.json was recorded on: the
// parent of CP 5.11 (27ae99d), still on the dual-mode inline switch.
const inlineSwitchCommit = "e8a8f84"

// inlinePairRounds is the number of alternating old/new bench pairs per core.
const inlinePairRounds = 5

// archiveTree extracts commit from the repository into a fresh directory.
func archiveTree(t *testing.T, commit string) string {
	t.Helper()
	dir := t.TempDir()
	archive := exec.Command("git", "-C", filepath.Join("..", ".."), "archive", commit)
	untar := exec.Command("tar", "-x", "-C", dir)
	pipe, err := archive.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	untar.Stdin = pipe
	if err := untar.Start(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Run(); err != nil {
		t.Fatalf("git archive %s: %v", commit, err)
	}
	if err := untar.Wait(); err != nil {
		t.Fatalf("untar %s: %v", commit, err)
	}
	return dir
}

// benchMedianInSandbox runs the slice's bench in the image with its
// dependencies mounted and returns the first workload's median in ticks.
func benchMedianInSandbox(t *testing.T, image, dir string) float64 {
	t.Helper()
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	deps, err := contract.ResolveDeps(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var mounts []docker.DepMount
	var flags []string
	for _, d := range deps {
		mounts = append(mounts, docker.DepMount{Name: d.Name, HostDir: d.Dir})
		flags = append(flags, "--dep", d.Name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	raw, err := docker.RunInSandboxRawWithDeps(ctx, image, dir, mounts, append([]string{"bench"}, flags...)...)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	var bench struct {
		Status  string `json:"status"`
		Benches []struct {
			Median uint64 `json:"median"`
		} `json:"benches"`
	}
	if err := json.Unmarshal(raw, &bench); err != nil || bench.Status != "pass" || len(bench.Benches) != 1 || bench.Benches[0].Median == 0 {
		t.Fatalf("invalid bench report for %s: %s (%v)", dir, raw, err)
	}
	return float64(bench.Benches[0].Median)
}

func timingSelected() bool {
	f := flag.Lookup("test.run")
	return f != nil && strings.Contains(f.Value.String(), "c99_matches_baseline")
}

func requireImage(t *testing.T) string {
	t.Helper()
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE to run the inline export tests (the AST scan and clang-20 run in the image)")
	}
	return image
}

// exportStd exports a core slice with the CLI's sandbox overlay and AST scan.
func exportStd(t *testing.T, slice, std string) (string, Result) {
	t.Helper()
	sliceDir := filepath.Join("..", "..", "core", slice)
	out := t.TempDir()
	res, err := Export(Options{
		SliceDir:   sliceDir,
		OutDir:     out,
		Version:    version.Number,
		Std:        std,
		Verify:     true,
		OpenCode:   exportTestOverlay(t, sliceDir),
		InlineScan: exportTestInline(t, sliceDir),
	})
	if err != nil {
		t.Fatalf("export %s --std %s: %v (%s)", slice, std, err, res.VerifyLog)
	}
	if res.Std != std {
		t.Fatalf("result std %q, want %q", res.Std, std)
	}
	return out, res
}

// sandboxTool runs argv in the image with dir mounted read-only as the cwd.
func sandboxTool(t *testing.T, image, dir string, argv ...string) string {
	t.Helper()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	stdout, stderr, err := docker.RunToolInSandbox(ctx, image, dir, argv...)
	if err != nil {
		t.Fatalf("%v: %v\nstdout:\n%s\nstderr:\n%s", argv, err, stdout, stderr)
	}
	return stdout
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

var reAsmFunc = regexp.MustCompile(`^(_Z\w*t_consumer\w*|t_consumer):`)

// consumerBody returns the normalized instructions of t_consumer, the same
// extraction that recorded consumer_asm in the baseline.
func consumerBody(asm string) []string {
	var out []string
	on := false
	for _, l := range strings.Split(asm, "\n") {
		if reAsmFunc.MatchString(l) {
			on = true
			continue
		}
		if on && strings.HasPrefix(l, ".Lfunc_end") {
			break
		}
		if on && strings.HasPrefix(l, "\t") && !strings.HasPrefix(l, "\t.") {
			l = strings.TrimSpace(strings.SplitN(l, "#", 2)[0])
			if l != "" {
				out = append(out, strings.Join(strings.Fields(l), " "))
			}
		}
	}
	return out
}

func assertNoRtmathCall(t *testing.T, what string, body []string) {
	t.Helper()
	if len(body) == 0 {
		t.Fatalf("%s: t_consumer not found in the assembly", what)
	}
	for _, ins := range body {
		for _, fn := range rtmathFuncs {
			if (strings.HasPrefix(ins, "call") || strings.HasPrefix(ins, "jmp")) && strings.Contains(ins, fn) {
				t.Fatalf("%s: %q calls %s, which the pre-change build inlined", what, ins, fn)
			}
		}
	}
}

func sameAsm(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("%s: assembly differs from the pre-change build\nwant:\n%s\ngot:\n%s",
			what, strings.Join(want, "\n"), strings.Join(got, "\n"))
	}
}

func TestInlineParity(t *testing.T) {
	base := loadInlineBaseline(t)

	// The C99 export is the code the in-repo bench measures: for every benched
	// core, the --std c99 export equals the --std c89 export (no core calls an
	// @tartarus-inline function), and the bench of that code is >= 1.00x the
	// inline-switch tree. The inline-switch tree (inlineSwitchCommit, where
	// inline-baseline.json was recorded) is benched beside the current tree in
	// one session, rounds alternating old,new then new,old (Andrew, 2026-12-08:
	// the fixed recorded medians drifted ~2% on the host with no code change).
	// Pass (the CP 5.10 noise-aware rule): old/new median ratio >= 1.00x, or
	// below by no more than the larger A/A spread of the two sides. The old
	// t_json gets the mode check of CP 9.13j first (timing.AddJSONModeCheck):
	// that check is a cost of safety, not of the inline switch.
	t.Run("c99_matches_baseline", func(t *testing.T) {
		image := requireImage(t)
		var old string
		if timingSelected() {
			old = archiveTree(t, inlineSwitchCommit)
			if err := timing.AddJSONModeCheck(old); err != nil {
				t.Fatalf("%s: %v", inlineSwitchCommit, err)
			}
		}
		for _, name := range []string{"t_sha256", "t_json", "t_lock"} {
			t.Run(name, func(t *testing.T) {
				b, ok := base.Cores[name]
				if !ok || b.Bench.Median == 0 || b.AABand.Runs != 20 || b.AABand.RatioMin <= 0 {
					t.Fatalf("missing inline baseline bench for %s", name)
				}
				out89, _ := exportStd(t, name, "c89")
				out99, _ := exportStd(t, name, "c99")
				for _, f := range []string{name + ".h", name + ".c"} {
					a, _ := os.ReadFile(filepath.Join(out89, f))
					c, _ := os.ReadFile(filepath.Join(out99, f))
					if string(a) != string(c) {
						t.Fatalf("%s: --std c99 %s differs from --std c89", name, f)
					}
				}
				if !timingSelected() {
					t.Logf("%s: timing skipped; run -run '^TestInlineParity/c99_matches_baseline$' alone to measure", name)
					return
				}
				cur, _ := filepath.Abs(filepath.Join("..", "..", "core", name))
				dirs := [2]string{filepath.Join(old, "core", name), cur}
				var samples [2][]float64
				measure := func() ([]float64, []float64) {
					samples = [2][]float64{}
					for round := 0; round < inlinePairRounds; round++ {
						for offset := 0; offset < 2; offset++ {
							side := (round + offset) % 2
							samples[side] = append(samples[side], benchMedianInSandbox(t, image, dirs[side]))
						}
					}
					return samples[0], samples[1]
				}
				// CP 8.21l: timing.Judge's rule (old/new >= 1 - A/A spread, with
				// the 5% ceiling on the spread), one more measurement above
				// the ceiling, then "timing inconclusive": a failure, never a
				// pass or a skip, as in TestObjConstZeroCostE2E.
				r, tries := timing.JudgeWithRetry(measure)
				t.Logf("%s: inline switch %.0f ticks, C99 export %.0f ticks (medians of %d paired rounds, measurement %d): %s (recorded 5.11 median %d)",
					name, timing.Median(samples[0]), timing.Median(samples[1]), inlinePairRounds, tries, r, b.Bench.Median)
				switch r.Verdict {
				case timing.Fail:
					t.Fatalf("%s failed the zero-penalty timing gate: %.4fx is below 1.00x by more than the A/A spread %.2f%%", name, r.Ratio, 100*r.Noise)
				case timing.Inconclusive:
					t.Fatalf("%s: %s (%s)", name, timing.InconclusiveMessage, r)
				}
			})
		}
	})

	t.Run("no_extra_calls", func(t *testing.T) {
		image := requireImage(t)
		out, _ := exportStd(t, "t_rtmath", "c99")
		src := strings.Replace(base.ConsumerAsm.Source, `#include "tartarus.h"`, `#include "t_rtmath.h"`, 1)
		writeFiles(t, out, map[string]string{"consumer.c": src})
		asm := sandboxTool(t, image, out, "clang-20", "-std=c99", "-O2", "-S", "-o", "-", "consumer.c")
		body := consumerBody(asm)
		assertNoRtmathCall(t, "C99 export", body)
		sameAsm(t, "C99 export", body, base.ConsumerAsm.C99)
	})

	t.Run("c89_variant_links", func(t *testing.T) {
		image := requireImage(t)
		out, _ := exportStd(t, "t_rtmath", "c89")
		h, _ := os.ReadFile(filepath.Join(out, "t_rtmath.h"))
		if strings.Contains(string(h), "static inline") {
			t.Fatal("--std c89 header carries static inline definitions")
		}
		test, err := os.ReadFile(filepath.Join("..", "..", "core", "t_rtmath", "test_t_rtmath.c"))
		if err != nil {
			t.Fatal(err)
		}
		// CP 6.11: the amalgamated t_rtmath.c carries both slice sources,
		// t_rtmath_f64.c (t_f64_sum) included.
		if rt, _ := os.ReadFile(filepath.Join(out, "t_rtmath.c")); !strings.Contains(string(rt), "\ndouble t_f64_sum_lanes(") {
			t.Fatal("the amalgamated t_rtmath.c does not define t_f64_sum_lanes")
		}
		// The slice test uses the runtime's t_assert, t_emit_u32 and
		// t_emit_f64_bits, which the standalone export does not ship: a
		// minimal C89 shim provides them.
		writeFiles(t, out, map[string]string{
			"test_t_rtmath.c": string(test),
			"shim.h": "void t_assert(int ok);\nvoid t_emit_u32(const char *tag, unsigned int val);\n" +
				"void t_emit_f64_bits(const char *tag, double v);\n",
			"shim.c": "#include <stdio.h>\n#include <stdlib.h>\n" +
				"void t_assert(int ok) { if (!ok) { exit(3); } }\n" +
				"void t_emit_u32(const char *tag, unsigned int val) { printf(\"T_DIFF:%s=%u\\n\", tag, val); }\n" +
				"void t_emit_f64_bits(const char *tag, double v) { const unsigned char *p = (const unsigned char *)&v; unsigned int i;" +
				" printf(\"T_DIFF:%s=\", tag); for (i = 0U; i < sizeof v; ++i) { printf(\"%02x\", p[i]); } printf(\"\\n\"); }\n",
		})
		cc := "clang-20 -std=c89 -pedantic-errors -Wall -Wextra -Werror -O2 -ffp-contract=off"
		got := sandboxTool(t, image, out, "sh", "-c",
			cc+" -c t_rtmath.c -o /tmp/r.o && "+cc+" -include shim.h -c test_t_rtmath.c -o /tmp/t.o && "+
				cc+" -c shim.c -o /tmp/s.o && clang-20 /tmp/r.o /tmp/t.o /tmp/s.o -o /tmp/test && /tmp/test && echo SLICE-TEST-PASS")
		if !strings.Contains(got, "SLICE-TEST-PASS") || !strings.Contains(got, "T_DIFF:rtm_mul=") ||
			!strings.Contains(got, "T_DIFF:sum_cancel=") {
			t.Fatalf("C89 export did not pass the slice test:\n%s", got)
		}
	})

	t.Run("c99_multi_tu_links", func(t *testing.T) {
		image := requireImage(t)
		out, _ := exportStd(t, "t_rtmath", "c99")
		writeFiles(t, out, map[string]string{
			"tu_a.c": "#include \"t_rtmath.h\"\nt_u32 tu_a(t_u32 x);\nt_u32 tu_a(t_u32 x)\n{\n    return t_rotr_u32(t_wrap_mul_u32(x, x), 7U);\n}\n",
			"tu_b.c": "#include \"t_rtmath.h\"\nt_u32 tu_a(t_u32 x);\nint main(void)\n{\n" +
				"    return (tu_a(3U) == t_rotr_u32(9U, 7U) && t_wrap_sub_u32(0U, 1U) == 0xFFFFFFFFUL) ? 0 : 1;\n}\n",
		})
		cc := "clang-20 -std=c99 -pedantic-errors -Wall -Wextra -Werror -O2"
		got := sandboxTool(t, image, out, "sh", "-c",
			cc+" -c tu_a.c -o /tmp/a.o && "+cc+" -c tu_b.c -o /tmp/b.o && "+cc+" -c t_rtmath.c -o /tmp/r.o && "+
				"clang-20 /tmp/a.o /tmp/b.o /tmp/r.o -o /tmp/m && /tmp/m && echo LINKED")
		if !strings.Contains(got, "LINKED") {
			t.Fatalf("two C99 TUs plus the C99 .c did not link and run:\n%s", got)
		}
	})

	t.Run("c99_dep_order", func(t *testing.T) {
		requireImage(t)
		out, _ := exportStd(t, "t_rtmath", "c99")
		h, _ := os.ReadFile(filepath.Join(out, "t_rtmath.h"))
		pos := func(fn string) int {
			i := strings.Index(string(h), "static inline t_u32 "+fn+"(")
			if i < 0 {
				t.Fatalf("%s missing from the C99 header", fn)
			}
			return i
		}
		if pos("t_wrap_add_u32") > pos("t_wrap_mul_u32") || pos("t_rotl_u32") > pos("t_rotr_u32") {
			t.Fatal("callees must precede their callers in the C99 header")
		}
		// OrderInline itself, on callers listed before callees.
		got, err := OrderInline([]InlineFunc{
			{Name: "t_rotr_u32", Callees: []string{"t_rotl_u32"}},
			{Name: "t_wrap_mul_u32", Callees: []string{"t_wrap_add_u32"}},
			{Name: "t_rotl_u32"},
			{Name: "t_wrap_add_u32"},
		})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, f := range got {
			names = append(names, f.Name)
		}
		if strings.Join(names, ",") != "t_rotl_u32,t_rotr_u32,t_wrap_add_u32,t_wrap_mul_u32" {
			t.Fatalf("dependency order %v", names)
		}
		if _, err := OrderInline([]InlineFunc{{Name: "a", Callees: []string{"b"}}, {Name: "b", Callees: []string{"a"}}}); err == nil {
			t.Fatal("a call cycle must be refused")
		}
	})
}

func TestHppConsumer(t *testing.T) {
	base := loadInlineBaseline(t)
	cxxSrc := strings.Replace(base.ConsumerAsm.Source, `#include "tartarus.h"`, `#include "t_rtmath.hpp"`, 1)

	t.Run("default_export_inlined", func(t *testing.T) {
		image := requireImage(t)
		out, res := exportStd(t, "t_rtmath", "c89")
		if !containsFile(res.Files, "t_rtmath.hpp") {
			t.Fatalf("default export lists no .hpp: %v", res.Files)
		}
		writeFiles(t, out, map[string]string{"consumer.cpp": cxxSrc})
		asm := sandboxTool(t, image, out, "clang++-20", "-std=c++17", "-O2", "-S", "-o", "-", "consumer.cpp")
		body := consumerBody(asm)
		assertNoRtmathCall(t, "default export .hpp", body)
		sameAsm(t, "default export .hpp", body, base.ConsumerAsm.Cxx17)
	})

	t.Run("cpp17_builds", func(t *testing.T) {
		image := requireImage(t)
		for _, std := range []string{"c89", "c99"} {
			out, _ := exportStd(t, "t_rtmath", std)
			writeFiles(t, out, map[string]string{"main.cpp": "#include \"t_rtmath.hpp\"\n" +
				"int main() { return (t_rotr_u32(t_wrap_add_u32(1U, 2U), 1U) == 0x80000001UL) ? 0 : 1; }\n"})
			got := sandboxTool(t, image, out, "sh", "-c",
				"clang-20 -std="+std+" -pedantic-errors -Wall -Wextra -Werror -O2 -c t_rtmath.c -o /tmp/r.o && "+
					"clang++-20 -std=c++17 -Wall -Wextra -Werror -O2 -c main.cpp -o /tmp/m.o && "+
					"clang++-20 /tmp/m.o /tmp/r.o -o /tmp/m && /tmp/m && echo CXX-OK")
			if !strings.Contains(got, "CXX-OK") {
				t.Fatalf("--std %s: C++17 consumer did not build and run:\n%s", std, got)
			}
		}
	})

	t.Run("mixed_hpp_and_h_guard", func(t *testing.T) {
		image := requireImage(t)
		// C++ includes the .hpp; a later include of the .h (directly or from
		// another header) is absorbed by the shared include guards. The .hpp
		// says so in its header comment: C++ includes the .hpp, never the .h first.
		for _, std := range []string{"c89", "c99"} {
			out, _ := exportStd(t, "t_rtmath", std)
			hpp, err := os.ReadFile(filepath.Join(out, "t_rtmath.hpp"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(hpp), "Include this .hpp before anything that includes t_rtmath.h") {
				t.Fatalf("the .hpp does not document include order:\n%s", hpp)
			}
			writeFiles(t, out, map[string]string{"mixed.cpp": "#include \"t_rtmath.hpp\"\n#include \"t_rtmath.h\"\n#include \"t_rtmath.hpp\"\n" +
				"int main() { return (int)t_wrap_sub_u32(5U, 5U); }\n"})
			got := sandboxTool(t, image, out, "sh", "-c",
				"clang-20 -std="+std+" -O2 -c t_rtmath.c -o /tmp/r.o && "+
					"clang++-20 -std=c++17 -Wall -Wextra -Werror -O2 mixed.cpp /tmp/r.o -o /tmp/m && /tmp/m && echo MIXED-OK")
			if !strings.Contains(got, "MIXED-OK") {
				t.Fatalf("--std %s: .hpp then .h in one TU failed:\n%s", std, got)
			}
		}
	})

	t.Run("h_before_hpp_fails", func(t *testing.T) {
		image := requireImage(t)
		for _, std := range []string{"c89", "c99"} {
			out, _ := exportStd(t, "t_rtmath", std)
			writeFiles(t, out, map[string]string{
				"other.h":    "#include \"t_rtmath.h\"\n",
				"direct.cpp": "#include \"t_rtmath.h\"\n#include \"t_rtmath.hpp\"\n",
				"via.cpp":    "#include \"other.h\"\n#include \"t_rtmath.hpp\"\n",
			})
			if err := os.Chmod(out, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, source := range []string{"direct.cpp", "via.cpp"} {
				ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
				_, stderr, err := docker.RunToolInSandbox(ctx, image, out,
					"clang++-20", "-std=c++17", "-Wall", "-Wextra", "-Werror", "-fsyntax-only", source)
				cancel()
				if err == nil || !strings.Contains(stderr, "Include t_rtmath.hpp before anything that includes t_rtmath.h") {
					t.Fatalf("--std %s, %s: wanted an include-order error, got %v\n%s", std, source, err, stderr)
				}
			}
		}
	})

	t.Run("cxx_slice_untouched", func(t *testing.T) {
		requireImage(t)
		sliceDir := filepath.Join("..", "..", "examples", "cxx_ringbuf")
		m, err := contract.LoadManifest(sliceDir)
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		res, err := Export(Options{SliceDir: sliceDir, OutDir: out, Version: version.Number,
			OpenCode: exportTestOverlay(t, sliceDir), InlineScan: exportTestInline(t, sliceDir)})
		if err != nil {
			t.Fatalf("export %s: %v", sliceDir, err)
		}
		hdr := filepath.Base(m.Header)
		want, _ := os.ReadFile(filepath.Join(sliceDir, m.Header))
		got, err := os.ReadFile(filepath.Join(out, hdr))
		if err != nil {
			t.Fatalf("C++ slice header not exported: %v (files %v)", err, res.Files)
		}
		// Unchanged except for the CP 3.11 non-portable banner, which goes
		// right after the line 1 provenance stamp of every exported file.
		first, rest, _ := strings.Cut(string(want), "\n")
		if exp := first + "\n" + NonPortableBanner(sliceDir, m, nil) + rest; string(got) != exp {
			t.Fatalf("exported %s differs from the source plus banner:\n%s", hdr, got)
		}
		for _, f := range res.Files {
			if f == m.Name+".h" || (strings.HasSuffix(f, ".hpp") && f != hdr) {
				t.Fatalf("a C++ slice export generated %s: %v", f, res.Files)
			}
		}
	})
}

func containsFile(files []string, name string) bool {
	for _, f := range files {
		if f == name {
			return true
		}
	}
	return false
}

func TestRemoveInlineDefinitions(t *testing.T) {
	f := InlineFunc{Name: "increment", Text: "int increment(int x) { return x + 1; }"}
	t.Run("definition_text_in_comment", func(t *testing.T) {
		sample := "/* Usage example: " + f.Text + " */\n"
		got, err := removeInlineDefinitions(sample+InlineMarker+"\n"+f.Text+"\n", []InlineFunc{f})
		if want := sample + "\n"; err != nil || got != want {
			t.Fatalf("remove = %q, %v, want %q", got, err, want)
		}
	})
	t.Run("ambiguous_definition", func(t *testing.T) {
		code := InlineMarker + "\n" + f.Text + "\n" + InlineMarker + "\n" + f.Text
		if _, err := removeInlineDefinitions(code, []InlineFunc{f}); err == nil {
			t.Fatal("duplicate definitions were accepted")
		}
	})
	t.Run("repeated_markers", func(t *testing.T) {
		prefix := "/* Keep this note. */\n"
		code := prefix + InlineMarker + "\n" + InlineMarker + "\n/* @tartarus-hot */\n" + f.Text + "\n"
		got, err := removeInlineDefinitions(code, []InlineFunc{f})
		if want := prefix + "\n"; err != nil || got != want {
			t.Fatalf("remove = %q, %v, want %q", got, err, want)
		}
	})
}

func TestOrderInlineDuplicateNames(t *testing.T) {
	_, err := OrderInline([]InlineFunc{{Name: "duplicate", File: "a.c"}, {Name: "duplicate", File: "b.c"}})
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("OrderInline returned %v for duplicate definitions", err)
	}
}
