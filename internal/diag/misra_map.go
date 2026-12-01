package diag

import (
	"fmt"
	"strings"
)

type ruleTranslation struct {
	RuleID string
	Desc   string
	Hint   string
}

// Original non-copyrighted technical descriptions and remediation hints for
// MISRA C rule classes detected by Cppcheck.
var misraTranslations = map[string]ruleTranslation{
	"c2012-2.1":   {"T-MISRA-2.1", "Unreachable code detected.", "Remove dead code paths that cannot execute."},
	"c2012-2.2":   {"T-MISRA-2.2", "Dead/redundant store or no-op code detected.", "Remove redundant operations whose values are never observed."},
	"c2012-2.3":   {"T-MISRA-2.3", "Unused typedef declaration in slice.", "Remove unused typedefs or reference them in the interface."},
	"c2012-2.4":   {"T-MISRA-2.4", "Unused struct/union/enum tag declaration.", "Remove unused tag declarations."},
	"c2012-2.5":   {"T-MISRA-2.5", "Unused object-like macro definition.", "Remove unused macros from slice headers/sources."},
	"c2012-2.7":   {"T-MISRA-2.7", "Unused function parameter.", "Use all parameters or remove unused parameters from the signature."},
	"c2012-5.1":   {"T-MISRA-5.1", "External identifiers are not distinct within C89 significance limits.", "Ensure public/external identifier names differ in the first 31 characters (and 6 for strict linkers if feasible)."},
	"c2012-5.2":   {"T-MISRA-5.2", "Distinct identifiers collide within scope significance limits.", "Rename identifiers so each name is unambiguous within scope."},
	"c2012-5.3":   {"T-MISRA-5.3", "Inner-scope identifier shadows an outer-scope identifier.", "Rename the inner variable to avoid variable shadowing."},
	"c2012-5.4":   {"T-MISRA-5.4", "Macro identifiers collide within significance limits.", "Use distinct prefixes for macro names."},
	"c2012-5.5":   {"T-MISRA-5.5", "Identifier reuses the name of a defined macro.", "Choose distinct names for macros and C identifiers."},
	"c2012-5.6":   {"T-MISRA-5.6", "Typedef name is not globally unique across translation units.", "Keep typedef names unique across the slice."},
	"c2012-5.7":   {"T-MISRA-5.7", "Tag name is reused across structs/unions/enums.", "Use unique tag names such as struct foo_s."},
	"c2012-5.8":   {"T-MISRA-5.8", "External linkage identifier is reused by an internal entity.", "Give internal symbols distinct names from external API symbols."},
	"c2012-5.9":   {"T-MISRA-5.9", "Internal linkage identifier name is reused across translation units.", "Give static symbols distinct names."},
	"c2012-6.1":   {"T-MISRA-6.1", "Bit-field uses a non-unsigned / non-standard base type.", "Use unsigned int / unsigned bit-fields or explicit bit masks."},
	"c2012-6.2":   {"T-MISRA-6.2", "Single-bit signed bit-field lacks a value representation for +1.", "Use unsigned int for single-bit bit-fields."},
	"c2012-7.1":   {"T-MISRA-7.1", "Octal integer constant detected (error-prone leading zero).", "Use decimal or hexadecimal literals instead of octal."},
	"c2012-7.2":   {"T-MISRA-7.2", "Unsigned integer constant lacks explicit U suffix.", "Append 'U' to unsigned integer literals."},
	"c2012-7.3":   {"T-MISRA-7.3", "Lowercase 'l' suffix used on integer constant (easily confused with '1').", "Use uppercase 'L' or 'UL' suffixes."},
	"c2012-7.4":   {"T-MISRA-7.4", "String literal assigned to non-const char pointer.", "Qualify string literal targets as 'const char *'."},
	"c2012-8.2":   {"T-MISRA-8.2", "Function declaration/definition lacks explicit parameter types or prototype.", "Specify full prototypes including '(void)' for zero-arg functions."},
	"c2012-8.3":   {"T-MISRA-8.3", "Function declaration parameter names/types mismatch its definition.", "Keep header declarations and source definitions identical."},
	"c2012-8.4":   {"T-MISRA-8.4", "External function/object definition lacks a prior visible declaration.", "Declare public functions/objects in the slice header included by the .c file."},
	"c2012-8.5":   {"T-MISRA-8.5", "External declaration repeated in multiple locations.", "Place external declarations once in a shared header."},
	"c2012-8.7":   {"T-MISRA-8.7", "External-linkage symbol is only referenced in one translation unit.", "Mark internal helpers 'static' if they are not part of the header API."},
	"c2012-8.8":   {"T-MISRA-8.8", "Internal linkage symbol lacks 'static' on all redeclarations.", "Include 'static' consistently on both declaration and definition."},
	"c2012-8.9":   {"T-MISRA-8.9", "File-scope variable is used inside a single function only.", "Move single-function constants/state into function scope or explicit params."},
	"c2012-8.11":  {"T-MISRA-8.11", "External array declaration omits explicit array size.", "Specify an explicit array bound in external array declarations."},
	"c2012-8.12":  {"T-MISRA-8.12", "Enum contains implicit duplicate enumerator values.", "Make enum values distinct or explicit."},
	"c2012-8.13":  {"T-MISRA-8.13", "Pointer parameter or variable is never written through and can be const.", "Add 'const' to read-only pointer parameters."},
	"c2012-9.1":   {"T-MISRA-9.1", "Automatic variable may be read before initialization.", "Initialize local variables deterministically before reading them."},
	"c2012-9.2":   {"T-MISRA-9.2", "Aggregate initializer braces do not match nested structure.", "Fully brace nested array/struct initializers."},
	"c2012-9.3":   {"T-MISRA-9.3", "Array is partially initialized without explicit zero-tail intent.", "Initialize arrays cleanly or use '{0}'."},
	"c2012-9.4":   {"T-MISRA-9.4", "Aggregate initializer initializes an element multiple times.", "Initialize each field/element at most once."},
	"c2012-10.1":  {"T-MISRA-10.1", "Operator applied to inappropriate essential type (e.g., signed bitwise or mixed bool).", "Keep bitwise operations on unsigned types and boolean conditions pure."},
	"c2012-10.3":  {"T-MISRA-10.3", "Implicit narrowing or signedness-changing assignment conversion.", "Use an explicit cast after verifying value range (e.g., use (t_u32)0U rather than 0UL when assigning to t_u32)."},
	"c2012-10.4":  {"T-MISRA-10.4", "Binary arithmetic/comparison mixes mismatched essential types (signed vs unsigned).", "Align operand types explicitly before arithmetic or comparison."},
	"c2012-10.6":  {"T-MISRA-10.6", "Composite expression assigned to a wider essential type before widening.", "Cast operands to the wider type before computing the expression."},
	"c2012-10.7":  {"T-MISRA-10.7", "Composite expression combined with wider operand without explicit cast.", "Cast narrower subexpressions explicitly to avoid overflow before promotion."},
	"c2012-10.8":  {"T-MISRA-10.8", "Composite expression cast to a wider/different essential type category.", "Compute composite t_u32 expressions in a typed local before casting to t_i32 or a wider type."},
	"c2012-11.3":  {"T-MISRA-11.3", "Cast between pointers to incompatible object types.", "Avoid pointer punning; read/copy bytes cleanly or use typed structs."},
	"c2012-11.4":  {"T-MISRA-11.4", "Conversion between pointer type and integer type.", "Keep pointer values and integer arithmetic strictly separated."},
	"c2012-11.5":  {"T-MISRA-11.5", "Conversion from void* to typed object pointer requires caution.", "Validate alignment and contract boundary when converting void*."},
	"c2012-11.6":  {"T-MISRA-11.6", "Conversion between void* and arithmetic integer type.", "Do not convert integers to/from void*."},
	"c2012-11.8":  {"T-MISRA-11.8", "Cast strips const or volatile qualification from pointed type.", "Preserve const/volatile qualifiers across pointer conversions."},
	"c2012-11.9":  {"T-MISRA-11.9", "Null pointer expressed as raw 0 instead of NULL.", "Use standard NULL macro for null pointer constants."},
	"c2012-12.1":  {"T-MISRA-12.1", "Expression relies on subtle operator precedence.", "Parenthesize subexpressions explicitly for clarity."},
	"c2012-12.2":  {"T-MISRA-12.2", "Shift count negative or >= width of promoted left operand.", "Ensure shift counts stay in [0, bitwidth - 1] on unsigned types."},
	"c2012-12.3":  {"T-MISRA-12.3", "Comma operator used in expression.", "Split comma-separated expressions into sequential statements."},
	"c2012-12.4":  {"T-MISRA-12.4", "Unsigned constant expression wraps around.", "Avoid compile-time unsigned integer wraparound."},
	"c2012-13.3":  {"T-MISRA-13.3", "Increment/decrement expression contains additional side effects.", "Keep ++/-- on its own standalone statement."},
	"c2012-13.4":  {"T-MISRA-13.4", "Value of an assignment expression is used inside another expression.", "Perform assignment in its own statement before testing the result."},
	"c2012-13.5":  {"T-MISRA-13.5", "Right-hand operand of && or || has side effects (short-circuit hazard).", "Evaluate side-effecting calls before logical && / || conditions."},
	"c2012-13.6":  {"T-MISRA-13.6", "Operand of sizeof has potential side effects.", "Do not place side-effecting expressions inside sizeof(...)."},
	"c2012-14.2":  {"T-MISRA-14.2", "For-loop control variable modified ambiguously or not monotonically.", "Keep loop counter initialization, bound check, and step clean."},
	"c2012-14.3":  {"T-MISRA-14.3", "Controlling boolean expression is invariant (always true or always false).", "Remove dead branches or fix the condition logic."},
	"c2012-14.4":  {"T-MISRA-14.4", "Control condition does not use an explicit relational/boolean comparison.", "Write explicit comparisons such as 'x != 0' or 'ptr != NULL'."},
	"c2012-15.2":  {"T-MISRA-15.2", "Backward goto jump detected.", "Use bounded structured loops instead of backward jumps."},
	"c2012-15.3":  {"T-MISRA-15.3", "Goto jumps into a nested block.", "Keep teardown labels at outer/top-level function scope."},
	"c2012-15.4":  {"T-MISRA-15.4", "Loop contains multiple break or goto exits.", "Fold exit predicates directly into the loop condition or status variable instead of multiple break statements."},
	"c2012-15.6":  {"T-MISRA-15.6", "Body of if/else/for/while is not enclosed in braces.", "Always wrap branch and loop bodies in { } braces."},
	"c2012-15.7":  {"T-MISRA-15.7", "if / else-if chain lacks a final terminating else branch.", "Add a trailing else branch to handle unexpected cases explicitly."},
	"c2012-16.1":  {"T-MISRA-16.1", "Switch statement structure violates well-formed switch constraints.", "Keep switch bodies cleanly structured with braces and breaks."},
	"c2012-16.2":  {"T-MISRA-16.2", "Switch label nested inside an inner block.", "Place case/default labels directly at top level of the switch body."},
	"c2012-16.3":  {"T-MISRA-16.3", "Switch clause falls through without break or return.", "Terminate every switch clause explicitly with break or return."},
	"c2012-16.4":  {"T-MISRA-16.4", "Switch statement lacks a default clause.", "Add a default clause with defensive assertion or error return."},
	"c2012-16.5":  {"T-MISRA-16.5", "Switch default clause is not placed first or last.", "Place default as the final clause in the switch."},
	"c2012-16.6":  {"T-MISRA-16.6", "Switch statement has fewer than two switch clauses.", "Use an if/else statement instead of a trivial switch."},
	"c2012-16.7":  {"T-MISRA-16.7", "Switch controlling expression has boolean type.", "Use an if/else statement for boolean conditions."},
	"c2012-17.2":  {"T-MISRA-17.2", "Direct or indirect recursion detected.", "Use bounded iterative loops instead of recursion."},
	"c2012-17.5":  {"T-MISRA-17.5", "Array argument passed is smaller than parameter's stated array size.", "Verify buffer capacities match declared array bounds."},
	"c2012-17.7":  {"T-MISRA-17.7", "Return value of non-void function discarded.", "Check return codes or explicitly cast intentional ignores to (void)."},
	"c2012-17.8":  {"T-MISRA-17.8", "Function parameter variable modified directly inside body.", "Use a distinct local variable rather than mutating parameters."},
	"c2012-18.4":  {"T-MISRA-18.4", "Pointer arithmetic (+, -, +=, -=) used instead of array indexing.", "Prefer bounded array indexing 'buf[idx]' over pointer arithmetic."},
	"c2012-18.5":  {"T-MISRA-18.5", "Excessive pointer indirection depth (> 2 levels).", "Keep pointer indirection at most 2 levels deep."},
	"c2012-18.8":  {"T-MISRA-18.8", "Variable-length array (VLA) used.", "Use fixed compile-time array bounds (C89 compliant)."},
	"c2012-20.4":  {"T-MISRA-20.4", "Macro name collides with a C keyword.", "Never define macros matching C keywords."},
	"c2012-20.5":  {"T-MISRA-20.5", "Use of #undef is forbidden.", "Remove #undef directives."},
	"c2012-20.7":  {"T-MISRA-20.7", "Macro expansion parameter not enclosed in parentheses.", "Prefer functions; where constant macros exist, parenthesize expressions."},
	"c2012-20.10": {"T-MISRA-20.10", "Preprocessor # / ## operators used.", "Avoid stringification and token-pasting in slice code."},
	"c2012-21.3":  {"T-MISRA-21.3", "Dynamic heap allocation (<stdlib.h> malloc/free) used.", "Pass explicit caller-owned buffers in no_alloc mode."},
	"c2012-21.4":  {"T-MISRA-21.4", "<setjmp.h> / non-local jumps used.", "Use structured error return codes instead of setjmp/longjmp."},
	"c2012-21.5":  {"T-MISRA-21.5", "<signal.h> signal handling used.", "Avoid asynchronous signal handlers."},
	"c2012-21.6":  {"T-MISRA-21.6", "Standard I/O (<stdio.h>) stream call inside production slice.", "Separate pure computation from hosted I/O boundaries."},
	"c2012-21.7":  {"T-MISRA-21.7", "Unsafe string-to-number conversion (atoi/atol/atof) used.", "Use strtol/strtoul with explicit errno and endptr validation."},
	"c2012-21.8":  {"T-MISRA-21.8", "Unchecked process control call (abort/exit/system) used.", "Route fatal invariants through T_ASSERT or return explicit error codes."},
}

