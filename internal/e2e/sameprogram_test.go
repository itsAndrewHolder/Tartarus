package e2e

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// sameFiles is a slice with two choices of source: a function for each form of t_u64,
// and a table for each way to work out a float. The table is data in a source of a
// backend, so the text of the sources says nothing certain (l5Reaching). Its harnesses
// reach neither, the function by a call, the function by its address alone, and the
// table.
func sameFiles() map[string]string {
	const stamp = "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=portable */\n#include \"t_same.h\"\n\n"
	harness := func(body string) string {
		return stamp + "int main(void)\n{\n    const t_u32 v = t_nondet_u32() & 0xFFU;\n" + body + "    return 0;\n}\n"
	}
	step := "t_u32 t_same_step(t_u32 v)\n{\n    return v ^ 1U;\n}\n"
	table := "const t_u32 t_same_table[2] = { 3U, 5U };\n"
	return map[string]string{
		"t_same.h": `/* @tartarus-file version=` + version.Number + ` schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_SAME_H
#define T_SAME_H

#include "tartarus.h"

/* Two numbers; the second is the larger one. */
extern const t_u32 t_same_table[2];

/* Returns v with its lowest bit turned. */
t_u32 t_same_step(t_u32 v);

/* Returns v, and 9 for a larger one. */
t_u32 t_same_most(t_u32 v);

/* The same, through a pointer. */
t_u32 t_same_through(t_u32 v);

#endif /* T_SAME_H */
`,
		"t_same.c": stamp + `typedef t_u32 (*same_step_fn)(t_u32 v);

t_u32 t_same_most(t_u32 v)
{
    return (v > 9U) ? 9U : v;
}

t_u32 t_same_through(t_u32 v)
{
    const same_step_fn step = &t_same_step;

    return step(v);
}
`,
		"t_same_native.c": stamp + step, "t_same_pair.c": stamp + step,
		"t_same_binary64.c": stamp + table, "t_same_x87.c": stamp + table,
		"formal_same_most.c":    harness("    t_assert((t_same_most(v) <= 9U) ? T_TRUE : T_FALSE);\n"),
		"formal_same_step.c":    harness("    t_assert((t_same_step(v) == (v ^ 1U)) ? T_TRUE : T_FALSE);\n"),
		"formal_same_through.c": harness("    t_assert((t_same_through(v) == (v ^ 1U)) ? T_TRUE : T_FALSE);\n"),
		"formal_same_table.c":   harness("    t_assert((t_same_table[v & 1U] <= 5U) ? T_TRUE : T_FALSE);\n    t_assert((t_same_table[0] < t_same_table[1]) ? T_TRUE : T_FALSE);\n    t_assert((t_same_most(v) <= 9U) ? T_TRUE : T_FALSE);\n"),
		"test_t_same.c":         stamp + "int main(void)\n{\n    return ((t_same_most(12U) == 9U) && (t_same_step(1U) == 0U) && (t_same_through(1U) == 0U)) ? 0 : 1;\n}\n",
		"tartarus.json": `{"schema_version": 2, "name": "t_same", "mode": "greenfield", "triage": "tartarus_core", "compliance": "portable",
"purpose": "One harness, several backends (CP 9.14a)", "env": "freestanding", "concurrency": "pure", "memory": "no_alloc",
"header": "t_same.h", "sources": ["t_same.c", "t_same_native.c", "t_same_pair.c", "t_same_binary64.c", "t_same_x87.c"],
"source_when": {"t_same_native.c": {"u64_backend": "native"}, "t_same_pair.c": {"u64_backend": "pair"},
"t_same_binary64.c": {"float_eval": "binary64"}, "t_same_x87.c": {"float_eval": "x87"}},
"tests": ["test_t_same.c"],
"formal_harnesses": ["formal_same_most.c", "formal_same_step.c", "formal_same_through.c", "formal_same_table.c"],
"unverified_boundary": "none", "max_retries": 10, "max_amendments": 3}
`,
	}
}

