package gates

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestDOS16FallbackRule (CP 2.10a): the 16->32-bit fallback follows the
// stored Layer 2 rule: size/segment overflow or Watcom 64-bit integer helpers
// only. Any other undefined reference fails the 16-bit lane.
func TestDOS16FallbackRule(t *testing.T) {
	for msg, want := range map[string]bool{
		"Error! E2028: __I8M is an undefined reference":                                                                              true,
		"Error! E2028: __U8D is an undefined reference\nError! E2028: __I8LS is an undefined reference":                              true,
		"Error! E2028: t_missing_symbol_ is an undefined reference":                                                                  false,
		"Warning! W1008: cannot open math87l.lib : No such file or directory\nError! E2028: __EFG_Format_ is an undefined reference": false,
		"Error! E2028: __U8M is an undefined reference\nError! E2028: foo_ is an undefined reference":                                false,
		"Error! E2020: segment _DATA exceeds 64K":                                                                                    true,
		"Error! E1098: 'buf' object size too large":                                                                                  true,
		"Error! E2030: multiple starting addresses found":                                                                            false,
		// CP 9.13i: words in the name of a file or of a symbol say nothing.
		"/tmp/x/segment_tree/segment_tree.c(9): Warning! W106: Constant out of range - truncated":          false,
		"segment.c(9): Error! E1011: Symbol 'object size' has not been declared":                           false,
		"too large/a.c(9): Error! E1009: Expecting ';' but found 'dgroup'":                                 false,
		"/tmp/x/a.c(9): Error! E1011: Symbol segment_64k has not been declared":                            false,
		"segment_tree.obj(/tmp/segment_tree.c): Error! E2021: size of segment _DATA exceeds 64k by 1 byte": true,
	} {
		if got := is16BitOverflowOr64BitErr(msg); got != want {
			t.Errorf("fallback(%q) = %v, want %v", msg, got, want)
		}
	}
	if got := dosUndefinedNon64("Error! E2028: __I8M is an undefined reference\nError! E2028: t_x_ is an undefined reference"); len(got) != 1 || got[0] != "t_x_" {
		t.Errorf("dosUndefinedNon64 = %v", got)
	}
}

func TestDOSIrqRuntimeAndCBackendDetection(t *testing.T) {
	dir := t.TempDir()
	dosC := filepath.Join(dir, "t_atomic_dos.c")
	if err := os.WriteFile(dosC, []byte("void f(void) { t_dos_irq_disable(); t_dos_irq_enable(); }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plainC := filepath.Join(dir, "plain.c")
	if err := os.WriteFile(plainC, []byte("int x(void) { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := dosIrqRuntimeFor([]string{plainC}); len(got) != 0 {
		t.Fatalf("plain C unexpectedly requested DOS IRQ runtime: %v", got)
	}
	wantIrq := filepath.Join(archDir(), "dos", "t_dos_irq.c")
	if got := dosIrqRuntimeFor([]string{dosC}); len(got) != 1 || got[0] != wantIrq {
		t.Fatalf("dos C runtime = %v, want [%s]", got, wantIrq)
	}

	m := &contract.Manifest{
		Sources: []string{"t_atomic.c", "t_atomic_dos.c", "t_atomic.x86_64.S"},
		SourceWhen: map[string]map[string]string{
			"t_atomic_dos.c": {"asm_arch": "dos16|dos32"},
		},
	}
	if !hasLaneCBackend(m, lanes.LaneDOS16) {
		t.Fatal("expected hasLaneCBackend=true for a C source of both DOS conventions")
	}
	// CP 9.14: L2-dos runs both conventions, so a backend for one leaves the
	// slice without a DOS variant, whichever it is.
	for one, other := range map[string]string{lanes.LaneDOS16: lanes.LaneDOS32, lanes.LaneDOS32: lanes.LaneDOS16} {
		half := &contract.Manifest{SchemaVersion: 2, Sources: m.Sources, SourceWhen: map[string]map[string]string{"t_atomic_dos.c": {"asm_arch": one}}}
		if !hasLaneCBackend(half, one) || hasLaneCBackend(half, other) {
			t.Errorf("a C backend for %s alone: %v on %s, %v on %s", one, hasLaneCBackend(half, one), one, hasLaneCBackend(half, other), other)
		}
		if plan := dosPlan(dir, half); plan.none != "skipped (no dos variant)" || len(plan.unmet) == 0 {
			t.Errorf("a C backend for %s alone: plan %+v", one, plan)
		}
	}
	if hasLaneCBackend(m, lanes.LaneX8664GCC) {
		t.Fatal("expected hasLaneCBackend=false on x86_64 when only dos C backend exists")
	}
}
