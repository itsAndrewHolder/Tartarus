package gates

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// TestL5ParallelMatchesSerial (CP 7.12a): the merge of programs run in
// parallel is identical to the serial merge, for fake outputs finishing in a
// random order and for real verifyProgram runs of programs with assembly
// symbols (each goes through goto-cc/goto-instrument with fixed goto-binary
// names, which a shared work directory would mix up). Run it under -race.
func TestL5ParallelMatchesSerial(t *testing.T) {
	t.Run("fake programs", func(t *testing.T) {
		const n = 9
		outs := make([]gateOutput, n)
		labels := make([]string, n)
		for i := range n {
			labels[i] = fmt.Sprintf("v%d h%d", i%3, i)
			props := map[string]diag.AssertProperty{
				"aaaaaaaa":             {CondText: "a", Status: diag.StatusPass, Instances: 1 + i%2},
				fmt.Sprintf("%08x", i): {CondText: "own", Status: diag.StatusPass, Instances: 1},
			}
			status := diag.StatusPass
			var diags []diag.Diagnostic
			switch i {
			case 4:
				status = diag.StatusFail
				props["bbbbbbbb"] = diag.AssertProperty{CondText: "b", Status: diag.StatusFail, Instances: 1}
				diags = []diag.Diagnostic{{Gate: "L5-cbmc", RuleID: "T-L5-CBMC", Message: "first"}, {Gate: "L5-cbmc", RuleID: "T-L5-CBMC", Message: "second"}}
			case 6:
				status = diag.StatusSkipped
				props["aaaaaaaa"] = diag.AssertProperty{CondText: "a", Status: diag.StatusSkipped, Instances: 1}
			case 7:
				diags = []diag.Diagnostic{{Gate: "L5-cbmc", RuleID: "T-L5-OOM", Message: "killed"}}
				status = diag.StatusFail
			}
			outs[i] = gateOutput{Gate: diag.GateResult{Name: "L5-cbmc", Status: status, AssertProperties: props}, Diags: diags}
		}
		run := func(i int) gateOutput {
			time.Sleep(time.Duration(rand.Intn(5)) * time.Millisecond)
			return outs[i]
		}
		serial := mergeL5Programs("L5-cbmc", labels, runL5Programs(n, 1, run))
		for _, jobs := range []int{2, 4, 9, 50} {
			for range 5 {
				got := mergeL5Programs("L5-cbmc", labels, runL5Programs(n, jobs, run))
				if !reflect.DeepEqual(got, serial) {
					t.Fatalf("jobs=%d merge differs:\n got %+v\nwant %+v", jobs, got, serial)
				}
			}
		}
		if serial.Gate.Status != diag.StatusFail || serial.Diags[0].Message != labels[4]+": first" || serial.Diags[2].Message != labels[7]+": killed" {
			t.Fatalf("serial merge lost a failure or the program order: %+v", serial)
		}
	})

	t.Run("real programs with assembly symbols", func(t *testing.T) {
		tools := t.TempDir()
		// goto-cc names its output after the harness it compiled; the
		// instrument step is slow so a shared slice.gb would be rewritten
		// by the other program before cbmc reads it.
		write := func(name, body string) {
			if err := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		write("goto-cc", `out=""; h=""
while [ $# -gt 0 ]; do case "$1" in -o) out="$2"; shift;; *harness_*) h="$1";; esac; shift; done
basename "$h" > "$out"
`)
		write("goto-instrument", `case "$*" in *--show-symbol-table*)
echo '[{"symbolTable":{"t_x_fast":{"prettyType":"void (void)","type":{"id":"code"},"value":{"id":"nil"},"location":{"namedSub":{"file":{"id":"t_x.h"}}}}}}]'; exit 0;;
esac
src=""; prev=""; for a; do src="$prev"; prev="$a"; done
sleep 0.2; cp "$src" "$prev"
`)
		write("cbmc", proverReaches(true)+`for a; do gb="$a"; done
case "$(cat "$gb")" in
*harness_a*) id=aaaaaaaa;;
*harness_b*) id=bbbbbbbb;;
*) id=cccccccc;;
esac
echo "$(cat "$gb") function main"
echo "[main.assertion.1] line 1 tartarus-site-$id: SUCCESS"
echo "** 0 of 1 failed (1 iterations)"
echo "VERIFICATION SUCCESSFUL"
`)
		t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))

		slice := t.TempDir()
		if err := os.WriteFile(filepath.Join(slice, "t_x.x86_64.S"), []byte(".globl t_x_fast\nt_x_fast:\n ret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		table := sites.NewTable("test")
		for _, id := range []string{"aaaaaaaa", "bbbbbbbb", "cccccccc"} {
			table.Sites[id] = sites.Site{File: "t_x.c", CondText: id}
		}
		m := &contract.Manifest{Name: "t_x", Sources: []string{"t_x.c", "t_x.x86_64.S"}, AssertSites: table}
		if len(asmSymbols(slice, m)) == 0 {
			t.Fatal("fixture has no assembly symbols")
		}
		var programs []l5Program
		for i := range 6 {
			h := "harness_a.c"
			if i%2 == 1 {
				h = "harness_b.c"
			}
			programs = append(programs, l5Program{label: fmt.Sprintf("p%d %s", i, h), args: []string{"--c89", "--unwind", "8", "t_x.c", h}})
		}
		v := &CBMCVerifier{}
		serial := v.runPrograms(context.Background(), slice, t.TempDir(), "C89", programs, m, 1)
		parallel := v.runPrograms(context.Background(), slice, t.TempDir(), "C89", programs, m, 4)
		for _, g := range []*gateOutput{&serial, &parallel} {
			for id, p := range g.Gate.AssertProperties {
				p.Status = strings.TrimSpace(p.Status)
				g.Gate.AssertProperties[id] = p
			}
		}
		if !reflect.DeepEqual(parallel, serial) {
			t.Fatalf("parallel merge differs:\n got %+v\nwant %+v", parallel, serial)
		}
		want := map[string]int{"aaaaaaaa": 3, "bbbbbbbb": 3}
		for id, n := range want {
			if p := serial.Gate.AssertProperties[id]; p.Instances != n || p.Status != diag.StatusPass {
				t.Fatalf("site %s: %+v, want %d passing instances (serial %+v)", id, p, n, serial)
			}
		}
		if p := serial.Gate.AssertProperties["cccccccc"]; p.Instances != 0 {
			t.Fatalf("site cccccccc was never in a harness, got %+v", p)
		}
	})
}

// TestL5SkipUnreached (CP 7.12a): the reachability test keeps every harness
// whose program can reach a variant-dependent function and skips only the
// others; any doubt keeps every program.
func TestL5SkipUnreached(t *testing.T) {
	const pair = "#include \"t_u64.h\"\nstatic t_u32 lo(t_u64 a) { return a.lo; }\nt_u64 t_u64_mul(t_u64 a, t_u64 b) { t_u64 r; r.lo = lo(a) * lo(b); r.hi = 0U; return r; }\n"
	const native = "#include \"t_u64.h\"\nt_u64 t_u64_mul(t_u64 a, t_u64 b) { return a * b; }\n"
	const header = "#ifndef T_U64_H\n#define T_U64_H\nt_u64 t_u64_mul(t_u64 a, t_u64 b);\n#endif\n"
	const str = "#include \"t_str.h\"\n" +
		"t_u32 t_str_len(const char *s) { t_u32 n = 0U; while (s[n] != '\\0') { n++; } return n; }\n" +
		"static t_u64 str_acc(t_u64 acc, t_u64 base) { return t_u64_mul(acc, base); }\n" +
		"t_u64 t_str_num64(const char *s, t_u64 base) { t_u64 acc; acc = str_acc(acc, base); (void)s; return acc; }\n" +
		"t_bool t_str_eq(const char *a, const char *b) { return t_str_len(a) == t_str_len(b); }\n"
	type slice struct {
		name     string
		files    map[string]string
		variants [][]string // variant inputs (without harnesses)
		groups   [][]string
		want     []bool
		doubt    bool
	}
	strFiles := func(extra map[string]string) map[string]string {
		f := map[string]string{"t_u64.h": header, "t_u64_pair.c": pair, "t_u64_native.c": native, "t_str.c": str,
			"formal_len.c": "int main(void) { return (int)t_str_len(\"ab\"); }\n",
			"formal_eq.c":  "static void check(void) { (void)t_str_eq(\"a\", \"b\"); }\nint main(void) { check(); return 0; }\n",
			"formal_num.c": "int main(void) { t_u64 b; (void)t_str_num64(\"1\", b); return 0; }\n"}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	strVariants := [][]string{{"t_str.c", "t_u64_pair.c"}, {"t_str.c", "t_u64_native.c"}}
	strGroups := [][]string{{"formal_len.c"}, {"formal_eq.c"}, {"formal_num.c"}}
	tests := []slice{
		{name: "t_str-shaped: only the parser reaches t_u64", files: strFiles(nil), variants: strVariants, groups: strGroups, want: []bool{false, false, true}},
		{name: "one program for all harnesses reaches", files: strFiles(nil), variants: strVariants,
			groups: [][]string{{"formal_len.c", "formal_eq.c", "formal_num.c"}}, want: []bool{true}},
		{name: "taking the address counts as reaching", variants: strVariants, groups: strGroups,
			files: strFiles(map[string]string{"formal_len.c": "int main(void) { t_u64 (*f)(t_u64, t_u64) = t_u64_mul; (void)f; return 0; }\n"}),
			want:  []bool{true, false, true}},
		{name: "a file-scope mention reaches every program", variants: [][]string{{"t_str.c", "tbl.c", "t_u64_pair.c"}, {"t_str.c", "tbl.c", "t_u64_native.c"}}, groups: strGroups,
			files: strFiles(map[string]string{"tbl.c": "static t_u64 (*const tbl)(t_u64, t_u64) = t_u64_mul;\nvoid t_tbl_use(void) { (void)tbl; }\n"}),
			want:  []bool{true, true, true}},
		{name: "single variant: nothing to skip", files: strFiles(nil), variants: strVariants[:1], groups: strGroups, want: []bool{true, true, true}},
		{name: "a variant source with data", variants: strVariants, groups: strGroups, doubt: true, want: []bool{true, true, true},
			files: strFiles(map[string]string{"t_u64_native.c": native + "const t_u32 t_u64_native_tag = 1U;\n"})},
		{name: "a variant source in assembly", variants: [][]string{{"t_str.c", "t_u64_pair.c"}, {"t_str.c", "t_u64.x86_64.S"}}, groups: strGroups, doubt: true, want: []bool{true, true, true},
			files: strFiles(map[string]string{"t_u64.x86_64.S": ".globl t_u64_mul\n"})},
		{name: "a macro names a variant function", variants: strVariants, groups: strGroups, doubt: true, want: []bool{true, true, true},
			files: strFiles(map[string]string{"t_str.h": "#define T_STR_MUL t_u64_mul\n"})},
		{name: "a static helper defined twice", variants: [][]string{{"t_str.c", "dup.c", "t_u64_pair.c"}, {"t_str.c", "dup.c", "t_u64_native.c"}}, groups: strGroups, doubt: true, want: []bool{true, true, true},
			files: strFiles(map[string]string{"dup.c": "static t_u64 str_acc(t_u64 a, t_u64 b) { return a; }\nvoid t_dup(void) { }\n"})},
		// A doubt inside one harness keeps only that harness's programs.
		{name: "a definition the parser cannot read", variants: strVariants, groups: strGroups, want: []bool{false, true, true},
			files: strFiles(map[string]string{"formal_eq.c": "static void each(void (*fn)(void)) { fn(); }\nint main(void) { return 0; }\n"})},
		{name: "a body in a header under a subdirectory reaches", variants: strVariants, groups: strGroups, want: []bool{true, false, true},
			files: strFiles(map[string]string{"sub/inl.h": "static t_u64 inl_sq(t_u64 a) { return t_u64_mul(a, a); }\n",
				"formal_len.c": "#include \"sub/inl.h\"\nint main(void) { t_u64 a; (void)inl_sq(a); return (int)t_str_len(\"ab\"); }\n"})},
		{name: "a brace in a literal", variants: strVariants, groups: strGroups, want: []bool{true, false, true},
			files: strFiles(map[string]string{"formal_len.c": "int main(void) { return (int)t_str_len(\"{\"); }\n"})},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tc.files {
				_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			abs := func(in [][]string) [][]string {
				out := make([][]string, len(in))
				for i, g := range in {
					for _, f := range g {
						out[i] = append(out[i], filepath.Join(dir, f))
					}
				}
				return out
			}
			got, doubt := l5Reaching(abs(tc.groups), abs(tc.variants), []string{dir})
			if (doubt != "") != tc.doubt || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("l5Reaching = %v (doubt %q), want %v (doubt %v)", got, doubt, tc.want, tc.doubt)
			}
		})
	}

	// Every backend variant keeps at least one program, so the assertions
	// of its own sources stay in the property list.
	t.Run("one program per variant survives", func(t *testing.T) {
		var programs []l5Program
		for v := range 3 {
			for g := range 3 {
				programs = append(programs, l5Program{label: fmt.Sprintf("v%d g%d", v, g), variant: v, group: g})
			}
		}
		labels := func(ps []l5Program) []string {
			var out []string
			for _, p := range ps {
				out = append(out, p.label)
			}
			return out
		}
		kept, skipped := skipUnreached(programs, []bool{false, false, false})
		if want := []string{"v0 g0", "v0 g1", "v0 g2", "v1 g0", "v2 g0"}; !reflect.DeepEqual(labels(kept), want) {
			t.Fatalf("no group reaches: kept %v, want %v", labels(kept), want)
		}
		if len(skipped) != 4 {
			t.Fatalf("skipped %v", skipped)
		}
		kept, _ = skipUnreached(programs, []bool{false, true, false})
		if want := []string{"v0 g0", "v0 g1", "v0 g2", "v1 g1", "v2 g1"}; !reflect.DeepEqual(labels(kept), want) {
			t.Fatalf("group 1 reaches: kept %v, want %v", labels(kept), want)
		}
		kept, skipped = skipUnreached(programs, []bool{true, true, true})
		if len(kept) != 9 || len(skipped) != 0 {
			t.Fatalf("every group reaches: kept %d skipped %v", len(kept), skipped)
		}
	})

	// A function counts as reached when every variant reaches it (CP 9.13m), and a
	// harness that was skipped on a variant counts there with its first program.
	t.Run("reached on every variant", func(t *testing.T) {
		programs := []l5Program{{variant: 0, group: 0}, {variant: 0, group: 1}, {variant: 1, group: 0}}
		outs := []gateOutput{{reached: []string{"both", "first"}}, {reached: []string{"skipped"}}, {reached: []string{"both", "second"}}}
		want := []map[string]bool{{"both": true, "first": true, "skipped": true}, {"both": true, "second": true, "skipped": true}}
		if got := reachedOnEach(programs, outs); !reflect.DeepEqual(got, want) {
			t.Fatalf("reached %v, want %v", got, want)
		}
	})

	// The real t_str: only formal_t_str_num64.c reaches t_u64 (the u32/i32
	// parsers build their arithmetic from 16-bit pieces, CP 7.10).
	t.Run("real core/t_str", func(t *testing.T) {
		root, _ := filepath.Abs("../..")
		m, err := contract.LoadManifest(filepath.Join(root, "core", "t_str"))
		if err != nil {
			t.Fatal(err)
		}
		var groups [][]string
		for _, h := range m.FormalHarnesses {
			groups = append(groups, []string{filepath.Join(root, "core", "t_str", h)})
		}
		var variants [][]string
		for _, b := range []string{"t_u64_pair.c", "t_u64_native.c"} {
			variants = append(variants, []string{filepath.Join(root, "core", "t_str", "t_str.c"), filepath.Join(root, "core", "t_u64", b)})
		}
		incs := []string{filepath.Join(root, "core", "t_str"), filepath.Join(root, "core", "t_u64"), filepath.Join(root, "include")}
		got, doubt := l5Reaching(groups, variants, incs)
		reached := 0
		for _, r := range got {
			if r {
				reached++
			}
		}
		t.Logf("harnesses %v reach %v (doubt %q)", m.FormalHarnesses, got, doubt)
		want := make([]bool, len(m.FormalHarnesses))
		for i, h := range m.FormalHarnesses {
			want[i] = h == "formal_t_str_num64.c"
		}
		if doubt != "" || reached != 1 || !reflect.DeepEqual(got, want) {
			t.Fatalf("want only formal_t_str_num64.c reaching t_u64, got %v (doubt %q)", got, doubt)
		}
	})
}

// TestNoFormalInvocationNeverCached (CP 7.12a): the deferred L5 invocation
// of check --no-formal is never stored or replayed.
func TestNoFormalInvocationNeverCached(t *testing.T) {
	// CP 7.15a: only allow-listed skips are cacheable, so the precondition
	// uses one; the Deferred flag alone must still block it.
	skip := func(why string) VerifyInvocation {
		return VerifyInvocation{Gates: []diag.GateResult{{Name: proofGate, Status: diag.StatusSkipped, Summary: why}}}
	}
	deferred := skip(quarantineSkip)
	if !deferred.cacheable() {
		t.Fatal("precondition: a plain skipped invocation is cacheable")
	}
	deferred.Deferred = true
	if deferred.cacheable() {
		t.Fatal("a deferred L5 invocation must not be cacheable")
	}
	if skip(NoFormalSummary).cacheable() {
		t.Fatal("the --no-formal summary is not an allow-listed skip")
	}
}
