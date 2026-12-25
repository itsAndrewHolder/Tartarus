package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// TestHarnessKeepsItsHeaderInEveryLane (CP 9.13m): the assertions of a slice are
// written out before the lanes compile it, its proof harnesses with them, and a
// harness may name a constant that only tartarus_cprover.h declares. C89 lets an
// undeclared function pass, so nobody saw that the lanes of L2 to L4 read the
// harness without that header. The slice's own files must never get it.
func TestHarnessKeepsItsHeaderInEveryLane(t *testing.T) {
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "calls")
	fake := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >>\"$FAKE_LINT_LOG\"\n" +
		"case \"$1\" in *consts) echo '{}' ;; *) echo '[]' ;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "tartarus-lint"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_LINT_LOG", log)
	dir := t.TempDir()
	stamp := "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=portable */\n"
	const constant = "static const t_u32 one = 1U;\n"
	for name, text := range map[string]string{
		"s.h":        "#ifndef S_H\n#define S_H\nt_u32 s_one(void);\n#endif\n",
		"s.c":        "#include \"s.h\"\n" + constant + "t_u32 s_one(void) { t_assert(T_TRUE); return one; }\n",
		"test_s.c":   "#include \"s.h\"\n" + constant + "int main(void) { t_assert(T_TRUE); return 0; }\n",
		"formal_s.c": "#include \"s.h\"\n" + constant + "int main(void) { t_assert(T_TRUE); return (int)T_MODEL_REFUSE_NONE; }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(stamp+text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := &contract.Manifest{Name: "s", Header: "s.h", Sources: []string{"s.c"}, Tests: []string{"test_s.c"},
		FormalHarnesses: []string{"formal_s.c"}, Mode: contract.ModeGreenfield, Compliance: contract.CompliancePortable}
	_, _, cleanup, err := stageAssertionMode(context.Background(), dir, m, false)
	if err != nil {
		t.Fatal(err)
	}
	cleanup()
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for line := range strings.Lines(string(calls)) {
		mode, _, _ := strings.Cut(line, " ")
		harness, own := strings.Contains(line, "formal_s.c"), strings.Contains(line, "/s.c") || strings.Contains(line, "test_s.c")
		if harness && own {
			t.Errorf("the harness and the slice's own files are read in one call: %s", line)
		}
		if has := strings.Contains(line, "-include "+cproverHeaderPath()); has != harness {
			t.Errorf("prover's header given: %v, a harness: %v: %s", has, harness, line)
		}
		if harness {
			seen[mode]++
		}
	}
	if len(seen) != 2 {
		t.Errorf("the harness was read by %v, want both the assertion and the constant pass:\n%s", seen, calls)
	}
}