// TestSameProgramOnce (CP 9.14a): where the prover would see the same program with two
// backends, one proof stands for both, and the report says so. A backend whose function
// the harness reaches, by a call or through a pointer, and one that differs in data
// alone, keep their own proofs: what is wrong there is found.
func TestSameProgramOnce(t *testing.T) {
	t.Parallel()
	bin, image, _ := requireE2E(t)
	check := func(t *testing.T, edit func(map[string]string)) (int, diag.Report, string, string) {
		files := sameFiles()
		edit(files)
		dir := t.TempDir()
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		lockSliceDir(t, dir)
		code, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", "L5-cbmc", "--image", image, "--json")
		_, notes := gateNotes(rep, "L5-cbmc")
		return code, rep, raw, notes
	}
	swap := func(file, old, now string) func(map[string]string) {
		return func(files map[string]string) {
			if strings.Count(files[file], old) != 1 {
				panic(fmt.Sprintf("%s does not hold %q once", file, old))
			}
			files[file] = strings.Replace(files[file], old, now, 1)
		}
	}
	stands := func(harness, ran, other string) string {
		said := "proof"
		if strings.HasPrefix(harness, "every input of ") {
			said = "answer"
		}
		return harness + ": the " + said + " with backend " + ran + " stands for " + other + " too"
	}
	const native, pair, x87 = "t_same_native.c+t_same_binary64.c", "t_same_pair.c+t_same_binary64.c", "t_same_pair.c+t_same_x87.c"

	t.Run("one proof for two backends", func(t *testing.T) {
		t.Parallel()
		code, _, raw, notes := check(t, func(map[string]string) {})
		if code != 0 {
			t.Fatalf("does not pass:\n%s", raw)
		}
		for _, harness := range []string{"formal_same_most.c", "formal_same_table.c", "every input of t_same_most"} {
			if want := stands(harness, pair, native); !strings.Contains(notes, want) {
				t.Errorf("without %q: %s", want, notes)
			}
		}
		// The functions stand in two files, and each program with x87 has another table.
		for _, not := range []string{"formal_same_step.c: the proof", "formal_same_through.c: the proof", "t_same_step: the answer", "t_same_through: the answer", x87} {
			if strings.Contains(notes, not) {
				t.Errorf("one proof was taken for two programs (%s): %s", not, notes)
			}
		}
	})
	for name, c := range map[string]struct {
		file, old, now string
		failed         []string // the program that finds it
		not            string
	}{
		"a function that the harness reaches, in the backend that is asked first": {"t_same_pair.c", "v ^ 1U", "v ^ 2U",
			[]string{pair + " formal_same_step.c", pair + " formal_same_through.c"}, native + " formal"},
		"a function that the harness reaches, in another one": {"t_same_native.c", "v ^ 1U", "v ^ 2U",
			[]string{native + " formal_same_step.c", native + " formal_same_through.c"}, "t_same_pair.c+t_same_binary64.c formal"},
		"data alone": {"t_same_x87.c", "5U", "3U", []string{x87 + " formal_same_table.c"}, "binary64.c formal"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, rep, raw, _ := check(t, swap(c.file, c.old, c.now))
			var said string
			for _, d := range rep.Diagnostics {
				said += d.Message + "\n"
			}
			for _, want := range c.failed {
				if code == 0 || !strings.Contains(said, want) {
					t.Errorf("the difference is not found by %s:\n%s\n%s", want, said, raw)
				}
			}
			if strings.Contains(said, c.not) {
				t.Errorf("a program without the difference fails:\n%s", said)
			}
		})
	}
	// An input that no harness gives: the program that the gate makes for the function
	// finds it, on the one backend that has it.
	t.Run("a function that fails for one input", func(t *testing.T) {
		t.Parallel()
		code, rep, raw, _ := check(t, swap("t_same_native.c", "v ^ 1U", "(v == 1000U) ? (v / (v - 1000U)) : (v ^ 1U)"))
		found := slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
			return d.RuleID == "T-L5-EVERY-INPUT" && strings.HasPrefix(d.Message, native+": ") && strings.Contains(d.Message, "t_same_step")
		})
		if code == 0 || !found {
			t.Errorf("the input is not found on %s alone:\n%s", native, raw)
		}
	})
	t.Run("a function that fails on each backend", func(t *testing.T) {
		t.Parallel()
		code, rep, raw, notes := check(t, swap("t_same.c", "(v > 9U) ? 9U : v", "(v == 1000U) ? (v / (v - 1000U)) : ((v > 9U) ? 9U : v)"))
		found := slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool {
			return d.RuleID == "T-L5-EVERY-INPUT" && strings.Contains(d.Message, "t_same_most") && !strings.Contains(d.Message, ".c+")
		})
		if code == 0 || !found || strings.Contains(notes, "every input of t_same_most: the answer") {
			t.Errorf("the input is not found on each backend by itself: %s\n%s", notes, raw)
		}
	})
	// The proof that would stand for another one fails: the other is proved itself.
	t.Run("a proof that fails stands for nothing", func(t *testing.T) {
		t.Parallel()
		code, rep, raw, notes := check(t, swap("formal_same_most.c", "<= 9U", "<= 8U"))
		var said string
		for _, d := range rep.Diagnostics {
			said += d.Message + "\n"
		}
		for _, backend := range []string{native, pair, x87} {
			if code == 0 || !strings.Contains(said, backend+" formal_same_most.c") {
				t.Errorf("%s does not fail by itself:\n%s\n%s", backend, said, raw)
			}
		}
		if strings.Contains(notes, "formal_same_most.c: the proof") {
			t.Errorf("a proof that failed stands for another: %s", notes)
		}
	})
}
