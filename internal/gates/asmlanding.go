package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/asmmark"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// CP 9.14 (Andrew, 2026-12-23): a processor that checks indirect branches
// stops a program that enters a function through a pointer when the function
// does not begin with the landing mark. The compiler writes the mark; assembly
// has to write its own. The gate reads the first instruction of the assembled
// function, because the property note of a file is only what the file says.

const landingRule = "T-L4-ASM-LANDING"

// landingSources are the assembly files with marks: those that a lane links,
// the runtime's included, and those of the slice and its dependencies that a
// predicate keeps from every lane of their processor.
func landingSources(sliceDir string, m *contract.Manifest) []string {
	var out []string
	own := func(dir string, m *contract.Manifest) {
		for _, s := range m.AllSources() {
			if p := filepath.Join(dir, filepath.Clean(s)); contract.AsmArch(s) == asmmark.Arch && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	own(sliceDir, m)
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil {
			own(d.Dir, d.Manifest)
		}
	}
	for _, l := range lanes.All() {
		if l.AsmArch != asmmark.Arch {
			continue
		}
		for _, p := range laneAsmPaths(sliceDir, m, l.Name) {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

var (
	// "0000000000000000 g     F .text.f\t0000000000000004 .hidden f"
	objSymbolRe  = regexp.MustCompile(`^([[:xdigit:]]+) (.{7}) (\S+)\t[[:xdigit:]]+\s+(?:\.\w+ )?(\S+)$`)
	objSectionRe = regexp.MustCompile(`^Disassembly of section (\S+):$`)
	objInsnRe    = regexp.MustCompile(`^\s*([[:xdigit:]]+):\s+(\S+)`)
)

// unmarked is a global symbol of code that does not begin with the mark.
type unmarked struct{ symbol, insn string }

// unmarkedEntries reads `objdump -t -d` of one object: every global or weak
// symbol of a section with code, and what stands at its address. A symbol for
// data in such a section is reported too: a call could land there. seen is the
// number of such symbols.
func unmarkedEntries(text string) (bad []unmarked, seen int) {
	type place struct{ section, addr string }
	type entry struct {
		place
		symbol string
	}
	addr := func(s string) string { return strings.TrimLeft(s, "0") }
	var entries []entry
	insns := map[place]string{}
	code := map[string]bool{}
	section := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \r")
		if s := objSectionRe.FindStringSubmatch(line); s != nil {
			section = s[1]
			code[section] = true
			continue
		}
		if s := objSymbolRe.FindStringSubmatch(line); section == "" && s != nil {
			if flags := s[2]; flags[0] == 'g' || flags[0] == 'u' || flags[1] == 'w' {
				entries = append(entries, entry{place{s[3], addr(s[1])}, s[4]})
			}
			continue
		}
		if i := objInsnRe.FindStringSubmatch(line); section != "" && i != nil {
			insns[place{section, addr(i[1])}] = i[2]
		}
	}
	for _, e := range entries {
		if !code[e.section] {
			continue
		}
		seen++
		if insn := insns[e.place]; insn != asmmark.Insn {
			if insn == "" {
				insn = "no instruction"
			}
			bad = append(bad, unmarked{e.symbol, insn})
		}
	}
	return bad, seen
}

// lineOfLabel is the line of a file that has the symbol's label, or 0.
func lineOfLabel(src, symbol string) int {
	raw, err := os.ReadFile(src)
	if err != nil {
		return 0
	}
	label := regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(symbol) + `:`)
	for i, l := range strings.Split(string(raw), "\n") {
		if label.MatchString(l) {
			return i + 1
		}
	}
	return 0
}

// asmChecker is what runAsmCheck and checkLanding share.
type asmChecker struct {
	ctx              context.Context
	sliceDir, tmpDir string
	m                *contract.Manifest
	out              *gateOutput
	attempted        map[string]string // the compiler of each lane that was used
	add              func(file, tool, rule string, line int, msg string)
	landed           int // entries with or without the mark
}

// checkLanding looks at the entries of every file of landingSources.
func (c *asmChecker) checkLanding() {
	lane, _ := lanes.Get(lanes.LaneX8664GCC)
	for i, src := range landingSources(c.sliceDir, c.m) {
		file, _ := filepath.Rel(c.sliceDir, src)
		obj := filepath.Join(c.tmpDir, fmt.Sprintf("landing-%d.o", i))
		compiler, flags := asmCompileArgs(c.sliceDir, src, obj, lane, c.m)
		c.attempted[lane.Name] = compiler
		if res := runCmd(c.ctx, CompileTimeout, nil, c.tmpDir, compiler, flags...); res.ExitCode != 0 {
			c.add(file, compiler, "T-L4-ASM-INSPECT", 0, fmt.Sprintf("%s assembly failed: %s", lane.Name, asmToolError(res)))
			continue
		}
		res := runCmd(c.ctx, CompileTimeout, nil, c.tmpDir, lane.Disassembler, "-t", "-d", "--no-show-raw-insn", obj)
		if res.ExitCode != 0 {
			c.add(file, lane.Disassembler, "T-L4-ASM-INSPECT", 0, fmt.Sprintf("%s disassembly failed: %s", lane.Name, asmToolError(res)))
			continue
		}
		if !disassembled(res.Stdout, obj, lane) {
			c.out.lost = append(c.out.lost, fmt.Sprintf("%s says nothing of the machine code of %s", lane.Disassembler, file))
			continue
		}
		c.out.seen = append(c.out.seen, landingItem(treeItem(c.sliceDir, c.m, src)))
		bad, seen := unmarkedEntries(res.Stdout)
		c.landed += seen
		for _, u := range bad {
			c.add(file, lane.Disassembler, landingRule, lineOfLabel(src, u.symbol),
				fmt.Sprintf("global function %s begins with %s, not with %s", u.symbol, u.insn, asmmark.Insn))
		}
	}
}

func landingItem(file string) string { return "landing marks of " + file }
