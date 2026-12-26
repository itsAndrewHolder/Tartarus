package gates

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/asmmark"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// TestUnmarkedEntries (CP 9.14) reads an object as objdump prints it: aliases
// at one address, a weak and a hidden function, a static one, and data.
func TestUnmarkedEntries(t *testing.T) {
	const text = `
x.o:     file format elf64-x86-64

SYMBOL TABLE:
0000000000000000 l    d  .text.a	0000000000000000 .text.a
0000000000000000 g       .text.a	0000000000000000 a_one
0000000000000000 g     F .text.a	0000000000000000 a_alias
0000000000000010 l     F .text.a	0000000000000000 a_static
0000000000000000 g     F .text.b	0000000000000000 .hidden b_bare
0000000000000008  w    F .text.b	0000000000000000 b_weak
0000000000000004 g     O .data	0000000000000004 c_word
0000000000000000         *UND*	0000000000000000 d_other


Disassembly of section .text.a:

0000000000000000 <a_alias>:
   0:	endbr64
   4:	jmp    10 <a_static>

0000000000000010 <a_static>:
  10:	ret

Disassembly of section .text.b:

0000000000000000 <b_bare>:
   0:	push   %rbx
   1:	ret

0000000000000008 <b_weak>:
   8:	nop
`
	bad, seen := unmarkedEntries(text)
	want := []unmarked{{"b_bare", "push"}, {"b_weak", "nop"}}
	if !slices.Equal(bad, want) || seen != 4 {
		t.Errorf("unmarked %v of %d entries, want %v of 4", bad, seen, want)
	}
}

// globlRe lists the names of one .globl line, labelRe a label on its line.
var (
	globlRe    = regexp.MustCompile(`(?m)^\s*\.globl\s+(.+)$`)
	labelsRe   = regexp.MustCompile(`^((?:[A-Za-z_]\w*:\s*)+)(.*)$`)
	sectionsRe = regexp.MustCompile(`^\s*(?:\.section\s+(\S+?)[,\s]|\.section\s+(\S+)$|(\.data|\.text|\.bss)\s*$)`)
)

// unmarkedInSource is the same question to the text of a file of ours, whose
// generators write no macros: the runtime's file is in no slice, so no gate
// of a slice looks at it.
func unmarkedInSource(src string) (bad []string, seen int) {
	global := map[string]bool{}
	for _, m := range globlRe.FindAllStringSubmatch(src, -1) {
		for _, s := range globalNames(m[1]) {
			global[s] = true
		}
	}
	section, waiting := ".text", []string(nil)
	for _, l := range strings.Split(src, "\n") {
		if m := sectionsRe.FindStringSubmatch(l + " "); m != nil {
			section = m[1] + m[2] + m[3]
			continue
		}
		rest := strings.TrimSpace(l)
		if m := labelsRe.FindStringSubmatch(l); m != nil {
			for _, s := range strings.Fields(strings.ReplaceAll(m[1], ":", " ")) {
				if global[s] && strings.HasPrefix(section, ".text") {
					waiting = append(waiting, s)
				}
			}
			rest = strings.TrimSpace(m[2])
		}
		if rest == "" || strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "/*") || strings.HasPrefix(rest, "*") {
			continue
		}
		seen += len(waiting)
		if rest != asmmark.Insn {
			bad = append(bad, waiting...)
		}
		waiting = nil
	}
	return bad, seen
}

