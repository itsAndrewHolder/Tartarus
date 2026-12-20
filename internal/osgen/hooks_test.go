package osgen

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// repoFile reads a repository-relative file of the committed tree.
func repoFile(t *testing.T, rel string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// writeToRoot writes a repository-relative file under a temporary root.
func writeToRoot(t *testing.T, root, rel string, raw []byte) {
	t.Helper()
	dst := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// copyToRoot copies a committed file to the same relative path under root.
func copyToRoot(t *testing.T, root, rel string) {
	t.Helper()
	writeToRoot(t, root, rel, repoFile(t, rel))
}

// TestEveryThunkHasSanitizerHook (CP 7.13c, CP 8.21b): every syscall row of
// the committed table names a hook the committed hooks file has, the table and
// the hooks agree on its arity, Generate writes the one wrapper file SanKPath
// whose wrapper of each typed label makes the pre and post calls around
// <label>_raw, SanKSymbols names every typed label once, and a syscall row
// without a hook is refused by ParseTable.
func TestEveryThunkHasSanitizerHook(t *testing.T) {
	tbl := repoFile(t, TablePath)
	rows, err := ParseTable(tbl)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatalf("%s has no rows", TablePath)
	}

	// (a) every syscall row names a hook.
	syscalls := 0
	for _, r := range rows {
		if r.Kind != KindSyscall {
			continue
		}
		syscalls++
		if r.Hook == "" {
			t.Errorf("%s:%d: function %s names no hook", TablePath, r.Line, r.Func)
		}
	}
	if syscalls == 0 {
		t.Fatalf("%s has no syscall row", TablePath)
	}

	// (b) the committed hooks cover every row (arity, staleness, names).
	hooks, err := ParseHooks(repoFile(t, HooksPath))
	if err != nil {
		t.Fatal(err)
	}
	used, err := hooksFor(rows, hooks)
	if err != nil {
		t.Fatalf("hooksFor(%s, %s): %v", TablePath, HooksPath, err)
	}
	for _, r := range rows {
		if r.Kind != KindSyscall {
			continue
		}
		h, ok := used[[2]string{r.OS, r.Hook}]
		if !ok {
			t.Errorf("%s:%d: function %s: hooksFor kept no hook %s %s", TablePath, r.Line, r.Func, r.OS, r.Hook)
			continue
		}
		if f, _ := FuncByDecl(r.Func); h.Args != len(f.Params) {
			t.Errorf("%s:%d: function %s: hook %s takes %d argument(s), %s takes %d", TablePath, r.Line, r.Func, r.Hook, h.Args, f.Symbol(), len(f.Params))
		}
	}

	// (c) the one generated wrapper file (CP 8.21b): a wrapper per typed
	// label, making the pre call, the raw label and, unless the call never
	// returns, the post call.
	files, err := Generate(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	san, ok := files[SanKPath]
	if !ok {
		t.Fatalf("Generate writes no %s", SanKPath)
	}
	text := string(san)
	// wrapperBody is the body of f's wrapper definition, so that the pre,
	// raw and post checks are per seam function.
	wrapperBody := func(f Func) (string, bool) {
		_, rest, ok := strings.Cut(text, "\n\n"+f.LabelPrototype(f.LabelSymbol())+"\n{\n")
		if !ok {
			return "", false
		}
		body, _, ok := strings.Cut(rest, "\n}\n")
		if !ok {
			return "", false
		}
		return body, true
	}
	wrapped := 0
	for _, r := range rows {
		if !r.HasSanWrapper() {
			continue
		}
		wrapped++
		f, ok := FuncByDecl(r.Func)
		if !ok {
			t.Errorf("%s:%d: no seam function %s", TablePath, r.Line, r.Func)
			continue
		}
		body, ok := wrapperBody(f)
		if !ok {
			t.Errorf("%s: no wrapper of %s (CP 8.21b)", SanKPath, f.LabelSymbol())
			continue
		}
		pre := "__sanitizer_syscall_pre_" + r.Hook + "("
		if !strings.Contains(body, pre) {
			t.Errorf("%s: the wrapper of %s makes no call of %s (CP 7.13c)", SanKPath, f.LabelSymbol(), pre)
		}
		if raw := f.LabelSymbol() + RawSuffix + "("; !strings.Contains(body, raw) {
			t.Errorf("%s: the wrapper of %s calls no %s", SanKPath, f.LabelSymbol(), raw)
		}
		post := "__sanitizer_syscall_post_" + r.Hook + "("
		if f.NoReturn {
			if strings.Contains(body, post) {
				t.Errorf("%s: the wrapper of %s: %s never returns, so it must make no _post_ call", SanKPath, f.LabelSymbol(), f.Decl)
			}
			continue
		}
		if !strings.Contains(body, post) {
			t.Errorf("%s: the wrapper of %s makes no call of %s", SanKPath, f.LabelSymbol(), post)
		}
	}
	if wrapped != len(SanCPUs)*len(OSes)*len(Funcs) {
		t.Errorf("%d rows carry a sanitizer wrapper, want one per (os, cpu of %v, seam function) = %d",
			wrapped, SanCPUs, len(SanCPUs)*len(OSes)*len(Funcs))
	}

	// (d) the rename list and the wrappers agree: every seam function's typed
	// label is wrapped exactly once and SanKSymbols names each of them once.
	syms := SanKSymbols()
	seenSyms := map[string]int{}
	for _, s := range syms {
		seenSyms[s]++
	}
	if len(seenSyms) != len(Funcs) || len(syms) != len(Funcs) {
		t.Errorf("SanKSymbols() lists %d symbols (%d distinct), want %d: one per seam function", len(syms), len(seenSyms), len(Funcs))
	}
	for _, f := range Funcs {
		label := f.LabelSymbol()
		if n := seenSyms[label]; n != 1 {
			t.Errorf("SanKSymbols() lists %s %d time(s), want exactly once", label, n)
		}
		if n := strings.Count(text, f.LabelPrototype(label)+"\n{\n"); n != 1 {
			t.Errorf("%s defines %s %d time(s), want exactly one wrapper", SanKPath, label, n)
		}
	}

	// (e) a syscall row without its hook field is refused, row by row.
	lines := strings.Split(string(tbl), "\n")
	for _, r := range rows {
		if r.Kind != KindSyscall {
			continue
		}
		i := r.Line - 1
		if i < 0 || i >= len(lines) {
			t.Fatalf("%s:%d: line %d is outside the %d lines read", TablePath, r.Line, r.Line, len(lines))
		}
		fields := strings.Fields(lines[i])
		if len(fields) < 2 || fields[0] != r.OS || fields[1] != r.CPU || (len(fields) > 2 && fields[2] != r.Func) {
			t.Fatalf("%s line %d (%q) is not the %s %s %s row", TablePath, r.Line, lines[i], r.OS, r.CPU, r.Func)
		}
		if len(fields) != 6 {
			t.Fatalf("%s:%d: row has %d fields, want 6: %q", TablePath, r.Line, len(fields), lines[i])
		}
		broken := slices.Clone(lines)
		broken[i] = strings.Join(fields[:5], " ")
		_, err := ParseTable([]byte(strings.Join(broken, "\n")))
		if err == nil {
			t.Errorf("%s:%d: the %s row without its hook parsed", TablePath, r.Line, r.Func)
			continue
		}
		if !strings.Contains(err.Error(), r.Func) || !strings.Contains(err.Error(), "hook") {
			t.Errorf("%s:%d: the %s row without its hook: error %q, want it to name the function and the hook", TablePath, r.Line, r.Func, err)
		}
	}

	// (f) Generate re-derives the failures from a temporary root.
	t.Run("temp-root", func(t *testing.T) {
		root := t.TempDir()
		for _, p := range []string{TablePath, NumbersPath, HooksPath, SliceDir + "/tartarus.json", PortKitPath} {
			copyToRoot(t, root, p)
		}
		committed := string(repoFile(t, HooksPath))
		const readLine = "linux read 3\n"
		if !strings.Contains(committed, readLine) {
			t.Fatalf("%s has no %q line", HooksPath, strings.TrimSpace(readLine))
		}

		// (f1) without the read hook, the read row has no committed hook.
		writeToRoot(t, root, HooksPath, []byte(strings.Replace(committed, readLine, "", 1)))
		if _, err := Generate(root); err == nil || !strings.Contains(err.Error(), "read") || !strings.Contains(err.Error(), "hook") {
			t.Errorf("Generate without %q: error %v, want one naming read and the hook", strings.TrimSpace(readLine), err)
		}

		// (f2) a hook whose arity differs from the seam function's.
		writeToRoot(t, root, HooksPath, []byte(strings.Replace(committed, readLine, "linux read 2\n", 1)))
		if _, err := Generate(root); err == nil || !strings.Contains(err.Error(), "read") || !strings.Contains(err.Error(), "argument") {
			t.Errorf("Generate with %q: error %v, want one naming read and the arguments", "linux read 2", err)
		}

		// (f3) a committed hook no row names is stale.
		writeToRoot(t, root, HooksPath, []byte(committed+"linux openat 4\n"))
		if _, err := Generate(root); err == nil || !strings.Contains(err.Error(), "openat") {
			t.Errorf("Generate with a stale %q: error %v, want one naming openat", "linux openat 4", err)
		}

		// The untouched copy still generates, so the three failures above are
		// the edit's, not the temp root's.
		writeToRoot(t, root, HooksPath, []byte(committed))
		if _, err := Generate(root); err != nil {
			t.Fatalf("Generate on the untouched copy: %v", err)
		}
	})
}

// hooksHeaderStub is a synthetic stand-in for compiler-rt's
// sanitizer/linux_syscall_hooks.h: a zero-argument pair (getpid), a
// three-argument pair (read), a pair whose parameter list is split over a
// backslash-continued line (lseek), a pre without a post (unlink), and
// #defines that are not hooks at all.
const hooksHeaderStub = `/* synthetic stand-in for sanitizer/linux_syscall_hooks.h */
#define __NR_read 0
#define SOME_UNRELATED_THING(pathname, flags) ((void)(pathname), (void)(flags))
#define __sanitizer_syscall_pre_getpid() __sanitizer_syscall_pre_impl_getpid()
#define __sanitizer_syscall_post_getpid(res) __sanitizer_syscall_post_impl_getpid(res)
#define __sanitizer_syscall_pre_read(fd, buf, count) __sanitizer_syscall_pre_impl_read((long)(fd), (long)(buf), (long)(count))
#define __sanitizer_syscall_post_read(res, fd, buf, count) __sanitizer_syscall_post_impl_read((long)(res), (long)(fd), (long)(buf), (long)(count))
#define __sanitizer_syscall_pre_lseek(fd, offset, \
                                      whence) __sanitizer_syscall_pre_impl_lseek((long)(fd), (long)(offset), (long)(whence))
#define __sanitizer_syscall_post_lseek(res, fd, offset, \
                                       whence) __sanitizer_syscall_post_impl_lseek((long)(res), (long)(fd), (long)(offset), (long)(whence))
#define __sanitizer_syscall_pre_write(fd, buf, count) __sanitizer_syscall_pre_impl_write((long)(fd), (long)(buf), (long)(count))
#define __sanitizer_syscall_post_write(res, fd, buf, count) __sanitizer_syscall_post_impl_write((long)(res), (long)(fd), (long)(buf), (long)(count))
#define __sanitizer_syscall_pre_unlink(pathname) __sanitizer_syscall_pre_impl_unlink((long)(pathname))
`

// hooksTableStub names the stub header's hooks; the two reads and two
// getpids differ only in CPU, so the hooks must be deduplicated, and the
// regop row must be skipped.
const hooksTableStub = `# synthetic table: the first-use order decides the hook order
linux x86_64 getpid syscall getpid getpid
linux x86_64 read   syscall read   read
linux i386   read   syscall read   read
linux i386   getpid syscall getpid getpid
linux sparc  write  syscall write  write
linux i386   fp_get regop   x87_mxcsr_read
`

// TestParseHooksHeader (CP 7.13c): the header's macros are counted per hook
// name, continuation lines included, and DeriveHooks picks them in
// first-use table order, deduplicated across CPUs, never guessing.
func TestParseHooksHeader(t *testing.T) {
	defs := ParseHooksHeader([]byte(hooksHeaderStub))
	if len(defs) != 5 {
		t.Fatalf("ParseHooksHeader found %d hooks %v, want getpid, read, lseek, write and unlink", len(defs), defs)
	}
	for _, tc := range []struct {
		name      string
		pre, post bool
		preArgs   int
		postArgs  int
	}{
		{"getpid", true, true, 0, 1},
		{"read", true, true, 3, 4},
		{"lseek", true, true, 3, 4},
		{"write", true, true, 3, 4},
		{"unlink", true, false, 1, 0},
	} {
		got, ok := defs[tc.name]
		if !ok {
			t.Errorf("ParseHooksHeader found no hook %s", tc.name)
			continue
		}
		want := headerHook{pre: tc.pre, post: tc.post, preArgs: tc.preArgs, postArgs: tc.postArgs}
		if got != want {
			t.Errorf("hook %s = %+v, want %+v", tc.name, got, want)
		}
	}

	t.Run("table order, deduplicated across CPUs", func(t *testing.T) {
		rows, err := ParseTable([]byte(hooksTableStub))
		if err != nil {
			t.Fatal(err)
		}
		hooks, err := DeriveHooks(rows, []byte(hooksHeaderStub))
		if err != nil {
			t.Fatal(err)
		}
		want := []Hook{
			{OS: "linux", Name: "getpid", Args: 0},
			{OS: "linux", Name: "read", Args: 3},
			{OS: "linux", Name: "write", Args: 3},
		}
		if !slices.Equal(hooks, want) {
			t.Errorf("DeriveHooks = %v, want %v", hooks, want)
		}
		// The derived hooks render to lines ParseHooks reads back.
		back, err := ParseHooks(RenderHooks(hooks))
		if err != nil || !slices.Equal(back, want) {
			t.Errorf("ParseHooks(RenderHooks(%v)) = %v, %v", want, back, err)
		}
	})

	t.Run("a hook the header does not define", func(t *testing.T) {
		rows, err := ParseTable([]byte("linux x86_64 open syscall open open\n"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = DeriveHooks(rows, []byte(hooksHeaderStub))
		if err == nil || !strings.Contains(err.Error(), "function open") ||
			!strings.Contains(err.Error(), "__sanitizer_syscall_pre_open") {
			t.Fatalf("DeriveHooks without a hook for open: %v, want an error naming function open", err)
		}
	})

	t.Run("a pre without a post", func(t *testing.T) {
		rows, err := ParseTable([]byte("linux x86_64 unlink syscall unlink unlink\n"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = DeriveHooks(rows, []byte(hooksHeaderStub))
		if err == nil || !strings.Contains(err.Error(), "function unlink") ||
			!strings.Contains(err.Error(), "__sanitizer_syscall_post_unlink") {
			t.Fatalf("DeriveHooks with a pre hook only: %v, want an error naming function unlink", err)
		}
	})

	t.Run("a post of the wrong arity", func(t *testing.T) {
		const hdr = "#define __sanitizer_syscall_pre_close(fd) x\n#define __sanitizer_syscall_post_close(fd) x\n"
		rows, err := ParseTable([]byte("linux x86_64 close syscall close close\n"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = DeriveHooks(rows, []byte(hdr))
		if err == nil || !strings.Contains(err.Error(), "function close") ||
			!strings.Contains(err.Error(), "argument(s)") || !strings.Contains(err.Error(), "want one more") {
			t.Fatalf("DeriveHooks with a 1-argument post for close: %v, want an arity error naming function close", err)
		}
	})
}

// TestHooksRoundTrip (CP 7.13c): the committed hooks file is what RenderHooks
// writes, and malformed lines are refused rather than guessed.
func TestHooksRoundTrip(t *testing.T) {
	committed, err := ParseHooks(repoFile(t, HooksPath))
	if err != nil {
		t.Fatal(err)
	}
	if len(committed) == 0 {
		t.Fatalf("%s holds no hook", HooksPath)
	}
	back, err := ParseHooks(RenderHooks(committed))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(back, committed) {
		t.Errorf("ParseHooks(RenderHooks(x)) = %v, want %v", back, committed)
	}
	if !bytes.Equal(RenderHooks(committed), repoFile(t, HooksPath)) {
		t.Errorf("RenderHooks(ParseHooks(%s)) differs from the file", HooksPath)
	}
	if got, err := ParseHooks(RenderHooks(nil)); err != nil || len(got) != 0 {
		t.Errorf("ParseHooks(RenderHooks(nil)) = %v, %v, want no hook", got, err)
	}

	for _, tc := range []struct{ name, src, want string }{
		{"two fields", "linux read\n", "want 3 fields"},
		{"negative arguments", "linux read -1\n", `arguments "-1"`},
		{"arguments not a number", "linux read three\n", `arguments "three"`},
		{"four fields", "linux read 3 4\n", "want 3 fields"},
	} {
		_, err := ParseHooks([]byte(tc.src))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s (%q): error %v, want one containing %q", tc.name, tc.src, err, tc.want)
		}
	}
}

// TestHooksMatchImageHeader (CP 7.13c): on a host with the pinned image's
// sanitizer header, re-deriving the hooks from it reproduces the committed
// arch/os/syscall_hooks.tbl byte for byte. A host without clang says so and
// checks nothing here (the doctor probe doc-os-hooks checks it in the image).
func TestHooksMatchImageHeader(t *testing.T) {
	header, err := os.ReadFile(HooksHeader)
	if err != nil {
		t.Logf("no %s on this host (no clang): %s is checked only by the doctor probe doc-os-hooks", HooksHeader, HooksPath)
		return
	}
	rows, err := ParseTable(repoFile(t, TablePath))
	if err != nil {
		t.Fatal(err)
	}
	derived, err := DeriveHooks(rows, header)
	if err != nil {
		t.Fatalf("DeriveHooks(%s): %v", HooksHeader, err)
	}
	got := RenderHooks(derived)
	if want := repoFile(t, HooksPath); !bytes.Equal(got, want) {
		t.Errorf("%s differs from RenderHooks(DeriveHooks(rows, %s)) (re-derive it: doctor probe doc-os-hooks)\n--- derived ---\n%s--- committed ---\n%s",
			HooksPath, HooksHeader, got, want)
	}
}
