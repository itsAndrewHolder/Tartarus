package gates

import (
	"fmt"
	"iter"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/ctxgen"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
)

// L1-no-suppress (CP 2.11, Q39, Axiom 11): a Tier 0 slice may not silence a
// finding. Suppression markers live in comments (cppcheck-suppress, NOLINT),
// in #pragma directives, or are attributes that take a function out of a
// sanitizer or out of the coverage, or macros that tell one tool from the
// others (CP 9.13i). Text inside string and character literals is data and
// is no marker, except NOLINT, which clang-tidy obeys there too.

var (
	commentMarkerRe = regexp.MustCompile(`cppcheck-suppress`)
	pragmaMarkerRe  = regexp.MustCompile(`^\s*(?:#|%:)\s*pragma\s+(GCC\s+(?:diagnostic|system_header)|clang\s+system_header|clang\s+(diagnostic|attribute)|warning)\b`)
	// pragmaOperatorRe finds _Pragma in code with blanked strings, and its operand
	// when that is one plain string.
	pragmaOperatorRe = regexp.MustCompile(`\b_Pragma\b(?:\s*\(\s*(?:L\s*)?("")\s*\))?`)
	// pragmaKeywordRe is Microsoft's operator, which only the Windows compilers obey.
	pragmaKeywordRe = regexp.MustCompile(`\b__pragma\b`)
	unsanitizedRe   = regexp.MustCompile(`\b_*(?:no_sanitize\w*|no_address_safety_analysis\w*|disable_sanitizer_instrumentation\w*|no_profile_instrument_function\w*)|\b__(?:clang_analyzer|cppcheck|SANITIZE_\w+)__\b|\b_*(?:address|memory|thread|hwaddress|leak|type|dataflow|undefined_behavior)_sanitizer_*\b`)
	proverNameRe    = regexp.MustCompile(`\b__CPROVER\w*`)
	sanitizerCallRe = regexp.MustCompile(`\b__(?:(?:a|l|m|t|ty|ub|h)san|sanitizer)_\w+`)
	lineDirectiveRe = regexp.MustCompile(`^\s*(?:#|%:)\s*(?:line\b|\d)`)
	plainLineRe     = regexp.MustCompile(`^\s*(?:#|%:)\s*(?:line\s+)?\d+(?:\s+"([^"\\]*)")?(?:\s+\d+)*\s*(?:/[/*].*)?$`)
)

// sanitizerAid are the calls that make a sanitizer see more: an allocator marks
// its own memory, and a scheduler names the stack that it switches to.
var sanitizerAid = map[string]bool{
	"__asan_poison_memory_region": true, "__asan_unpoison_memory_region": true,
	"__asan_address_is_poisoned": true, "__asan_region_is_poisoned": true,
	"__sanitizer_start_switch_fiber": true, "__sanitizer_finish_switch_fiber": true,
	"__tsan_get_current_fiber": true, "__tsan_create_fiber": true, "__tsan_destroy_fiber": true, "__tsan_switch_to_fiber": true,
}

// suppressionHit is one marker found in a file.
type suppressionHit struct {
	Line   int
	Marker string
}

// scanSuppressions returns the suppression markers in C source text.
func scanSuppressions(src string) []suppressionHit {
	var hits []suppressionHit
	inBlock := false
	for lineNo, text := range logicalLines(src) {
		code, comments, stillBlock := splitCLine(text, inBlock)
		inBlock = stillBlock
		if m := pragmaMarkerRe.FindString(code); m != "" {
			hits = append(hits, suppressionHit{lineNo, strings.Join(strings.Fields(m), " ")})
			continue
		}
		if m := unsanitizedRe.FindString(code); m != "" {
			hits = append(hits, suppressionHit{lineNo, m})
			continue
		}
		// CP 9.13i: clang-tidy takes the word wherever the line holds it, also in
		// a name or a string.
		if strings.Contains(text, "NOLINT") {
			hits = append(hits, suppressionHit{lineNo, "NOLINT"})
			continue
		}
		// An assembler name stands in a string: __asm__("__msan_default_options").
		if i := slices.IndexFunc(sanitizerCallRe.FindAllString(text, -1), func(name string) bool { return !sanitizerAid[name] }); i >= 0 {
			hits = append(hits, suppressionHit{lineNo, sanitizerCallRe.FindAllString(text, -1)[i]})
			continue
		}
		if m := commentMarkerRe.FindString(comments); m != "" {
			hits = append(hits, suppressionHit{lineNo, m})
		}
	}
	return hits
}

