package gates

import (
	"context"
	"debug/elf"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

func TestSizeDeterministic(t *testing.T) {
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE to run two independent sandbox builds")
	}
	dir, err := filepath.Abs(filepath.Join("..", "..", "examples", "ringbuf"))
	if err != nil {
		t.Fatal(err)
	}
	var previous []diag.LaneSize
	for i := range 2 {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
		rep, err := docker.RunInSandbox(ctx, image, dir, "verify")
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if rep.Status != diag.StatusPass {
			t.Fatalf("report-only slice failed: %+v", rep.Diagnostics)
		}
		var sizes []diag.LaneSize
		for _, gate := range rep.Gates {
			if gate.Name == sizeGate && gate.Status == diag.StatusPass {
				sizes = gate.Sizes
			}
		}
		wanted := map[string]bool{
			lanes.LaneX8664GCC: true, lanes.LaneX8664Clang: true, lanes.LaneX8664Musl: true,
			lanes.LaneDOS16: true, lanes.LaneLeon3Bare: true, lanes.LaneWinLLP64MinGW: true,
		}
		if repHasSDK := hasSizeSDK(rep); repHasSDK {
			wanted[lanes.LaneWinLLP64ClangCL] = true
		}
		for _, size := range sizes {
			if !wanted[size.Lane] || size.Text == 0 {
				t.Fatalf("unexpected lane size: %+v", size)
			}
			delete(wanted, size.Lane)
		}
		if len(wanted) != 0 {
			t.Fatalf("missing lane sizes: %v", wanted)
		}
		if i != 0 && !reflect.DeepEqual(sizes, previous) {
			t.Fatalf("size reports differ: %+v and %+v", previous, sizes)
		}
		previous = sizes
	}
	t.Logf("identical linked section sizes: %+v", previous)
}

func hasSizeSDK(rep diag.Report) bool {
	for _, gate := range rep.Gates {
		if gate.Name == lanes.GateWinLLP64 {
			for _, p := range gate.Provenance {
				if p.Lane == lanes.LaneWinLLP64ClangCL {
					return true
				}
			}
		}
	}
	return false
}

// TestSizeFirstProgram (CP 9.13k): a slice with two test programs that link
// on their own is measured with the first one, as on the ELF lanes; before,
// the mingw lane linked both and L4-size failed on their two mains.
func TestSizeFirstProgram(t *testing.T) {
	objs := []string{"own_a.o", "own_b.o", "test_a.o", "test_b.o"}
	two := map[string]any{"schema_version": 2, "mode": "greenfield", "name": "x", "tests": []string{"test_a.c", "test_b.c"}}
	for _, tc := range []struct {
		name      string
		manifest  map[string]any
		have, own int
		want      int
	}{
		{"two programs of one file each", two, 4, 2, 3},
		{"one own file more", two, 4, 1, 2},
		{"a lane that compiles no test", two, 2, 2, 2},
		{"schema 1 links its tests into one program", map[string]any{"name": "x", "tests": []string{"test_a.c", "test_b.c"}}, 4, 2, 4},
		{"brownfield links its tests into one program", map[string]any{"schema_version": 2, "name": "x", "mode": "brownfield", "tests": []string{"test_a.c", "test_b.c"}}, 4, 2, 4},
		{"no test at all", map[string]any{"schema_version": 2, "name": "x"}, 2, 2, 2},
	} {
		raw, err := json.Marshal(tc.manifest)
		if err != nil {
			t.Fatal(err)
		}
		var m contract.Manifest
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		got := firstProgram(objs[:tc.have], tc.own, testPrograms("/s", &m, lanes.LaneWinLLP64MinGW))
		if !slices.Equal(got, objs[:tc.want]) {
			t.Errorf("%s: %v, want the first %d", tc.name, got, tc.want)
		}
	}
}

func TestSizeBudget(t *testing.T) {
	sizes := []diag.LaneSize{{Lane: "leon3-bare", Text: 9, Data: 1, Regions: map[string]uint64{"RAM": 50}}}
	text, zero := uint64(9), uint64(0)
	b := &contract.SizeBudget{Text: &text, Data: &zero, Regions: map[string]uint64{"RAM": 49, "FLASH": 0}}
	ds := checkSizeBudget(sizes, b)
	if len(ds) != 3 ||
		ds[0].Message != "leon3-bare .data: actual 1 bytes, budget 0 bytes, delta +1 bytes" ||
		ds[1].Message != "leon3-bare region \"RAM\": actual 50 bytes, budget 49 bytes, delta +1 bytes" ||
		ds[2].RuleID != "T-L4-SIZE-MEASURE" {
		t.Fatalf("unexpected budget diagnostics: %+v", ds)
	}
}

func TestSizeLinkRegions(t *testing.T) {
	regions, err := parseLinkRegions(`Memory Configuration

Name             Origin             Length             Attributes
FLASH            0x00001000         0x00000400         xr
RAM              0x00002000         0x00000400         rw
*default*        0x00000000         0xffffffff

Linker script and memory map
`)
	if err != nil {
		t.Fatal(err)
	}
	totals := map[string]uint64{}
	progs := []*elf.Prog{{ProgHeader: elf.ProgHeader{
		Type: elf.PT_LOAD, Vaddr: 0x2000, Paddr: 0x1100, Off: 0x100, Filesz: 64, Memsz: 96,
	}}}
	data := &elf.Section{SectionHeader: elf.SectionHeader{
		Type: elf.SHT_PROGBITS, Addr: 0x2010, Offset: 0x110, Size: 32,
	}}
	bss := &elf.Section{SectionHeader: elf.SectionHeader{
		Type: elf.SHT_NOBITS, Addr: 0x2040, Offset: 0x140, Size: 16,
	}}
	chargeSection(totals, regions, data, progs)
	chargeSection(totals, regions, bss, progs)
	if !reflect.DeepEqual(totals, map[string]uint64{"FLASH": 32, "RAM": 48}) {
		t.Fatalf("incorrect VMA/LMA region usage: %v", totals)
	}
}

func TestSizeSectionFamilies(t *testing.T) {
	var size diag.LaneSize
	for _, name := range []string{".text.boot", ".srodata", ".data$path", ".tdata", ".tbss", ".sdata2"} {
		addSection(&size, name, 5)
	}
	if size.Text != 5 || size.ROData != 10 || size.Data != 10 || size.BSS != 5 {
		t.Fatalf("incorrect section families: %+v", size)
	}
}

func TestSizeRejectsAmbiguousRegions(t *testing.T) {
	for _, rows := range []string{
		"*default* 0x0 0xffffffff",
		"FLASH 0x1000 0x2000\nRAM 0x2000 0x1000",
	} {
		_, err := parseLinkRegions("Memory Configuration\n" + rows + "\nLinker script and memory map\n")
		if err == nil {
			t.Fatalf("invalid linker regions accepted: %s", rows)
		}
	}
}

func TestSizeWatcomMap(t *testing.T) {
	size, err := readDOSSize("testdata/watcom_sample.map")
	if err != nil || size.Text != 0xb75 || size.ROData != 0xf7 || size.Data != 0x63 || size.BSS != 0x66 {
		t.Fatalf("Watcom map: %+v, %v", size, err)
	}
}
