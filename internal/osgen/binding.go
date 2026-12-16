package osgen

import (
	"bytes"
	"fmt"
	"path"
	"strconv"
	"strings"
)

// CP 8.21b: generated C bindings around the one system-call stub.
//
// Every Linux CPU has one hand-written assembly file, arch/linux/
// t_os_sys.<cpu>.S: a single generic system-call entry (the call number
// first, then up to six arguments in the CPU's own convention) with, at that
// same address, one typed label per seam function, t_os_sys_k_<stem>. The
// label's arguments are already the CPU's system-call words and its result
// is t_isys (void for a call that never returns), so this file widens each
// argument once, in C, and never converts a pointer to an integer (Rule
// 11.6, checkpoint "Do not").
//
// The call number comes from per-CPU data (t_os_sys_nr, indexed by the
// T_OS_SYS_NR_<STEM> enum the header declares) and, where the kernel takes
// the signal restorer as an argument (SPARC, Func.RestorerArg), from
// t_os_sys_sa_restorer: no CPU constant appears in C, so one binding serves
// every CPU that selects it.
//
// The prototype is exactly today's: f.Prototype(), the same declaration the
// libc wrapper carries, so t_os_posix.c and every t_os test stay
// byte-identical.

// LabelPrefix begins the typed label of a seam function in the generic stub.
const LabelPrefix = "t_os_sys_k_"

// BindingPath is the generated binding of f: core/t_os/t_os_sys_<stem>_sys.c.
// It replaces the per-function assembly thunk arch/linux/t_os_sys_*.S.
func (f Func) BindingPath() string { return SliceDir + "/" + f.Symbol() + "_sys.c" }

// IsBinding reports whether base is the file name of a generated binding.
func IsBinding(base string) bool {
	for _, f := range Funcs {
		if path.Base(f.BindingPath()) == base {
			return true
		}
	}
	return false
}

// LabelSymbol is f's typed label, at the generic stub's address.
func (f Func) LabelSymbol() string { return LabelPrefix + f.Stem }

// NRIndex is the seam header's enum constant of f's slot in t_os_sys_nr.
func (f Func) NRIndex() string { return "T_OS_SYS_NR_" + strings.ToUpper(f.Stem) }

// labelParams are the typed label's parameters after nr: every integer
// parameter as t_usys and every pointer unchanged. Where the kernel takes the
// signal restorer as an argument (RestorerArg, SPARC) one more trailing
// t_usys follows, so the last two words are the restorer (or the size) and
// the size (or 0); the binding fills them.
func (f Func) labelParams() []Param {
	out := make([]Param, 0, len(f.Params)+1)
	for _, p := range f.Params {
		if p.Kind == ParamPtr {
			out = append(out, p)
			continue
		}
		out = append(out, Param{Name: p.Name, CType: "t_usys", Kind: ParamU32})
	}
	if f.RestorerArg > 0 {
		out = append(out, Param{Name: "extra", CType: "t_usys", Kind: ParamU32})
	}
	return out
}

// wrapProto renders a declaration, breaking it between parameters at
// 98 columns (the Prototype style).
func wrapProto(prefix string, parts []string) string {
	proto := prefix + strings.Join(parts, ", ") + ")"
	if len(parts) > 1 && len(proto) > 98 {
		i := len(parts) / 2
		proto = prefix + strings.Join(parts[:i], ", ") + ",\n" +
			strings.Repeat(" ", len(prefix)) + strings.Join(parts[i:], ", ") + ")"
	}
	return proto
}

// LabelPrototype is the declaration of f's typed label under the C name name
// (the label itself, or its renamed form in a sanitizer build): the call
// number first, then the seam arguments, widened.
func (f Func) LabelPrototype(name string) string {
	ret := "t_isys "
	if f.NoReturn {
		ret = "void "
	}
	ps := []string{"t_usys nr"}
	for _, p := range f.labelParams() {
		sep := " "
		if strings.HasSuffix(p.CType, "*") {
			sep = ""
		}
		ps = append(ps, p.CType+sep+p.Name)
	}
	return wrapProto(ret+name+"(", ps)
}

