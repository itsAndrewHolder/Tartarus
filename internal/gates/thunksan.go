package gates

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/atomgen"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

// CP 7.13c, CP 8.21b: the sanitizer gates link every system-call entry
// behind compiler-rt's system-call hooks.
//
// The entry enters the kernel from assembly, which no sanitizer instruments:
// MemorySanitizer reports a buffer the kernel filled as uninitialised and
// AddressSanitizer misses an overflow the kernel makes. So a sanitizer
// build renames every typed entry label t_os_sys_k_<fn> of the assembled
// CPU file to t_os_sys_k_<fn>_raw (objcopy --redefine-sym; the object's
// bytes are the ones every other gate links) and links the generated
// wrapper arch/linux/san/t_os_sys_k_san.c, compiled with the profile's
// sanitizer flags: each wrapper calls __sanitizer_syscall_pre_<call>, the
// raw label, then __sanitizer_syscall_post_<call>. The entry itself still
// runs under every sanitizer: no exemption, no libc call in its place.

// thunkHookSanitizers are the sanitizer profiles (buildProfile.Sanitizer)
// whose runtime carries the hooks. TypeSanitizer's does not (LLVM 20;
// libclang_rt.tysan has no __sanitizer_syscall_* symbol), so L4-tysan links
// the thunks unwrapped: it tracks the types of stores it instrumented, and
// memory the kernel wrote has no recorded type, which it accepts. The
// doctor probe doc-os-hooks re-checks both facts in the image, so an LLVM
// bump that changes either fails the doctor instead of going unnoticed.
var thunkHookSanitizers = map[string]bool{"asan_ubsan": true, "msan": true, "tsan": true}

// thunkSanWrap returns the wrapping of an assembly input when it is the
// CPU file of the arch tree that sanitizer lanes wrap.
func thunkSanWrap(asmPath string) (osgen.SanWrap, bool) {
	rel, err := filepath.Rel(archDir(), asmPath)
	if err != nil || strings.HasPrefix(rel, "..") {
		return osgen.SanWrap{}, false
	}
	return osgen.SanWrapFor(contract.TreeSourcePrefix + filepath.ToSlash(rel))
}

// sanWrapperPath is a wrapper's file in the image's arch directory.
func sanWrapperPath(w osgen.SanWrap) string {
	return treeSourcePath(w.Wrapper)
}

// wrapThunkObject turns the assembled CPU file obj into the pair a sanitizer
// build links: obj with its entry labels renamed to w.Raws, and the wrapper's
// object (returned), compiled by the C compiler cc with the profile's
// flags minus the slice's language flags (the wrapper is harness code that
// includes the compiler's own header). On failure it returns the failing
// command's result and what failed.
func wrapThunkObject(ctx context.Context, sliceDir, obj string, w osgen.SanWrap, cc string, compileArgs, incArgs []string) (string, cmdResult, string) {
	var rename []string
	for i, s := range w.Symbols {
		rename = append(rename, "--redefine-sym", s+"="+w.Raws[i])
	}
	res := runCmd(ctx, CompileTimeout, nil, sliceDir, "objcopy", append(rename, obj)...)
	if res.ExitCode != 0 {
		return "", res, fmt.Sprintf("objcopy could not rename the %d system-call entries to their _raw names", len(w.Symbols))
	}
	wobj := strings.TrimSuffix(obj, ".o") + "-san.o"
	args := append([]string{}, stripStdFlags(compileArgs)...)
	args = append(args, incArgs...)
	args = append(args, "-c", sanWrapperPath(w), "-o", wobj)
	cres := runCmd(ctx, CompileTimeout, nil, sliceDir, cc, args...)
	cres.Duration += res.Duration
	if cres.ExitCode != 0 {
		return "", cres, fmt.Sprintf("the sanitizer wrapper %s did not compile", w.Wrapper)
	}
	return wobj, cres, ""
}

// thunkWrapNote is the report text for the thunks a sanitizer build linked:
// which ones went behind the hooks, or that the profile's runtime has none.
func thunkWrapNote(sanitizer string, wrapped, unwrapped []string) string {
	switch {
	case len(wrapped) > 0:
		return fmt.Sprintf("wrapped %d system-call entr(ies) in compiler-rt's system-call hooks: %s", len(wrapped), strings.Join(wrapped, ", "))
	case len(unwrapped) > 0 && sanitizer != "":
		return fmt.Sprintf("%d system-call entr(ies) linked without system-call hooks (this sanitizer's runtime has none): %s", len(unwrapped), strings.Join(unwrapped, ", "))
	}
	return ""
}

// joinNote appends a report note to a gate summary.
func joinNote(summary, note string) string {
	if note == "" {
		return summary
	}
	return summary + "; " + note
}

// linksSysBinding reports whether a build's C inputs include one of t_os's
// generated system-call bindings, so its C calls the CPU file's entries.
func linksSysBinding(cInputs []string) bool {
	for _, src := range cInputs {
		if osgen.IsBinding(filepath.Base(src)) {
			return true
		}
	}
	return false
}

// atomicSanWrap returns the sanitizer wrap specification when asmPath is a
// generated x86_64 atomic assembly file (CP 9.5, A1).
func atomicSanWrap(asmPath string) (atomgen.SanWrap, bool) {
	if !atomgen.IsGeneratedAtomicX8664(asmPath) {
		return atomgen.SanWrap{}, false
	}
	w, err := atomgen.SanWrapX8664()
	if err != nil {
		return atomgen.SanWrap{}, false
	}
	return w, true
}

// wrapAtomicObject renames the assembled atomic symbols to *_raw and compiles
// arch/linux/san/t_atomic_<sanitizer>.c with the sanitizer profile's flags.
func wrapAtomicObject(ctx context.Context, sliceDir, obj string, w atomgen.SanWrap, sanitizer, cc string, compileArgs, incArgs []string) (string, cmdResult, string) {
	wrapper, ok := w.Wrappers[sanitizer]
	if !ok {
		return "", cmdResult{ExitCode: 1}, fmt.Sprintf("no atomic sanitizer wrapper for profile %q", sanitizer)
	}
	var rename []string
	for i, s := range w.Symbols {
		rename = append(rename, "--redefine-sym", s+"="+w.Raws[i])
	}
	res := runCmd(ctx, CompileTimeout, nil, sliceDir, "objcopy", append(rename, obj)...)
	if res.ExitCode != 0 {
		return "", res, fmt.Sprintf("objcopy could not rename the %d atomic entries to their _raw names", len(w.Symbols))
	}
	wobj := strings.TrimSuffix(obj, ".o") + "-atomicsan.o"
	args := append([]string{}, stripStdFlags(compileArgs)...)
	args = append(args, incArgs...)
	args = append(args, "-c", treeSourcePath(wrapper), "-o", wobj)
	cres := runCmd(ctx, CompileTimeout, nil, sliceDir, cc, args...)
	cres.Duration += res.Duration
	if cres.ExitCode != 0 {
		return "", cres, fmt.Sprintf("the atomic sanitizer wrapper %s did not compile", wrapper)
	}
	return wobj, cres, ""
}
