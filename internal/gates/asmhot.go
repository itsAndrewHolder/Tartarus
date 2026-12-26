package gates

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/linttool"
)

const asmCheckGate = "L4-asm-check"

type hotSymbol struct {
	Name   string
	Symbol string
	Line   int
}

// hotSymbolsTopic names the answers of askHotSymbols in the invocation's log.
const hotSymbolsTopic = "hot-symbols"

// hotMarker is in every source that has a function askHotSymbols finds.
var hotMarker = []byte("@tartarus-hot")

// hotMarkRe is a mark as tartarus-lint reads it (checks_pp.cpp): a comment that
// starts its line and holds nothing else. Text that names the tag is no mark.
var hotMarkRe = regexp.MustCompile(`(?m)^[ \t]*(?:/\*\s*@tartarus-hot\s*\*/|//[ \t]*@tartarus-hot[ \t\r]*$)`)

// askHotSymbols asks tartarus-lint for the @tartarus-hot functions of src.
func askHotSymbols(ctx context.Context, sliceDir, src string, m *contract.Manifest) cmdResult {
	mode, files := []string{"--hot-symbols"}, []string{src}
	flags := append(cStdArgs(m), asmLanguageArgs(src, m)...)
	flags = append(flags, cIncludeRuntimeArgsForLane(sliceDir, m, lanes.LaneX8664GCC)...)
	res := runCmd(linttool.Confined(ctx), CompileTimeout, nil, sliceDir, linttool.Bin, linttool.Args(mode, files, flags)...)
	linttool.Note(ctx, mode, files, []byte(res.Stdout), res.Err)
	return res
}

