package osgen_test

// The tests of core/t_os's manifest against the table. They live in the
// external test package because internal/contract imports osgen (CP 8.21b:
// the manifest check recognises osgen's generated bindings).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
)

const root = "../.."

// cpuTrees is what every posix lane of cpu links from the arch tree: its
// one generated file (CP 8.21b).
func cpuTrees(cpu string) []string { return []string{osgen.CPUFilePath("linux", cpu)} }

// TestTableCPUsAreAsmArches: every table CPU is an assembly arch token.
func TestTableCPUsAreAsmArches(t *testing.T) {
	for _, c := range osgen.CPUs {
		if !slices.Contains(contract.AsmArches, c) {
			t.Errorf("table CPU %s is not an assembly arch token", c)
		}
	}
}

// TestNoThunkForQualifiedFunctions checks that the shipped lane tables
// select libc for qualified calls and the generated binding for each
// unqualified call. The CPU file is lane runtime (CP 8.21b), not t_os's.
func TestNoThunkForQualifiedFunctions(t *testing.T) {
	m := tOSManifest(t)
	posix := 0
	for _, l := range lanes.All() {
		if l.OSBackend != lanes.OSPosix {
			if got := m.TreeSourcesOnLaneFacts(l); len(got) > 0 {
				t.Errorf("%s (os_backend %s) links %v", l.Name, l.OSBackend, got)
			}
			for _, f := range osgen.Funcs {
				if b := filepath.Base(f.BindingPath()); m.SourceOnLaneFacts(b, l) {
					t.Errorf("%s (os_backend %s) builds %s", l.Name, l.OSBackend, b)
				}
			}
			continue
		}
		posix++
		raw, err := os.ReadFile(filepath.Join(root, "arch", l.Name, "os_decls.json"))
		if err != nil {
			t.Fatal(err)
		}
		var table map[string]string
		if err := json.Unmarshal(raw, &table); err != nil {
			t.Fatal(err)
		}
		for _, f := range osgen.Funcs {
			want := lanes.OSDeclLibc
			if !f.HasLibc() {
				want = lanes.OSDeclThunk
			}
			fact, _ := l.Fact(lanes.OSDeclFactPrefix + f.Decl)
			if table[f.Decl] != want || fact != want {
				t.Errorf("%s: %s is %q in os_decls.json and %q on lane, want %s", l.Name, f.Decl, table[f.Decl], fact, want)
			}
			w := filepath.Base(f.LibcPath())
			if f.HasLibc() && !m.SourceOnLaneFacts(w, l) {
				t.Errorf("%s does not build %s", l.Name, w)
			}
			if b := filepath.Base(f.BindingPath()); m.SourceOnLaneFacts(b, l) != (want == lanes.OSDeclThunk) {
				t.Errorf("%s: %s selected=%v, want selected only for os_decl %s", l.Name, b, !(want == lanes.OSDeclThunk), lanes.OSDeclThunk)
			}
		}
	}
	if posix == 0 {
		t.Fatal("no posix lane")
	}
}

// expectedTrace is the libc path's trace in a fresh directory (descriptor 3
// is the first free one: the test passes only 0, 1 and 2).
const expectedTrace = `getpid() > 0 -> 1
open(t_os_trace.tmp, RDWR|CREAT|TRUNC, 0600) -> 3
write(fd, "trace\n", 6) -> 6
lseek(fd, 0, SET) -> 0
read(fd, buf, 16) -> 6
read data equals written data -> 1
lseek(fd, -2, END) -> 4
lseek(fd, 1, CUR) -> 5
lseek(fd, -1, SET) -> refused
close(fd) -> 0
close(fd) again -> refused
write(fd, "trace\n", 6) after close -> refused
read(fd, buf, 16) after close -> refused
open(t_os_trace.missing, RDONLY, 0) -> refused
unlink(t_os_trace.tmp) -> 0
unlink(t_os_trace.tmp) again -> refused
clock_gettime(monotonic) -> 0
nanosleep(0) -> 0
futex(wake, 1) -> 0
sigact records name the bodies and the restorer -> 1
rt_sigaction(USR1, body) -> 0
rt_sigaction(USR1, NULL, old) -> 0
old handler is the USR1 body -> 1
tgkill(pid, tid, USR1) -> 0
USR1 flag after tgkill -> 1
USR1 flag after a plain call of the body -> 1
rt_sigaction(USR1, default) -> 0
rt_sigaction(0, default) -> refused
rt_sigaction(USR1, NULL, old, size 4) -> refused
tgkill(pid, tid, 0) -> 0
pipe2(fds, 0) -> 0
write(pipe, "abc", 3) -> 3
read(pipe, buf, 4) -> 3
pipe carried abc -> 1
close(pipe read end) -> 0
close(pipe write end) -> 0
socket(INET, DGRAM, 0) -> 3
bind(s, 127.0.0.1:0, 16) -> 0
getsockopt(s, SOL_SOCKET, SO_ERROR) -> 0
SO_ERROR value -> 0
fcntl(s, F_GETFL) -> 2
fcntl(s, F_SETFL, flags|O_NONBLOCK) -> 0
recvfrom(s, buf, 4) with nothing sent -> refused
poll(s IN, 1, 0) -> 0
sendto(s, "x", 1) with no destination -> refused
listen(s, 1) on a datagram socket -> refused
accept4(s) on a datagram socket -> refused
shutdown(s, RDWR) unconnected -> refused
connect(-1, 127.0.0.1:0, 16) -> refused
shutdown(-1, RDWR) -> refused
close(s) -> 0
T_DIFF:os_trace_mismatches=0
exit(3)
`

