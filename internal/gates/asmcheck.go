package gates

import (
	"bytes"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/ctxgen"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// CP 3.4 (Q39, D10): isolated, documented assembly is how Tier 0 meets MISRA
// Dir 4.2 and Dir 4.3. Assembly lives only in `<name>.<arch>.S` (`.asm` for
// the DOS lanes), is documented by an @tartarus-asm annotation in its first
// comment block, and exports only symbols the slice header declares. Inline
// assembly in Tier 0 C is never allowed.

const asmGate = "L1-asm-isolation"

// inlineAsmRe matches inline assembly in C code (comments and literals blanked).
var inlineAsmRe = regexp.MustCompile(`\b(__asm__|__asm|_asm|asm)\b|#\s*pragma\s+aux\b`)

// includeLineRe matches a preprocessor include, whose path may contain "asm".
var includeLineRe = regexp.MustCompile(`^\s*#\s*include\b`)

// asmAnnotRe parses `@tartarus-asm arch=<arch> reason=<text> symbols=<a,b>`.
var asmAnnotRe = regexp.MustCompile(`@tartarus-asm\s+arch=(\S+)\s+reason=(.+?)\s+symbols=([A-Za-z_][A-Za-z0-9_]*(?:,[A-Za-z_][A-Za-z0-9_]*)*)`)

// asmGlobalRe matches a GNU `.globl`/`.global` or a MASM/wasm `PUBLIC` symbol.
var asmGlobalRe = regexp.MustCompile(`(?i)^\s*(?:\.globl|\.global|public)\s+([A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)`)

// asmWeakRe matches a GNU `.weak` or `.weakref` symbol.
var asmWeakRe = regexp.MustCompile(`^\s*\.weak(?:ref)?\s+([A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)`)

// globalNames splits the symbol list of one match.
func globalNames(list string) []string {
	var out []string
	for _, s := range strings.Split(list, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// runL1AsmIsolation is the L1-asm-isolation gate.
func runL1AsmIsolation(a *account, m *contract.Manifest) verdict {
	start, sliceDir := time.Now(), a.sliceDir
	var ds []diag.Diagnostic
	if m.EffectiveCompliance() == contract.CompliancePortable {
		ds = append(ds, findInlineAsm(a, m)...)
	}
	header := readHeaderDecls(sliceDir, m)
	nAsm := 0
	for _, s := range m.AllSources() {
		if !contract.IsAsmSource(s) {
			continue
		}
		nAsm++
		text, ok := a.readText(a.file(s), filepath.Join(sliceDir, filepath.Clean(s)))
		if ok {
			ds = append(ds, checkAsmFile(text, s, header)...)
		}
	}
	// CP 7.13: every tree source is checked the same way, wherever it is
	// linked; its symbols may be declared in any header of the slice (the
	// OS-call seam t_os_sys.h is internal to core/t_os).
	if len(m.TreeSources) > 0 {
		decls := sliceHeaderDecls(sliceDir, m, header)
		for _, t := range m.TreeSources {
			nAsm++
			// Review B8: the gates read the image's arch copy, the lock pins
			// the embedded one; they must be the same bytes.
			if d, drift := treeSourceDrift(t); drift {
				ds = append(ds, d)
				continue
			}
			rel := contract.TreeSourceArchRel(t)
			text, ok := a.readText("tree:"+t, filepath.Join(archDir(), filepath.Clean(rel)))
			if !ok {
				continue
			}
			for _, d := range checkAsmFile(text, rel, decls) {
				d.File = t
				ds = append(ds, d)
			}
		}
	}
	v := verdict{ms: time.Since(start).Milliseconds(), diags: ds, summary: a.plan.none}
	switch {
	case len(ds) > 0:
		v.summary = fmt.Sprintf("%d assembly isolation finding(s)", len(ds))
	case nAsm > 0:
		v.summary = fmt.Sprintf("%d isolated assembly file(s) documented and declared", nAsm)
	}
	return v
}

// treeSourceDrift reports a tree source whose copy in the image's arch
// directory (what the gates assemble and check) is missing or differs from
// the copy embedded in Tartarus (what the lock's tree_source_hashes pin).
func treeSourceDrift(t string) (diag.Diagnostic, bool) {
	mk := func(msg string) (diag.Diagnostic, bool) {
		return diag.Diagnostic{Gate: asmGate, Tool: "tartarus", RuleID: "T-L1-ASM-TREE-DRIFT", Severity: "error", File: t, Message: msg}, true
	}
	want, err := contract.TreeSourceBytes(t)
	if err != nil {
		return mk(fmt.Sprintf("tree source %s is not in the arch tree built into Tartarus: %v", t, err))
	}
	got, err := os.ReadFile(treeSourcePath(t))
	if err != nil {
		return mk(fmt.Sprintf("tree source %s is missing from the image's arch directory %s: %v", t, archDir(), err))
	}
	if !bytes.Equal(got, want) {
		return mk(fmt.Sprintf("tree source %s in %s differs from the copy built into Tartarus (the bytes the lock pins)", t, archDir()))
	}
	return diag.Diagnostic{}, false
}

// findInlineAsm reports inline assembly in every C text of the slice.
func findInlineAsm(a *account, m *contract.Manifest) []diag.Diagnostic {
	files := slices.DeleteFunc(sliceTextFiles(a.sliceDir, m, proofsAndBenches(m)...), contract.IsAsmSource)
	var ds []diag.Diagnostic
	for _, rel := range files {
		raw, ok := a.readText(filepath.ToSlash(rel), filepath.Join(a.sliceDir, rel))
		if !ok {
			continue
		}
		inBlock := false
		for i, text := range strings.Split(raw, "\n") {
			code, _, still := splitCLine(text, inBlock)
			inBlock = still
			if includeLineRe.MatchString(code) {
				continue
			}
			if hit := inlineAsmRe.FindString(code); hit != "" {
				ds = append(ds, diag.Diagnostic{
					Gate: asmGate, Tool: "tartarus", RuleID: "T-L1-ASM-INLINE", Severity: "error",
					File: filepath.ToSlash(rel), Line: i + 1,
					Message: fmt.Sprintf("inline assembly (%s) in Tier 0 C; move it to an isolated <name>.<arch>.S file", strings.Join(strings.Fields(hit), " ")),
				})
			}
		}
	}
	return ds
}

// readHeaderDecls returns the identifiers declared in the slice header, with
// comments and literals blanked.
func readHeaderDecls(sliceDir string, m *contract.Manifest) map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(m.Header)))
	if err != nil {
		return out
	}
	inBlock := false
	idRe := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	for _, text := range strings.Split(string(raw), "\n") {
		code, _, still := splitCLine(text, inBlock)
		inBlock = still
		for _, id := range idRe.FindAllString(code, -1) {
			out[id] = true
		}
	}
	return out
}

