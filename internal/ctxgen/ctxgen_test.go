package ctxgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/arch"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

const repoRoot = "../.."

func load(t *testing.T) *Table {
	t.Helper()
	tbl, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return tbl
}

func TestRegenerationIsClean(t *testing.T) {
	files, err := Generate(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		got, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(p)))
		if err != nil {
			t.Errorf("%s: %v (run go generate ./internal/ctxgen)", p, err)
			continue
		}
		if !bytes.Equal(got, files[p]) {
			t.Errorf("%s differs from regeneration (edited by hand? run go generate ./internal/ctxgen)", p)
		}
	}
	// A file that the table no longer has is not left behind.
	for _, dir := range []string{"core/t_ctx", "testdata/ctx_clobber"} {
		for _, pat := range []string{"*.S", "*.asm"} {
			found, _ := filepath.Glob(filepath.Join(repoRoot, dir, pat))
			for _, f := range found {
				if _, ok := files[dir+"/"+filepath.Base(f)]; !ok {
					t.Errorf("%s/%s has no row in %s", dir, filepath.Base(f), TablePath)
				}
			}
		}
	}
}

// TestConventionsCoverAsmLanes: every lane that can run assembly has a
// convention, and no convention is without a lane.
func TestConventionsCoverAsmLanes(t *testing.T) {
	tbl := load(t)
	want := map[string]bool{}
	for _, l := range lanes.All() {
		if l.AsmArch != "" {
			want[l.AsmArch] = true
			if tbl.Lookup(l.AsmArch) == nil {
				t.Errorf("lane %s: %s has no convention for %s", l.Name, TablePath, l.AsmArch)
			}
		}
	}
	for _, c := range tbl.Conventions {
		if !want[c.Arch] {
			t.Errorf("%s: no lane has asm_arch %s", c.Name, c.Arch)
		}
	}
}

// TestTableIsChecked plants an error in the table and wants it refused.
func TestTableIsChecked(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*Table)
		want   string
	}{
		"as it is":               {func(*Table) {}, ""},
		"no such format":         {func(t *Table) { t.Conventions[0].Format = "coff" }, "no object format"},
		"no emitter":             {func(t *Table) { t.Conventions[0].Arch = "vax" }, "no emitter"},
		"twice":                  {func(t *Table) { t.Conventions = append(t.Conventions, t.Conventions[0]) }, "two conventions for"},
		"no source":              {func(t *Table) { t.Conventions[0].Source = "" }, "source"},
		"saved and scratch":      {func(t *Table) { t.Conventions[0].Saved = append(t.Conventions[0].Saved, t.Conventions[0].Scratch[0]) }, " is "},
		"no untouched registers": {func(t *Table) { t.Conventions[0].Untouched = nil }, "untouched"},
		"patterns too alike": {func(t *Table) {
			t.Conventions[0].Control[0].Patterns[1] ^= t.Conventions[0].Control[0].Keep & -t.Conventions[0].Control[0].Keep
		}, "differ in every kept bit"},
		"odd alignment": {func(t *Table) { t.Conventions[0].Stack.Align = 12 }, "stack align"},
	} {
		var tbl Table
		if err := json.Unmarshal(arch.ConventionsJSON, &tbl); err != nil {
			t.Fatal(err)
		}
		tc.change(&tbl)
		raw, err := json.Marshal(&tbl)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(raw)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
	if _, err := Parse([]byte(`{"schema": 1, "surprise": 2}`)); err == nil {
		t.Error("an unknown key was accepted")
	}
}

// TestEveryRowCanBeForgotten: a planted loss that changes nothing would let a
// probe pass for no reason.
func TestEveryRowCanBeForgotten(t *testing.T) {
	tbl := load(t)
	for i := range tbl.Conventions {
		c := &tbl.Conventions[i]
		whole := tbl.EmitSwitch(c, "")
		probe := string(tbl.EmitProbe(c))
		if len(c.Rows()) == 0 || len(c.Rows()) > WindowBit {
			t.Errorf("%s: %d rows, want 1 to %d (a bit for each)", c.Name, len(c.Rows()), WindowBit)
		}
		seen := map[string]string{string(whole): "the real switch"}
		for _, row := range append(c.Rows(), c.Derailing()...) {
			got := string(tbl.EmitSwitch(c, row))
			if same, dup := seen[got]; dup {
				t.Errorf("%s: the switch without %s is %s", c.Name, row, same)
			}
			seen[got] = "also the one without " + row
		}
		for _, row := range c.Rows() {
			if !strings.Contains(probe, "the switch without "+row) {
				t.Errorf("%s: the probe has no switch without %s", c.Name, row)
			}
		}
	}
}

// TestPatternsAreNoAddress: a switch that forgets a register leaves an address
// there, and the addresses of contexts and stacks are even.
func TestPatternsAreNoAddress(t *testing.T) {
	seen := map[uint32]int{}
	for i := range 8 * windowDepth * 2 {
		p := pattern(i)
		if p&1 != 1 || p>>32 == p&0xffffffff {
			t.Errorf("pattern %d is %#x: want it odd, with two different halves", i, p)
		}
		if j, dup := seen[uint32(p)]; dup {
			t.Errorf("patterns %d and %d are alike", i, j)
		}
		seen[uint32(p)] = i
	}
}

// comments of the generated files, and the instruction of a line.
var asmComment = regexp.MustCompile(`/\*.*?\*/|;.*`)

