package gates

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// addr2lineBin resolves the trap PC to a function and a source position.
// It is a var (not a const) so unit tests can point it at a fake script.
var addr2lineBin = "llvm-addr2line-20"

// objdumpBins is tried in order for the instruction excerpt: the pinned
// llvm-objdump-20 first (its SPARC target is optional in the image), then the
// GNU objdump from the existing cross toolchain. A var so tests can fake it.
var objdumpBins = []string{"llvm-objdump-20", "sparc64-linux-gnu-objdump"}

// leon3PCRe matches the bare-metal guest trap marker, name plus faulting PC
// (arch/leon3/leon3_runtime.c prints "T_LEON3_TRAP:<NAME> pc=0x<hex>").
var leon3PCRe = regexp.MustCompile(`T_LEON3_TRAP:([A-Za-z0-9_]+) pc=0x([0-9a-fA-F]+)`)

const (
	// locateTimeout bounds one addr2line or objdump invocation.
	locateTimeout = 20 * time.Second
	// SPARC V8 instructions are 4 bytes wide, so a +/-4 instruction window is
	// 9 words: 16 bytes before the PC and 20 bytes after it.
	objdumpBefore = 16
	objdumpAfter  = 20
	// maxExcerpt caps related[] at the 9 instructions of that window.
	maxExcerpt = 9
)

// trapLocation is the result of locating a LEON3 trap: the marker's trap name
// and PC, the addr2line source position when the ELF still has symbols, and a
// disassembly excerpt for the fault classes that benefit from one.
type trapLocation struct {
	Name    string
	PC      uint64
	Func    string
	File    string
	Line    int
	Excerpt []diag.Location
}

// locateLeon3Trap parses "T_LEON3_TRAP:<NAME> pc=0x<hex>" out of serialLine
// and maps the PC to file:line via addr2line. ok is false only when the marker
// itself cannot be parsed; a missing symbol table still returns ok with an
// empty File/Line and Func.
func locateLeon3Trap(ctx context.Context, elf, serialLine string) (loc trapLocation, ok bool) {
	m := leon3PCRe.FindStringSubmatch(serialLine)
	if m == nil {
		return trapLocation{}, false
	}
	pc, err := strconv.ParseUint(m[2], 16, 64)
	if err != nil {
		return trapLocation{}, false
	}
	loc = trapLocation{Name: m[1], PC: pc}
	loc.Func, loc.File, loc.Line = addrToSource(ctx, elf, pc)
	if loc.Line > 0 {
		loc.Line = refineStmtLine(ctx, elf, pc, loc.Line)
	}
	if leon3WantsExcerpt(loc.Name) {
		loc.Excerpt = objdumpExcerpt(ctx, elf, pc)
	}
	return loc, true
}

// leon3WantsExcerpt reports whether the trap class is one where the faulting
// instruction matters: misaligned accesses and illegal/unimplemented
// instructions (TRAP_xx are the V8 traps the runtime names individually).
func leon3WantsExcerpt(name string) bool {
	return name == "UNALIGNED_ACCESS" ||
		strings.HasPrefix(name, "TRAP_") ||
		strings.Contains(name, "ILLEGAL")
}

// addrToSource runs addr2line for one PC and parses its two output lines.
func addrToSource(ctx context.Context, elf string, pc uint64) (fn, file string, line int) {
	res := runCmd(ctx, locateTimeout, nil, "", addr2lineBin,
		"-e", elf, "-f", "-C", fmt.Sprintf("0x%x", pc))
	if res.ExitCode != 0 {
		return "", "", 0
	}
	return parseAddr2line(res.Stdout)
}

// parseAddr2line parses "<function>\n<path>:<line>" as printed by
// `addr2line -f`. A " (discriminator N)" suffix is dropped. "??" as the
// function, or "??:0"/"??:?" as the position, means the tool has no symbol:
// never invent a line, leave File "" and Line 0 in that case.
func parseAddr2line(out string) (fn, file string, line int) {
	var vals []string
	for _, raw := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if s := strings.TrimSpace(raw); s != "" {
			vals = append(vals, s)
		}
	}
	if len(vals) < 2 {
		return "", "", 0
	}
	if vals[0] != "??" {
		fn = vals[0]
	}
	pos := vals[1]
	if i := strings.Index(pos, " (discriminator "); i >= 0 {
		pos = strings.TrimSpace(pos[:i])
	}
	colon := strings.LastIndex(pos, ":")
	if colon < 0 {
		if pos == "" || pos == "??" {
			return fn, "", 0
		}
		return fn, diag.CleanSlicePath(pos), 0
	}
	path, numStr := strings.TrimSpace(pos[:colon]), strings.TrimSpace(pos[colon+1:])
	if path == "" || path == "??" {
		return fn, "", 0
	}
	file = diag.CleanSlicePath(path)
	n, err := strconv.Atoi(numStr)
	if err != nil || n <= 0 {
		return fn, file, 0
	}
	return fn, file, n
}

// objdumpInsnRe matches one disassembly line: the address, a colon, then the
// rest (raw bytes followed by the instruction text).
var objdumpInsnRe = regexp.MustCompile(`^\s*([0-9a-fA-F]+):\s+(\S.*)$`)