// sliceHeaderDecls adds the identifiers declared in every .h file directly in
// the slice directory to the slice header's.
func sliceHeaderDecls(sliceDir string, m *contract.Manifest, header map[string]bool) map[string]bool {
	out := make(map[string]bool, len(header))
	for k := range header {
		out[k] = true
	}
	hs, _ := filepath.Glob(filepath.Join(sliceDir, "*.h"))
	sort.Strings(hs)
	for _, h := range hs {
		hm := *m
		hm.Header = filepath.Base(h)
		for k := range readHeaderDecls(sliceDir, &hm) {
			out[k] = true
		}
	}
	return out
}

// firstCommentBlock returns the text of the file's leading comment block: a
// /* */ block, or consecutive `//`, `#` or `;` comment lines, after blank lines.
func firstCommentBlock(src string) string {
	lines := strings.Split(src, "\n")
	var b strings.Builder
	inBlock := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case inBlock:
			b.WriteString(t + "\n")
			if strings.Contains(t, "*/") {
				inBlock = false
			}
		case t == "" && b.Len() == 0:
			continue
		case strings.HasPrefix(t, "/*"):
			// Consecutive comments (an SPDX line, then the annotation block)
			// form one leading block.
			b.WriteString(t + "\n")
			if !strings.Contains(t[2:], "*/") {
				inBlock = true
			}
		case strings.HasPrefix(t, "//"), strings.HasPrefix(t, ";"),
			strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "#include") && !strings.HasPrefix(t, "#define"):
			b.WriteString(t + "\n")
		default:
			return b.String()
		}
	}
	return b.String()
}

