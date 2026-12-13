package gates

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

func u64BackendManifest() *contract.Manifest {
	return &contract.Manifest{
		Name:    "t_u64",
		Sources: []string{"t_u64_pair.c", "t_u64_native.c"},
		SourceWhen: map[string]map[string]string{
			"t_u64_pair.c":   {"u64_backend": "pair"},
			"t_u64_native.c": {"u64_backend": "native"},
		},
	}
}

// TestU64BackendSources (CP 6.5): each lane's build gets exactly one t_u64
// backend, parse-only gates get both, and asm-check skips the other one.
func TestU64BackendSources(t *testing.T) {
	m := u64BackendManifest()
	dir := "/s"
	for _, l := range lanes.All() {
		if l.Name == lanes.LaneAnalysis {
			continue
		}
		want := filepath.Join(dir, "t_u64_pair.c")
		if l.U64Backend == lanes.U64Native {
			want = filepath.Join(dir, "t_u64_native.c")
		}
		if got := sliceSourcePaths(dir, m, l.Name); !reflect.DeepEqual(got, []string{want}) {
			t.Errorf("%s: sources %v, want [%s]", l.Name, got, want)
		}
		if !sourcePathOnLane(dir, m, want, l.Name) {
			t.Errorf("%s: asm-check would skip its own backend %s", l.Name, want)
		}
		if sourcePathOnLane(dir, m, filepath.Join(dir, "t_u64.h"), l.Name) == false {
			t.Errorf("%s: the header must be inspected on every lane", l.Name)
		}
	}
	if got := sliceSourcePaths(dir, m, ""); len(got) != 2 {
		t.Errorf("parse-only sources %v, want both backends", got)
	}
}

// TestL4ProfilesShareSources: RunLayer4 builds one input list (as for
// x86_64-gcc) for every layer4Profiles lane, which is right only while those
// lanes agree on every field a backend predicate uses (CP 7.13a: every
// selection fact, so asm_arch and each os_decl.<fn> too: the musl and glibc
// tables must not differ while they share one build).
func TestL4ProfilesShareSources(t *testing.T) {
	ref, _ := lanes.Get(lanes.LaneX8664GCC)
	keys := append([]string{"data_model", "arch", "endian", "sync_backend"}, lanes.SelectionFactKeys()...)
	for _, p := range layer4Profiles() {
		for _, name := range lanes.ForGate(p.Gate, false) {
			l, _ := lanes.Get(name)
			for _, key := range keys {
				a, _ := ref.Field(key)
				b, _ := l.Field(key)
				if a != b {
					t.Errorf("%s (lane %s) differs from x86_64-gcc on %s: %q vs %q; give RunLayer4 per-profile inputs", p.Gate, name, key, b, a)
				}
			}
		}
	}
}

// TestBackendVariants: a slice with backend sources is proved once per
// backend; a slice without one keeps the single analysis run.
func TestBackendVariants(t *testing.T) {
	got := backendVariants(u64BackendManifest())
	if len(got) != 2 {
		t.Fatalf("variants %+v, want pair and native", got)
	}
	labels := map[string]bool{}
	for _, v := range got {
		labels[v.label] = true
		srcs := sliceSourcePaths("/s", u64BackendManifest(), v.lane)
		if len(srcs) != 1 || filepath.Base(srcs[0]) != v.label {
			t.Errorf("variant %+v compiles %v", v, srcs)
		}
	}
	if !labels["t_u64_pair.c"] || !labels["t_u64_native.c"] {
		t.Errorf("variant labels %v", labels)
	}
	plain := &contract.Manifest{Sources: []string{"a.c"}}
	if v := backendVariants(plain); len(v) != 1 || v[0].lane != lanes.LaneAnalysis || v[0].label != "" {
		t.Errorf("plain slice variants %+v", v)
	}
}

// TestParseAsmOps: moves, returns and padding do not count; one lea or one
// imul is one op; OMF listings count the same way.
func TestParseAsmOps(t *testing.T) {
	elf := `
0000000000000000 <t_u64_add>:
   0:	lea    (%rsi,%rdi,1),%rax
   4:	ret
   5:	data16 cs nopw 0x0(%rax,%rax,1)
  10:	endbr64

0000000000000020 <t_u64_mul_32x32>:
  20:	mov    %edi,%eax
  22:	mov    %esi,%esi
  24:	imul   %rsi,%rax
  28:	ret

0000000000000030 <t_u64_divmod_u32>:
  30:	test   %esi,%esi
  32:	je     40 <t_u64_divmod_u32+0x10>
  34:	call   0 <t_assert>
			35: R_X86_64_PLT32	t_assert-0x4
  39:	div    %rsi
  3c:	ret
`
	ops := parseAsmOps(elf, false)
	if n, ok := hotAsmOps(ops, "t_u64_add", false); !ok || n != 1 {
		t.Errorf("add ops %d %v, want 1", n, ok)
	}
	if n, ok := hotAsmOps(ops, "t_u64_mul_32x32", false); !ok || n != 1 {
		t.Errorf("mul ops %d %v, want 1", n, ok)
	}
	if n, _ := hotAsmOps(ops, "t_u64_divmod_u32", false); n != 4 {
		t.Errorf("divmod ops %d, want 4 (test, je, call, div)", n)
	}
	if _, ok := hotAsmOps(ops, "t_u64_sub", false); ok {
		t.Error("absent symbol reported as found")
	}
	omf := `
0000                t_u64_add_:
0000    01 D8                     ADD         AX,BX
0002    11 CA                     ADC         DX,CX
0004    C3                        RET
Routine Size: 5 bytes
`
	if n, ok := hotAsmOps(parseAsmOps(omf, true), "t_u64_add", true); !ok || n != 2 {
		t.Errorf("OMF add ops %d %v, want 2", n, ok)
	}
}

// TestBuildUnitsPerLane: `tartarus build` links one backend per lane.
func TestBuildUnitsPerLane(t *testing.T) {
	m := u64BackendManifest()
	for lane, want := range map[string]string{lanes.LaneX8664GCC: "t_u64_native.c", lanes.LaneDOS16: "t_u64_pair.c", lanes.LaneLeon3Bare: "t_u64_pair.c"} {
		units := collectBuildUnits("/s", m, lane)
		if len(units) != 1 || units[0].RelPath != want {
			t.Errorf("%s: build units %+v, want only %s", lane, units, want)
		}
	}
}
