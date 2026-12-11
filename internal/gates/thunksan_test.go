package gates

import (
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

// TestThunkSanWrapPaths (CP 7.13c): only an x86_64 OS-call thunk of the arch
// directory is wrapped, its wrapper is the generated file beside it, and
// the report note says which thunks went behind the hooks.
func TestThunkSanWrapPaths(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TARTARUS_ARCH_DIR", root)
	w, ok := thunkSanWrap(filepath.Join(root, "linux", "t_os_sys_read.x86_64.S"))
	if !ok || w.Decl != "read" || w.Symbol != "t_os_sys_read" || w.Raw != "t_os_sys_read_raw" {
		t.Fatalf("the x86_64 read thunk: %+v, %v", w, ok)
	}
	if got, want := sanWrapperPath(w), filepath.Join(root, "linux", "san", "t_os_sys_read_san.c"); got != want {
		t.Errorf("wrapper path %s, want %s", got, want)
	}
	if w, ok := thunkSanWrap(filepath.Join(root, "linux", "t_os_sys_exit.x86_64.S")); !ok || w.Decl != "_exit" || w.Raw != "t_os_sys_exit_raw" {
		t.Errorf("the x86_64 _exit thunk: %+v, %v", w, ok)
	}
	for _, p := range []string{
		filepath.Join(root, "linux", "t_os_sys_read.sparc.S"),        // no sanitizer lane on sparc
		filepath.Join(root, "linux", "t_os_sys_read.i386.S"),         // nor on i386
		filepath.Join(root, "linux", "t_rt_asm.x86_64.S"),            // the runtime's assembly
		filepath.Join(root, "native", "cycles.x86_64.S"),             // a cycle counter
		filepath.Join(t.TempDir(), "t_os_sys_read.x86_64.S"),         // a slice's own file of that name
		filepath.Join(root, "..", "linux", "t_os_sys_read.x86_64.S"), // outside the arch directory
	} {
		if w, ok := thunkSanWrap(p); ok {
			t.Errorf("thunkSanWrap(%s) = %+v, want no wrapping", p, w)
		}
	}
	if got := thunkWrapNote("msan", []string{"read", "write"}, nil); got != "wrapped 2 OS-call thunk(s) in compiler-rt's system-call hooks: read, write" {
		t.Errorf("wrapped note: %q", got)
	}
	if got := thunkWrapNote("tysan", nil, []string{"read"}); !strings.Contains(got, "1 OS-call thunk(s) linked without system-call hooks") {
		t.Errorf("unwrapped note: %q", got)
	}
	if got := thunkWrapNote("", nil, nil); got != "" || joinNote("s", got) != "s" || joinNote("s", "n") != "s; n" {
		t.Errorf("no thunk, no note: %q", got)
	}
}
