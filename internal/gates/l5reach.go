package gates

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/hotproof"
)

var (
	includeCRe = regexp.MustCompile(`(?m)^\s*#\s*include\s*["<][^">]*\.c[">]`)
	includeRe  = regexp.MustCompile(`^[\s\v]*(?:#|%:)[\s\v]*include(?:_next)?\b[\s\v]*(.*)`)
	quotedRe   = regexp.MustCompile(`^(?:"([^"]+)"|<([^>]+)>)`)
	// An assembler has its own way to read another file: .include "x" for the
	// GNU one, also behind a label or a semicolon, and include x for Open
	// Watcom's. No C line looks like it.
	asmIncludeRe = regexp.MustCompile(`(?i)(?:^|[;:])\s*\.include\s+"([^"]+)"|^\s*include\s+"?([^\s"';]+)`)
	identRe      = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]*\b`)
)

// l5Reaching decides, for each harness group (the harness files of one L5
// program), whether that program can reach a function defined in a source
// that differs between backend variants (CP 7.12a). variantInputs holds each
// variant's input files without the harness; includeDirs are the -I
// directories, whose headers are read too.
//
// Every variant compiles the same harness and the same common sources with
// the same flags, so a program that reaches no variant-dependent function
// executes the same code on every variant and needs proving only once. The
// test errs only towards running: any doubt (a variant source that is not C,
// that holds data, a definition the call-graph parser may have missed, a
// name defined twice, a macro that names a variant function) returns a
// non-empty doubt and the caller runs every program. CallGraph counts any
// mention of a function as a call, so taking an address counts as reaching.
func l5Reaching(groups [][]string, variantInputs [][]string, includeDirs []string) ([]bool, string) {
	reaches := make([]bool, len(groups))
	for i := range reaches {
		reaches[i] = true
	}
	if len(variantInputs) < 2 {
		return reaches, ""
	}
	count := map[string]int{}
	for _, inputs := range variantInputs {
		for _, f := range uniqueStrings(inputs) {
			count[f]++
		}
	}
	var common, diff []string
	for f, n := range count {
		if n == len(variantInputs) {
			common = append(common, f)
		} else {
			diff = append(diff, f)
		}
	}
	sort.Strings(common)
	sort.Strings(diff)
	if len(diff) == 0 {
		return reaches, "variants select the same sources"
	}

	read := func(path string) (string, string) {
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", "cannot read " + filepath.Base(path) + ": " + err.Error()
		}
		if includeCRe.Match(raw) {
			return "", filepath.Base(path) + " includes a .c file"
		}
		return string(raw), ""
	}
	var texts []string
	variantFns := map[string]bool{}
	for _, f := range diff {
		if filepath.Ext(f) != ".c" {
			return reaches, "variant source " + filepath.Base(f) + " is not C"
		}
		text, doubt := read(f)
		if doubt != "" {
			return reaches, doubt
		}
		shape := hotproof.Shape(text)
		switch {
		case shape.Doubt != "":
			return reaches, filepath.Base(f) + ": " + shape.Doubt
		case shape.Data:
			return reaches, "variant source " + filepath.Base(f) + " defines data"
		}
		for _, fn := range shape.Functions {
			variantFns[fn] = true
		}
		texts = append(texts, text)
	}

	// Sources every program shares: the common inputs and every header of
	// the include path.
	var shared []string
	for _, f := range common {
		if filepath.Ext(f) == ".c" {
			shared = append(shared, f)
		}
	}
	for _, dir := range uniqueStrings(includeDirs) {
		headers, _ := filepath.Glob(filepath.Join(dir, "*.h"))
		shared = append(shared, headers...)
	}
	var withGroups []string
	for _, g := range groups {
		withGroups = append(withGroups, g...)
	}
	// Every header any program file includes, followed transitively, so a
	// body in a header under a subdirectory is not missed. A name that
	// resolves nowhere on the include path is a system header.
	shared = append(shared, resolveIncludes(append(append(slices.Clone(shared), withGroups...), diff...), includeDirs)...)
	definedIn := map[string]string{}
	// add reads one file of a program into texts, checking that it hides
	// nothing from CallGraph and defines no name twice.
	add := func(f string, defined map[string]string, texts *[]string) ([]string, string) {
		text, doubt := read(f)
		if doubt != "" {
			return nil, doubt
		}
		shape := hotproof.Shape(text)
		if shape.Doubt != "" {
			return nil, filepath.Base(f) + ": " + shape.Doubt
		}
		for _, macro := range shape.Macros {
			for _, id := range identRe.FindAllString(macro, -1) {
				if variantFns[id] {
					return nil, filepath.Base(f) + ": a macro names " + id
				}
			}
		}
		for _, fn := range shape.Functions {
			if variantFns[fn] {
				return nil, fn + " is defined both in " + filepath.Base(f) + " and in a variant source"
			}
			if prev, ok := defined[fn]; ok {
				return nil, fn + " is defined in " + filepath.Base(prev) + " and " + filepath.Base(f)
			}
			defined[fn] = f
		}
		*texts = append(*texts, text)
		return shape.Functions, ""
	}
	for _, f := range uniqueStrings(shared) {
		if _, doubt := add(f, definedIn, &texts); doubt != "" {
			return reaches, doubt
		}
	}

	// Each group is its own program (its own main): graph it alone.
	for i, g := range groups {
		defined := maps.Clone(definedIn)
		programTexts := slices.Clone(texts)
		var roots []string
		doubt := ""
		for _, f := range uniqueStrings(g) {
			fns, d := add(f, defined, &programTexts)
			if d != "" {
				doubt = d
				break
			}
			roots = append(roots, fns...)
		}
		if doubt != "" || len(roots) == 0 {
			continue // keep it: run on every variant
		}
		graph := hotproof.CallGraph(programTexts)
		seen := map[string]bool{}
		stack := roots
		hit := false
		for len(stack) > 0 && !hit {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[cur] {
				continue
			}
			seen[cur] = true
			hit = variantFns[cur]
			stack = append(stack, graph[cur]...)
		}
		reaches[i] = hit
	}
	return reaches, ""
}

// includesOf returns the names that a C or assembly text includes, and the operand of each
// #include that names no file itself but a macro. It reads the text as the
// compiler does: a byte order mark, trigraphs, spliced lines and comments first
// (CP 9.13h).
func includesOf(text string) (names, computed []string) {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "??=", "#", "??/", "\\").Replace(strings.TrimPrefix(text, "\ufeff"))
	inBlock := false
	for _, line := range strings.Split(strings.ReplaceAll(text, "\\\n", ""), "\n") {
		line, inBlock = stripCommentsKeepLiterals(line, inBlock)
		m := includeRe.FindStringSubmatch(line)
		if m == nil {
			for _, inc := range asmIncludeRe.FindAllStringSubmatch(line, -1) {
				names = append(names, inc[1]+inc[2])
			}
			continue
		}
		operand := strings.TrimSpace(m[1])
		if quoted := quotedRe.FindStringSubmatch(operand); quoted != nil {
			names = append(names, quoted[1]+quoted[2])
		} else {
			computed = append(computed, operand)
		}
	}
	return names, computed
}

// resolveIncludes returns the headers that files include, transitively: every
// file of that name in the including file's directory or in includeDirs, since
// <...> does not look in the first and #include_next passes one over.
func resolveIncludes(files, includeDirs []string) []string {
	seen := map[string]bool{}
	for _, f := range files {
		seen[f] = true
	}
	var out []string
	queue := slices.Clone(files)
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		names, _ := includesOf(string(raw))
		for _, name := range names {
			for _, dir := range append([]string{filepath.Dir(f)}, includeDirs...) {
				cand := filepath.Join(dir, name)
				if info, err := os.Stat(cand); err == nil && info.Mode().IsRegular() {
					if !seen[cand] {
						seen[cand] = true
						out = append(out, cand)
						queue = append(queue, cand)
					}
				}
			}
		}
	}
	return out
}

func uniqueStrings(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return slices.Compact(out)
}
