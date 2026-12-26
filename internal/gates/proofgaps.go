package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const proofGapRule = "T-L5-PROOF-GAP"

// coverGaps holds the manifest's proof_gaps against what the proofs reached (CP
// 9.13m). A true entry says in the report what covers its function; each other one
// is a finding, and its function counts as if the entry were not there.
func (e *everyInput) coverGaps(proofs *diag.FunctionProofs, calls []*calledFunc) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, entry := range e.m.ProofGaps {
		if wrong := e.wrongGap(proofs, calls, entry); wrong != "" {
			out = append(out, diag.Diagnostic{
				Gate: e.gate, Tool: "tartarus", RuleID: proofGapRule, Severity: "error", File: contract.ManifestFilename,
				Message: fmt.Sprintf("proof_gaps: %s: %s.", entry.Function, wrong),
				Hint:    "Take the entry back, or name what is true. An entry is for assembly, the operating system and other threads, never for a proof that is slow or hard.",
			})
			continue
		}
		at := slices.IndexFunc(proofs.Gaps, func(g diag.FunctionGap) bool { return g.Function == entry.Function })
		proofs.Gaps[at].Why, proofs.Gaps[at].CoveredBy = strings.TrimSpace(entry.Why), strings.TrimSpace(entry.CoveredBy)
	}
	return out
}

// wrongGap says what is not true of an entry, or "".
func (e *everyInput) wrongGap(proofs *diag.FunctionProofs, calls []*calledFunc, entry contract.ProofGap) string {
	if !slices.ContainsFunc(e.facts.Declared, func(d declaredFunc) bool { return d.Name == entry.Function }) {
		return "the slice exports no such function"
	}
	if !slices.ContainsFunc(proofs.Gaps, func(g diag.FunctionGap) bool {
		return g.Function == entry.Function && g.Proved == diag.ProvedNothing
	}) {
		return "a proof reaches it"
	}
	because := func(why string) bool {
		return slices.ContainsFunc(calls, func(c *calledFunc) bool { return c.decl.Name == entry.Function && c.why == why })
	}
	covered, mixed := e.elsewhere[entry.Function]
	switch {
	case because(asmModel):
		return "the prover has a C model of it (formal_models), so a harness can reach it"
	case mixed && entry.Unseen != contract.UnseenAssembly:
		return "it is assembly on some backends, and the entry does not say so"
	case mixed && !covered:
		return "it is assembly on some backends only, and no proof reaches its C on the others"
	case !mixed && because(""):
		return "the gate makes a proof of it, and what stands against that proof is no reason for an entry"
	}
	switch entry.Unseen {
	case contract.UnseenAssembly:
		// A body in assembly may belong to a machine that no build here has.
		inC := !slices.ContainsFunc(calls, func(c *calledFunc) bool { return c.decl.Name == entry.Function && c.def == nil })
		if inC || !slices.Contains(e.asm.syms, entry.Function) {
			return "it is not assembly in the prover's build of the slice"
		}
	case contract.UnseenOS:
		if !e.goesTo(entry.Function, func(name string, body *definedFunc) bool { return body == nil && e.isSystemCall(name) }) {
			return "it calls no operating system, itself or through a function whose body the slice has"
		}
	case contract.UnseenThreads:
		if !e.goesTo(entry.Function, func(name string, body *definedFunc) bool {
			return body != nil && body.Shared != "" || threadNameRe.MatchString(name)
		}) {
			return "it touches nothing that threads share: no lock, no atomic object and no thread, itself or through a function that it calls"
		}
	}
	review, isReview := strings.CutPrefix(entry.CoveredBy, contract.ReviewPrefix)
	switch {
	case isReview:
		file := strings.TrimRight(append(strings.Fields(review), "")[0], ",;:.")
		if !filepath.IsLocal(file) { // the cache's key has the files of the slice
			return "its review is no file of the slice"
		}
		// The manifest and the sources name every function, and a review of them
		// is not in them.
		if ext := filepath.Ext(file); ext != ".md" && ext != ".txt" {
			return "its review is no text (.md or .txt) of the slice"
		}
		text, err := os.ReadFile(filepath.Join(e.sliceDir, file))
		if err != nil {
			return "its review cannot be read: " + err.Error()
		}
		if !functionName(entry.Function).Match(text) {
			return file + " does not name it"
		}
	case strings.HasSuffix(entry.CoveredBy, ".c") || strings.HasSuffix(entry.CoveredBy, ".cpp") || strings.HasSuffix(entry.CoveredBy, ".cc"):
		text, err := os.ReadFile(filepath.Join(e.sliceDir, entry.CoveredBy))
		if err != nil {
			return "its test cannot be read: " + err.Error()
		}
		if !namesFunction(string(text), entry.Function) {
			return entry.CoveredBy + " does not call it"
		}
	case !slices.Contains(gateCatalogue, entry.CoveredBy):
		return "there is no gate " + entry.CoveredBy
	case !e.gateRuns(entry.CoveredBy):
		return entry.CoveredBy + " does not run for this slice"
	case !slices.Contains(testingGates, entry.CoveredBy) || !e.tested(entry.Function):
		return entry.CoveredBy + " does not run it"
	}
	return ""
}

