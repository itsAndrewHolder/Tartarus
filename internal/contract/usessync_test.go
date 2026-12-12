package contract

import "testing"

// TestUsesSync: a pure slice links the sync backend only through a
// concurrent dependency (CP 7.18, t_spill on t_page_policy).
func TestUsesSync(t *testing.T) {
	pure := &Manifest{Concurrency: "pure"}
	conc := &Manifest{Concurrency: "concurrent"}
	cases := []struct {
		name string
		m    *Manifest
		deps []ResolvedDep
		want bool
	}{
		{"nil", nil, nil, false},
		{"pure_alone", pure, nil, false},
		{"concurrent_alone", conc, nil, true},
		{"pure_dep_pure", pure, []ResolvedDep{{Name: "a", Manifest: pure}}, false},
		{"pure_dep_concurrent", pure, []ResolvedDep{{Name: "a", Manifest: pure}, {Name: "b", Manifest: conc}}, true},
		{"dep_without_manifest", pure, []ResolvedDep{{Name: "a"}}, false},
	}
	for _, c := range cases {
		if got := UsesSync(c.m, c.deps); got != c.want {
			t.Errorf("%s: UsesSync = %v, want %v", c.name, got, c.want)
		}
	}
}
