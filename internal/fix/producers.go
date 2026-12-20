package fix

// Fix producers (CP 8.18, D14). Rules reported by Cppcheck or the
// preprocessor check carry no fix of their own, so their producers live here,
// in Go: a producer reads one finding's file:line and the source text and
// emits a fix only when the edit is unambiguous.
//
// A producer returns nil whenever the edit is ambiguous: two candidates on the
// line, a target type it cannot pin down, an operand it would have to reason
// about, a comment on the line. Nil is the normal answer, never an error;
// attachProducerFixes then records the occurrence as having no mechanical fix,
// so `tartarus fix` lists it instead of guessing.

import (
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// Producer turns one finding (one occurrence: File, Line, Column of d) into a
// fix, or nil when the edit is ambiguous. src is the whole file d points into.
// The fix edits the statement d reports, which may start or end on another line
// (a body under its header); its Applicability is set by the caller from the
// rule's registry FixKind.
type Producer func(d diag.Diagnostic, src []byte) *diag.Fix

// producers is the registry: rule ID -> producer. The brace producers (CP 8.40)
// are in braces.go, the comment wrapper (CP 8.41) in wrap.go.
var producers = map[string]Producer{
	"T-L1-LINE-LEN": produceLineLen,
	"T-MISRA-10.3":  produceMisra103,
	"T-MISRA-15.6":  produceMisra156,
	"T-MISRA-15.7":  produceMisra157,
}

// ProducerRules lists the rule IDs that have a producer, sorted.
func ProducerRules() []string {
	out := make([]string, 0, len(producers))
	for id := range producers {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// NoFixReason is recorded for an occurrence a producer declined.
const NoFixReason = "no single unambiguous edit on this line (left for a person)"

// attachProducerFixes runs the registered producers over every occurrence of
// every finding in rep (the primary location and each "similar finding" a
// group folded in), for rules whose registry FixKind is machine or suggested.
// Each produced fix gets that FixKind as its applicability; each declined
// occurrence gets a fix of applicability none with NoFixReason. Files are read
// from dir; an unreadable file is skipped. rep's diagnostics are replaced by
// copies, so the caller's report is never modified.
func attachProducerFixes(rep *diag.Report, dir string) {
	if len(rep.Diagnostics) == 0 {
		return
	}
	out := make([]diag.Diagnostic, len(rep.Diagnostics))
	copy(out, rep.Diagnostics)
	files := map[string][]byte{}
	for i := range out {
		d := &out[i]
		p, ok := producers[d.RuleID]
		if !ok {
			continue
		}
		doc, ok := diag.LookupRule(d.RuleID)
		if !ok || (doc.FixKind != diag.FixKindMachine && doc.FixKind != diag.FixKindSuggested) {
			continue
		}
		applicability := diag.ApplicabilityMachine
		if doc.FixKind == diag.FixKindSuggested {
			applicability = diag.ApplicabilitySuggested
		}
		rel := RelPath(dir, d.File)
		if rel == "" || rel == "." {
			continue
		}
		src, seen := files[rel]
		if !seen {
			b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil {
				b = nil
			}
			files[rel] = b
			src = b
		}
		if src == nil {
			continue
		}
		fixes := append([]diag.Fix(nil), d.Fixes...)
		lines := map[int]bool{}
		for _, loc := range occurrenceLines(*d, rel, dir) {
			if lines[loc] {
				continue // one attempt per line: a line's candidates are judged together
			}
			lines[loc] = true
			one := *d
			one.Line = loc
			if f := p(one, src); f != nil {
				f.Applicability = applicability
				fixes = append(fixes, *f)
				continue
			}
			fixes = append(fixes, diag.Fix{
				ID:                    strings.ToLower(d.RuleID) + "-none",
				Range:                 diag.Range{StartLine: loc, StartCol: 1, EndLine: loc, EndCol: 1},
				Applicability:         diag.ApplicabilityNone,
				NoMechanicalFixReason: NoFixReason,
			})
		}
		d.Fixes = fixes
	}
	rep.Diagnostics = out
}

// occurrenceLines returns the lines of d's occurrences in its own file: the
// primary line and every related location of the same file (a group's
// folded-in "similar finding"s), in order.
func occurrenceLines(d diag.Diagnostic, rel, dir string) []int {
	var out []int
	if d.Line > 0 {
		out = append(out, d.Line)
	}
	for _, r := range d.Related {
		if r.Line > 0 && RelPath(dir, r.File) == rel {
			out = append(out, r.Line)
		}
	}
	return out
}

// --- Rule 10.3: assignment to a narrower or differently signed type -------

// intWidth gives the width and signedness of the integer types whose literal
// range the producer can check on every lane. Lane-sized typedefs (t_usys,
// t_irt, ...) and plain C types are castable but have no fixed width here.
var intWidth = map[string]struct {
	bits     int
	unsigned bool
}{
	"t_u8": {8, true}, "t_u16": {16, true}, "t_u32": {32, true}, "t_u64n": {64, true},
	"t_i8": {8, false}, "t_i16": {16, false}, "t_i32": {32, false},
	// Plain types at their C89 minimum widths, so a literal that fits fits everywhere.
	"unsigned char": {8, true}, "unsigned short": {16, true}, "unsigned int": {16, true},
	"unsigned": {16, true}, "unsigned long": {32, true},
	"signed char": {8, false}, "short": {16, false}, "int": {16, false}, "long": {32, false},
}

// castable are the integer target types a cast may name. t_bool is excluded on
// purpose: a cast to it truncates instead of testing for nonzero.
var castable = map[string]bool{
	"t_u8": true, "t_u16": true, "t_u32": true, "t_u64n": true,
	"t_i8": true, "t_i16": true, "t_i32": true,
	"t_usys": true, "t_isys": true, "t_urt": true, "t_irt": true,
	"unsigned char": true, "unsigned short": true, "unsigned int": true, "unsigned": true,
	"unsigned long": true, "signed char": true, "short": true, "int": true, "long": true,
}

const typeAlt = `t_u8|t_u16|t_u32|t_u64n|t_i8|t_i16|t_i32|t_usys|t_isys|t_urt|t_irt|t_bool|` +
	`unsigned[ \t]+char|unsigned[ \t]+short|unsigned[ \t]+int|unsigned[ \t]+long|unsigned|` +
	`signed[ \t]+char|short|int|long`

var (
	// stmt103: optional declaration type, the target, a simple '=', the value.
	stmt103 = regexp.MustCompile(`^[ \t]*(?:(?:const[ \t]+)?(` + typeAlt + `)[ \t]+)?([A-Za-z_][A-Za-z0-9_]*)[ \t]*=[ \t]*([^=;]+?)[ \t]*;[ \t]*\r?$`)
	// decl103: a declaration line inside a function: type, then a declarator list.
	decl103 = regexp.MustCompile(`^[ \t]*(?:const[ \t]+)?(` + typeAlt + `)[ \t]+([^;]*);`)
	// operand103: an identifier, member chain or simple subscript, no operators.
	operand103 = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:(?:\.|->)[A-Za-z_][A-Za-z0-9_]*|\[[A-Za-z0-9_]+\])*$`)
	// literal103: a lone unsuffixed decimal or hexadecimal integer constant.
	literal103 = regexp.MustCompile(`^(?:0[xX][0-9A-Fa-f]+|[1-9][0-9]*|0)$`)
	spaces     = regexp.MustCompile(`[ \t]+`)
	// ptrOrArray: a declarator with pointer stars or array bounds; group 1 is its name.
	ptrOrArray = regexp.MustCompile(`^(?:\*[ \t]*)*([A-Za-z_][A-Za-z0-9_]*)[ \t]*(?:\[[^\]]*\][ \t]*)*$`)
)

// produceMisra103 fixes one Rule 10.3 occurrence: `<target> = <value>;` (or a
// declaration with that initializer) whose target type is known exactly:
// declared on the same line, or declared exactly once in the enclosing
// function. A lone unsuffixed literal assigned to an unsigned type gets a U
// suffix when its value fits the type on every lane; a lone operand
// (identifier, member chain, simple subscript) gets an explicit cast to the
// target type, parenthesized, which is what the assignment already did
// implicitly. Anything
// else, including a line with two statements or a comment, returns nil.
func produceMisra103(d diag.Diagnostic, src []byte) *diag.Fix {
	all := strings.Split(string(src), "\n")
	if d.Line < 1 || d.Line > len(all) {
		return nil
	}
	line := strings.TrimSuffix(all[d.Line-1], "\r")
	if strings.Contains(line, "/*") || strings.Contains(line, "//") || strings.Count(line, ";") != 1 {
		return nil
	}
	m := stmt103.FindStringSubmatch(line)
	if m == nil || assignIsCompound(line) {
		return nil
	}
	typ, target, value := normType(m[1]), m[2], strings.TrimSpace(m[3])
	if typ == "" {
		var ok bool
		if typ, ok = declaredIn(all, d.Line, target); !ok {
			return nil
		}
	}
	start := strings.LastIndex(line, value)
	if start < 0 {
		return nil
	}
	rng := diag.Range{StartLine: d.Line, StartCol: start + 1, EndLine: d.Line, EndCol: start + 1 + len(value)}
	switch {
	case literal103.MatchString(value):
		w, ok := intWidth[typ]
		if !ok || !w.unsigned || !fits(value, w.bits) {
			return nil
		}
		return &diag.Fix{ID: "misra-10.3-unsigned-suffix", Range: rng, Replacement: value + "U"}
	case operand103.MatchString(value) && castable[typ]:
		// Parenthesized, so an operand that is a macro expanding to an
		// expression is cast as a whole.
		return &diag.Fix{ID: "misra-10.3-explicit-cast", Range: rng, Replacement: fmt.Sprintf("(%s)(%s)", typ, value)}
	}
	return nil
}

// assignIsCompound reports whether the line's only '=' is part of another
// operator (+=, <<=, ==, <=, ...): those are not this producer's shape.
func assignIsCompound(line string) bool {
	i := strings.IndexByte(line, '=')
	if i < 0 || strings.Count(line, "=") != 1 {
		return true
	}
	return i > 0 && strings.ContainsRune("+-*/%&|^<>!", rune(line[i-1]))
}

// normType collapses internal whitespace of a matched type ("unsigned  int").
func normType(t string) string {
	return spaces.ReplaceAllString(strings.TrimSpace(t), " ")
}

// declaredIn finds the one declaration of name in a block enclosing line,
// scanning up to the function's '{' in column 0. A declaration inside an inner
// block that closed before line names a different object and is skipped.
// Zero or several declarations, a pointer or array declarator, a line with
// both braces, or t_bool: not known.
func declaredIn(all []string, line int, name string) (string, bool) {
	found := ""
	n := 0
	depth := 0 // inner blocks entered while scanning upward (closed before line)
	for i := line - 2; i >= 0; i-- {
		l := strings.TrimSuffix(all[i], "\r")
		if strings.HasPrefix(l, "{") {
			break
		}
		opens, closes := strings.Count(l, "{"), strings.Count(l, "}")
		if opens > 0 && closes > 0 {
			return "", false
		}
		depth += closes
		if opens > 0 {
			if depth -= opens; depth < 0 {
				depth = 0 // an enclosing block opens here
			}
			continue
		}
		if depth > 0 {
			continue
		}
		m := decl103.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		for _, part := range strings.Split(m[2], ",") {
			decl := strings.TrimSpace(part)
			if eq := strings.IndexByte(decl, '='); eq >= 0 {
				decl = strings.TrimSpace(decl[:eq])
			}
			if decl == name {
				found = normType(m[1])
				n++
			} else if bare := ptrOrArray.FindStringSubmatch(decl); bare != nil && bare[1] == name {
				return "", false // a pointer or array of that name
			}
		}
	}
	if n != 1 || found == "t_bool" {
		return "", false
	}
	return found, true
}

// fits reports whether the literal's value is representable in an unsigned
// type of the given width.
func fits(lit string, bits int) bool {
	v := new(big.Int)
	if _, ok := v.SetString(lit, 0); !ok || v.Sign() < 0 {
		return false
	}
	return v.BitLen() <= bits
}
