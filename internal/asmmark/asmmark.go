// Package asmmark holds the landing mark of generated x86_64 assembly
// (CP 9.14, Andrew 2026-12-23). A processor that checks indirect branches
// stops a program that enters a function through a pointer when the function
// does not begin with the mark; the property note tells the linker that every
// entry of the file has it. internal/atomgen, internal/osgen and
// internal/ctxgen write both; L4-asm-check looks at the instruction itself.
package asmmark

import "strings"

// Arch is the one arch token whose assembly carries the mark: SPARC and DOS
// have none, and on i386 it is no known instruction on a 486.
const Arch = "x86_64"

// Insn is the mark, the first instruction of every global function.
const Insn = "endbr64"

// Note is the end of a marked file: GNU_PROPERTY_X86_FEATURE_1_AND with IBT
// alone. The shadow stack bit is not ours to claim: a stack switch breaks it.
var Note = []string{
	`.section .note.gnu.property,"a"`,
	`.balign 8`,
	`.long 4, 16, 5`,
	`.asciz "GNU"`,
	`.long 0xc0000002, 4, 1, 0`,
}

// Enter is what stands after the label of a global function: the mark, or
// nothing where the arch has none.
func Enter(arch string) string {
	if arch != Arch {
		return ""
	}
	return "    " + Insn + "\n"
}

// End is the end of a file whose every entry has the mark.
func End(arch string) string {
	if arch != Arch {
		return ""
	}
	return "    " + strings.Join(Note, "\n    ") + "\n"
}
