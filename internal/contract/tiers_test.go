package contract

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTierRankTable pins the six-rung ladder (D2 lock 4, U9/U10).
func TestTierRankTable(t *testing.T) {
	want := map[string]int{
		"portable": 0, "c89_lp64": 1,
		"c99_strict": 2, "c11_strict": 2, "c17_strict": 2, "c23_strict": 2,
		"gnu99_linux": 3, "gnu11_linux": 3, "gnu17_linux": 3, "gnu11_kernel": 3,
		"cxx17_strict": 4, "cxx20_strict": 4, "cxx23_strict": 4,
		"gnu++17_linux": 5, "gnu++20_linux": 5, "gnu++23_linux": 5,
	}
	for name, r := range want {
		if got, ok := TierRank(name); !ok || got != r {
			t.Errorf("TierRank(%s) = %d,%v, want %d", name, got, ok, r)
		}
	}
	if len(tierRanks) != len(want) {
		t.Errorf("ladder has %d names, want %d", len(tierRanks), len(want))
	}
	for _, c := range ComplianceNames {
		if _, ok := TierRank(c); !ok {
			t.Errorf("compliance %s is not on the ladder", c)
		}
	}
	if _, ok := TierRank("c90"); ok {
		t.Error("unknown tier ranked")
	}
}

func mm(name, compliance, triage string) *Manifest {
	return &Manifest{Name: name, Compliance: compliance, Triage: triage}
}

func TestCheckTierContagionEdges(t *testing.T) {
	core := "tartarus_core"
	q := triageQuarantine
	cases := []struct {
		from, to *Manifest
		bad      bool
	}{
		{mm("a", "portable", core), mm("b", "c99_strict", core), true},
		{mm("a", "c89_lp64", core), mm("b", "gnu11_linux", core), true},
		{mm("a", "c23_strict", core), mm("b", "gnu11_linux", core), true},
		{mm("a", "gnu11_linux", core), mm("b", "cxx17_strict", core), true}, // C never depends on C++
		{mm("a", "gnu11_linux", core), mm("b", "portable", core), false},
		{mm("a", "c23_strict", core), mm("b", "portable", core), false},
		{mm("a", "c23_strict", core), mm("b", "c99_strict", core), false}, // Tier 2 peers
		{mm("a", "c99_strict", core), mm("b", "c23_strict", core), false},
		{mm("a", "cxx17_strict", core), mm("b", "gnu11_linux", core), false},
		{mm("a", "", core), mm("b", "", core), false}, // omitted means portable
		{mm("a", "portable", core), mm("b", "portable", q), true},
		{mm("a", "portable", q), mm("b", "portable", q), false},
		{mm("a", "portable", core), mm("b", "nonsense", core), true},
	}
	for _, tc := range cases {
		got := checkTierContagion([]depEdge{{from: tc.from, to: tc.to}})
		if (len(got) > 0) != tc.bad {
			t.Errorf("%s(%s,%s) -> %s(%s,%s): got %v, want bad=%v", tc.from.Name, tc.from.Compliance, tc.from.Triage,
				tc.to.Name, tc.to.Compliance, tc.to.Triage, got, tc.bad)
		}
		for _, e := range got {
			if !strings.Contains(e.Message(), `"a"`) || !strings.Contains(e.Message(), `"b"`) {
				t.Errorf("message must name both slices: %s", e.Message())
			}
		}
	}
}

// TestContagionBothReasons: an edge that is both less portable and
// quarantined gives one diagnostic naming both rules, with the quarantine hint.
func TestContagionBothReasons(t *testing.T) {
	got := CheckDepEdge(mm("app", "c17_strict", "tartarus_core"), mm("vendor", "gnu11_linux", triageQuarantine))
	if len(got) != 1 || !strings.Contains(got[0].Why, "rank 3 > 2") || !strings.Contains(got[0].Why, "quarantine") ||
		!strings.Contains(got[0].Hint(), "foreign_quarantine shell") || got[0].ToTier != "gnu11_linux" {
		t.Fatalf("want one edge with both reasons, got %+v", got)
	}
}