func runAsmCheck(ctx context.Context, sliceDir, tmpDir string, m *contract.Manifest) gateOutput {
	start := time.Now()
	ctx = linttool.Topic(ctx, hotSymbolsTopic)
	out := gateOutput{Gate: diag.GateResult{Name: asmCheckGate, Status: statusRan}}
	checked := make(map[string]int)
	attempted := make(map[string]string)
	var fallback []string
	selected := asmCheckLanes(m)
	if m.EffectiveCompliance() == contract.CompliancePortable {
		out.Gate.AsmCalls = make(map[string][]string)
	}
	add := func(file, tool, rule string, line int, msg string) {
		out.Diags = append(out.Diags, diag.Diagnostic{
			Gate: asmCheckGate, Tool: tool, RuleID: rule, Severity: "error",
			File: file, Line: line, Message: msg,
		})
	}
	for i, src := range asmCheckInputs(sliceDir, m) {
		file, _ := filepath.Rel(sliceDir, src)
		onLane := func(lane string) bool { return sourcePathOnLane(sliceDir, m, src, lane) }
		data, err := os.ReadFile(src)
		if err != nil {
			add(file, "tartarus-runner", "T-L4-ASM-INSPECT", 0, err.Error())
			continue
		}
		var hot []hotSymbol
		if bytes.Contains(data, hotMarker) {
			res := askHotSymbols(ctx, sliceDir, src, m)
			if res.ExitCode != 0 {
				add(file, "tartarus-lint", "T-L4-ASM-INSPECT", 0, asmToolError(res))
				continue
			}
			if err := json.Unmarshal([]byte(res.Stdout), &hot); err != nil {
				add(file, "tartarus-lint", "T-L4-ASM-INSPECT", 0, err.Error())
				continue
			}
		}
		if hotMarkRe.Match(data) && len(hot) == 0 {
			// CP 9.13i: a mark that belongs to no function was skipped here.
			out.lost = append(out.lost, "tartarus-lint finds no function for the @tartarus-hot in "+file)
			continue
		}
		if len(hot) == 0 && !asmCallsChecked(m, src) {
			continue
		}
		for _, name := range selected {
			if !onLane(name) {
				continue // the other backend's source (CP 6.5 source_when)
			}
			lane, _ := lanes.Get(name)
			obj := filepath.Join(tmpDir, fmt.Sprintf("asm-%d-%s.o", i, name))
			input := src
			if lane.Disassembler == "wdis" && len(hot) > 0 {
				input = filepath.Join(tmpDir, fmt.Sprintf("asm-keep-%d.c", i))
				if err := writeWatcomAsmInput(input, src, hot); err != nil {
					add(file, "tartarus-runner", "T-L4-ASM-INSPECT", 0, err.Error())
					continue
				}
			}
			compiler, flags := asmCompileArgs(sliceDir, input, obj, lane, m)
			attempted[name] = compiler
			res := runCmd(ctx, CompileTimeout, nil, tmpDir, compiler, flags...)
			if res.ExitCode != 0 && dos16FallbackSkip(name, selected, asmToolError(res)) {
				fallback = append(fallback, file)
				out.seen = append(out.seen, asmItem(name, treeItem(sliceDir, m, src)))
				continue
			}
			if res.ExitCode != 0 {
				add(file, compiler, "T-L4-ASM-INSPECT", 0,
					fmt.Sprintf("%s compile failed: %s", name, asmToolError(res)))
				continue
			}
			res = disassembleAsm(ctx, tmpDir, obj, lane)
			if res.ExitCode != 0 {
				add(file, lane.Disassembler, "T-L4-ASM-INSPECT", 0,
					fmt.Sprintf("%s disassembly failed: %s", name, asmToolError(res)))
				continue
			}
			if !disassembled(res.Stdout, obj, lane) {
				out.lost = append(out.lost, fmt.Sprintf("%s says nothing of the machine code of %s on %s", lane.Disassembler, file, name))
				continue
			}
			out.seen = append(out.seen, asmItem(name, treeItem(sliceDir, m, src)))
			// CP 6.10: no lane may fuse a multiply and an add (D10).
			for _, f := range parseAsmFusedOps(res.Stdout, lane.Disassembler == "wdis") {
				add(file, lane.Disassembler, "T-L4-ASM-FUSED-OP", 0,
					fmt.Sprintf("%s uses fused op %s on lane %s", f.Symbol, f.Op, name))
			}
			calls := parseAsmCalls(res.Stdout, lane.Disassembler == "wdis")
			bodies := parseAsmOps(res.Stdout, lane.Disassembler == "wdis")
			if out.Gate.AsmCalls != nil {
				if out.Gate.AsmCalls[name] == nil {
					out.Gate.AsmCalls[name] = []string{}
				}
				for _, callees := range calls {
					for _, callee := range callees {
						out.Gate.AsmCalls[name] = append(out.Gate.AsmCalls[name], callee)
						if asmAssertCall(callee) {
							add(file, lane.Disassembler, "T-L4-ASM-CALL-CLIFF", 0,
								fmt.Sprintf("production code calls %s on lane %s", callee, name))
						}
					}
				}
				slices.Sort(out.Gate.AsmCalls[name])
			}
			for _, fn := range hot {
				callees, ok := hotAsmCallees(calls, fn.Symbol, lane.Disassembler == "wdis")
				if !ok {
					add(file, lane.Disassembler, "T-L4-ASM-INSPECT", fn.Line,
						fmt.Sprintf("hot function %s (symbol %s) missing on lane %s", fn.Name, fn.Symbol, name))
					continue
				}
				checked[name]++
				if ops, found := hotAsmOps(bodies, fn.Symbol, lane.Disassembler == "wdis"); found {
					if out.Gate.AsmOps == nil {
						out.Gate.AsmOps = make(map[string]map[string]int)
					}
					if out.Gate.AsmOps[name] == nil {
						out.Gate.AsmOps[name] = make(map[string]int)
					}
					out.Gate.AsmOps[name][fn.Name] = ops
				}
				for _, callee := range callees {
					add(file, lane.Disassembler, "T-L4-ASM-CALL-CLIFF", fn.Line,
						fmt.Sprintf("hot function %s calls %s on lane %s", fn.Name, callee, name))
				}
			}
		}
	}
	landing := &asmChecker{ctx: ctx, sliceDir: sliceDir, tmpDir: tmpDir, m: m, out: &out, attempted: attempted, add: add}
	landing.checkLanding()
	out.Gate.Summary = "no hot functions"
	var evidence []string
	for _, name := range selected {
		if checked[name] > 0 {
			evidence = append(evidence, fmt.Sprintf("%s=%d", name, checked[name]))
		}
	}
	if len(evidence) > 0 {
		out.Gate.Summary = "hot functions checked: " + strings.Join(evidence, ", ")
	}
	if len(fallback) > 0 {
		out.Gate.Summary += "; dos16 skipped for " + strings.Join(fallback, ", ") +
			" (needs the 32-bit DOS fallback; inspected on dos32)"
	}
	if landing.landed > 0 {
		out.Gate.Summary += fmt.Sprintf("; %d entries of x86_64 assembly looked at for their landing mark", landing.landed)
	}
	if len(out.Diags) != 0 {
		out.Gate.Status = diag.StatusFail
	}
	for _, name := range selected {
		if tool, ok := attempted[name]; ok {
			lane, _ := lanes.Get(name)
			out.Gate.Provenance = append(out.Gate.Provenance, diag.ProvenanceEntry{
				Lane: name, Toolchain: tool, ToolchainVersion: probeVersion(ctx, tool),
				ToolchainSource: lane.ToolchainSource,
			})
		}
	}
	if len(out.Gate.Provenance) == 0 {
		out.Gate.Provenance = []diag.ProvenanceEntry{{
			Lane: lanes.LaneAnalysis, Toolchain: lanes.ToolchainTartarus,
			ToolchainVersion: probeVersion(ctx, lanes.ToolchainTartarus),
			ToolchainSource:  lanes.SourcePinned,
		}}
	}
	out.Gate.DurationMs = time.Since(start).Milliseconds()
	return out
}