// logicalLines yields the lines of C text as the compiler joins them at a
// backslash, each with the number of its first line (CP 9.13i).
func logicalLines(src string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		joined, first := "", 0
		for i, text := range strings.Split(src, "\n") {
			if first == 0 {
				first = i + 1
			}
			text = strings.TrimSuffix(text, "\r")
			if head, more := strings.CutSuffix(text, "\\"); more {
				joined += head
				continue
			}
			if !yield(first, joined+text) {
				return
			}
			joined, first = "", 0
		}
		if first != 0 {
			yield(first, joined)
		}
	}
}

// foreignLines returns the #line directives of the file rel that give the code
// after them to a file outside the slice, or do not say plainly to which one.
// The analyzers name a finding there by that file, and one outside the slice is
// nobody's finding (CP 9.13i).
func foreignLines(rel, src string) []suppressionHit {
	var hits []suppressionHit
	inBlock := false
	for lineNo, text := range logicalLines(src) {
		was := inBlock
		var code string
		code, _, inBlock = splitCLine(text, inBlock)
		if was || !lineDirectiveRe.MatchString(code) {
			continue
		}
		m := plainLineRe.FindStringSubmatch(text)
		if m != nil && !filepath.IsAbs(m[1]) && filepath.IsLocal(filepath.Join(filepath.Dir(rel), m[1])) {
			continue
		}
		hits = append(hits, suppressionHit{lineNo, strings.Join(strings.Fields(text), " ")})
	}
	return hits
}

// proverNames returns the names of the prover in C text (CP 9.13l).
func proverNames(src string) []suppressionHit {
	var hits []suppressionHit
	inBlock := false
	for lineNo, text := range logicalLines(src) {
		line := scanCLine(text, inBlock)
		inBlock = line.inBlock
		if m := proverNameRe.FindString(line.code); m != "" {
			hits = append(hits, suppressionHit{lineNo, m})
		}
	}
	return hits
}

// pragmaOperators returns the _Pragma operators in C text that stand for a
// #pragma that scanSuppressions refuses, and those whose operand is no plain
// string on the same line: what they say is not in the text (CP 9.13l). __pragma
// counts whatever it says (CP 9.13m): no other compiler reads it, so it can only
// tell the Windows lanes something that the others do not know. A _Pragma that a
// macro pastes together is found by tartarus-lint, which asks the preprocessor.
func pragmaOperators(src string) []suppressionHit {
	var hits []suppressionHit
	inBlock := false
	for lineNo, text := range logicalLines(src) {
		line := scanCLine(text, inBlock)
		inBlock = line.inBlock
		for range pragmaKeywordRe.FindAllStringIndex(line.code, -1) {
			hits = append(hits, suppressionHit{lineNo, "__pragma"})
		}
		for _, at := range pragmaOperatorRe.FindAllStringSubmatchIndex(line.code, -1) {
			if at[2] < 0 {
				hits = append(hits, suppressionHit{lineNo, "_Pragma"})
				continue
			}
			said := line.strings[strings.Count(line.code[:at[2]], `"`)/2]
			// A compiler reads the string as the text of a #pragma: a comment is a space.
			said = scanCLine(strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(said), false).code
			if m := pragmaMarkerRe.FindString("#pragma " + said); m != "" {
				hits = append(hits, suppressionHit{lineNo, "_Pragma " + strings.Join(strings.Fields(m)[1:], " ")})
			}
		}
	}
	return hits
}

// splitCLine separates one physical line into code (string and character
// literal contents blanked) and comment text, given whether the line starts
// inside a block comment. It returns the block-comment state at line end.
func splitCLine(text string, inBlock bool) (string, string, bool) {
	line := scanCLine(text, inBlock)
	return line.code, line.comments, line.inBlock
}

// cLine is one line of C text in its parts; strings are the contents of the
// string literals that code has blanked, in their order.
type cLine struct {
	code, comments string
	strings        []string
	inBlock        bool
}

