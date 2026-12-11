package gates

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

// CP 7.13c: the sanitizer gates link each OS-call thunk behind compiler-rt's
// system-call hooks.
//
// A thunk enters the kernel from assembly, which no sanitizer instruments:
// MemorySanitizer reports a buffer the kernel filled as uninitialised and
// AddressSanitizer misses an overflow the kernel makes. So a sanitizer
// build renames the assembled thunk's symbol to <symbol>_raw (objcopy
// --redefine-sym; the object's bytes are the ones every other gate links)
// and links the generated wrapper arch/<os>/san/<symbol>_san.c, compiled
// with the profile's sanitizer flags: it calls
// __sanitizer_syscall_pre_<call>, the thunk, then
// __sanitizer_syscall_post_<call>. The thunk itself still runs under every
// sanitizer: no exemption, no libc call in its place.

// thunkHookSanitizers are the sanitizer profiles (buildProfile.Sanitizer)
// whose runtime carries the hooks. TypeSanitizer's does not (LLVM 20;
// libclang_rt.tysan has no __sanitizer_syscall_* symbol), so L4-tysan links
// the thunks unwrapped: it tracks the types of stores it instrumented, and
// memory the kernel wrote has no recorded type, which it accepts. The
// doctor probe doc-os-hooks re-checks both facts in the image, so an LLVM
// bump that changes either fails the doctor instead of going unnoticed.
var thunkHookSanitizers = map[string]bool{"asan_ubsan": true, "msan": true, "tsan": true}

// thunkSanWrap returns the wrapping of an assembly input when it is an
// OS-call thunk of the arch tree (a selected tree source) that sanitizer
// lanes wrap.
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

// wrapThunkObject turns the assembled thunk obj into the pair a sanitizer
// build links: obj with its symbol renamed to w.Raw, and the wrapper's
// object (returned), compiled by the C compiler cc with the profile's
// flags minus the slice's language flags (the wrapper is harness code that
// includes the compiler's own header). On failure it returns the failing
// command's result and what failed.
func wrapThunkObject(ctx context.Context, sliceDir, obj string, w osgen.SanWrap, cc string, compileArgs, incArgs []string) (string, cmdResult, string) {
	res := runCmd(ctx, CompileTimeout, nil, sliceDir, "objcopy", "--redefine-sym", w.Symbol+"="+w.Raw, obj)
	if res.ExitCode != 0 {
		return "", res, fmt.Sprintf("objcopy could not rename %s to %s", w.Symbol, w.Raw)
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
		return fmt.Sprintf("wrapped %d OS-call thunk(s) in compiler-rt's system-call hooks: %s", len(wrapped), strings.Join(wrapped, ", "))
	case len(unwrapped) > 0 && sanitizer != "":
		return fmt.Sprintf("%d OS-call thunk(s) linked without system-call hooks (this sanitizer's runtime has none): %s", len(unwrapped), strings.Join(unwrapped, ", "))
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