// disassembled says that a disassembler wrote about this object: its head line
// is there for an object without code, too.
func disassembled(text, obj string, lane lanes.Lane) bool {
	if lane.Disassembler == "wdis" {
		return strings.HasPrefix(text, "Module: ")
	}
	return strings.Contains(text, "\n"+obj+":") && strings.Contains(text, "file format ")
}

// asmCallsChecked says that the calls of all code in a file are read, and not
// those of its @tartarus-hot functions only.
func asmCallsChecked(m *contract.Manifest, src string) bool {
	return m.EffectiveCompliance() == contract.CompliancePortable && filepath.Ext(src) == ".c"
}

// dos16FallbackSkip reports whether a failed dos16 compile is the CP 2.10a
// case: L2-dos falls back to 32-bit extended DOS on exactly this error, so no
// 16-bit image exists to inspect and the dos32 lane inspects the code that
// actually runs. Any other dos16 error, or a run without dos32, still fails.
func dos16FallbackSkip(lane string, selected []string, msg string) bool {
	return lane == lanes.LaneDOS16 && slices.Contains(selected, lanes.LaneDOS32) &&
		is16BitOverflowOr64BitErr(msg)
}

func asmToolError(res cmdResult) string {
	if out := strings.TrimSpace(res.Stdout + "\n" + res.Stderr); out != "" {
		return out
	}
	return fmt.Sprint(res.Err)
}

func asmCheckInputs(sliceDir string, m *contract.Manifest) []string {
	// Every backend's source; the lane loop skips the ones a lane does not
	// compile (sourcePathOnLane).
	inputs := append(sliceSourcePaths(sliceDir, m, ""), depSourcePaths(m, "")...)
	addHeaders := func(dir string, manifest *contract.Manifest) {
		for _, header := range append([]string{manifest.Header}, manifest.GeneratedHeaders()...) {
			if header != "" {
				inputs = append(inputs, filepath.Join(dir, header))
			}
		}
	}
	addHeaders(sliceDir, m)
	for _, dep := range m.ResolvedDeps {
		if dep.Manifest != nil {
			addHeaders(dep.Dir, dep.Manifest)
		}
	}
	return inputs
}

func asmCheckLanes(m *contract.Manifest) []string {
	compliance := m.EffectiveCompliance()
	var names []string
	for _, lane := range lanes.ForGate(asmCheckGate, false) {
		switch lane {
		case lanes.LaneI386:
			if compliance == contract.ComplianceC89LP64 || m.Env == "kernel" || contract.IsCxxTier(compliance) {
				continue
			}
		case lanes.LaneDOS16, lanes.LaneDOS32:
			if Classify("L2-dos", compliance).Mode == ModeSkip ||
				(m.Env != "freestanding" && (m.Env != "hosted" || m.Concurrency == "concurrent")) {
				continue
			}
		case lanes.LaneLeon3Bare:
			if m.Env != "freestanding" || Classify("L3-sparc-leon3", compliance).Mode == ModeSkip {
				continue
			}
		case lanes.LaneSPARCUser:
			if m.Env != "hosted" || Classify("L3-sparc-user", compliance).Mode == ModeSkip {
				continue
			}
		case lanes.LaneSPARC64User:
			if m.Env != "hosted" || Classify(sparc64UserGate, compliance).Mode == ModeSkip {
				continue
			}
		}
		names = append(names, lane)
	}
	return names
}

