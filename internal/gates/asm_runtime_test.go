package gates

import (
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// runtimeAsmStartup lists the assembly under arch/ that is not isolated
// runtime code: the LEON3 startup file and trap table defines the entry point
// and trap vectors, not a C-callable API, so it has no `<name>.<arch>.S`
// name and no header to declare against.
var runtimeAsmStartup = map[string]bool{"arch/leon3/crt0.S": true}

// TestRuntimeAsmIsolation (CP 3.5): every assembly file under arch/ either is
// named in runtimeAsmStartup or passes the T-L1-ASM-* checks (annotation,
// arch, declared and listed symbols) against the runtime headers.
// scripts/lint-runtimes.sh runs it.
func TestRuntimeAsmIsolation(t *testing.T) {
	root := filepath.Join("..", "..")
	header := readHeaderDecls(root, &contract.Manifest{Header: "include/tartarus_rt_asm.h"})
	for sym := range readHeaderDecls(root, &contract.Manifest{Header: "include/tartarus_cycles.h"}) {
		header[sym] = true
	}
	// CP 8.21b: the CPU file (arch/linux/t_os_sys.<cpu>.S) is lane runtime;
	// its system-call entries are declared in include/tartarus_os_sys.h, its
	// handler, FP and data symbols in t_os's seam header, which uses them.
	for sym := range readHeaderDecls(root, &contract.Manifest{Header: osgen.RuntimeSysHeaderPath}) {
		header[sym] = true
	}
	for sym := range readHeaderDecls(root, &contract.Manifest{Header: "core/t_os/t_os_sys.h"}) {
		header[sym] = true
	}
	// CP 7.20: the startup vector accessor belongs to the host slice.
	for sym := range readHeaderDecls(root, &contract.Manifest{Header: "core/t_host/t_host_env.h"}) {
		header[sym] = true
	}
	// CP 8.21: the real-kernel init's system-call stub (arch/kernel/
	// t_kernel_sys.<cpu>.S), harness code declared in its own header.
	for sym := range readHeaderDecls(root, &contract.Manifest{Header: "arch/kernel/t_kernel_sys.h"}) {
		header[sym] = true
	}
	for _, sym := range []string{"t_host_env_entry", "t_rt_write", "t_rt_trap", "t_cycles_lo", "t_cycles_hi", "t_os_sys_write", "t_kernel_sys_write", "t_kernel_sys_reboot"} {
		if !header[sym] {
			t.Fatalf("runtime headers do not declare %s", sym)
		}
	}
	n := 0
	err := filepath.WalkDir(filepath.Join(root, "arch"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if !contract.IsAsmSource(rel) || runtimeAsmStartup[rel] {
			return nil
		}
		n++
		if contract.AsmArch(rel) == "" {
			t.Errorf("%s: not named <name>.<arch>.S or <name>.asm", rel)
			return nil
		}
		for _, d := range checkAsmFile(readAsm(t, root, rel), rel, header) {
			t.Errorf("%s:%d %s: %s", d.File, d.Line, d.RuleID, d.Message)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 4 {
		t.Errorf("found %d isolated runtime assembly files under arch/, want at least 4", n)
	}
}
