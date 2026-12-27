package gates

import (
	"github.com/itsAndrewHolder/Tartarus/internal/osgen"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestLaneProfileSelection (CP 7.13): check --lane-profile applies its
// os_decl facts in selectionLane only, and so reaches every selection
// helper: with testdata/lane_nodecl_write, each posix lane builds the
// write thunk for its CPU instead of the write wrapper, L5 gets a new
// variant and havocs t_os_sys_write, and uart/none lanes are unchanged.
// The thunk-only calls (the three time calls; CP 7.15: rt_sigaction, gettid,
// tgkill and pipe2), the signal handler files and the FP environment regops
// (CP 7.16) remain selected with and without a profile.
func TestLaneProfileSelection(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TARTARUS_ARCH_DIR", filepath.Join(root, "arch"))
	dir := filepath.Join(root, "core", "t_os")
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	base := backendVariants(m)
	// CP 8.21b (Path A): t_os has no assembly of its own; the CPU files are
	// the lane runtime, so its assembly inputs are none. L5 still havocs the
	// CPU files' globals for it (asmSymbols, linksLinuxRuntimeOS), and
	// neither depends on the lane profile (the profile selects C bindings).
	var timeSymbols []string
	for _, cpu := range osgen.CPUs {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(osgen.CPUFilePath("linux", cpu))))
		if err != nil {
			t.Fatal(err)
		}
		first, _, _ := strings.Cut(string(raw), "\n")
		_, list, _ := strings.Cut(first, "symbols=")
		for _, sym := range strings.Split(strings.TrimSuffix(strings.TrimSpace(list), " */"), ",") {
			if !slices.Contains(timeSymbols, sym) {
				timeSymbols = append(timeSymbols, sym)
			}
		}
	}
	slices.Sort(timeSymbols)
	if syms := asmSymbols(dir, m); !slices.Equal(syms, timeSymbols) {
		t.Fatalf("no profile: asm symbols %v, want %v", syms, timeSymbols)
	}
	shipped := map[string][]string{}
	for _, l := range lanes.All() {
		if l.OSBackend == lanes.OSPosix {
			shipped[l.Name] = nil
		}
		if asm := laneAsmPaths(dir, m, l.Name); !slices.Equal(asm, shipped[l.Name]) {
			t.Fatalf("no profile: %s links %v, want %v", l.Name, asm, shipped[l.Name])
		}
	}

	facts, err := ReadLaneProfile(filepath.Join(root, "testdata", "lane_nodecl_write"))
	if err != nil {
		t.Fatal(err)
	}
	if got := EncodeLaneProfile(facts); !strings.Contains(got, "os_decl.write=thunk") {
		t.Fatalf("encoded profile %q", got)
	}
	back, err := DecodeLaneProfile(EncodeLaneProfile(facts))
	if err != nil || len(back) != len(facts) {
		t.Fatalf("decode: %v %v", back, err)
	}
	restore, err := SetLaneProfile(facts)
	if err != nil {
		t.Fatal(err)
	}
	defer restore()
	for _, l := range lanes.All() {
		asm := laneAsmPaths(dir, m, l.Name)
		srcs := sliceSourcePaths(dir, m, l.Name)
		hasWrapper := slices.Contains(srcs, filepath.Join(dir, "t_os_sys_write_libc.c"))
		hasBinding := slices.Contains(srcs, filepath.Join(dir, "t_os_sys_write_sys.c"))
		if l.OSBackend == lanes.OSPosix {
			if want := shipped[l.Name]; !slices.Equal(asm, want) || hasWrapper || !hasBinding {
				t.Errorf("%s: asm %v, write wrapper built %v, binding built %v; want %v, the binding and no wrapper", l.Name, asm, hasWrapper, hasBinding, want)
			}
			if !slices.Contains(srcs, filepath.Join(dir, "t_os_sys_read_libc.c")) {
				t.Errorf("%s: the read wrapper is gone", l.Name)
			}
		} else if len(asm) != 0 || hasWrapper || hasBinding {
			t.Errorf("%s (os_backend %s): asm %v, write wrapper %v, binding %v", l.Name, l.OSBackend, asm, hasWrapper, hasBinding)
		}
	}
	if syms := asmSymbols(dir, m); !slices.Equal(syms, timeSymbols) {
		t.Errorf("profile: asm symbols %v, want %v", syms, timeSymbols)
	}
	if got := backendVariants(m); len(got) != len(base) {
		// The posix variant changes its label (no write wrapper); the count
		// stays one per distinct selection.
		t.Errorf("profile: %d variants %v, want %d", len(got), got, len(base))
	} else if slices.Equal(got, base) {
		t.Errorf("profile: variants unchanged %v", got)
	}
	if _, err := SetLaneProfile(map[string]string{"os_decl.printf": "thunk"}); err == nil {
		t.Error("an unknown os_decl function was accepted")
	}
	if _, err := DecodeLaneProfile("os_decl.write"); err == nil {
		t.Error("a pair without = was accepted")
	}
}