func asmLanguageArgs(src string, m *contract.Manifest) []string {
	if !contract.IsGeneratedHeaderExt(src) {
		return nil
	}
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		return []string{"-x", "c++"}
	}
	return []string{"-x", "c"}
}

func writeWatcomAsmInput(path, src string, hot []hotSymbol) error {
	// Taking the address of a marked static definition keeps an inspectable
	// body with -ox, including when Watcom inlines every ordinary caller.
	var source strings.Builder
	fmt.Fprintf(&source, "#include %s\n", strconv.Quote(src))
	for i, fn := range hot {
		fmt.Fprintf(&source, "void (*tartarus_asm_keep_%d)(void) = (void (*)(void)) %s;\n", i, fn.Name)
	}
	return os.WriteFile(path, []byte(source.String()), 0600)
}

func hotAsmCallees(calls map[string][]string, symbol string, omf bool) ([]string, bool) {
	var variants []string
	for name := range calls {
		if name == symbol || strings.HasPrefix(name, symbol+".") ||
			(omf && (name == symbol+"_" || name == "_"+symbol)) {
			variants = append(variants, name)
		}
	}
	slices.Sort(variants)
	var callees []string
	for _, variant := range variants {
		callees = append(callees, calls[variant]...)
	}
	slices.Sort(callees)
	return slices.Compact(callees), len(variants) != 0
}

func asmCompileArgs(sliceDir, src, obj string, lane lanes.Lane, m *contract.Manifest) (string, []string) {
	if lane.Disassembler == "wdis" {
		args := []string{"-za", "-zq", "-ox", "-bt=dos", "-i=/opt/watcom/h"}
		if lane.Name == lanes.LaneDOS16 {
			args = append(args, "-ml")
		}
		args = append(args, "-i="+laneIncludeDir(lane.Name), "-i="+includeDir(), "-i="+sliceDir)
		for _, dep := range m.ResolvedDeps {
			args = append(args, "-i="+dep.Dir)
		}
		return lane.Toolchain, append(args, "-fo="+obj, src)
	}
	args := append(cStdArgs(m), cIncludeRuntimeArgsForLane(sliceDir, m, lane.Name)...)
	args = append(args, asmLanguageArgs(src, m)...)
	args = append(args, fpContractOff, "-O2", "-fkeep-static-functions", "-fkeep-inline-functions")
	if m.Env == "freestanding" || m.Env == "kernel" {
		args = append(args, "-ffreestanding")
	}
	switch lane.Name {
	case lanes.LaneI386:
		args = append(append(args, "-m32"), i386FloatArgs...)
	case lanes.LaneLeon3Bare, lanes.LaneSPARCUser:
		args = append(args, "-m32", "-mcpu=v8")
	case lanes.LaneSPARC64User:
		args = append(args, "-m64")
	}
	compiler := lane.Toolchain
	if compiler == "gcc" {
		compiler = driverForCompliance(compiler, m.EffectiveCompliance())
	}
	return compiler, append(args, "-c", src, "-o", obj)
}

func disassembleAsm(ctx context.Context, dir, obj string, lane lanes.Lane) cmdResult {
	args := []string{"-dr", "--no-show-raw-insn", obj}
	if lane.Disassembler == "wdis" {
		args = []string{obj}
	}
	return runCmd(ctx, CompileTimeout, nil, dir, lane.Disassembler, args...)
}