func scanCLine(text string, inBlock bool) cLine {
	var code, comments strings.Builder
	var literals []string
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case inBlock:
			if c == '*' && i+1 < len(text) && text[i+1] == '/' {
				inBlock = false
				i++
				code.WriteByte(' ')
				continue
			}
			comments.WriteByte(c)
		case c == '/' && i+1 < len(text) && text[i+1] == '*':
			inBlock = true
			i++
		case c == '/' && i+1 < len(text) && text[i+1] == '/':
			comments.WriteString(text[i+2:])
			return cLine{code.String(), comments.String(), literals, false}
		case c == '\'' && export.DigitSeparator(text, i):
			code.WriteByte(c)
		case c == '"' || c == '\'':
			q := c
			code.WriteByte(q)
			start := i + 1
			for i++; i < len(text) && text[i] != q; i++ {
				if text[i] == '\\' {
					i++
				}
			}
			if q == '"' {
				literals = append(literals, text[start:min(i, len(text))])
			}
			code.WriteByte(q)
		default:
			code.WriteByte(c)
		}
	}
	return cLine{code.String(), comments.String(), literals, inBlock}
}

// sliceTextFiles is the header, sources and tests a manifest names, and more,
// each with the files of the slice that it includes.
func sliceTextFiles(sliceDir string, m *contract.Manifest, more ...string) []string {
	files := []string{}
	seen := map[string]bool{}
	all := append(append([]string{m.Header}, m.AllSources()...), m.Tests...)
	all = append(append(all, m.GeneratedHeaders()...), more...)
	for _, f := range withIncluded(sliceDir, m, all) {
		if f == "" || seen[filepath.Clean(f)] {
			continue
		}
		seen[filepath.Clean(f)] = true
		files = append(files, filepath.Clean(f))
	}
	return files
}

// proofsAndBenches are the slice's C files that no shipped program holds.
func proofsAndBenches(m *contract.Manifest) []string {
	return slices.Concat(m.SpillFiles(), m.FormalModels, m.FormalHarnesses, m.Benches)
}

// withIncluded returns files and every other file of the slice that one of them
// includes, directly or through another. A private header stands in no list of
// the manifest, and what it holds is compiled all the same (CP 9.13h).
func withIncluded(sliceDir string, m *contract.Manifest, files []string) []string {
	var paths []string
	for _, f := range files {
		if f != "" {
			paths = append(paths, filepath.Join(sliceDir, filepath.Clean(f)))
		}
	}
	return append(slices.Clone(files), includedFiles(sliceDir, m, paths)...)
}

// includedFiles names the files of the slice that the files at paths include.
func includedFiles(sliceDir string, m *contract.Manifest, paths []string) []string {
	dirs := []string{sliceDir}
	for _, dir := range m.IncludeDirs {
		dirs = append(dirs, filepath.Join(sliceDir, dir))
	}
	var out []string
	for _, path := range resolveIncludes(paths, dirs) {
		if rel, err := filepath.Rel(sliceDir, path); err == nil && filepath.IsLocal(rel) {
			out = append(out, rel)
		}
	}
	return out
}

