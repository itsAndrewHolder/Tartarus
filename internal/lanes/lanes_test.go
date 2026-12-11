package lanes_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// laneNamesInOrder is the registry order CP 3.3 fixes.
var laneNamesInOrder = []string{
	"analysis",
	"i386-gcc",
	"x86_64-gcc",
	"x86_64-clang",
	"x86_64-musl",
	"win-llp64-mingw",
	"win-llp64-clang-cl",
	"dos16",
	"dos32",
	"leon3-bare",
	"sparc-user",
	"sparc-kernel",
	"i386-kernel",
	// CP 7.13e: appended, so the earlier order is unchanged.
	"sparc64-user",
	"sparc64-kernel",
}

func TestRegistry(t *testing.T) {
	all := lanes.All()
	if len(all) != len(laneNamesInOrder) {
		t.Fatalf("registry has %d lanes, want %d", len(all), len(laneNamesInOrder))
	}

	models := map[string]bool{
		lanes.DataModelI16LP32: true, lanes.DataModelILP32: true,
		lanes.DataModelLP64: true, lanes.DataModelLLP64: true,
	}
	endians := map[string]bool{lanes.EndianLittle: true, lanes.EndianBig: true}
	aligns := map[string]bool{
		lanes.AlignFaultsTrap: true, lanes.AlignFaultsLenient: true, lanes.AlignFaultsNone: true,
	}
	sources := map[string]bool{
		lanes.SourcePinned: true, lanes.SourceUserSupplied: true, lanes.SourceSubstitute: true,
	}

	seen := map[string]bool{}
	for _, l := range all {
		if l.Name == "" {
			t.Fatalf("lane with an empty name: %+v", l)
		}
		if seen[l.Name] {
			t.Fatalf("duplicate lane name %q", l.Name)
		}
		seen[l.Name] = true
		if !models[l.DataModel] {
			t.Fatalf("lane %q has invalid data_model %q", l.Name, l.DataModel)
		}
		if !endians[l.Endian] {
			t.Fatalf("lane %q has invalid endian %q", l.Name, l.Endian)
		}
		if !aligns[l.AlignFaults] {
			t.Fatalf("lane %q has invalid align_faults %q", l.Name, l.AlignFaults)
		}
		if !sources[l.ToolchainSource] {
			t.Fatalf("lane %q has invalid toolchain_source %q", l.Name, l.ToolchainSource)
		}
		if l.Arch == "" {
			t.Fatalf("lane %q declares no arch", l.Name)
		}
		if l.Toolchain == "" {
			t.Fatalf("lane %q declares no toolchain to probe", l.Name)
		}
		got, ok := lanes.Get(l.Name)
		if !ok || got.Name != l.Name {
			t.Fatalf("Get(%q) = %+v, %v; want the lane from All()", l.Name, got, ok)
		}
	}

	if _, ok := lanes.Get("pdp11"); ok {
		t.Fatal("Get must not invent a lane")
	}

	names := lanes.Names()
	if len(names) != len(all) {
		t.Fatalf("Names() has %d entries, All() has %d", len(names), len(all))
	}
	for i, want := range laneNamesInOrder {
		if names[i] != want {
			t.Fatalf("Names()[%d] = %q, want %q (registry order is part of the contract)", i, names[i], want)
		}
		if all[i].Name != want {
			t.Fatalf("All()[%d] = %q, want %q", i, all[i].Name, want)
		}
	}

	// D18: the clang-cl lane is the only user_supplied one; everything else that
	// ships in the pinned image must say so.
	cl, ok := lanes.Get(lanes.LaneWinLLP64ClangCL)
	if !ok {
		t.Fatalf("lane %q is missing", lanes.LaneWinLLP64ClangCL)
	}
	if cl.ToolchainSource != lanes.SourceUserSupplied {
		t.Fatalf("lane %q has toolchain_source %q, want %q", cl.Name, cl.ToolchainSource, lanes.SourceUserSupplied)
	}
	for _, l := range all {
		if l.Name == lanes.LaneWinLLP64ClangCL {
			continue
		}
		if l.ToolchainSource != lanes.SourcePinned {
			t.Fatalf("lane %q has toolchain_source %q, want %q", l.Name, l.ToolchainSource, lanes.SourcePinned)
		}
	}

	// Mutating a returned copy must not corrupt the registry.
	all[0].Name = "mutated"
	if got := lanes.Names()[0]; got != laneNamesInOrder[0] {
		t.Fatalf("All() must return a copy, but Names()[0] became %q", got)
	}
}