type traceCase struct {
	lane, cpu string
	flags     []string
}

// TestThunkTraceEqualsLibcTrace (CP 7.13; CP 8.21b): core/t_os/
// test_t_os_trace.c built through the libc path and through the system-call
// path (the testdata/lane_nodecl_write profile: write goes through its
// generated binding; and every function through its binding) prints the
// same trace and exits with the same status, on the native x86_64 lane and,
// where the host can link -m32, on i386. The files come from core/t_os's
// manifest through the one selection model (SourceOnLaneFacts on the lane's
// facts with the profile applied); the CPU file is linked on every path.
func TestThunkTraceEqualsLibcTrace(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	m := tOSManifest(t)
	writeOnly := readProfile(t, filepath.Join(root, "testdata", "lane_nodecl_write", "os_decls.json"))
	allThunk := map[string]string{}
	for _, f := range lanes.OSDeclFuncs {
		allThunk[lanes.OSDeclFactPrefix+f.Name] = lanes.OSDeclThunk
	}
	for _, tc := range []traceCase{
		{lanes.LaneX8664GCC, "x86_64", nil},
		{lanes.LaneI386, "i386", []string{"-m32"}},
	} {
		t.Run(tc.cpu, func(t *testing.T) {
			if tc.cpu == "i386" && !canLink(t, gcc, tc.flags) {
				t.Skip("host gcc cannot link -m32")
			}
			base := lanes.Facts(tc.lane)
			libcOut, libcCode, _ := traceRun(t, gcc, tc, m, base)
			if libcOut != expectedTrace || libcCode != 3 {
				t.Fatalf("libc path: exit %d, trace\n%s\nwant exit 3, trace\n%s", libcCode, libcOut, expectedTrace)
			}
			for _, p := range []struct {
				name     string
				facts    map[string]string
				bindings int
			}{
				{"lane_nodecl_write", writeOnly, -1},
				{"all_thunk", allThunk, len(osgen.Funcs)},
			} {
				t.Run(p.name, func(t *testing.T) {
					l, err := base.WithFacts(p.facts)
					if err != nil {
						t.Fatal(err)
					}
					out, code, bound := traceRun(t, gcc, tc, m, l)
					if p.bindings >= 0 && bound != p.bindings {
						t.Fatalf("profile builds %d bindings, want %d", bound, p.bindings)
					}
					if p.name == "lane_nodecl_write" && !m.SourceOnLaneFacts("t_os_sys_write_sys.c", l) {
						t.Fatal("lane_nodecl_write does not build t_os_sys_write_sys.c")
					}
					if out != libcOut || code != libcCode {
						t.Errorf("system-call path: exit %d, trace\n%s\nlibc path: exit %d, trace\n%s", code, out, libcCode, libcOut)
					}
				})
			}
		})
	}
}

// traceRun builds the trace with the seam files lane l selects and runs it
// in a fresh directory, returning its output, exit status and the number of
// bindings built.
func traceRun(t *testing.T, gcc string, tc traceCase, m *contract.Manifest, l lanes.Lane) (string, int, int) {
	t.Helper()
	sliceDir := filepath.Join(root, osgen.SliceDir)
	args := append([]string{"-std=c89", "-pedantic-errors", "-O1", "-Wall", "-Wextra", "-Werror"}, tc.flags...)
	args = append(args, "-I"+filepath.Join(root, "include", "lanes", tc.lane), "-I"+filepath.Join(root, "include"), "-I"+sliceDir,
		filepath.Join(sliceDir, "test_t_os_trace.c"))
	wrappers, bindings := 0, 0
	for _, s := range m.AllSources() {
		if strings.HasPrefix(s, "t_os_sys_") && m.SourceOnLaneFacts(s, l) {
			args = append(args, filepath.Join(sliceDir, s))
			if strings.HasSuffix(s, "_sys.c") {
				bindings++
			} else {
				wrappers++
			}
		}
	}
	if wrappers+bindings != len(osgen.Funcs) {
		t.Fatalf("%d wrappers + %d bindings selected, want %d functions", wrappers, bindings, len(osgen.Funcs))
	}
	// The lane runtime's CPU file (CP 8.21b), as every Linux build links it.
	for _, tr := range cpuTrees(tc.cpu) {
		args = append(args, filepath.Join(root, filepath.FromSlash(tr)))
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "trace")
	args = append(args, "-o", bin)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	run := filepath.Join(dir, "run")
	if err := os.Mkdir(run, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin)
	cmd.Dir = run
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("run: %v", err)
	}
	if left, _ := os.ReadDir(run); len(left) != 0 {
		t.Errorf("the trace left %d file(s) behind", len(left))
	}
	return stdout.String(), code, bindings
}