// gateRuns reports whether the gate has something to do for this slice.
func (e *everyInput) gateRuns(gate string) bool {
	plan, ok := lanePlanners(e.sliceDir, e.m, sdkPresent())[gate]
	return ok && !plan().idle
}

// testingGates run the tests of a slice, each on its own lane or build. The other
// gates compile, measure or read, so none of them covers a function.
var testingGates = []string{
	"L2-dos", kernelGate, "L3-sparc-leon3", "L3-sparc-user", sparc64UserGate,
	"L4-asan-ubsan", "L4-clang-O0", "L4-clang-O2", "L4-coverage", "L4-diff-exec",
	"L4-gcc-O0", "L4-gcc-O2", "L4-msan", "L4-musl", "L4-tsan", "L4-tysan",
}

// goesTo reports whether some backend's build of the function reaches a body or a
// name without one for which found is true: the function's own, and those of the
// functions that it names, at any depth.
func (e *everyInput) goesTo(function string, found func(name string, body *definedFunc) bool) bool {
	return slices.ContainsFunc(e.variants, func(variant backendVariant) bool {
		sources := proofSources(e.sliceDir, e.m, variant.lane)
		seen := map[*definedFunc]bool{}
		var walk func(name, caller string) bool
		walk = func(name, caller string) bool {
			body := e.definition(name, sources, caller)
			if caller != "" && found(name, body) {
				return true
			}
			if body == nil || seen[body] {
				return false
			}
			seen[body] = true
			return body.Shared != "" && found("", body) ||
				slices.ContainsFunc(body.Names, func(next string) bool { return walk(next, body.File) })
		}
		return walk(function, "")
	})
}

// isSystemCall reports whether a function without a body in the slice asks the
// operating system: an entry of core/t_os, or a function of the C library that is
// not one of those that only compute. The slice's own missing body is none.
func (e *everyInput) isSystemCall(name string) bool {
	return strings.HasPrefix(name, "t_os_sys_") || !slices.Contains(e.asm.syms, name) && !computesRe.MatchString(name) &&
		!slices.ContainsFunc(e.facts.Declared, func(d declaredFunc) bool { return d.Name == name })
}

// computesRe matches the functions of the C library that only compute, all of ours
// (isSystemCall looks for the entries of core/t_os first), and what the compilers
// and the prover add.
var computesRe = regexp.MustCompile(`^(?:` + strings.Join([]string{
	`str\w+`, `(?:__)?(?:mem(?:cpy|move|set|cmp|chr|rchr|mem|ccpy|pcpy)|b(?:cmp|copy|zero))`, `(?:wcs|wmem)\w+`,
	`is(?:alnum|alpha|ascii|blank|cntrl|digit|graph|lower|print|punct|space|upper|xdigit)`, `to(?:lower|upper|ascii)`,
	`(?:l|ll|imax)?(?:abs|div)`, `ato(?:i|l|ll|f)`, `ffs(?:l|ll)?`, `s?rand`, `rand_r`, `qsort`, `bsearch`,
	`(?:m|c|re)alloc`, `free`, `v?sn?printf`, `v?sscanf`, `mb\w+`, `wc\w*tomb\w*`, `(?:gm|mk|asc|c)time(?:_r)?`, `difftime`,
	`_?(?:set|long)jmp`, `localeconv`, `exit`, `abort`, `_[Ee]xit`, `atexit`, `__assert\w*`, `__errno_location`,
	`(?:a?(?:sin|cos|tan)h?|atan2|exp(?:2|m1)?|log(?:2|10|1p|b)?|pow|sqrt|cbrt|hypot|erfc?|[tl]gamma|ceil|floor|trunc|l?l?rint|nearbyint|l?l?round|fmod|remainder|remquo|copysign|nan|nextafter|nexttoward|fdim|fmax|fmin|fma|fabs|frexp|ldexp|modf|scalbl?n|ilogb)[fl]?`,
	`__fpclassify\w*|__(?:isnan|isinf|finite|signbit)\w*`, `__builtin_\w+`, `__CPROVER_\w+`, `t_\w+`,
}, "|") + `)$`)

// threadNameRe matches the names by which C code shares something with a thread:
// the ones of our cores, of POSIX, C11, the compilers and Windows.
var threadNameRe = regexp.MustCompile(`\b(t_(atomic|spinlock|threads|mutex|page_shared)_\w+|t_os_(thread_\w+|wait|notify)|pthread_\w+|(thrd|mtx|cnd|tss|atomic)_\w+|_Atomic|__(atomic|sync)_\w+|Interlocked\w+|CreateThread|std::(thread|mutex|atomic\w*))\b`)

// tested reports whether a test of the slice names the function.
func (e *everyInput) tested(function string) bool {
	return slices.ContainsFunc(e.m.Tests, func(test string) bool {
		text, err := os.ReadFile(filepath.Join(e.sliceDir, test))
		return err == nil && namesFunction(string(text), function)
	})
}

func functionName(function string) *regexp.Regexp {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(function) + `\b`)
}

// namesFunction reports whether C text names a function outside comments and strings.
func namesFunction(text, function string) bool {
	re, inBlock := functionName(function), false
	for _, text := range logicalLines(text) {
		line := scanCLine(text, inBlock)
		if inBlock = line.inBlock; re.MatchString(line.code) {
			return true
		}
	}
	return false
}