func setTier(t *testing.T, dir, compliance string) {
	t.Helper()
	p := filepath.Join(dir, ManifestFilename)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	raw["schema_version"] = 2
	raw["compliance"] = compliance
	if compliance != CompliancePortable {
		raw["compliance_reason"] = "test slice needs " + compliance
	}
	out, _ := json.MarshalIndent(raw, "", "  ")
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestResolveDepsTierContagionTransitive: a breach two levels below the root
// is found, and an edge to an already visited slice (a diamond) is checked.
func TestResolveDepsTierContagionTransitive(t *testing.T) {
	root := t.TempDir()
	c := makeTestSlice(t, root, "c", nil, false)
	setTier(t, c, "c99_strict")
	b := makeTestSlice(t, root, "b", []string{"../c"}, false)
	setTier(t, b, "portable")
	a := makeTestSlice(t, root, "a", []string{"../b"}, false)
	setTier(t, a, "portable")
	m, err := LoadManifest(a)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ResolveDeps(a, m)
	var tc *TierContagionError
	if !errors.As(err, &tc) || len(tc.Edges) != 1 || tc.Edges[0].From != "b" || tc.Edges[0].To != "c" {
		t.Fatalf("want one edge b -> c, got %v", err)
	}
	if filepath.Base(tc.Edges[0].FromDir) != "b" {
		t.Fatalf("edge must point at b's directory, got %q", tc.Edges[0].FromDir)
	}

	// The same dependency reached through a symlink is one edge, one
	// diagnostic (the manifest itself rejects a repeated path).
	root2 := t.TempDir()
	x := makeTestSlice(t, root2, "x", nil, false)
	setTier(t, x, "gnu11_linux")
	if err := os.Symlink(x, filepath.Join(root2, "xl")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	y := makeTestSlice(t, root2, "y", []string{"../x", "../xl"}, false)
	setTier(t, y, "portable")
	my, err := LoadManifest(y)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ResolveDeps(y, my); !errors.As(err, &tc) || len(tc.Edges) != 1 {
		t.Fatalf("want one deduplicated edge, got %v", err)
	}

	// Diamond: d (c99) -> e (portable) and d -> f (c99) -> e; then f -> g (gnu)
	// reached a second time through e's sibling is still checked.
	root = t.TempDir()
	g := makeTestSlice(t, root, "g", nil, false)
	setTier(t, g, "gnu11_linux")
	e := makeTestSlice(t, root, "e", []string{"../g"}, false)
	setTier(t, e, "gnu11_linux")
	f := makeTestSlice(t, root, "f", []string{"../g"}, false)
	setTier(t, f, "c99_strict")
	d := makeTestSlice(t, root, "d", []string{"../e", "../f"}, false)
	setTier(t, d, "gnu17_linux")
	m, err = LoadManifest(d)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ResolveDeps(d, m)
	if !errors.As(err, &tc) || len(tc.Edges) != 1 || tc.Edges[0].From != "f" || tc.Edges[0].To != "g" {
		t.Fatalf("want one edge f -> g (g already visited via e), got %v", err)
	}
}

func TestStampOnlyChange(t *testing.T) {
	v1 := "/* @tartarus-file version=x schema=1 env=freestanding mem=no_alloc */\nint a;\n"
	v2 := "/* @tartarus-file version=y schema=2 env=freestanding mem=no_alloc compliance=portable */\nint a;\n"
	ok := func(next string) bool { return StampOnlyChange([]byte(v1), []byte(next), "y", "portable", "") }
	if !ok(v2) {
		t.Fatal("exact stamp-only change rejected")
	}
	crlf := strings.ReplaceAll(v1, "\n", "\r\n")
	if !StampOnlyChange([]byte(crlf), []byte(strings.ReplaceAll(v2, "\n", "\r\n")), "y", "portable", "") {
		t.Fatal("CRLF stamp-only change rejected")
	}
	for _, bad := range []string{
		v1, // no-op is not a migration
		strings.Replace(v2, "int a;", "int b;", 1),
		strings.Replace(v2, "env=freestanding", "env=hosted", 1),
		strings.Replace(v2, " */", " */ int evil;", 1),
		strings.Replace(v2, "version=y", "version=z", 1),
		strings.TrimSuffix(v2, "\n"),
		"/* @tartarus-file version=y schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=r */\nint a;\n",
	} {
		if ok(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}