// callArg renders one seam argument as the typed label takes it: a t_i32
// sign-extended into the system-call word, a t_u32 zero-extended, and a
// pointer passed unchanged (never converted to an integer).
func callArg(p Param) string {
	switch p.Kind {
	case ParamI32:
		return "(t_usys)(t_isys)" + p.Name
	case ParamU32:
		return "(t_usys)" + p.Name
	}
	return p.Name
}

// wrapCall renders one call, breaking between arguments so that no line
// exceeds 100 columns: the text of one statement ending in ");\n".
func wrapCall(head string, parts []string) string {
	const width = 100
	var b strings.Builder
	b.WriteString(head)
	col := len(head)
	for i, a := range parts {
		if i > 0 {
			if col+2+len(a)+1 > width {
				b.WriteString(",\n" + strings.Repeat(" ", len(head)))
				col = len(head)
			} else {
				b.WriteString(", ")
				col += 2
			}
		}
		b.WriteString(a)
		col += len(a)
	}
	b.WriteString(");\n")
	return b.String()
}

// Binding is core/t_os/t_os_sys_<stem>_sys.c: f through the generic stub.
// Strict C89, MISRA-clean: one statement per line, no line over 100 columns,
// one return at most, no conversion between a pointer and an integer, and
// the seam header the only include.
func Binding(version string, f Func) []byte {
	if f.RestorerArg > 0 && f.RestorerArg != len(f.Params)-1 {
		// The model has one such function (rt_sigaction) and the body below
		// shifts exactly one seam argument up one word; anything else needs a
		// wider shift, which is a model change, never a guess.
		panic(fmt.Sprintf("osgen: %s: RestorerArg %d is not the last parameter", f.Decl, f.RestorerArg))
	}
	var b bytes.Buffer
	b.WriteString(fileStamp(version))
	b.WriteString("#include \"t_os_sys.h\"\n#include \"tartarus_os_sys.h\"\n\n")
	fmt.Fprintf(&b, `/*
 * Generated by internal/osgen from arch/os/syscalls.tbl (CP 8.21b); do not
 * edit. %s through the one generic system-call stub of the CPU: this file
 * is linked where a lane's arch/<lane>/os_decls.json says os_decl.%s=thunk
 * (source_when), and calls the typed entry %s at the stub's
 * address with the CPU's call number (t_os_sys_nr, %s).
`, f.Decl, f.Decl, f.LabelSymbol(), f.NRIndex())
	b.WriteString(wrapComment("Widening: a t_i32 is sign-extended into the system-call word, a t_u32 is zero-extended, and a pointer passes unchanged, exactly as the isolated thunk did; no pointer ever becomes an integer."))
	if f.RestorerArg > 0 {
		b.WriteString(wrapComment("Where the kernel takes the signal restorer as an argument (t_os_sys_sa_restorer is not 0), the last two words are the restorer and then the size; where it reads the restorer from the action record they are the size and 0."))
	}
	if f.NoReturn {
		b.WriteString(wrapComment("Result: " + f.Result + "."))
	} else {
		b.WriteString(wrapComment("Result: " + f.Result + ", or -errno (below 0: the OS refused)."))
	}
	b.WriteString(" * Why not C: C89 has no syntax for the trap itself; it stays in\n * arch/linux/t_os_sys.<cpu>.S. */\n")
	b.WriteString(f.Prototype() + "\n{\n")

	parts := []string{"(t_usys)t_os_sys_nr[" + f.NRIndex() + "]"}
	if r := f.RestorerArg; r > 0 {
		w3, w4 := "word"+strconv.Itoa(r), "word"+strconv.Itoa(r+1)
		// The size-then-0 order first, replaced where the kernel takes the
		// restorer: one branch keeps the function within the lint's
		// 10 logical lines for a function without an assertion.
		fmt.Fprintf(&b, "    t_usys %s = %s;\n    t_usys %s = 0U;\n\n", w3, callArg(f.Params[r]), w4)
		fmt.Fprintf(&b, "    if (t_os_sys_sa_restorer != 0U) {\n        %s = t_os_sys_sa_restorer;\n        %s = %s;\n    }\n\n",
			w3, w4, callArg(f.Params[r]))
		for i, p := range f.Params {
			if i < r {
				parts = append(parts, callArg(p))
				continue
			}
			if i == r {
				parts = append(parts, w3, w4)
			}
		}
	} else {
		for _, p := range f.Params {
			parts = append(parts, callArg(p))
		}
	}
	head := "    return " + f.LabelSymbol() + "("
	if f.NoReturn {
		// The kernel never returns from this call: a void prototype, the call
		// and nothing after it (no loop, no trap the C compiler could delete).
		head = "    " + f.LabelSymbol() + "("
	}
	b.WriteString(wrapCall(head, parts))
	b.WriteString("}\n")
	return b.Bytes()
}