func TestEveryGateHasLane(t *testing.T) {
	gateNames := gates.AllGateNames()
	if len(gateNames) == 0 {
		t.Fatal("gate catalogue is empty")
	}
	known := map[string]bool{}
	for _, n := range lanes.Names() {
		known[n] = true
	}

	for _, gate := range gateNames {
		got := lanes.ForGate(gate, false)
		if len(got) == 0 {
			t.Fatalf("gate %q maps to no lane", gate)
		}
		for _, ln := range got {
			if !known[ln] {
				t.Fatalf("gate %q maps to unknown lane %q", gate, ln)
			}
		}
	}

	// Spot-check the lanes that are NOT analysis: a gate silently falling back to
	// the analysis lane must fail here, not just produce vague provenance.
	want := map[string][]string{
		"L1-gcc":            {lanes.LaneX8664GCC},
		"L1-c23-forward":    {lanes.LaneX8664GCC},
		"L1-clang":          {lanes.LaneX8664Clang},
		"L1-clang-tidy":     {lanes.LaneX8664Clang},
		"L2-dos":            {lanes.LaneDOS16, lanes.LaneDOS32},
		"L3-sparc-leon3":    {lanes.LaneLeon3Bare},
		"L3-sparc-user":     {lanes.LaneSPARCUser},
		"L3-sparc64-user":   {lanes.LaneSPARC64User},
		"L3-kernel":         {lanes.LaneSPARCKernel, lanes.LaneI386Kernel, lanes.LaneSPARC64Kernel},
		"L4-musl":           {lanes.LaneX8664Musl},
		"L4-win-llp64":      {lanes.LaneWinLLP64MinGW},
		"L4-gcc-O0":         {lanes.LaneX8664GCC},
		"L4-gcc-O2":         {lanes.LaneX8664GCC},
		"L4-clang-O0":       {lanes.LaneX8664Clang},
		"L4-clang-O2":       {lanes.LaneX8664Clang},
		"L4-coverage":       {lanes.LaneX8664Clang},
		"L4-msan":           {lanes.LaneX8664Clang},
		"L4-asan-ubsan":     {lanes.LaneX8664Clang},
		"L1-cppcheck-misra": {lanes.LaneAnalysis},
		"L1-tartarus-lint":  {lanes.LaneAnalysis},
		"L5-cbmc":           {lanes.LaneAnalysis},
	}
	for gate, lanesWant := range want {
		got := lanes.ForGate(gate, false)
		if strings.Join(got, ",") != strings.Join(lanesWant, ",") {
			t.Fatalf("ForGate(%q) = %v, want %v", gate, got, lanesWant)
		}
	}

	// ToolFor only overrides the lane default where a different tool runs.
	for gate, tool := range map[string]string{
		"L1-clang-tidy":     "clang-tidy-20",
		"L1-tartarus-lint":  "tartarus-lint",
		"L1-cppcheck-misra": "cppcheck",
		"L5-cbmc":           "cbmc",
	} {
		if got := lanes.ToolFor(gate); got != tool {
			t.Fatalf("ToolFor(%q) = %q, want %q", gate, got, tool)
		}
	}
	for _, gate := range []string{"L1-gcc", "L1-clang", "L4-win-llp64", "L0-manifest"} {
		if got := lanes.ToolFor(gate); got != "" {
			t.Fatalf("ToolFor(%q) = %q, want the lane default (empty)", gate, got)
		}
	}

	// An unknown gate still yields provenance instead of an empty list.
	if got := lanes.ForGate("L9-not-a-gate", false); len(got) != 1 || got[0] != lanes.LaneAnalysis {
		t.Fatalf("ForGate(unknown) = %v, want [analysis]", got)
	}
}

