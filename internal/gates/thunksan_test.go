package gates

import (
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// TestThunkHookSanitizersCoverProfiles (CP 7.13c): every sanitizer profile
// the L4 gates build is one the doctor probe doc-os-hooks links
// (sanitizerLinkFlags), and each is either wrapped (thunkHookSanitizers) or
// the one recorded exception, tysan. A new or renamed sanitizer profile
// therefore cannot link the OS-call thunks unwrapped by accident: it fails
// here until both tables say what its runtime has.
func TestThunkHookSanitizersCoverProfiles(t *testing.T) {
	profiled := map[string]bool{"tsan": true} // RunLayer4 adds L4-tsan for concurrent slices
	for _, p := range layer4Profiles() {
		if p.Sanitizer != "" {
			profiled[p.Sanitizer] = true
		}
	}
	probed := map[string]bool{}
	for _, s := range sanitizerLinkFlags {
		if probed[s.sanitizer] {
			t.Errorf("sanitizerLinkFlags lists %s twice", s.sanitizer)
		}
		probed[s.sanitizer] = true
		if !strings.HasPrefix(s.flag, "-fsanitize=") {
			t.Errorf("%s: %q is not a -fsanitize flag", s.sanitizer, s.flag)
		}
	}
	names := func(m map[string]bool) []string {
		var out []string
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	if !slices.Equal(names(profiled), names(probed)) {
		t.Errorf("the L4 sanitizer profiles are %v, doc-os-hooks probes %v: they must be the same set", names(profiled), names(probed))
	}
	var unwrapped []string
	for _, s := range names(profiled) {
		if !thunkHookSanitizers[s] {
			unwrapped = append(unwrapped, s)
		}
	}
	if !slices.Equal(unwrapped, []string{"tysan"}) {
		t.Errorf("sanitizer profiles that link the thunks unwrapped: %v, want only tysan (its runtime has no system-call hooks)", unwrapped)
	}
	for s := range thunkHookSanitizers {
		if !profiled[s] {
			t.Errorf("thunkHookSanitizers names %s, which is no L4 sanitizer profile", s)
		}
	}
}

// TestThunkSanWrapPaths (CP 7.13c, CP 8.21b): only the x86_64 CPU file of
// the arch directory is wrapped, every typed entry label goes to its _raw
// name, the one wrapper is the generated file beside it, and the report
// note says which calls went behind the hooks.
func TestThunkSanWrapPaths(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TARTARUS_ARCH_DIR", root)
	w, ok := thunkSanWrap(filepath.Join(root, "linux", "t_os_sys.x86_64.S"))
	if !ok || len(w.Symbols) != len(osgen.Funcs) || len(w.Raws) != len(w.Symbols) || len(w.Decls) != len(w.Symbols) {
		t.Fatalf("the x86_64 CPU file: %+v, %v", w, ok)
	}
	for i, f := range osgen.Funcs {
		if w.Decls[i] != f.Decl || w.Symbols[i] != f.LabelSymbol() || w.Raws[i] != f.LabelSymbol()+"_raw" {
			t.Errorf("entry %d: %s %s %s, want %s %s %s_raw", i, w.Decls[i], w.Symbols[i], w.Raws[i], f.Decl, f.LabelSymbol(), f.LabelSymbol())
		}
	}
	if got, want := sanWrapperPath(w), filepath.Join(root, "linux", "san", "t_os_sys_k_san.c"); got != want {
		t.Errorf("wrapper path %s, want %s", got, want)
	}
	for _, p := range []string{
		filepath.Join(root, "linux", "t_os_sys.sparc.S"),        // no sanitizer lane on sparc
		filepath.Join(root, "linux", "t_os_sys.i386.S"),         // nor on i386
		filepath.Join(root, "dos", "cycles.c"),                  // a cycle counter
		filepath.Join(t.TempDir(), "t_os_sys.x86_64.S"),         // a slice's own file of that name
		filepath.Join(root, "..", "linux", "t_os_sys.x86_64.S"), // outside the arch directory
	} {
		if w, ok := thunkSanWrap(p); ok {
			t.Errorf("thunkSanWrap(%s) = %+v, want no wrapping", p, w)
		}
	}
	if got := thunkWrapNote("msan", []string{"read", "write"}, nil); got != "wrapped 2 system-call entr(ies) in compiler-rt's system-call hooks: read, write" {
		t.Errorf("wrapped note: %q", got)
	}
	if got := thunkWrapNote("tysan", nil, []string{"read"}); !strings.Contains(got, "1 system-call entr(ies) linked without system-call hooks") {
		t.Errorf("unwrapped note: %q", got)
	}
	if got := thunkWrapNote("", nil, nil); got != "" || joinNote("s", got) != "s" || joinNote("s", "n") != "s; n" {
		t.Errorf("no thunk, no note: %q", got)
	}
}

// TestAtomicSanWrapPaths (CP 9.5): generated t_atomic.x86_64.S files are
// wrapped in arch/linux/san/t_atomic_<profile>.c so TSan/MSan/ASan observe the
// acquire/release/seqcst edges and memory accesses while running the real .S.
func TestAtomicSanWrapPaths(t *testing.T) {
	realAsm := filepath.Join("..", "..", "core", "t_atomic", "t_atomic.x86_64.S")
	w, ok := atomicSanWrap(realAsm)
	if !ok || len(w.Symbols) != 11 || len(w.Raws) != 11 {
		t.Fatalf("%s: %+v, %v", realAsm, w, ok)
	}
	for prof := range thunkHookSanitizers {
		if got := w.Wrappers[prof]; got == "" {
			t.Errorf("wrapper[%s] missing for thunkHookSanitizers profile", prof)
		}
	}
	for _, tc := range [][2]string{
		{"asan_ubsan", "arch/linux/san/t_atomic_asan.c"},
		{"msan", "arch/linux/san/t_atomic_msan.c"},
		{"tsan", "arch/linux/san/t_atomic_tsan.c"},
	} {
		if got := w.Wrappers[tc[0]]; got != tc[1] {
			t.Errorf("wrapper[%s] = %s, want %s", tc[0], got, tc[1])
		}
	}
	for _, p := range []string{
		filepath.Join("..", "..", "core", "t_atomic", "t_atomic.i386.S"),
		filepath.Join("..", "..", "core", "t_atomic", "t_atomic.sparc.S"),
		filepath.Join("..", "..", "core", "t_atomic", "t_atomic.sparc64.S"),
		filepath.Join(t.TempDir(), "t_atomic.x86_64.S"),
		filepath.Join(t.TempDir(), "other.x86_64.S"),
	} {
		if w, ok := atomicSanWrap(p); ok {
			t.Errorf("atomicSanWrap(%s) = %+v, want no wrapping", p, w)
		}
	}
}
