package gates

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// portKitRoot is the repository root seen from this package's tests.
var portKitRoot = filepath.Join("..", "..")

// portKitRowRe reads one row of docs/port-kit.md's table: the file and its
// symbol list.
var portKitRowRe = regexp.MustCompile("^\\| `(arch/[^`]+)` \\| ([^|]+) \\|")

// portKitTable returns docs/port-kit.md's file -> sorted symbols table.
func portKitTable(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(portKitRoot, "docs", "port-kit.md"))
	if err != nil {
		t.Fatal(err)
	}
	table := map[string][]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		m := portKitRowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		var syms []string
		for _, s := range strings.Split(m[2], ",") {
			if s = strings.Trim(strings.TrimSpace(s), "`"); s != "" {
				syms = append(syms, s)
			}
		}
		if len(syms) == 0 {
			t.Fatalf("docs/port-kit.md: %s lists no symbols", m[1])
		}
		slices.Sort(syms)
		table[m[1]] = syms
	}
	if len(table) == 0 {
		t.Fatal("docs/port-kit.md: no table rows")
	}
	return table
}

// TestPortKit (CP 6.10c): the runtime's assembly is the documented port kit
// (instructions C89 has no syntax for), and no runtime C reaches hardware or
// DOS through a toolchain library routine that hides assembly.
func TestPortKit(t *testing.T) {
	t.Run("only_irreducible_assembly", func(t *testing.T) {
		want := portKitTable(t)
		got := map[string][]string{}
		err := filepath.WalkDir(filepath.Join(portKitRoot, "arch"), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			ext := filepath.Ext(path)
			if ext != ".S" && ext != ".s" && ext != ".asm" {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			seen := map[string]bool{}
			for _, line := range strings.Split(string(raw), "\n") {
				m := asmGlobalRe.FindStringSubmatch(line)
				if m == nil {
					continue
				}
				for _, name := range globalNames(m[1]) {
					// Watcom register-convention names end in '_' (both
					// model halves export the same names).
					if ext == ".asm" {
						name = strings.TrimSuffix(name, "_")
					}
					seen[name] = true
				}
			}
			var syms []string
			for name := range seen {
				syms = append(syms, name)
			}
			slices.Sort(syms)
			rel, _ := filepath.Rel(portKitRoot, path)
			got[filepath.ToSlash(rel)] = syms
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		for file, syms := range got {
			w, ok := want[file]
			if !ok {
				t.Errorf("%s: assembly file not in docs/port-kit.md (move it to C, or document the instruction C lacks)", file)
				continue
			}
			if !slices.Equal(syms, w) {
				t.Errorf("%s exports %v; docs/port-kit.md lists %v", file, syms, w)
			}
		}
		for file := range want {
			if _, ok := got[file]; !ok {
				t.Errorf("docs/port-kit.md lists %s, which does not exist", file)
			}
		}
	})
	t.Run("no_hidden_toolchain_io", func(t *testing.T) {
		// Library routines whose bodies are port I/O, a DOS call or an
		// interrupt: calling them hides assembly from T-L1-ASM-*.
		hidden := regexp.MustCompile(`\b(outp|inp|outpw|inpw|outpd|inpd|exit|_exit|_dos_setvect|_dos_getvect|int86|int86x|intdos|intdosx|intr)\s*\(`)
		hiddenInc := regexp.MustCompile(`#\s*include\s*<(conio|i86)\.h>`)
		var files []string
		for _, pattern := range []string{"arch/*/*.c", "include/tartarus_*.c"} {
			m, err := filepath.Glob(filepath.Join(portKitRoot, pattern))
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, m...)
		}
		if len(files) < 8 {
			t.Fatalf("found only %d runtime C files", len(files))
		}
		for _, f := range files {
			// CP 7.12: the L5 OS model defines open, read, write, ... and
			// _exit for CBMC only; it never runs on a lane.
			if filepath.Base(f) == "tartarus_cbmc_os.c" {
				continue
			}
			// CP 7.13d: the guest init of the real-kernel lanes is a
			// hosted Linux process of the harness, never linked into a
			// slice; it calls the guest's C library by design (fork,
			// execv, _exit), which is what docs/port-kit.md says of it.
			if filepath.ToSlash(f) == filepath.ToSlash(filepath.Join(portKitRoot, "arch", "kernel", "t_kernel_init.c")) {
				continue
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			code := stripCComments(string(raw))
			for i, line := range strings.Split(code, "\n") {
				if m := hidden.FindString(line); m != "" {
					t.Errorf("%s:%d calls %s: use the lane's port kit (docs/port-kit.md)", f, i+1, strings.TrimRight(m, " ("))
				}
				if hiddenInc.MatchString(line) {
					t.Errorf("%s:%d includes a port I/O header: use the lane's port kit", f, i+1)
				}
			}
		}
	})
	t.Run("one_console_loop_per_lane", func(t *testing.T) {
		// LEON3: one store to the APBUART data register (uart_raw).
		leon, err := os.ReadFile(filepath.Join(portKitRoot, "arch", "leon3", "leon3_runtime.c"))
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(stripCComments(string(leon)), "t_leon3_apbuart0.data ="); n != 1 {
			t.Errorf("leon3_runtime.c stores to the APBUART data register %d times; want 1 (one loop)", n)
		}
		// DOS: the C runtime never polls COM1 itself; the wait loop lives in
		// t_rt_asm.asm, once per model half.
		dosC, err := os.ReadFile(filepath.Join(portKitRoot, "arch", "dos", "tartarus_dos_runtime.c"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(stripCComments(string(dosC)), "COM1_LSR)") {
			t.Error("tartarus_dos_runtime.c polls the COM1 line status itself; com1_putc must use t_rt_write")
		}
		dosAsm, err := os.ReadFile(filepath.Join(portKitRoot, "arch", "dos", "t_rt_asm.asm"))
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(dosAsm), "mov     dx, 3FDh"); n != 2 {
			t.Errorf("t_rt_asm.asm has %d COM1 wait loops; want 2 (one per model half)", n)
		}
	})
}

// stripCComments blanks /* */ and // comments, keeping line breaks so line
// numbers stay right.
func stripCComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				end = len(s) - i - 2
			}
			for _, c := range s[i : i+2+end] {
				if c == '\n' {
					b.WriteByte('\n')
				}
			}
			i += 2 + end + 1
		case strings.HasPrefix(s[i:], "//"):
			for i < len(s) && s[i] != '\n' {
				i++
			}
			if i < len(s) {
				b.WriteByte('\n')
			}
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
