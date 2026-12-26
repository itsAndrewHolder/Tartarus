package gates

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestAsmArchFromName(t *testing.T) {
	for in, want := range map[string]string{
		"add.x86_64.S": "x86_64", "k/add.sparc.S": "sparc", "add.thumb.S": "thumb",
		"add.S": "", "add.mips.S": "", ".x86_64.S": "", "add.asm": "", "add.dos.asm": "", "add.dos16.asm": "dos16", "k/add.dos32.asm": "dos32", "add.dos16.S": "", "add.sparc.asm": "", "add.c": "",
	} {
		if got := contract.AsmArch(in); got != want {
			t.Errorf("AsmArch(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckAsmFileRules(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	body := "\t.text\n\t.globl\tf_add\nf_add:\n\tret\n"
	write("ok.x86_64.S", "/* @tartarus-asm arch=x86_64 reason=carry flag symbols=f_add */\n"+body)
	write("undoc.x86_64.S", "/* adds */\n"+body)
	write("wrongarch.x86_64.S", "/* @tartarus-asm arch=sparc reason=x symbols=f_add */\n"+body)
	write("extra.x86_64.S", "/* @tartarus-asm arch=x86_64 reason=x symbols=f_add,f_gone */\n"+body)
	hdr := map[string]bool{"f_add": true}

	cases := map[string][]string{
		"ok.x86_64.S":        nil,
		"undoc.x86_64.S":     {"T-L1-ASM-UNDOCUMENTED"},
		"wrongarch.x86_64.S": {"T-L1-ASM-UNDOCUMENTED"},
		"extra.x86_64.S":     {"T-L1-ASM-UNDECLARED"},
	}
	for f, want := range cases {
		ds := checkAsmFile(readAsm(t, dir, f), f, hdr)
		if len(ds) != len(want) {
			t.Errorf("%s: %d findings %v, want %v", f, len(ds), ds, want)
			continue
		}
		for i, d := range ds {
			if d.RuleID != want[i] {
				t.Errorf("%s: rule %s, want %s", f, d.RuleID, want[i])
			}
		}
	}
	if ds := checkAsmFile(readAsm(t, dir, "ok.x86_64.S"), "ok.x86_64.S", map[string]bool{}); len(ds) != 1 || ds[0].RuleID != "T-L1-ASM-UNDECLARED" {
		t.Errorf("undeclared in header: got %v", ds)
	}
}

func TestInlineAsmRe(t *testing.T) {
	for s, hit := range map[string]bool{
		`__asm__("nop");`: true, `asm("nop");`: true, `#pragma aux f = "nop"`: true,
		`int asmcount;`: false, `t_asm_add32(a, b);`: false,
	} {
		if got := inlineAsmRe.MatchString(s); got != hit {
			t.Errorf("%q: match %v, want %v", s, got, hit)
		}
	}
}

func readAsm(t *testing.T, dir, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestAsmReviewRegressions(t *testing.T) {
	// SPDX line before the annotation still counts as the leading block.
	blk := firstCommentBlock("// SPDX-License-Identifier: MIT\n/* @tartarus-asm arch=x86_64 reason=r symbols=f */\n\t.text\n")
	if asmAnnotRe.FindStringSubmatch(blk) == nil {
		t.Errorf("annotation after an SPDX line not found in %q", blk)
	}
	// An include path containing "asm" is not inline assembly; _asm is.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.c"), []byte("#include \"asm.h\"\nint f(void) { _asm { nop } return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &contract.Manifest{Header: "x.h", Sources: []string{"x.c"}}
	ds := findInlineAsm(newAccount(asmGate, dir, gatePlan{}), m)
	if len(ds) != 1 || ds[0].Line != 2 {
		t.Errorf("want one T-L1-ASM-INLINE on line 2, got %v", ds)
	}
	// Every symbol of a multi-symbol .globl is checked.
	if err := os.WriteFile(filepath.Join(dir, "m.x86_64.S"), []byte("/* @tartarus-asm arch=x86_64 reason=r symbols=f_a */\n\t.globl f_a, f_b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ds = checkAsmFile(readAsm(t, dir, "m.x86_64.S"), "m.x86_64.S", map[string]bool{"f_a": true})
	if len(ds) != 1 || ds[0].RuleID != "T-L1-ASM-UNDECLARED" {
		t.Errorf("undeclared second symbol: got %v", ds)
	}
}