var (
	elfAsmSymbol = regexp.MustCompile(`^\s*[[:xdigit:]]+ <([^>]+)>:$`)
	omfAsmSymbol = regexp.MustCompile(`^\s*[[:xdigit:]]+\s+([^\s:]+):$`)
	elfAsmInsn   = regexp.MustCompile(`^\s*[[:xdigit:]]+:\s+(\S+)(?:\s+(.*))?$`)
	omfAsmInsn   = regexp.MustCompile(`^\s*[[:xdigit:]]+\s+(?:[[:xdigit:]]{2}\s+)+(\S+)(?:\s+(.*))?$`)
	asmTarget    = regexp.MustCompile(`<([^>]+)>`)
	asmAddend    = regexp.MustCompile(`[+-]0x[[:xdigit:]]+$`)
	asmBranch    = regexp.MustCompile(`^(?:l?call[qwl]?|blx?|jal|l?jmp[qwl]?|b|ba)$`)
	// libgcc/compiler-rt integer and floating point helpers plus Watcom's
	// I4/I8/U4/U8 arithmetic and out-of-line memory primitives.
	asmRuntime = regexp.MustCompile(`^(?:(?:a?eabi_)?(?:[a-z0-9_]*(?:div|mod|mul|shift|ashl|ashr|lshr|add|sub|cmp|neg|fix|float|extend|trunc|powi)[a-z0-9_]*(?:[sdtxq]f|[sdt]i)[0-9]*|[iu][248](?:d|m|ls|rs)|f[ds][a-z]+))$`)
)

func asmRuntimeCall(symbol string) bool {
	name := strings.ToLower(strings.TrimRight(symbol, "_"))
	trimmed := strings.TrimLeft(name, "_")
	switch trimmed {
	case ".div", ".udiv", ".mul", ".umul", ".rem", ".urem":
		return true // SPARC ABI arithmetic helpers
	}
	switch trimmed {
	case "memcpy", "memmove", "memset", "memcmp", "memchr", "memccpy",
		"mempcpy", "memcpy_chk", "memmove_chk", "memset_chk", "mempcpy_chk":
		return true
	}
	if !strings.HasPrefix(name, "__") {
		return false
	}
	return asmRuntime.MatchString(trimmed) || strings.Contains(trimmed, "div") ||
		strings.Contains(trimmed, "mul") || strings.Contains(trimmed, "shift")
}

func asmAssertCall(symbol string) bool {
	switch strings.Trim(symbol, "_") {
	case "t_assert", "t_hot_assert":
		return true
	default:
		return false
	}
}

// sourcePathOnLane reports whether the slice or dependency source at path is
// compiled on lane (CP 6.5 source_when); headers and unknown paths are.
func sourcePathOnLane(sliceDir string, m *contract.Manifest, path, lane string) bool {
	if rel, err := filepath.Rel(sliceDir, path); err == nil && !strings.HasPrefix(rel, "..") {
		return m.SourceInLaneSet(rel, selectionLane(lane))
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest == nil {
			continue
		}
		if rel, err := filepath.Rel(d.Dir, path); err == nil && !strings.HasPrefix(rel, "..") {
			return d.Manifest.SourceInLaneSet(rel, selectionLane(lane))
		}
	}
	return true
}

// asmIdleOp reports whether a mnemonic does no work for AsmOps: data moves
// (every mov* form, so sign/zero extensions and string moves too: AsmOps
// measures arithmetic and control, not data movement), returns, end-branch
// markers, nops and the prefixes objdump prints for alignment padding.
func asmIdleOp(mnemonic string) bool {
	op := strings.ToLower(mnemonic)
	switch {
	case strings.HasPrefix(op, "mov"), strings.HasPrefix(op, "ret"), strings.HasPrefix(op, "nop"),
		strings.HasPrefix(op, "endbr"), op == "data16", op == "cs", op == "xchg", op == "retl":
		return true
	}
	return false
}

// parseAsmOps counts the working instructions (asmIdleOp excluded; relocation
// lines are not instructions) of every symbol in a disassembly.
func parseAsmOps(text string, omf bool) map[string]int {
	symbolRE, insnRE := elfAsmSymbol, elfAsmInsn
	if omf {
		symbolRE, insnRE = omfAsmSymbol, omfAsmInsn
	}
	result := make(map[string]int)
	var symbol string
	for _, line := range strings.Split(text, "\n") {
		if m := symbolRE.FindStringSubmatch(line); m != nil {
			if omf && strings.HasPrefix(m[1], "L$") {
				continue
			}
			symbol = m[1]
			if _, exists := result[symbol]; !exists {
				result[symbol] = 0
			}
			continue
		}
		if omf && (strings.HasPrefix(line, "Routine Size:") || strings.HasPrefix(line, "Segment:")) {
			symbol = ""
		}
		m := insnRE.FindStringSubmatch(line)
		if symbol == "" || m == nil || strings.HasPrefix(m[1], "R_") || asmIdleOp(m[1]) {
			continue
		}
		result[symbol]++
	}
	return result
}

