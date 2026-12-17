package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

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
