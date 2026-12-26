package contract

import (
	"reflect"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// TestSourceWhen (CP 6.5): a source_when predicate keeps a source out of the
// builds of lanes it does not match, parse-only consumers (lane "") still see
// it, and a bad predicate is rejected at load time.
func TestSourceWhen(t *testing.T) {
	const backends = `, "sources": ["demo.c", "old.c"],
  "source_when": {"demo.c": {"u64_backend": "pair"}, "old.c": {"u64_backend": "native"}}`
	t.Run("selects_per_lane", func(t *testing.T) {
		m, err := LoadManifest(writeManifestSlice(t, manifestJSON(2, "greenfield", "tartarus_core", backends)))
		if err != nil {
			t.Fatal(err)
		}
		for lane, want := range map[string][]string{
			"":             {"demo.c", "old.c"},
			"dos16":        {"demo.c"},
			"leon3-bare":   {"demo.c"},
			"analysis":     {"demo.c"},
			"x86_64-gcc":   {"old.c"},
			"x86_64-musl":  {"old.c"},
			"no-such-lane": {},
		} {
			if got := m.SourcesForLane(lane); !reflect.DeepEqual(got, want) && !(len(got) == 0 && len(want) == 0) {
				t.Errorf("SourcesForLane(%q) = %v, want %v", lane, got, want)
			}
		}
		if got := m.AllSources(); len(got) != 2 {
			t.Errorf("AllSources = %v, want both backends", got)
		}
		if when, ok := m.SourceCondition("./old.c"); !ok || when["u64_backend"] != "native" {
			t.Errorf("SourceCondition(./old.c) = %v, %v", when, ok)
		}
	})
	t.Run("unconditional_everywhere", func(t *testing.T) {
		m, err := LoadManifest(writeManifestSlice(t, manifestJSON(2, "greenfield", "tartarus_core", "")))
		if err != nil {
			t.Fatal(err)
		}
		if got := m.SourcesForLane("dos16"); !reflect.DeepEqual(got, []string{"demo.c"}) {
			t.Errorf("SourcesForLane(dos16) = %v", got)
		}
	})
	for name, tc := range map[string]struct{ extra, want string }{
		"not_listed":    {`, "source_when": {"x.c": {"u64_backend": "pair"}}`, `"x.c" is not listed in sources`},
		"unknown_field": {`, "source_when": {"demo.c": {"word_size": "64"}}`, `unknown lane field "word_size"`},
		"empty":         {`, "source_when": {"demo.c": {}}`, `must name at least one lane field`},
		"no_lane":       {`, "source_when": {"demo.c": {"u64_backend": "quad"}}`, `no lane matches`},
		// CP 7.13a: a lane's name is not a selection fact (STATE.md watch item (a)).
		"analysis_only": {`, "source_when": {"demo.c": {"name": "analysis"}}`, `unknown lane field "name"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := LoadManifest(writeManifestSlice(t, manifestJSON(2, "greenfield", "tartarus_core", tc.extra)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("v1_rejected", func(t *testing.T) {
		_, err := LoadManifest(writeManifestSlice(t, manifestJSON(1, "greenfield", "tartarus_core", `, "source_when": {"demo.c": {"u64_backend": "pair"}}`)))
		if err == nil || !strings.Contains(err.Error(), `"source_when" requires schema_version 2`) {
			t.Fatalf("err = %v", err)
		}
	})
}

// TestSourceWhenAsm (CP 7.13a): assembly may carry a source_when predicate;
// its effective predicate is asm_arch=<its name's token> AND that predicate;
// an explicit asm_arch that contradicts the name is refused; os_decl.<fn>
// keys validate; keys outside the selection facts are refused.
func TestSourceWhenAsm(t *testing.T) {
	mk := func(when map[string]map[string]string) *Manifest {
		return &Manifest{
			Name:       "demo",
			Sources:    []string{"demo.c", "fast.x86_64.S", "fast.i386.S", "fast.sparc.S", "fast.aarch64.S", "fast.dos16.asm", "fast.dos32.asm"},
			SourceWhen: when,
		}
	}
	gcc, _ := lanes.Get(lanes.LaneX8664GCC)
	clang, _ := lanes.Get(lanes.LaneX8664Clang)
	i386, _ := lanes.Get(lanes.LaneI386)
	leon, _ := lanes.Get(lanes.LaneLeon3Bare)
	dos, _ := lanes.Get(lanes.LaneDOS32)
	mingw, _ := lanes.Get(lanes.LaneWinLLP64MinGW)

	t.Run("token_selects", func(t *testing.T) {
		m := mk(nil)
		for _, tc := range []struct {
			l    lanes.Lane
			want []string
		}{
			{gcc, []string{"demo.c", "fast.x86_64.S"}},
			{leon, []string{"demo.c", "fast.sparc.S"}},
			{dos, []string{"demo.c", "fast.dos32.asm"}},
			{i386, []string{"demo.c", "fast.i386.S"}},
			{mingw, []string{"demo.c"}},
			{lanes.Lane{}, m.Sources}, // parse-only view: every source
		} {
			var got []string
			for _, s := range m.Sources {
				if m.SourceOnLaneFacts(s, tc.l) {
					got = append(got, s)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("%q: selected %v, want %v", tc.l.Name, got, tc.want)
			}
			// The lane's file set keeps assembly of every arch (export).
			if fs := m.SourcesForLaneFacts(tc.l); len(fs) != len(m.Sources) {
				t.Errorf("%q: file set %v, want every source", tc.l.Name, fs)
			}
		}
	})
	t.Run("asm_predicate", func(t *testing.T) {
		m := mk(map[string]map[string]string{"fast.x86_64.S": {"os_decl.write": "libc"}})
		if err := m.validateSourceWhen(); err != nil {
			t.Fatal(err)
		}
		if !m.SourceOnLaneFacts("fast.x86_64.S", gcc) {
			t.Error("x86_64-gcc (write libc) does not link fast.x86_64.S")
		}
		thunk, err := clang.WithFacts(map[string]string{"os_decl.write": "thunk"})
		if err != nil {
			t.Fatal(err)
		}
		if m.SourceOnLaneFacts("fast.x86_64.S", thunk) {
			t.Error("a lane with write=thunk links an asm file whose predicate says libc")
		}
		if m.SourceOnLaneFacts("fast.x86_64.S", leon) {
			t.Error("leon3 links x86_64 assembly")
		}
		// The export file set drops it only where its own predicate fails.
		if m.SourceInLaneSet("fast.x86_64.S", thunk) || !m.SourceInLaneSet("fast.x86_64.S", i386) {
			t.Error("file set of an asm predicate")
		}
		ok := mk(map[string]map[string]string{"fast.sparc.S": {"asm_arch": "sparc", "u64_backend": "pair"}})
		if err := ok.validateSourceWhen(); err != nil {
			t.Errorf("a consistent asm_arch was refused: %v", err)
		}
		future := mk(map[string]map[string]string{"fast.aarch64.S": {"u64_backend": "native"}})
		if err := future.validateSourceWhen(); err != nil {
			t.Errorf("a predicate on assembly for an arch no lane has yet was refused: %v", err)
		}
	})
	for name, tc := range map[string]struct {
		when map[string]map[string]string
		want string
	}{
		"contradicting_asm_arch": {map[string]map[string]string{"fast.x86_64.S": {"asm_arch": "sparc"}}, `asm_arch "sparc" contradicts the file name`},
		"unknown_os_decl":        {map[string]map[string]string{"demo.c": {"os_decl.printf": "libc"}}, `unknown lane field "os_decl.printf"`},
		"not_a_selection_fact":   {map[string]map[string]string{"demo.c": {"toolchain": "gcc"}}, `unknown lane field "toolchain"`},
		"empty_value":            {map[string]map[string]string{"demo.c": {"asm_arch": ""}}, `asm_arch needs a nonempty value`},
		// CP 7.13: a slice source keeps its whole predicate in the "some
		// lane matches" check (only tree sources drop their os_decl terms,
		// review B4), and os_decl values are closed.
		"os_decl_no_lane":       {map[string]map[string]string{"demo.c": {"os_decl.write": "thunk"}}, `no lane matches`},
		"os_decl_posix_no_lane": {map[string]map[string]string{"demo.c": {"os_backend": "posix", "os_decl.write": "thunk"}}, `no lane matches`},
		"os_decl_bad_value":     {map[string]map[string]string{"demo.c": {"os_decl.write": "maybe"}}, `want libc or thunk`},
	} {
		t.Run(name, func(t *testing.T) {
			err := mk(tc.when).validateSourceWhen()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("tree_source_thunk_without_a_lane", func(t *testing.T) {
		// No shipped lane marks write thunk; a profile can, so a tree
		// source (a generated thunk) with that predicate validates, but its
		// other terms must still match a lane.
		const thunk = "arch/linux/t_profile_write.x86_64.S"
		m := mk(map[string]map[string]string{thunk: {"os_backend": "posix", "os_decl.write": "thunk"}})
		m.TreeSources = []string{thunk}
		if err := m.validateSourceWhen(); err != nil {
			t.Fatal(err)
		}
		m.SourceWhen[thunk]["u64_backend"] = "nosuch"
		if err := m.validateSourceWhen(); err == nil || !strings.Contains(err.Error(), "no lane matches") {
			t.Fatalf("err = %v, want no lane matches", err)
		}
	})
	t.Run("os_decl_validates", func(t *testing.T) {
		m := mk(map[string]map[string]string{"demo.c": {"os_backend": "posix", "os_decl.write": "libc"}})
		if err := m.validateSourceWhen(); err != nil {
			t.Fatal(err)
		}
		if !m.SourceOnLaneFacts("demo.c", gcc) || m.SourceOnLaneFacts("demo.c", leon) {
			t.Error("os_decl.write=libc selection")
		}
	})
}