// hotAsmOps sums parseAsmOps over the symbol variants hotAsmCallees accepts.
func hotAsmOps(ops map[string]int, symbol string, omf bool) (int, bool) {
	total, found := 0, false
	for name, n := range ops {
		if name == symbol || strings.HasPrefix(name, symbol+".") ||
			(omf && (name == symbol+"_" || name == "_"+symbol)) {
			total += n
			found = true
		}
	}
	return total, found
}

func parseAsmCalls(text string, omf bool) map[string][]string {
	symbolRE, insnRE := elfAsmSymbol, elfAsmInsn
	if omf {
		symbolRE, insnRE = omfAsmSymbol, omfAsmInsn
	}
	result := make(map[string][]string)
	var symbol string
	var branch bool
	for _, line := range strings.Split(text, "\n") {
		if m := symbolRE.FindStringSubmatch(line); m != nil {
			// Watcom labels internal jump targets L$N within the routine.
			if omf && strings.HasPrefix(m[1], "L$") {
				continue
			}
			symbol, branch = m[1], false
			if _, exists := result[symbol]; !exists {
				result[symbol] = nil
			}
			continue
		}
		if omf && (strings.HasPrefix(line, "Routine Size:") || strings.HasPrefix(line, "Segment:")) {
			symbol, branch = "", false
		}
		m := insnRE.FindStringSubmatch(line)
		if symbol == "" || m == nil {
			continue
		}
		target := ""
		if strings.HasPrefix(m[1], "R_") {
			if branch {
				target = asmAddend.ReplaceAllString(m[2], "")
			}
		} else {
			branch = asmBranch.MatchString(m[1])
			if branch && omf {
				target = m[2]
			} else if branch {
				if t := asmTarget.FindStringSubmatch(m[2]); t != nil && !strings.ContainsAny(t[1], "+-") {
					target = t[1]
				}
			}
		}
		if asmRuntimeCall(target) || asmAssertCall(target) {
			result[symbol] = append(result[symbol], target)
		}
	}
	return result
}

// asmFusedPrefixes are the fused multiply-add mnemonics of the lanes'
// instruction sets and their neighbours: x86 FMA3/FMA4 (vfmadd231sd,
// vfnmsubps, vfmaddsd, ...), SPARC FMAF and POWER (fmaddd, fnmsub, ...), and
// ARM/AArch64 (vfma.f64, fmla, fmls).
// x87, SSE2 and SPARC V8 have none, so a hit means a flag or an fma() call
// let one in (CP 6.10).
var asmFusedPrefixes = []string{"vfma", "vfms", "vfnma", "vfnms", "fmadd", "fmsub", "fnmadd", "fnmsub", "fmla", "fmls"}

// asmFusedOp reports whether mnemonic is a fused multiply-add instruction.
func asmFusedOp(mnemonic string) bool {
	op := strings.ToLower(mnemonic)
	for _, p := range asmFusedPrefixes {
		if strings.HasPrefix(op, p) {
			return true
		}
	}
	return false
}

// asmFused is one fused instruction found in a disassembly.
type asmFused struct {
	Symbol string
	Op     string
}

// parseAsmFusedOps lists the fused multiply-add instructions of every symbol
// in a disassembly, in listing order (CP 6.10).
func parseAsmFusedOps(text string, omf bool) []asmFused {
	symbolRE, insnRE := elfAsmSymbol, elfAsmInsn
	if omf {
		symbolRE, insnRE = omfAsmSymbol, omfAsmInsn
	}
	var out []asmFused
	symbol := "?"
	for _, line := range strings.Split(text, "\n") {
		if m := symbolRE.FindStringSubmatch(line); m != nil {
			symbol = m[1]
			continue
		}
		if m := insnRE.FindStringSubmatch(line); m != nil && asmFusedOp(m[1]) {
			out = append(out, asmFused{Symbol: symbol, Op: strings.ToLower(m[1])})
		}
	}
	return out
}