// writeTargetsSlice writes a minimal valid v2 slice whose manifest carries the
// given JSON array as targets (same shape as internal/contract's v2 fixtures).
func writeTargetsSlice(t *testing.T, targets string) string {
	t.Helper()
	dir := t.TempDir()
	body := fmt.Sprintf(`{
  "schema_version": 2,
  "name": "demo",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "Demo slice",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "unverified_boundary": "Caller buffer",
  "targets": %s
}`, targets)
	files := map[string]string{
		"tartarus.json": body,
		"demo.h":        "#ifndef DEMO_H\n#define DEMO_H\nint demo_fn(int x);\n#endif\n",
		"demo.c":        "#include \"demo.h\"\nint demo_fn(int x) { return x + 1; }\n",
		"test_demo.c":   "#include \"demo.h\"\nint main(void) { return demo_fn(1) == 2 ? 0 : 1; }\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func TestUnknownTargetRejected(t *testing.T) {
	if err := lanes.ValidateTargets([]string{"leon3-bare", "dos16"}); err != nil {
		t.Fatalf("known lanes must validate: %v", err)
	}
	if err := lanes.ValidateTargets(nil); err != nil {
		t.Fatalf("an empty target list must validate: %v", err)
	}

	err := lanes.ValidateTargets([]string{"leon3-bare", "pdp11"})
	if err == nil {
		t.Fatal("an unknown target must be rejected")
	}
	if msg := err.Error(); !strings.Contains(msg, "pdp11") {
		t.Fatalf("error %q must name the unknown target pdp11", msg)
	}
	if msg := err.Error(); !strings.Contains(msg, lanes.LaneLeon3Bare) {
		t.Fatalf("error %q must list the valid lane names", msg)
	}

	// The manifest path: a name that passes the 3.1 regex still has to be a lane.
	if _, err := contract.LoadManifest(writeTargetsSlice(t, `["leon3-bare", "dos16"]`)); err != nil {
		t.Fatalf("manifest with known targets must load: %v", err)
	}
	_, err = contract.LoadManifest(writeTargetsSlice(t, `["pdp11"]`))
	if err == nil {
		t.Fatal("manifest with targets [\"pdp11\"] must fail validation")
	}
	if msg := err.Error(); !strings.Contains(msg, "pdp11") {
		t.Fatalf("manifest error %q must name pdp11", msg)
	}
}

func TestWinLLP64TwoSources(t *testing.T) {
	withSDK := lanes.ForGate("L4-win-llp64", true)
	if len(withSDK) != 2 {
		t.Fatalf("ForGate(L4-win-llp64, sdkPresent=true) = %v, want two lanes", withSDK)
	}
	if withSDK[0] != lanes.LaneWinLLP64MinGW || withSDK[1] != lanes.LaneWinLLP64ClangCL {
		t.Fatalf("provenance order = %v, want [%s %s]", withSDK, lanes.LaneWinLLP64MinGW, lanes.LaneWinLLP64ClangCL)
	}

	mingw, ok := lanes.Get(withSDK[0])
	if !ok {
		t.Fatalf("lane %q is missing from the registry", withSDK[0])
	}
	clangCL, ok := lanes.Get(withSDK[1])
	if !ok {
		t.Fatalf("lane %q is missing from the registry", withSDK[1])
	}
	if mingw.ToolchainSource != lanes.SourcePinned {
		t.Fatalf("%q has source %q, want %q", mingw.Name, mingw.ToolchainSource, lanes.SourcePinned)
	}
	if clangCL.ToolchainSource != lanes.SourceUserSupplied {
		t.Fatalf("%q has source %q, want %q", clangCL.Name, clangCL.ToolchainSource, lanes.SourceUserSupplied)
	}
	if mingw.ToolchainSource == clangCL.ToolchainSource {
		t.Fatal("user_supplied provenance must never be merged with the pinned entry")
	}

	withoutSDK := lanes.ForGate("L4-win-llp64", false)
	if len(withoutSDK) != 1 || withoutSDK[0] != lanes.LaneWinLLP64MinGW {
		t.Fatalf("ForGate(L4-win-llp64, sdkPresent=false) = %v, want [%s]", withoutSDK, lanes.LaneWinLLP64MinGW)
	}

	// ForGate must hand back a copy: callers append to it.
	withSDK[0] = "mutated"
	if again := lanes.ForGate("L4-win-llp64", true); again[0] != lanes.LaneWinLLP64MinGW {
		t.Fatalf("ForGate must return a copy, got %v", again)
	}
}
