package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFakeTool writes a shell script and makes it executable.
func writeFakeTool(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake %s: %v", name, err)
	}
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatalf("chmod fake %s: %v", name, err)
	}
	return p
}

// useAddr2line points the package at a fake addr2line for one test.
func useAddr2line(t *testing.T, path string) {
	t.Helper()
	old := addr2lineBin
	addr2lineBin = path
	t.Cleanup(func() { addr2lineBin = old })
}

// useObjdump points the package at the given fake objdump binaries.
func useObjdump(t *testing.T, paths ...string) {
	t.Helper()
	old := objdumpBins
	objdumpBins = paths
	t.Cleanup(func() { objdumpBins = old })
}

// llvmExcerpt mimics llvm-objdump: "addr: xx xx xx xx \tinsn", plus a header
// and a section line that must not be mistaken for instructions.
const llvmExcerpt = `#!/bin/sh
echo '/tmp/tartarus-l3-leon3-1/leon3.elf:	file format elf32-sparc'
echo ''
echo 'Disassembly of section .text:'
echo '40001224: 01 00 00 00 	nop'
echo '40001228: 01 00 00 00 	nop'
echo '4000122c: 01 00 00 00 	nop'
echo '40001230: 01 00 00 00 	nop'
echo '40001234: 81 c3 e0 08 	jmp %o7 + 8'
echo '40001238: 01 00 00 00 	nop'
echo '4000123c: 01 00 00 00 	nop'
echo '40001240: c2 02 60 04 	ld [%o1 + 4], %g1'
echo '40001244: 91 d0 20 00 	mov %g0, %o0'
`

// TestLeon3TrapLocated (CP 2.3, D4): the PC maps to file:line and the 9
// instruction window around the fault lands in related[] with the fault marked.
func TestLeon3TrapLocated(t *testing.T) {
	dir := t.TempDir()
	useAddr2line(t, writeFakeTool(t, dir, "fake-addr2line", `#!/bin/sh
printf 'load_word\n/workspace/src/ualign.c:12\n'
`))
	useObjdump(t, writeFakeTool(t, dir, "fake-objdump", llvmExcerpt))

	d := leon3TrapDiagnostic(context.Background(), "L3-sparc-leon3", "/tmp/leon3.elf",
		"T_LEON3_TRAP:UNALIGNED_ACCESS pc=0x40001234")

	if d.RuleID != "T-L3-SPARC-TRAP" || d.Tool != "qemu-system-sparc" {
		t.Fatalf("rule/tool = %s/%s, want T-L3-SPARC-TRAP/qemu-system-sparc", d.RuleID, d.Tool)
	}
	if d.File != "ualign.c" || d.Line != 12 {
		t.Fatalf("file:line = %q:%d, want ualign.c:12", d.File, d.Line)
	}
	if !strings.Contains(d.Message, "load_word") {
		t.Fatalf("message = %q, want it to name load_word", d.Message)
	}
	if !strings.Contains(d.Message, "pc=0x40001234") {
		t.Fatalf("message = %q, want it to carry the pc", d.Message)
	}
	if len(d.Related) != 9 {
		t.Fatalf("related = %d lines, want 9: %+v", len(d.Related), d.Related)
	}

	var faults []string
	for _, r := range d.Related {
		if strings.Contains(r.Message, "<-- fault") {
			faults = append(faults, r.Message)
		}
	}
	if len(faults) != 1 {
		t.Fatalf("fault markers = %d, want exactly 1: %+v", len(faults), d.Related)
	}
	if !strings.HasPrefix(faults[0], "0x40001234:") {
		t.Fatalf("fault marker on %q, want the 0x40001234 line", faults[0])
	}
}