func canLink(t *testing.T, gcc string, flags []string) bool {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "p.c")
	if err := os.WriteFile(src, []byte("int main(void) { return 0; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return exec.Command(gcc, append(append([]string{}, flags...), src, "-o", filepath.Join(dir, "p"))...).Run() == nil
}

// readProfile reads a lane profile table (function: libc|thunk) as facts.
func readProfile(t *testing.T, p string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var table map[string]string
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	facts := map[string]string{}
	for k, v := range table {
		if k != "lane" && k != "comment" {
			facts[lanes.OSDeclFactPrefix+k] = v
		}
	}
	return facts
}

// TestManifestMatchesTable (CP 7.13; CP 8.21b): core/t_os lists every libc
// wrapper with {os_backend: posix, os_decl.<fn>: libc}, every binding with
// {os_backend: posix, os_decl.<fn>: thunk}, and no tree source.
func TestManifestMatchesTable(t *testing.T) {
	m := tOSManifest(t)
	for _, f := range osgen.Funcs {
		w := filepath.Base(f.LibcPath())
		if f.HasLibc() != slices.Contains(m.Sources, w) {
			t.Errorf("sources lists %s: %v, want %v", w, !f.HasLibc(), f.HasLibc())
		}
		if f.HasLibc() {
			want := map[string]string{"os_backend": lanes.OSPosix, lanes.OSDeclFactPrefix + f.Decl: lanes.OSDeclLibc}
			if got, _ := m.SourceCondition(w); !mapsEqual(got, want) {
				t.Errorf("source_when[%s] = %v, want %v", w, got, want)
			}
		}
		b := filepath.Base(f.BindingPath())
		if !slices.Contains(m.Sources, b) {
			t.Errorf("sources lacks %s", b)
		}
		want := map[string]string{"os_backend": lanes.OSPosix, lanes.OSDeclFactPrefix + f.Decl: lanes.OSDeclThunk}
		if got, _ := m.SourceCondition(b); !mapsEqual(got, want) {
			t.Errorf("source_when[%s] = %v, want %v", b, got, want)
		}
	}
	// CP 8.21b (Andrew 2026-12-16, Path A): the CPU files are the lane
	// runtime, so t_os names none of them.
	if len(m.TreeSources) != 0 {
		t.Errorf("tree_sources = %v, want none (the CPU files are lane runtime)", m.TreeSources)
	}
	for _, c := range osgen.CPUs {
		p := osgen.CPUFilePath("linux", c)
		if got, ok := m.SourceCondition(p); ok {
			t.Errorf("source_when[%s] = %v, want no entry", p, got)
		}
	}
	// Review A1: with every function marked thunk, each posix lane builds
	// every binding and no libc wrapper.
	allThunk := map[string]string{}
	for _, f := range lanes.OSDeclFuncs {
		allThunk[lanes.OSDeclFactPrefix+f.Name] = lanes.OSDeclThunk
	}
	for _, l := range lanes.All() {
		if l.OSBackend != lanes.OSPosix {
			continue
		}
		pl, err := l.WithFacts(allThunk)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range osgen.Funcs {
			if w := filepath.Base(f.LibcPath()); f.HasLibc() && m.SourceOnLaneFacts(w, pl) {
				t.Errorf("%s all-thunk: %s still selected", l.Name, w)
			}
			if b := filepath.Base(f.BindingPath()); !m.SourceOnLaneFacts(b, pl) {
				t.Errorf("%s all-thunk: %s not selected", l.Name, b)
			}
		}
	}
}

// TestSeamBindingExemption (CP 8.21b, Andrew 2026-12-15): the manifest check
// exempts a binding's os_decl term only for osgen's exact bytes and exact
// predicate. An edited binding, or another predicate, is refused as B4
// refuses any source only a lane profile selects.
func TestSeamBindingExemption(t *testing.T) {
	src := filepath.Join(root, osgen.SliceDir)
	dir := filepath.Join(t.TempDir(), filepath.Base(osgen.SliceDir))
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	load := func() error {
		_, err := contract.LoadManifest(dir)
		return err
	}
	if err := load(); err != nil {
		t.Fatalf("pristine copy refused: %v", err)
	}
	var libcFn osgen.Func
	for _, f := range osgen.Funcs {
		if f.HasLibc() {
			libcFn = f
			break
		}
	}
	b := filepath.Join(dir, filepath.Base(libcFn.BindingPath()))
	orig, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, append(append([]byte{}, orig...), "/* edited */\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := load(); err == nil || !strings.Contains(err.Error(), "no lane matches") {
		t.Errorf("edited %s accepted: %v", filepath.Base(b), err)
	}
	if err := os.WriteFile(b, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := load(); err != nil {
		t.Fatalf("restored copy refused: %v", err)
	}
}

func tOSManifest(t *testing.T) *contract.Manifest {
	t.Helper()
	m, err := contract.LoadManifest(filepath.Join(root, osgen.SliceDir))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
