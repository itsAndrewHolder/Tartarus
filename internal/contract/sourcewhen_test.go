package contract

import (
	"reflect"
	"strings"
	"testing"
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
		"analysis_only": {`, "source_when": {"demo.c": {"name": "analysis"}}`, `no lane matches`},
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
