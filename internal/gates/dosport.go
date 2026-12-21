package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/devmap"
)

// CP 8.21c: the DOS lanes carry no assembly. The port kit is C
// (arch/dos/t_rt_port.c: Open Watcom's inp/outp intrinsics and DOS calls
// through intdos/intdosx), the timing counter is C (arch/dos/cycles.c), and
// the BIOS tick word is a device object that a generated linker object
// places (internal/devmap, arch/devices.json): C never turns an integer into
// a pointer.

// dosPortKitSourcePath is the DOS port kit in C (CP 8.21c, formerly assembly):
// t_rt_write, t_rt_trap, t_port_in8, t_port_out8, t_dos_exit and
// t_dos_set_vector, one file for both DOS lanes.
func dosPortKitSourcePath() string {
	return filepath.Join(archDir(), "dos", "t_rt_port.c")
}

// dosIrqCall matches calls to the DOS interrupt-masking port kit (CP 9.5, A1).
var dosIrqCall = regexp.MustCompile(`\bt_dos_irq_(?:disable|enable)\s*\(`)

// dosIrqComments strips C block and line comments before scanning for calls.
var dosIrqComments = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)

// dosIrqRuntimeFor returns arch/dos/t_dos_irq.c only when a selected source
// calls t_dos_irq_disable() or t_dos_irq_enable() (ignoring comments), so
// programs that do not use DOS interrupt masking pay zero bytes in L4-size /
// docs/runtime-size-budget.json.
func dosIrqRuntimeFor(fileLists ...[]string) []string {
	for _, l := range fileLists {
		for _, f := range l {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if dosIrqCall.Match(dosIrqComments.ReplaceAll(b, nil)) {
				return []string{filepath.Join(archDir(), "dos", "t_dos_irq.c")}
			}
		}
	}
	return nil
}

// hasLaneCBackend reports whether every assembly-bearing manifest in m (m
// itself and its resolved deps) supplies a C source specifically gated on
// lane's asm_arch (CP 9.5, A1: DOS uses the C port kit rather than .asm).
func hasLaneCBackend(m *contract.Manifest, lane string) bool {
	l := selectionLane(lane)
	if l.AsmArch == "" {
		return false
	}
	checkOne := func(mf *contract.Manifest) bool {
		if !mf.HasAsmSources() {
			return true
		}
		for _, s := range mf.AllSources() {
			if contract.IsAsmSource(s) {
				continue
			}
			if when, ok := mf.SourceCondition(s); ok && when["asm_arch"] == l.AsmArch && mf.SourceOnLaneFacts(s, l) {
				return true
			}
		}
		return false
	}
	if !checkOne(m) {
		return false
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil && !checkOne(d.Manifest) {
			return false
		}
	}
	return true
}

// dosPortKitInlineFlag makes Open Watcom expand its intrinsic functions
// inline, so each inp/outp in the port-kit files is one in or out
// instruction rather than a library call. A compiler flag rather than
// #pragma intrinsic, which the Tier 0 preprocessor allow-list forbids.
const dosPortKitInlineFlag = "-oi"

// dosPortKitFlags returns the compiler flags for the DOS port-kit C files
// (t_rt_port.c and the cycle sources): the runtime flags plus
// dosPortKitInlineFlag.
func dosPortKitFlags(rtFlags []string) []string {
	return append(slices.Clone(rtFlags), dosPortKitInlineFlag)
}

// dosDeviceFarDataFlag makes the 16-bit compiler reach every external
// object through its own segment (data threshold 0) instead of assuming
// DGROUP: the device objects of arch/dos/t_dos_devices.h live outside the
// program (0040:006C), so the files that read them need it. The flat lane
// has one address space and needs nothing.
const dosDeviceFarDataFlag = "-zt0"

// dosCycleFlags returns the compiler flags for a DOS lane's cycle C sources:
// the port-kit flags, plus dosDeviceFarDataFlag on the 16-bit lane.
func dosCycleFlags(rtFlags []string, use32 bool) []string {
	if use32 {
		return dosPortKitFlags(rtFlags)
	}
	return append(dosPortKitFlags(rtFlags), dosDeviceFarDataFlag)
}

// writeDeviceObject writes lane's device object (internal/devmap) into dir
// and returns its path, or "" when the lane places no device.
func writeDeviceObject(dir, lane string) (string, error) {
	table, err := devmap.Load()
	if err != nil {
		return "", err
	}
	obj, ok, err := table.WatcomOMF(lane)
	if err != nil || !ok {
		return "", err
	}
	path := filepath.Join(dir, devmap.ObjectName(lane))
	if err := os.WriteFile(path, obj, 0o644); err != nil {
		return "", fmt.Errorf("device object for %s: %w", lane, err)
	}
	return path, nil
}