// objdumpBytesRe matches the raw byte columns at the start of that rest:
// llvm-objdump prints "addr: xx xx xx xx \tinsn" and GNU prints
// "addr:\txx xx xx xx \tinsn". At least two 4-digit-byte columns are required
// so a mnemonic that happens to be two hex letters ("ba") is never eaten.
var objdumpBytesRe = regexp.MustCompile(`^(?:[0-9a-fA-F]{2}[ \t]+){2,4}`)

// objdumpExcerpt disassembles the handful of instructions around pc with the
// first objdump binary that both succeeds and prints at least one instruction.
func objdumpExcerpt(ctx context.Context, elf string, pc uint64) []diag.Location {
	start := uint64(0)
	if pc > objdumpBefore {
		start = pc - objdumpBefore
	}
	args := []string{
		"-d",
		fmt.Sprintf("--start-address=0x%x", start),
		fmt.Sprintf("--stop-address=0x%x", pc+objdumpAfter),
		elf,
	}
	for _, bin := range objdumpBins {
		res := runCmd(ctx, locateTimeout, nil, "", bin, args...)
		if res.ExitCode != 0 {
			continue
		}
		if locs := parseObjdumpExcerpt(res.Stdout, pc); len(locs) > 0 {
			return locs
		}
	}
	return nil
}

// parseObjdumpExcerpt turns disassembly lines into related[] locations. The
// instruction at pc is marked as the fault. At most maxExcerpt lines are kept.
func parseObjdumpExcerpt(out string, pc uint64) []diag.Location {
	var locs []diag.Location
	faulted := false
	for _, raw := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		m := objdumpInsnRe.FindStringSubmatch(raw)
		if m == nil {
			continue
		}
		insn := strings.TrimSpace(objdumpBytesRe.ReplaceAllString(strings.TrimSpace(m[2]), ""))
		if insn == "" {
			continue
		}
		addr, err := strconv.ParseUint(m[1], 16, 64)
		if err != nil {
			continue
		}
		if len(locs) >= maxExcerpt {
			break
		}
		msg := fmt.Sprintf("0x%s: %s", strings.ToLower(m[1]), insn)
		if addr == pc && !faulted {
			msg += "  <-- fault"
			faulted = true
		}
		locs = append(locs, diag.Location{Message: msg})
	}
	return locs
}

// leon3TrapDiagnostic builds the T-L3-SPARC-TRAP finding for one trap. When
// the marker parses, the diagnostic carries file:line (if symbols exist), a
// message naming the trap, the faulting PC and the function, and the
// disassembly excerpt in related[]. When it does not parse, the message is the
// raw serial line, exactly as before.
func leon3TrapDiagnostic(ctx context.Context, gateName, elf, line string) diag.Diagnostic {
	d := diag.Diagnostic{
		Gate:     gateName,
		Tool:     "qemu-system-sparc",
		RuleID:   "T-L3-SPARC-TRAP",
		Severity: "error",
		Hint:     "Fix alignment, pointer bounds, stack depth, FPU, or divide-by-zero violation on 32-bit SPARC.",
	}
	loc, ok := locateLeon3Trap(ctx, elf, line)
	if !ok {
		d.Message = line
		return d
	}
	d.File, d.Line = loc.File, loc.Line
	d.Message = fmt.Sprintf("%s at pc=0x%x", loc.Name, loc.PC)
	if loc.Func != "" {
		d.Message += " in " + loc.Func
	}
	d.Related = loc.Excerpt
	return d
}

// dwarfdumpBin prints the DWARF line table (pinned llvm-20, already in the
// image). A var so tests can point it at a fake script.
var dwarfdumpBin = "llvm-dwarfdump-20"

// lineRowRe matches one row of `llvm-dwarfdump --debug-line`:
// address, line, column, file, ISA, discriminator, op-index, flags.
var lineRowRe = regexp.MustCompile(`^0x([0-9a-fA-F]+)\s+(\d+)\s+\d+\s+\d+\s+\d+\s+\d+\s+\d+\s*(.*)$`)

// refineStmtLine (CP 2.3): addr2line reports the last line-table row at pc.
// GCC at -O2 often ends a statement's rows with a non-statement row for the
// closing brace (e.g. a load that feeds the return value maps to "}"). When
// the last row at pc is that non-statement row with addr2line's line, the
// statement the instruction belongs to is the last is_stmt row at the same
// address. Any other shape (no rows, a mismatch, tool failure) keeps line.
func refineStmtLine(ctx context.Context, elf string, pc uint64, line int) int {
	res := runCmd(ctx, locateTimeout, nil, "", dwarfdumpBin, "--debug-line", elf)
	if res.ExitCode != 0 {
		return line
	}
	return pickStmtLine(res.Stdout, pc, line)
}

// pickStmtLine is refineStmtLine's parser, split out for tests.
func pickStmtLine(table string, pc uint64, line int) int {
	lastLine, lastStmt, stmtLine := 0, false, 0
	for _, raw := range strings.Split(table, "\n") {
		m := lineRowRe.FindStringSubmatch(strings.TrimSpace(raw))
		if m == nil {
			continue
		}
		addr, err := strconv.ParseUint(m[1], 16, 64)
		if err != nil || addr != pc {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		if strings.Contains(m[3], "end_sequence") {
			continue
		}
		isStmt := strings.Contains(m[3], "is_stmt")
		lastLine, lastStmt = n, isStmt
		if isStmt && n > 0 {
			stmtLine = n
		}
	}
	if lastLine == line && !lastStmt && stmtLine > 0 {
		return stmtLine
	}
	return line
}