// TestOurAssemblyHasLandingMarks (CP 9.14): every global function of every
// x86_64 assembly file that Tartarus ships begins with the mark, the runtime's
// file among them, and the file carries the note.
func TestOurAssemblyHasLandingMarks(t *testing.T) {
	root := filepath.Join("..", "..")
	want := map[string]int{"arch/linux/t_os_sys.x86_64.S": 40, "core/t_atomic/t_atomic.x86_64.S": 11, "core/t_ctx/t_ctx.x86_64.S": 2}
	for _, dir := range []string{"arch", "core"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || contract.AsmArch(p) != asmmark.Arch {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			src := readAsm(t, root, rel)
			bad, seen := unmarkedInSource(src)
			if len(bad) != 0 {
				t.Errorf("%s: %v begin without %s", rel, bad, asmmark.Insn)
			}
			if least, known := want[rel]; !known || seen < least {
				t.Errorf("%s: %d entries looked at, want at least %d (0: name the file here)", rel, seen, least)
			}
			delete(want, rel)
			if !strings.HasSuffix(src, asmmark.End(asmmark.Arch)) {
				t.Errorf("%s does not end with the property note", rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(want) != 0 {
		t.Errorf("not found: %v", want)
	}
	planted := strings.Replace(readAsm(t, root, "arch/linux/t_os_sys.x86_64.S"), "t_rt_trap:\n    endbr64\n", "t_rt_trap:\n", 1)
	if bad, _ := unmarkedInSource(planted); !slices.Equal(bad, []string{"t_rt_trap"}) {
		t.Errorf("a missing mark was planted in t_rt_trap; the test sees %v", bad)
	}
}

// TestLandingSourcesOfNoLane (CP 9.14): a file that no x86_64 lane selects is
// looked at too, or its predicate would hide a missing mark.
func TestLandingSourcesOfNoLane(t *testing.T) {
	m := &contract.Manifest{Name: "s", Sources: []string{"s.c", "s_a.x86_64.S", "s_b.i386.S"},
		SourceWhen: map[string]map[string]string{"s_a.x86_64.S": {"asm_arch": "x86_64", "os_backend": "uart"}}}
	if got := landingSources("/w", m); !slices.Equal(got, []string{filepath.Join("/w", "s_a.x86_64.S")}) {
		t.Errorf("landing sources %v", got)
	}
}

// TestWeakDefinition (CP 9.14): a weak definition may stand in for the stack
// limit of the file's own convention, and for nothing else; a weak reference is
// no definition. A slice's assembly may name that word, and no other name of the
// runtime.
func TestWeakDefinition(t *testing.T) {
	const limit = "    .weak t_leon3_stack_limit\nt_leon3_stack_limit:\n    .space 4\n"
	if ds := checkAsmFile("/* @tartarus-asm arch=x86_64 reason=r symbols=f_a */\n    .globl f_a\nf_a:\n    ret\n"+limit, "x.x86_64.S", map[string]bool{"f_a": true}); len(ds) != 1 {
		t.Errorf("the limit word of SPARC in x86_64 assembly: %v, want one finding", ds)
	}
	for _, c := range []struct {
		file, text string
		want       int
	}{
		{"x.sparc.S", "    st %l2, [%l0+%lo(t_leon3_stack_limit)]\n", 0},
		{"x.x86_64.S", "    movq t_leon3_stack_limit(%rip), %rax\n", 1},
		{"x.sparc64.S", "    set t_leon3_stack_limit, %o0\n", 1},
		{"x.sparc.S", "    set t_leon3_bss_words, %o0\n", 1},
		{"x.c", "extern t_u8 *t_leon3_stack_limit;\n", 1},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, c.file), []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		n := 0
		m := &contract.Manifest{SchemaVersion: 2, Name: "x", Header: "x.h", Sources: []string{c.file}, Triage: "tartarus_core"}
		for _, d := range runL1NoSuppress(newAccount("L1-no-suppress", dir, gatePlan{}), m).diags {
			if d.RuleID == "T-L1-RUNTIME-PRIVATE" {
				n++
			}
		}
		if n != c.want {
			t.Errorf("%s %q: %d finding(s), want %d", c.file, c.text, n, c.want)
		}
	}
	const head = "/* @tartarus-asm arch=sparc reason=r symbols=f_a */\n    .globl f_a\nf_a:\n    retl\n    nop\n"
	for body, want := range map[string]int{
		"    .weak environ\n": 0,
		limit:                 0,
		"    .weak f_b\nf_b:\n    retl\n    nop\n":                   1,
		"    .weak t_leon3_halt\nt_leon3_halt:\n    retl\n    nop\n": 1,
	} {
		ds := checkAsmFile(head+body, "x.sparc.S", map[string]bool{"f_a": true})
		if len(ds) != want {
			t.Errorf("%q: %v, want %d finding(s)", body, ds, want)
		}
	}
}