// written returns the operand that an instruction writes: the first in Intel
// syntax, the last in the others.
func written(c *Convention, line string) string {
	line = strings.TrimSpace(asmComment.ReplaceAllString(line, ""))
	_, operands, _ := strings.Cut(line, " ")
	all := strings.Split(operands, ",")
	if c.format.Name == "omf" {
		return strings.TrimSpace(all[0])
	}
	return strings.TrimSpace(all[len(all)-1])
}

// TestSwitchLeavesTheRest: the switch writes no register that is the system's
// and does not touch the direction flag, and it stores nothing below its own
// stack pointer, where an interrupt or a signal may write.
func TestSwitchLeavesTheRest(t *testing.T) {
	tbl := load(t)
	implicit := regexp.MustCompile(`^(std|cld|popfw?|popfd|l[defgs]s|wr|wrpr|int|syscall|ta)\b`)
	below := regexp.MustCompile(`-\d+\((%rsp|%esp)\)|\[%sp-|\[(esp|bp|sp)-`)
	for i := range tbl.Conventions {
		c := &tbl.Conventions[i]
		check := func(text string) []string {
			var bad []string
			for line := range strings.Lines(text) {
				insn := strings.TrimSpace(asmComment.ReplaceAllString(line, ""))
				if strings.HasPrefix(insn, "assume ") || strings.HasPrefix(insn, "*") {
					continue
				}
				if slices.Contains(c.Untouched, written(c, line)) || implicit.MatchString(insn) || below.MatchString(insn) {
					bad = append(bad, insn)
				}
			}
			return bad
		}
		if bad := check(string(tbl.EmitSwitch(c, ""))); bad != nil {
			t.Errorf("%s: the switch has %q", c.Name, bad)
		}
		planted := map[string]string{"elf": "    movl %eax, " + c.Untouched[0], "omf": "    mov " + c.Untouched[0] + ", ax"}[c.Format]
		if bad := check(planted + "\n    std\n"); len(bad) != 2 {
			t.Errorf("%s: %q and std are not both seen: %q", c.Name, planted, bad)
		}
	}
}

// TestLimitWordOrder: while the stack pointer changes the runtime's limit is 0,
// because an interrupt that checks its stack in between would compare one stack
// with the limit of the other. The old limit is read before that.
func TestLimitWordOrder(t *testing.T) {
	tbl := load(t)
	seen := 0
	for i := range tbl.Conventions {
		c := &tbl.Conventions[i]
		word := c.Stack.LimitWord
		if word == "" {
			continue
		}
		seen++
		var order []string
		text, _, _ := strings.Cut(string(tbl.EmitSwitch(c, "")), "\n"+fmt.Sprintf(c.format.Symbol, FrameSymbol)+":")
		_, text, _ = strings.Cut(text, "\n"+fmt.Sprintf(c.format.Symbol, SwapSymbol)+":")
		for line := range strings.Lines(text) {
			to := written(c, line)
			switch insn := strings.Fields(asmComment.ReplaceAllString(line, " ")); {
			case len(insn) == 0:
			case strings.Contains(to, word) && (strings.HasSuffix(strings.TrimSpace(line), ", 0") || strings.Contains(line, "%g0")):
				order = append(order, "zero")
			case strings.Contains(to, word):
				order = append(order, "limit")
			case strings.Contains(line, word) && (insn[0] == "mov" || insn[0] == "ld"):
				order = append(order, "read")
			case (insn[0] == "mov" || insn[0] == "ld") && (to == "sp" || to == "esp" || to == "%sp"):
				order = append(order, "stack")
			}
		}
		if got := strings.Join(order, " "); got != "read zero stack limit" {
			t.Errorf("%s: the switch has %q, want read zero stack limit", c.Name, got)
		}
	}
	if seen != 3 {
		t.Errorf("%d conventions have a limit word, want 3", seen)
	}
}

// TestCtxStackFitsBudget: the stacks of the tests are T_CTX_STACK_MIN for the
// switch and the manifest's stack_budget for the entry function, which L1
// checks against the worst case.
func TestCtxStackFitsBudget(t *testing.T) {
	number := func(file, pattern string) int {
		raw, err := os.ReadFile(filepath.Join(repoRoot, file))
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(pattern).FindSubmatch(raw)
		if m == nil {
			t.Fatalf("%s has no %s", file, pattern)
		}
		n, err := strconv.Atoi(string(m[1]))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	least := number("core/t_ctx/t_ctx.h", `T_CTX_STACK_MIN = (\d+)`)
	if body, budget := number("core/t_ctx/test_t_ctx.c", `TEST_BODY = (\d+)`), number("core/t_ctx/tartarus.json", `"stack_budget": (\d+)`); body != budget {
		t.Errorf("core/t_ctx: TEST_BODY is %d, stack_budget %d", body, budget)
	}
	for _, slice := range []string{"ctx_clobber", "ctx_hosted"} {
		stack := number(fmt.Sprintf("testdata/%s/test_%s.c", slice, slice), `TEST_STACK = (\d+)`)
		if budget := number("testdata/"+slice+"/tartarus.json", `"stack_budget": (\d+)`); stack < least+budget {
			t.Errorf("testdata/%s: stacks of %d bytes, want %d for the switch and %d for the entry", slice, stack, least, budget)
		}
	}
}
