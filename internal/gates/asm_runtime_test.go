package gates

import (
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
// arch, declared and listed symbols) against include/tartarus_rt_asm.h.
// scripts/lint-runtimes.sh runs it.
func TestRuntimeAsmIsolation(t *testing.T) {
	root := filepath.Join("..", "..")
	header := readHeaderDecls(root, &contract.Manifest{Header: "include/tartarus_rt_asm.h"})
	for _, sym := range []string{"t_rt_write", "t_rt_trap"} {
		if !header[sym] {
			t.Fatalf("include/tartarus_rt_asm.h does not declare %s", sym)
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
		for _, d := range checkAsmFile(root, rel, header) {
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