// TestOSThunksMissing (CP 7.13, T-DOCTOR-OS-THUNK): a thunk function is
// served on every posix lane's CPU, and one with no row is reported.
func TestOSThunksMissing(t *testing.T) {
	archRoot := filepath.Join("..", "..", "arch")
	for _, l := range lanes.All() {
		if l.OSBackend != lanes.OSPosix {
			continue
		}
		if miss := osThunksMissing(archRoot, l, []string{"write", "_exit"}); len(miss) != 0 {
			t.Errorf("%s: %v", l.Name, miss)
		}
	}
	l, _ := lanes.Get(lanes.LaneX8664GCC)
	l.AsmArch = "aarch64"
	if miss := osThunksMissing(archRoot, l, []string{"write"}); len(miss) != 1 || !strings.Contains(miss[0], "no linux aarch64 row") {
		t.Errorf("aarch64: %v", miss)
	}
}

// TestLaneProfileRefusals (CP 7.13, review B1 and B13): a profile is
// checked against every posix lane before it is active, and a profile file
// with a key that is neither metadata nor an os_decls function is refused
// with a message that names the profile, not a lane fact.
func TestLaneProfileRefusals(t *testing.T) {
	for name, tc := range map[string]struct{ table, want string }{
		"unknown_key":  {`{"lane": "x", "notes": "typo", "write": "thunk"}`, `unknown key "notes"`},
		"bad_value":    {`{"write": "maybe"}`, `want libc or thunk`},
		"no_function":  {`{"lane": "x", "comment": "only metadata"}`, `names no function`},
		"not_a_string": {`{"write": 1}`, `cannot unmarshal`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, LaneProfileFile), []byte(tc.table), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := ReadLaneProfile(dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	if _, err := SetLaneProfile(map[string]string{"asm_arch": "sparc"}); err == nil {
		t.Fatal("SetLaneProfile accepted a fact other than os_decl.<fn>")
	}
	if v, _ := selectionLane(lanes.LaneX8664GCC).Fact("os_decl.write"); v != lanes.OSDeclLibc {
		t.Fatalf("a refused profile changed the lane: os_decl.write = %q", v)
	}
	if _, err := DecodeLaneProfile("os_decl.write=thunk,os_decl.nosuch=libc"); err == nil {
		t.Fatal("DecodeLaneProfile accepted an unknown function")
	}
}

// TestTreeSourceDrift (CP 7.13, review B8): L1 refuses a tree source whose
// copy in the image's arch directory differs from, or is missing next to,
// the copy built into Tartarus that the lock pins.
func TestTreeSourceDrift(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	const ts = "arch/linux/t_os_sys.x86_64.S"
	t.Setenv("TARTARUS_ARCH_DIR", filepath.Join(root, "arch"))
	if d, drift := treeSourceDrift(ts); drift {
		t.Fatalf("the repository's arch tree drifts: %v", d.Message)
	}
	fake := t.TempDir()
	t.Setenv("TARTARUS_ARCH_DIR", fake)
	if d, drift := treeSourceDrift(ts); !drift || d.RuleID != "T-L1-ASM-TREE-DRIFT" || !strings.Contains(d.Message, "missing") {
		t.Fatalf("missing copy: drift %v, %+v", drift, d)
	}
	if err := os.MkdirAll(filepath.Join(fake, "linux"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ts)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fake, "linux", "t_os_sys.x86_64.S"), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if d, drift := treeSourceDrift(ts); !drift || !strings.Contains(d.Message, "differs") {
		t.Fatalf("changed copy: drift %v, %+v", drift, d)
	}
}
