package export_test // internal/audit imports internal/gates, which imports this package

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/audit"
	"github.com/itsAndrewHolder/Tartarus/internal/devmap"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

func TestCycleSourcesInAttestationList(t *testing.T) {
	root := filepath.Join("..", "..")
	header, err := os.ReadFile(filepath.Join(root, "include", "tartarus_cycles.h"))
	if err != nil {
		t.Fatal(err)
	}
	// The export ships one lane's tartarus_types.h beside it, so the exported
	// copy includes it by quotes; the repo copy uses <> so the lane include
	// directory selects it (CP 5.12).
	exported := strings.Replace(string(header), "#include <tartarus_types.h>", "#include \"tartarus_types.h\"", 1)
	if exported != export.TartarusCyclesH {
		t.Fatal("export asset drifted from include/tartarus_cycles.h")
	}
	table, err := misra.Load()
	if err != nil {
		t.Fatal(err)
	}
	coverage, err := misra.LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	report := audit.Build(audit.Inputs{Table: table, Coverage: coverage})
	assets := make(map[string]string)
	if err := export.CycleRuntimeAssets(func(name, src string) error {
		assets[name] = src
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, row := range report.Rows {
		if row.ID != "Dir 4.2" {
			continue
		}
		// CP 8.21c: the DOS cycle source is C, with its device header.
		for _, path := range []string{"arch/linux/t_os_sys.x86_64.S", "arch/dos/cycles.c", "arch/dos/t_dos_devices.h", "arch/leon3/cycles.c"} {
			isAsm := strings.HasSuffix(path, ".S") || strings.HasSuffix(path, ".asm")
			if slices.Contains(row.Evidence, "runtime assembly for review: "+path) != isAsm {
				t.Errorf("Dir 4.2 lists %s: %v, want %v (only assembly is listed)", path, !isAsm, isAsm)
			}
			raw, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				t.Fatal(err)
			}
			if assets[path] != string(raw) {
				t.Errorf("modular runtime assets omit or differ from %s", path)
			}
		}
		// The DOS lanes' device objects ship beside cycles.c, exactly as
		// internal/devmap writes them, and no review evidence names them
		// (they hold symbols only, no instructions).
		table, err := devmap.Load()
		if err != nil {
			t.Fatal(err)
		}
		for _, lane := range []string{lanes.LaneDOS16, lanes.LaneDOS32} {
			want, ok, err := table.WatcomOMF(lane)
			if err != nil || !ok {
				t.Fatalf("%s: ok=%v err=%v", lane, ok, err)
			}
			name, err := export.DeviceObjectAsset(lane)
			if err != nil {
				t.Fatal(err)
			}
			if name != "arch/dos/t_devices_"+lane+".obj" {
				t.Errorf("%s device object ships as %s", lane, name)
			}
			if assets[name] != string(want) {
				t.Errorf("modular runtime assets omit or differ from %s", name)
			}
			for _, ev := range row.Evidence {
				if strings.Contains(ev, name) {
					t.Errorf("Dir 4.2 evidence names the device object %s", name)
				}
			}
		}
		return
	}
	t.Fatal("Dir 4.2 missing from the audit")
}