// runL1NoSuppress scans every C text of the slice, the files of its proofs,
// benchmarks and spill program with it (CP 9.13h): the analyzers read those too.
func runL1NoSuppress(a *account, m *contract.Manifest) verdict {
	start := time.Now()
	var v verdict
	provers := slices.Concat(proofTexts(a.sliceDir, m), m.FormalModels)
	for _, rel := range sliceTextFiles(a.sliceDir, m, proofsAndBenches(m)...) {
		text, ok := a.readText(rel, filepath.Join(a.sliceDir, rel))
		if !ok {
			continue
		}
		for _, h := range scanSuppressions(text) {
			v.diags = append(v.diags, diag.Diagnostic{
				Gate: "L1-no-suppress", Tool: "tartarus", RuleID: "T-L1-SUPPRESSION",
				Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
				Message: fmt.Sprintf("suppression marker %q: Tier 0 has no suppressions or deviations", h.Marker),
				Hint:    "Remove the marker and fix the code, or leave the finding visible.",
			})
		}
		if !slices.Contains(m.GeneratedOutputPaths(), filepath.ToSlash(rel)) {
			for _, h := range pragmaOperators(text) {
				v.diags = append(v.diags, diag.Diagnostic{
					Gate: "L1-no-suppress", Tool: "tartarus", RuleID: "T-L1-SUPPRESSION",
					Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
					Message: fmt.Sprintf("suppression marker %q: %s silences a compiler as #pragma does", h.Marker, strings.Fields(h.Marker)[0]),
					Hint:    "Remove it and fix the code. A generator's output belongs into generated[] of the manifest.",
				})
			}
			for _, h := range foreignLines(rel, text) {
				v.diags = append(v.diags, diag.Diagnostic{
					Gate: "L1-no-suppress", Tool: "tartarus", RuleID: "T-L1-SUPPRESSION",
					Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
					Message: fmt.Sprintf("%q gives the code after it to a file outside the slice, and the findings with it", h.Marker),
					Hint:    "Remove the #line. A generator's output belongs into generated[] of the manifest.",
				})
			}
		}
		if !slices.ContainsFunc(provers, func(f string) bool { return filepath.Clean(f) == rel }) {
			for _, h := range proverNames(text) {
				v.diags = append(v.diags, diag.Diagnostic{
					Gate: "L1-no-suppress", Tool: "tartarus", RuleID: "T-L1-SUPPRESSION",
					Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
					Message: fmt.Sprintf("%s lets the prover see other code than the compilers", h.Marker),
					Hint:    "Remove it: only a proof harness and a formal model speak to the prover.",
				})
			}
		}
		for _, h := range privateRuntimeNames(text) {
			if contract.IsAsmSource(rel) && h.Marker == ctxgen.LimitWord(contract.AsmArch(rel)) {
				continue // a switch of stacks changes the limit of its own convention
			}
			v.diags = append(v.diags, diag.Diagnostic{
				Gate: "L1-no-suppress", Tool: "tartarus", RuleID: "T-L1-RUNTIME-PRIVATE",
				Severity: "error", File: filepath.ToSlash(rel), Line: h.Line,
				Message: fmt.Sprintf("%s belongs to the runtime of a bare lane, and no public header declares it", h.Marker),
				Hint:    "Use what include/tartarus*.h declares; to end a test, return its status from main.",
			})
		}
	}
	if len(v.diags) > 0 {
		v.summary = fmt.Sprintf("%d suppression marker(s) or private runtime name(s)", len(v.diags))
	}
	v.ms = time.Since(start).Milliseconds()
	return v
}

// bareRuntimeRe matches the names that the runtimes of the bare lanes keep to
// themselves: every function and symbol of arch/dos and arch/leon3 that is not
// the slice's own API (CP 9.13i, TestPrivateRuntimeNames).
var bareRuntimeRe = regexp.MustCompile(`\b(?:t_(?:dos|leon3)_\w+|_trap_table|_trap_stack\w*|_start|_stack_limit|_stack_top|__bss_(?:start|end))\b`)

// publicRuntimeNames are those of them that a header in include/ declares.
var publicRuntimeNames = map[string]bool{"t_dos_exit": true, "t_dos_irq_disable": true, "t_dos_irq_enable": true, "t_dos_set_vector": true}

// privateRuntimeNames returns the names in C source text that only the runtime
// of a bare lane may use. A test that calls the runtime's own end with status 0
// would print the exit marker of a test that passed.
func privateRuntimeNames(src string) []suppressionHit {
	var hits []suppressionHit
	inBlock := false
	for lineNo, text := range logicalLines(src) {
		var code string
		code, _, inBlock = splitCLine(text, inBlock)
		for _, name := range bareRuntimeRe.FindAllString(code, -1) {
			if !publicRuntimeNames[name] {
				hits = append(hits, suppressionHit{lineNo, name})
			}
		}
	}
	return hits
}

// CountSuppressions returns the number of suppression markers in the slice's
// texts (the L1-no-suppress scan, host-side; used by `tartarus audit --locks`,
// CP 8.19).
func CountSuppressions(sliceDir string, m *contract.Manifest) int {
	n := 0
	for _, d := range runL1NoSuppress(newAccount("L1-no-suppress", sliceDir, gatePlan{}), m).diags {
		if d.RuleID == "T-L1-SUPPRESSION" {
			n++
		}
	}
	return n
}
