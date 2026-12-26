package e2e

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/ctxgen"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestCtxLostRow (CP 9.14): core/t_ctx with one row of one convention left out
// of its switch, and the gate that runs this convention has to fail in the run
// of testdata/ctx_clobber: a program that did not build or boot shows nothing.
// A switch without its stack pointer, a register window or the alignment runs
// on a wrong stack, where no probe is left to report it. Each of these is lost
// here, and one register of each convention; the fixture itself loses every
// register and control word on each run, in a copy of the switch.
func TestCtxLostRow(t *testing.T) {
	t.Parallel() // CP 7.19b: independent; the run caps sandboxes (run_test.go)
	bin, image, root := requireE2E(t)
	table, err := ctxgen.Load()
	if err != nil {
		t.Fatal(err)
	}
	// Which gate runs a convention, and what its report calls it.
	gates := []struct{ arch, gate, says string }{
		{"x86_64", "L4-gcc-O2", "test_ctx_clobber.c"},
		{"i386", "L3-kernel", "i386-kernel"},
		{"sparc", "L3-kernel", "sparc-kernel"},
		{"sparc64", "L3-kernel", "sparc64-kernel"},
		{"sparc", "L3-sparc-leon3", "test_ctx_clobber.c"},
		{"dos16", "L2-dos", "[test_ctx_clobber.c]"},
		{"dos32", "L2-dos", "[test_ctx_clobber.c] [dos32]"},
	}
	notRun := regexp.MustCompile(`-(COMPILE|LINK|ASM|SETUP|FLOPPY|IMAGE|PORT)$`)
	// inRun says whether a finding is the end of the planted program in its lane.
	inRun := func(d diag.Diagnostic, archToken, says string) bool {
		if !strings.Contains(d.Message, says) || notRun.MatchString(d.RuleID) {
			return false
		}
		if archToken == "dos16" && strings.Contains(d.Message, "[dos32]") {
			return false
		}
		// QEMU itself stops at a trap that comes while the program has traps off.
		return d.FaultClass != diag.FaultInfrastructure || strings.Contains(d.Message, "qemu: fatal: Trap")
	}
	planted := map[string]bool{}
	for _, g := range gates {
		planted[g.arch] = true
	}
	for _, c := range table.Conventions {
		if !planted[c.Arch] {
			t.Errorf("no gate here runs the convention %s", c.Name)
		}
	}
	// lost plants a row of one convention, and returns a locked copy of the
	// slice and the fixture.
	lost := func(t *testing.T, c *ctxgen.Convention, row string) string {
		t.Helper()
		tmp := t.TempDir()
		for _, dir := range []string{"core/t_ctx", "testdata/ctx_clobber"} {
			copyDir(t, filepath.Join(root, dir), filepath.Join(tmp, dir))
		}
		file := filepath.Join(tmp, filepath.FromSlash(table.SwitchPath(c)))
		whole, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		forgetful := table.EmitSwitch(c, row)
		if bytes.Equal(whole, forgetful) {
			t.Fatalf("%s without %s is the file as it stands", c.Name, row)
		}
		if err := os.WriteFile(file, forgetful, 0o644); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{"core/t_ctx", "testdata/ctx_clobber"} {
			dir = filepath.Join(tmp, dir)
			m, err := contract.LoadManifest(dir)
			if err != nil {
				t.Fatal(err)
			}
			lf, err := contract.ComputeLock(dir, m)
			if err != nil {
				t.Fatal(err)
			}
			if err := contract.WriteLock(dir, lf); err != nil {
				t.Fatal(err)
			}
		}
		return filepath.Join(tmp, "testdata", "ctx_clobber")
	}
	once := map[string]bool{}
	for _, g := range gates {
		c := table.Lookup(g.arch)
		rows := c.Derailing()
		if !once[g.arch] {
			rows = append(rows, c.Rows()[0])
		}
		once[g.arch] = true
		for _, row := range rows {
			t.Run(g.arch+" without "+row+" in "+g.gate, func(t *testing.T) {
				t.Parallel()
				code, rep, raw := runTartarusJSON(t, bin, "check", lost(t, c, row), "--only", g.gate, "--image", image, "--json")
				if code == 0 || rep.Status != diag.StatusFail {
					t.Fatalf("exit %d, status %s: nothing saw the loss\n%s", code, rep.Status, raw)
				}
				for _, d := range rep.Diagnostics {
					if d.Gate == g.gate && inRun(d, g.arch, g.says) {
						t.Logf("%s: %s", d.RuleID, d.Message)
						return
					}
				}
				t.Errorf("no failed run of %s in %s:\n%s", g.says, g.gate, raw)
			})
		}
	}
}