// checkAsmFile checks one isolated assembly file for documentation and
// declaration.
func checkAsmFile(src, rel string, header map[string]bool) []diag.Diagnostic {
	file := filepath.ToSlash(rel)
	arch := contract.AsmArch(rel)
	mk := func(rule string, line int, msg string) diag.Diagnostic {
		return diag.Diagnostic{Gate: asmGate, Tool: "tartarus", RuleID: rule, Severity: "error", File: file, Line: line, Message: msg}
	}
	var ds []diag.Diagnostic

	am := asmAnnotRe.FindStringSubmatch(firstCommentBlock(src))
	var listed []string
	switch {
	case am == nil:
		ds = append(ds, mk("T-L1-ASM-UNDOCUMENTED", 1,
			"no `@tartarus-asm arch=<arch> reason=<text> symbols=<a,b>` annotation in the first comment block"))
	case am[1] != arch:
		ds = append(ds, mk("T-L1-ASM-UNDOCUMENTED", 1,
			fmt.Sprintf("@tartarus-asm arch=%s does not match the file's arch %s", am[1], arch)))
	default:
		listed = strings.Split(am[3], ",")
	}

	defined := map[string]int{}
	for i, l := range strings.Split(src, "\n") {
		if g := asmGlobalRe.FindStringSubmatch(l); g != nil {
			for _, s := range globalNames(g[1]) {
				if _, dup := defined[s]; !dup {
					defined[s] = i + 1
				}
			}
		}
		// CP 9.14: a weak definition was not looked at. It may stand in for the
		// stack limit of its own convention, which the lane's runtime has, and
		// never for a function of the slice. A weak name without a label here is
		// only a reference.
		if w := asmWeakRe.FindStringSubmatch(l); w != nil {
			for _, s := range globalNames(w[1]) {
				if definesLabel(src, s) && s != ctxgen.LimitWord(arch) {
					ds = append(ds, mk("T-L1-ASM-UNDECLARED", i+1,
						fmt.Sprintf("weak symbol %s is not the stack limit of this file's convention (arch/abi/conventions.json); define a function with .globl and declare it in the slice header", s)))
				}
			}
		}
	}
	// norm maps an assembly symbol to its C name. Watcom decorates C names
	// with a leading or trailing underscore; a name that is already declared
	// as written is kept.
	norm := func(s string) string {
		if !contract.IsDOSArch(arch) || header[s] {
			return s
		}
		return strings.TrimSuffix(strings.TrimPrefix(s, "_"), "_")
	}
	names := make([]string, 0, len(defined))
	for s := range defined {
		names = append(names, s)
	}
	sort.Strings(names)
	inList := map[string]bool{}
	for _, s := range listed {
		inList[s] = true
	}
	for _, s := range names {
		c := norm(s)
		if !header[c] {
			ds = append(ds, mk("T-L1-ASM-UNDECLARED", defined[s],
				fmt.Sprintf("global symbol %s is defined here but not declared in the slice header", c)))
		} else if am != nil && len(listed) > 0 && !inList[c] {
			ds = append(ds, mk("T-L1-ASM-UNDECLARED", defined[s],
				fmt.Sprintf("global symbol %s is not listed in the @tartarus-asm symbols", c)))
		}
	}
	defNorm := map[string]bool{}
	for s := range defined {
		defNorm[norm(s)] = true
	}
	for _, s := range listed {
		if !defNorm[s] {
			ds = append(ds, mk("T-L1-ASM-UNDECLARED", 1,
				fmt.Sprintf("@tartarus-asm lists %s but the file defines no such global symbol", s)))
		}
	}
	return ds
}

// definesLabel says that the assembly text defines the symbol.
func definesLabel(src, symbol string) bool {
	return regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(symbol) + `:`).MatchString(src)
}

// scanAsmGlobals adds to set the global symbols that the assembly files among srcs
// define, by their C names.
func scanAsmGlobals(set map[string]bool, dir string, srcs []string) {
	for _, s := range srcs {
		if !contract.IsAsmSource(s) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.Clean(s)))
		if err != nil {
			continue
		}
		dos := contract.IsDOSArch(contract.AsmArch(s))
		for _, l := range strings.Split(string(raw), "\n") {
			if g := asmGlobalRe.FindStringSubmatch(l); g != nil {
				for _, name := range globalNames(g[1]) {
					if dos {
						name = strings.TrimSuffix(strings.TrimPrefix(name, "_"), "_")
					}
					set[name] = true
				}
			}
		}
	}
}

// asmSymbols returns the global symbols defined by the slice's and its
// dependencies' assembly files, normalised to their C names and sorted.
func asmSymbols(sliceDir string, m *contract.Manifest) []string {
	set := map[string]bool{}
	scan := func(dir string, srcs []string) { scanAsmGlobals(set, dir, srcs) }
	scan(sliceDir, m.AllSources())
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil {
			scan(d.Dir, d.Manifest.AllSources())
		}
	}
	// CP 7.13: tree sources count only when some lane links them (a lane
	// profile); a stand-in is made only for a function without a C
	// body, and the hot-proof's API boundary keeps running without them.
	var trees []string
	for _, t := range selectedTreeSources(m) {
		trees = append(trees, contract.TreeSourceArchRel(t))
	}
	// CP 8.21b (Path A): the Linux CPU files are lane runtime, no longer t_os
	// tree sources. A slice whose own or dependency code calls the OS on some
	// executing lane calls their entries, so their globals get stand-ins
	// exactly as when t_os selected them as tree sources on those lanes.
	if linksLinuxRuntimeOS(m) {
		for _, cpu := range osgen.CPUs {
			trees = append(trees, contract.TreeSourceArchRel(osgen.CPUFilePath("linux", cpu)))
		}
	}
	scan(archDir(), trees)
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// linksLinuxRuntimeOS reports whether the slice or a dependency selects
// OS-calling code (os_backend posix) on some executing lane, the lanes whose
// builds call the Linux CPU file's system-call, signal and FP entries.
func linksLinuxRuntimeOS(m *contract.Manifest) bool {
	for _, l := range lanes.All() {
		if l.Name != lanes.LaneAnalysis && l.OSBackend == lanes.OSPosix && linksPosixOSCode(m, selectionLane(l.Name)) {
			return true
		}
	}
	return false
}