// TestLeon3TrapNoSymbols (CP 2.3): without -g the tool answers "??:0"; the
// diagnostic keeps the PC and falls back to the raw line's information but
// never invents a source position.
func TestLeon3TrapNoSymbols(t *testing.T) {
	dir := t.TempDir()
	useAddr2line(t, writeFakeTool(t, dir, "fake-addr2line", `#!/bin/sh
printf '??\n??:0\n'
`))
	// No disassembler needed for this trap class; make sure nothing is found.
	useObjdump(t)

	d := leon3TrapDiagnostic(context.Background(), "L3-sparc-leon3", "/tmp/leon3.elf",
		"T_LEON3_TRAP:DATA_ACCESS_FAULT pc=0x40001234")

	if d.Line != 0 {
		t.Fatalf("line = %d, want 0 (no symbols)", d.Line)
	}
	if d.File != "" {
		t.Fatalf("file = %q, want empty (no symbols)", d.File)
	}
	if !strings.Contains(d.Message, "pc=0x40001234") {
		t.Fatalf("message = %q, want it to carry the pc", d.Message)
	}
	if strings.Contains(d.Message, " in ") {
		t.Fatalf("message = %q, want no unknown function name", d.Message)
	}
}

// TestLeon3TrapStackOverflowSkipsObjdump (CP 2.3): only unaligned, TRAP_ and
// illegal-instruction traps pay for a disassembly run.
func TestLeon3TrapStackOverflowSkipsObjdump(t *testing.T) {
	dir := t.TempDir()
	useAddr2line(t, writeFakeTool(t, dir, "fake-addr2line", `#!/bin/sh
printf 'deep_call\n/workspace/src/recurse.c:5\n'
`))
	marker := filepath.Join(dir, "objdump.ran")
	useObjdump(t, writeFakeTool(t, dir, "fake-objdump", "#!/bin/sh\n"+
		"echo ran > "+marker+"\n"+
		"echo '40001234: 81 c3 e0 08 	jmp %o7 + 8'\n"))

	d := leon3TrapDiagnostic(context.Background(), "L3-sparc-leon3", "/tmp/leon3.elf",
		"T_LEON3_TRAP:STACK_OVERFLOW pc=0x40001234")

	if _, err := os.Stat(marker); err == nil {
		t.Fatal("objdump was run for STACK_OVERFLOW, want it skipped")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat marker: %v", err)
	}
	if len(d.Related) != 0 {
		t.Fatalf("related = %+v, want none for STACK_OVERFLOW", d.Related)
	}
	if !strings.Contains(d.Message, "in deep_call") {
		t.Fatalf("message = %q, want the symbolised function", d.Message)
	}
}

// TestLeon3TrapStmtLine: the real -O2 line table of fixture 62's load ends
// with a non-statement row for "}" (line 9); the statement is line 8.
func TestLeon3TrapStmtLine(t *testing.T) {
	table := `0x0000000000000044      6      5      1   0             3       0  is_stmt
0x0000000000000044      7      5      1   0             0       0  is_stmt
0x0000000000000044      8      5      1   0             0       0  is_stmt
0x0000000000000044      9      1      1   0             0       0 
0x0000000000000048      9      1      1   0             0       0 
0x0000000000000050      9      1      1   0             0       0  end_sequence`
	if got := pickStmtLine(table, 0x44, 9); got != 8 {
		t.Fatalf("pickStmtLine = %d, want 8", got)
	}
	if got := pickStmtLine(table, 0x48, 9); got != 9 {
		t.Fatalf("no is_stmt row at pc: got %d, want 9 unchanged", got)
	}
	if got := pickStmtLine(table, 0x44, 12); got != 12 {
		t.Fatalf("addr2line line disagrees with table: got %d, want 12 unchanged", got)
	}
	if got := parseObjdumpExcerpt("40002d58: 02 80 00 05 \tbe 5\n", 0x40002d58); len(got) != 1 || !strings.Contains(got[0].Message, "be 5") {
		t.Fatalf("mnemonic 'be' must survive byte stripping: %+v", got)
	}
}
