package diag

import (
	"fmt"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

type ruleTranslation struct {
	RuleID string
	Desc   string
	Hint   string
}

// cppcheckLegacyInputs holds Cppcheck legacy input IDs (the addon still
// numbers by 2012), re-keyed to their MISRA C:2025 number (CP 2.8). Values
// are Tartarus's own descriptions and hints; output IDs are T-MISRA-<2025>.
// Only this file (and its test) may spell the addon's 2012 prefix.
var cppcheckLegacyInputs = map[string]ruleTranslation{
	"2.1":   {"T-MISRA-2.1", "Unreachable code detected.", "Remove dead code paths that cannot execute."},
	"2.2":   {"T-MISRA-2.2", "Dead/redundant store or no-op code detected.", "Remove redundant operations whose values are never observed."},
	"2.3":   {"T-MISRA-2.3", "Unused typedef declaration in slice.", "Remove unused typedefs or reference them in the interface."},
	"2.4":   {"T-MISRA-2.4", "Unused struct/union/enum tag declaration.", "Remove unused tag declarations."},
	"2.5":   {"T-MISRA-2.5", "Unused object-like macro definition.", "Remove unused macros from slice headers/sources."},
	"2.7":   {"T-MISRA-2.7", "Unused function parameter.", "Use all parameters or remove unused parameters from the signature."},
	"5.1":   {"T-MISRA-5.1", "External identifiers are not distinct within C89 significance limits.", "Ensure public/external identifier names differ in the first 31 characters (and 6 for strict linkers if feasible)."},
	"5.2":   {"T-MISRA-5.2", "Distinct identifiers collide within scope significance limits.", "Rename identifiers so each name is unambiguous within scope."},
	"5.3":   {"T-MISRA-5.3", "Inner-scope identifier shadows an outer-scope identifier.", "Rename the inner variable to avoid variable shadowing."},
	"5.4":   {"T-MISRA-5.4", "Macro identifiers collide within significance limits.", "Use distinct prefixes for macro names."},
	"5.5":   {"T-MISRA-5.5", "Identifier reuses the name of a defined macro.", "Choose distinct names for macros and C identifiers."},
	"5.6":   {"T-MISRA-5.6", "Typedef name is not globally unique across translation units.", "Keep typedef names unique across the slice."},
	"5.7":   {"T-MISRA-5.7", "Tag name is reused across structs/unions/enums.", "Use unique tag names such as struct foo_s."},
	"5.8":   {"T-MISRA-5.8", "External linkage identifier is reused by an internal entity.", "Give internal symbols distinct names from external API symbols."},
	"5.9":   {"T-MISRA-5.9", "Internal linkage identifier name is reused across translation units.", "Give static symbols distinct names."},
	"6.1":   {"T-MISRA-6.1", "Bit-field uses a non-unsigned / non-standard base type.", "Use unsigned int / unsigned bit-fields or explicit bit masks."},
	"6.2":   {"T-MISRA-6.2", "Single-bit signed bit-field lacks a value representation for +1.", "Use unsigned int for single-bit bit-fields."},
	"7.1":   {"T-MISRA-7.1", "Octal integer constant detected (error-prone leading zero).", "Use decimal or hexadecimal literals instead of octal."},
	"7.2":   {"T-MISRA-7.2", "Unsigned integer constant lacks explicit U suffix.", "Append 'U' to unsigned integer literals."},
	"7.3":   {"T-MISRA-7.3", "Lowercase 'l' suffix used on integer constant (easily confused with '1').", "Use uppercase 'L' or 'UL' suffixes."},
	"7.4":   {"T-MISRA-7.4", "String literal assigned to non-const char pointer.", "Qualify string literal targets as 'const char *'."},
	"8.2":   {"T-MISRA-8.2", "Function declaration/definition lacks explicit parameter types or prototype.", "Specify full prototypes including '(void)' for zero-arg functions."},
	"8.3":   {"T-MISRA-8.3", "Function declaration parameter names/types mismatch its definition.", "Keep header declarations and source definitions identical."},
	"8.4":   {"T-MISRA-8.4", "External function/object definition lacks a prior visible declaration.", "Declare public functions/objects in the slice header included by the .c file."},
	"8.5":   {"T-MISRA-8.5", "External declaration repeated in multiple locations.", "Place external declarations once in a shared header."},
	"8.7":   {"T-MISRA-8.7", "External-linkage symbol is only referenced in one translation unit.", "Mark internal helpers 'static' if they are not part of the header API."},
	"8.8":   {"T-MISRA-8.8", "Internal linkage symbol lacks 'static' on all redeclarations.", "Include 'static' consistently on both declaration and definition."},
	"8.9":   {"T-MISRA-8.9", "File-scope variable is used inside a single function only.", "Move single-function constants/state into function scope or explicit params."},
	"8.11":  {"T-MISRA-8.11", "External array declaration omits explicit array size.", "Specify an explicit array bound in external array declarations."},
	"8.12":  {"T-MISRA-8.12", "Enum contains implicit duplicate enumerator values.", "Make enum values distinct or explicit."},
	"8.13":  {"T-MISRA-8.13", "Pointer parameter or variable is never written through and can be const.", "Add 'const' to read-only pointer parameters."},
	"9.1":   {"T-MISRA-9.1", "Automatic variable may be read before initialization.", "Initialize local variables deterministically before reading them."},
	"9.2":   {"T-MISRA-9.2", "Aggregate initializer braces do not match nested structure.", "Fully brace nested array/struct initializers."},
	"9.3":   {"T-MISRA-9.3", "Array is partially initialized without explicit zero-tail intent.", "Initialize arrays cleanly or use '{0}'."},
	"10.1":  {"T-MISRA-10.1", "Operator applied to inappropriate essential type (e.g., signed bitwise or mixed bool).", "Keep bitwise operations on unsigned types and boolean conditions pure."},
	"10.3":  {"T-MISRA-10.3", "Implicit narrowing or signedness-changing assignment conversion.", "Use an explicit cast after verifying value range (e.g., use (t_u32)0U rather than 0UL when assigning to t_u32)."},
	"10.4":  {"T-MISRA-10.4", "Binary arithmetic/comparison mixes mismatched essential types (signed vs unsigned).", "Align operand types explicitly before arithmetic or comparison."},
	"10.6":  {"T-MISRA-10.6", "Composite expression assigned to a wider essential type before widening.", "Cast operands to the wider type before computing the expression."},
	"10.7":  {"T-MISRA-10.7", "Composite expression combined with wider operand without explicit cast.", "Cast narrower subexpressions explicitly to avoid overflow before promotion."},
	"10.8":  {"T-MISRA-10.8", "Composite expression cast to a wider/different essential type category.", "Compute composite t_u32 expressions in a typed local before casting to t_i32 or a wider type."},
	"11.3":  {"T-MISRA-11.3", "Cast between pointers to incompatible object types.", "Avoid pointer punning; read/copy bytes cleanly or use typed structs."},
	"11.4":  {"T-MISRA-11.4", "Conversion between pointer type and integer type.", "Keep pointer values and integer arithmetic strictly separated."},
	"11.5":  {"T-MISRA-11.5", "Conversion from void* to typed object pointer requires caution.", "Validate alignment and contract boundary when converting void*."},
	"11.6":  {"T-MISRA-11.6", "Conversion between void* and arithmetic integer type.", "Do not convert integers to/from void*."},
	"11.8":  {"T-MISRA-11.8", "Cast strips const or volatile qualification from pointed type.", "Preserve const/volatile qualifiers across pointer conversions."},
	"11.9":  {"T-MISRA-11.9", "Null pointer expressed as raw 0 instead of NULL.", "Use standard NULL macro for null pointer constants."},
	"12.1":  {"T-MISRA-12.1", "Expression relies on subtle operator precedence.", "Parenthesize subexpressions explicitly for clarity."},
	"12.2":  {"T-MISRA-12.2", "Shift count negative or >= width of promoted left operand.", "Ensure shift counts stay in [0, bitwidth - 1] on unsigned types."},
	"12.3":  {"T-MISRA-12.3", "Comma operator used in expression.", "Split comma-separated expressions into sequential statements."},
	"12.4":  {"T-MISRA-12.4", "Unsigned constant expression wraps around.", "Avoid compile-time unsigned integer wraparound."},
	"13.3":  {"T-MISRA-13.3", "Increment/decrement expression contains additional side effects.", "Keep ++/-- on its own standalone statement."},
	"13.4":  {"T-MISRA-13.4", "Value of an assignment expression is used inside another expression.", "Perform assignment in its own statement before testing the result."},
	"13.5":  {"T-MISRA-13.5", "Right-hand operand of && or || has side effects (short-circuit hazard).", "Evaluate side-effecting calls before logical && / || conditions."},
	"13.6":  {"T-MISRA-13.6", "Operand of sizeof has potential side effects.", "Do not place side-effecting expressions inside sizeof(...)."},
	"14.2":  {"T-MISRA-14.2", "For-loop control variable modified ambiguously or not monotonically.", "Keep loop counter initialization, bound check, and step clean."},
	"14.3":  {"T-MISRA-14.3", "Controlling boolean expression is invariant (always true or always false).", "Remove dead branches or fix the condition logic."},
	"14.4":  {"T-MISRA-14.4", "Control condition does not use an explicit relational/boolean comparison.", "Write explicit comparisons such as 'x != 0' or 'ptr != NULL'."},
	"15.2":  {"T-MISRA-15.2", "Backward goto jump detected.", "Use bounded structured loops instead of backward jumps."},
	"15.3":  {"T-MISRA-15.3", "Goto jumps into a nested block.", "Keep teardown labels at outer/top-level function scope."},
	"15.4":  {"T-MISRA-15.4", "Loop contains multiple break or goto exits.", "Fold exit predicates directly into the loop condition or status variable instead of multiple break statements."},
	"15.6":  {"T-MISRA-15.6", "Body of if/else/for/while is not enclosed in braces.", "Always wrap branch and loop bodies in { } braces."},
	"15.7":  {"T-MISRA-15.7", "if / else-if chain lacks a final terminating else branch.", "Add a trailing else branch to handle unexpected cases explicitly."},
	"16.1":  {"T-MISRA-16.1", "Switch statement structure violates well-formed switch constraints.", "Keep switch bodies cleanly structured with braces and breaks."},
	"16.2":  {"T-MISRA-16.2", "Switch label nested inside an inner block.", "Place case/default labels directly at top level of the switch body."},
	"16.3":  {"T-MISRA-16.3", "Switch clause falls through without break or return.", "Terminate every switch clause explicitly with break or return."},
	"16.4":  {"T-MISRA-16.4", "Switch statement lacks a default clause.", "Add a default clause with defensive assertion or error return."},
	"16.5":  {"T-MISRA-16.5", "Switch default clause is not placed first or last.", "Place default as the final clause in the switch."},
	"16.6":  {"T-MISRA-16.6", "Switch statement has fewer than two switch clauses.", "Use an if/else statement instead of a trivial switch."},
	"16.7":  {"T-MISRA-16.7", "Switch controlling expression has boolean type.", "Use an if/else statement for boolean conditions."},
	"17.2":  {"T-MISRA-17.2", "Direct or indirect recursion detected.", "Use bounded iterative loops instead of recursion."},
	"17.5":  {"T-MISRA-17.5", "Array argument passed is smaller than parameter's stated array size.", "Verify buffer capacities match declared array bounds."},
	"17.7":  {"T-MISRA-17.7", "Return value of non-void function discarded.", "Check return codes or explicitly cast intentional ignores to (void)."},
	"17.8":  {"T-MISRA-17.8", "Function parameter variable modified directly inside body.", "Use a distinct local variable rather than mutating parameters."},
	"18.4":  {"T-MISRA-18.4", "Pointer arithmetic (+, -, +=, -=) used instead of array indexing.", "Prefer bounded array indexing 'buf[idx]' over pointer arithmetic."},
	"18.5":  {"T-MISRA-18.5", "Excessive pointer indirection depth (> 2 levels).", "Keep pointer indirection at most 2 levels deep."},
	"20.4":  {"T-MISRA-20.4", "Macro name collides with a C keyword.", "Never define macros matching C keywords."},
	"20.5":  {"T-MISRA-20.5", "Use of #undef is forbidden.", "Remove #undef directives."},
	"20.7":  {"T-MISRA-20.7", "Macro expansion parameter not enclosed in parentheses.", "Prefer functions; where constant macros exist, parenthesize expressions."},
	"20.10": {"T-MISRA-20.10", "Preprocessor # / ## operators used.", "Avoid stringification and token-pasting in slice code."},
	"21.3":  {"T-MISRA-21.3", "Dynamic heap allocation (<stdlib.h> malloc/free) used.", replacementHintForRule("T-L1-NO-MALLOC", "Pass caller-owned bounded buffers (no_alloc) or use static/paged core/ replacements: ", ".")},
	"21.4":  {"T-MISRA-21.4", "<setjmp.h> / non-local jumps used.", "Use structured error return codes instead of setjmp/longjmp."},
	"21.5":  {"T-MISRA-21.5", "<signal.h> signal handling used.", replacementHintForRule("T-L1-NO-SIGNAL", "Avoid asynchronous signal handlers; use ", " and poll with t_os_flag_take.")},
	"21.6":  {"T-MISRA-21.6", "Standard I/O (<stdio.h>) stream call inside production slice.", replacementHintForRule("T-MISRA-21.6", "Keep pure cores I/O-free; in kind: executable slices use ", " (also t_host_write_file, t_host_out, t_host_err).")},
	"21.7":  {"T-MISRA-21.7", "Unsafe string-to-number conversion (atoi/atol/atof) used.", replacementHintForBanned("Use checked core/t_str parsers: ", " (also t_str_parse_u32, t_str_parse_u64).", "atoi", "atol")},
	"21.8":  {"T-MISRA-21.8", "Unchecked process control or environment call (abort/exit/getenv/system) used.", replacementHintForRule("T-MISRA-21.8", "Route fatal invariants through t_assert or return status codes from main: ", ".")},
	"21.9":  {"T-MISRA-21.9", "Standard library bsearch or qsort used.", replacementHintForRule("T-MISRA-21.9", "Use bounded, deterministic core/t_sort replacements: ", ".")},
	"21.10": {"T-MISRA-21.10", "Standard library time and date (<time.h>) facility used.", replacementHintForRule("T-MISRA-21.10", "Use core/t_os clocks instead of <time.h>: ", " (also t_os_clock_real, t_os_sleep).")},
}

// cppcheckLegacyPrefix is how the Cppcheck MISRA addon spells its IDs. It is
// an input format only: Tartarus never labels anything with it.
const cppcheckLegacyPrefix = "misra-c2012-"

// legacyRenumbered maps addon numbers that MISRA C:2025 moved.
var legacyRenumbered = map[string]string{
	"1.2":  "Dir 1.2",
	"11.7": "11.4",
	"17.6": "17.5",
	"21.1": "20.15",
	"21.2": "5.10",
}

// legacyNotC90 lists addon numbers whose 2025 guideline does not apply to
// C90; findings for them are dropped.
var legacyNotC90 = map[string]bool{"9.4": true, "18.8": true}

// isCppcheckMisraID reports whether raw is a Cppcheck MISRA addon ID.
func isCppcheckMisraID(raw string) bool {
	return strings.HasPrefix(raw, cppcheckLegacyPrefix)
}

// legacyToC2025 converts a Cppcheck MISRA addon ID ("misra-c2012-11.7") or a
// bare addon number ("11.7") to its MISRA C:2025 number ("11.4", "Dir 1.2").
// applicable is false for non-MISRA input and for guidelines that do not
// apply to C90, which Tartarus drops.
func legacyToC2025(raw string) (id string, applicable bool) {
	n := strings.TrimPrefix(raw, cppcheckLegacyPrefix)
	if !isBareNumber(n) {
		return "", false
	}
	if legacyNotC90[n] {
		return "", false
	}
	if to, ok := legacyRenumbered[n]; ok {
		return to, true
	}
	return n, true
}

// isBareNumber reports whether s looks like "X.Y".
func isBareNumber(s string) bool {
	dot := strings.IndexByte(s, '.')
	if dot <= 0 || dot == len(s)-1 {
		return false
	}
	for i, c := range s {
		if i != dot && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// isCppcheckMisraNumber reports whether raw is the addon ID for the given
// MISRA C:2025 number.
func isCppcheckMisraNumber(raw, c2025 string) bool {
	id, ok := legacyToC2025(raw)
	return ok && isCppcheckMisraID(raw) && id == c2025
}

// misraOutputID is the Tartarus rule ID for a MISRA C:2025 number:
// "T-MISRA-11.4", or "T-MISRA-DIR-1.2" for a directive.
func misraOutputID(c2025 string) string {
	if strings.HasPrefix(c2025, "Dir ") {
		return "T-MISRA-DIR-" + strings.TrimPrefix(c2025, "Dir ")
	}
	return "T-MISRA-" + c2025
}

// IsMisraNotApplicable reports an addon finding whose MISRA C:2025 guideline
// does not apply to C90 (addon 9.4, 18.8). Tartarus slices are C90, so such
// findings are dropped: they are not suppressions of a C90 guideline.
func IsMisraNotApplicable(rawID string) bool {
	if !isCppcheckMisraID(rawID) {
		return false
	}
	_, applicable := legacyToC2025(rawID)
	return !applicable
}

// misraTier0 returns the Tier 0 resolution of a MISRA C:2025 number
// ("15.5", "Dir 1.2") from the GRP (docs/misra/grp.json, CP 2.9).
func misraTier0(c2025 string) (misra.Resolved, bool) {
	res, err := misra.Tier0()
	if err != nil {
		return misra.Resolved{}, false
	}
	id := c2025
	if !strings.HasPrefix(id, "Dir ") {
		id = "Rule " + id
	}
	r, ok := res[id]
	return r, ok
}

// IsSuppressedMisraID reports whether an addon finding is silenced. CP 2.11:
// derived from the GRP only; true exactly when the guideline's Tier 0
// category is Disapplied (15.5, 19.2, 8.7). There is no other list. A
// Disapplied guideline with a scope (8.7: header exports only) is silenced
// only inside that scope; see MisraDisappliedScope.
func IsSuppressedMisraID(rawID string) bool {
	if !isCppcheckMisraID(rawID) {
		return false
	}
	id, applicable := legacyToC2025(rawID)
	if !applicable {
		return false
	}
	r, ok := misraTier0(id)
	return ok && r.Tier0 == misra.CatDisapplied
}

// MisraDisappliedScope is the GRP scope of a silenced addon finding: "" when
// the whole guideline is Disapplied, else the scope text (8.7).
func MisraDisappliedScope(rawID string) string {
	id, applicable := legacyToC2025(rawID)
	if !applicable {
		return ""
	}
	r, ok := misraTier0(id)
	if !ok || r.Tier0 != misra.CatDisapplied {
		return ""
	}
	return r.Scope
}

var cppcheckStyleHints = map[string]string{
	"variableScope":           "Move the local variable declaration into the narrowest inner { } block where it is used.",
	"redundantAssignment":     "Remove the redundant dead write or avoid rolling back state before an error is known.",
	"knownConditionTrueFalse": "Simplify the always-true/always-false condition or validate inputs via an out-parameter.",
	"unreadVariable":          "Remove the unread variable or consume its value in a test/assertion.",
}

// TranslateCppcheckID maps a Cppcheck ID to a Tartarus rule ID, description
// and hint without redistributing copyrighted prose. MISRA addon IDs are
// renumbered to MISRA C:2025 (CP 2.8).
func TranslateCppcheckID(rawID, rawMsg string) (ruleID, desc, hint string) {
	if isCppcheckMisraID(rawID) {
		id, ok := legacyToC2025(rawID)
		if !ok {
			// Dropped upstream (IsSuppressedMisraID); never echo the addon ID.
			n := strings.TrimPrefix(rawID, cppcheckLegacyPrefix)
			return "T-MISRA-" + n, "Finding for a guideline that does not apply to C90.", ""
		}
		{
			if tr, ok := cppcheckLegacyInputs[id]; ok {
				return tr.RuleID, tr.Desc, tr.Hint
			}
			return misraOutputID(id),
				fmt.Sprintf("Strict C safety rule violation (MISRA C:2025 %s).", id),
				"Review C89 portability, types, and control flow at this location."
		}
	}
	cleanMsg := strings.TrimSpace(rawMsg)
	if cleanMsg == "" {
		cleanMsg = fmt.Sprintf("Static analysis finding (%s).", rawID)
	}
	return "T-CPPCHECK-" + rawID, cleanMsg, cppcheckStyleHints[rawID]
}

// MisraGuideline turns an output rule ID into its MISRA C:2025 guideline:
// T-MISRA-21.6 is "Rule 21.6", T-MISRA-DIR-4.12 is "Dir 4.12" (CP 2.12).
func MisraGuideline(ruleID string) (string, bool) {
	if n := strings.TrimPrefix(ruleID, "T-MISRA-DIR-"); n != ruleID {
		return "Dir " + n, true
	}
	if n := strings.TrimPrefix(ruleID, "T-MISRA-"); n != ruleID {
		return "Rule " + n, true
	}
	return "", false
}