// SeamTypedLabels is the seam header's typed-label section (CP 8.21b): the
// indexes into t_os_sys_nr, the two data objects of the generic stub and the
// declaration of every typed label.
func SeamTypedLabels() string {
	var b strings.Builder
	b.WriteString(`
/*
 * The one system-call stub of each CPU (CP 8.21b). Per CPU,
 * arch/linux/t_os_sys.<cpu>.S holds one generic entry (the call number
 * first, then up to six arguments in the CPU's convention) and, at that same
 * address, the typed labels t_os_sys_k_<stem>, declared with the entry in
 * the lane runtime's include/tartarus_os_sys.h: each takes the CPU's
 * system-call words and returns t_isys. core/t_os/t_os_sys_<stem>_sys.c
 * widens each argument in C and calls its label with the CPU's number, so no
 * CPU constant appears in C. The indexes are Funcs order:
 */
enum {
`)
	for i, f := range Funcs {
		fmt.Fprintf(&b, "    %s = %d,\n", f.NRIndex(), i)
	}
	fmt.Fprintf(&b, "    T_OS_SYS_NR_COUNT = %d\n};\n", len(Funcs))
	b.WriteString(`
/* The CPU's system-call numbers, in seam order. */
extern const t_u32 t_os_sys_nr[T_OS_SYS_NR_COUNT];

/* The signal restorer argument the SPARC kernels take in rt_sigaction (the
 * restorer's address less 8); 0 on the CPUs whose kernel reads the restorer
 * from the action record. */
extern const t_usys t_os_sys_sa_restorer;
`)
	return b.String()
}

// RuntimeSysHeaderPath is the lane runtime's declaration of the CPU file's
// system-call entries (CP 8.21b).
const RuntimeSysHeaderPath = "include/tartarus_os_sys.h"

// RuntimeSysHeader is include/tartarus_os_sys.h: the generic entry and its
// typed labels. The CPU file is the lane runtime, not a slice source, so its
// entries are declared beside the runtime's other assembly entries
// (include/tartarus_rt_asm.h) rather than in a slice's API.
func RuntimeSysHeader(version string) []byte {
	var b bytes.Buffer
	b.WriteString(fileStamp(version))
	b.WriteString("#ifndef TARTARUS_OS_SYS_H\n#define TARTARUS_OS_SYS_H\n\n#include \"tartarus.h\"\n#include \"tartarus_sys.h\"\n\n")
	b.WriteString(`/*
 * The Linux system-call entries of the lane runtime (CP 8.21b). Generated by
 * internal/osgen from arch/os/syscalls.tbl; do not edit. Each CPU's
 * arch/linux/t_os_sys.<cpu>.S defines one generic entry and, at its address,
 * one typed label per call. Only the generated bindings
 * core/t_os/t_os_sys_<stem>_sys.c call them: they widen each argument in C
 * and pass the CPU's call number (t_os_sys_nr, core/t_os/t_os_sys.h).
 */

/* The generic entry itself, the address every typed label names: the call
 * number, then six system-call words (unused ones are ignored). C calls the
 * typed labels; this declaration names the symbol the CPU file defines. */
t_isys t_os_sys_call(t_usys nr, t_usys a1, t_usys a2, t_usys a3, t_usys a4, t_usys a5, t_usys a6);
`)
	for _, f := range Funcs {
		about := f.Decl + ": the typed entry of the generic stub; the binding passes the call number first"
		if f.RestorerArg > 0 {
			about += ", and the last two words are the restorer and the size, or the size and 0"
		}
		fmt.Fprintf(&b, "\n%s%s;\n", seamComment(about+"."), f.LabelPrototype(f.LabelSymbol()))
	}
	b.WriteString("\n#endif /* TARTARUS_OS_SYS_H */\n")
	return b.Bytes()
}