// IsSuppressedMisraID returns true for rules intentionally overridden by Tartarus policy.
func IsSuppressedMisraID(rawID string) bool {
	norm := strings.TrimPrefix(rawID, "misra-")
	// 15.5 (single exit) is disapplied per MISRA 2025 + Zig early-return guard clauses.
	// 15.1 (all goto banned) is replaced by T-L1-GOTO-POLICY (permits forward-only goto cleanup;).
	// 8.7 (symbol used in only one TU) is an advisory whole-program rule that false-positives on
	//     exported library slice APIs; non-static internal helpers remain blocked by -Wmissing-prototypes.
	// 1.1/1.2 compiler conformance diagnostics are handled directly by strict GCC/Clang gates.
	return norm == "c2012-15.5" || norm == "c2012-15.1" ||
		norm == "c2012-8.7" || norm == "c2012-1.1" || norm == "c2012-1.2"
}

var cppcheckStyleHints = map[string]string{
	"variableScope":           "Move the local variable declaration into the narrowest inner { } block where it is used.",
	"redundantAssignment":     "Remove the redundant dead write or avoid rolling back state before an error is known.",
	"knownConditionTrueFalse": "Simplify the always-true/always-false condition or validate inputs via an out-parameter.",
	"unreadVariable":          "Remove the unread variable or consume its value in a test/assertion.",
}

// TranslateCppcheckID maps a Cppcheck ID (including misra-c2012-*) to an original
// Tartarus rule ID, description, and hint without redistributing copyrighted prose.
func TranslateCppcheckID(rawID, rawMsg string) (ruleID, desc, hint string) {
	norm := strings.TrimPrefix(rawID, "misra-")
	if tr, ok := misraTranslations[norm]; ok {
		return tr.RuleID, tr.Desc, tr.Hint
	}
	if strings.HasPrefix(norm, "c2012-") {
		suffix := strings.TrimPrefix(norm, "c2012-")
		return "T-MISRA-" + suffix,
			fmt.Sprintf("Strict C safety rule violation (%s).", suffix),
			"Review C89 portability, types, and control flow at this location."
	}
	cleanMsg := strings.TrimSpace(rawMsg)
	if cleanMsg == "" {
		cleanMsg = fmt.Sprintf("Static analysis finding (%s).", rawID)
	}
	return "T-CPPCHECK-" + rawID, cleanMsg, cppcheckStyleHints[rawID]
}
