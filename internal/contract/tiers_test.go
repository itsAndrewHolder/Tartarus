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

// TestAdoptedNotTier0Dependency enforces Q10 for CP 4.9: adopted-mode projects
// carry no compliance tier and are never Tier 0, so no Tier 0-5 slice may
// depend on an adopted project (only another adopted project or a
// foreign_quarantine shell may).
func TestAdoptedNotTier0Dependency(t *testing.T) {
	adopted := &Manifest{Name: "legacy_proj", Mode: ModeAdopted, Triage: "adopted"}
	if got := adopted.EffectiveCompliance(); got != "" {
		t.Fatalf("adopted EffectiveCompliance() = %q, want empty (never Tier 0)", got)
	}

	// Direct edge checks: Tier 0 through Tier 5 must all reject depending on adopted.
	for _, tier := range []string{
		CompliancePortable,
		ComplianceC89LP64,
		ComplianceC99Strict,
		ComplianceC17Strict,
		ComplianceC23Strict,
		ComplianceGNU11Linux,
		ComplianceCxx17Strict,
		ComplianceGnuxx17Linux,
	} {
		from := &Manifest{Name: "slice_" + tier, Mode: ModeGreenfield, Triage: "tartarus_core", Compliance: tier}
		edges := CheckDepEdge(from, adopted)
		if len(edges) != 1 || !edges[0].Adopted {
			t.Fatalf("%s -> adopted: got %+v, want 1 edge with Adopted=true", tier, edges)
		}
		if !strings.Contains(edges[0].Message(), "adopted") {
			t.Errorf("%s -> adopted message should mention adopted: %s", tier, edges[0].Message())
		}
		if !strings.Contains(edges[0].Hint(), "adopted") {
			t.Errorf("%s -> adopted hint should mention adopted: %s", tier, edges[0].Hint())
		}
	}

	// Allowed edges: adopted -> adopted, quarantine -> adopted, adopted -> Tier 0, adopted -> quarantine.
	qShell := &Manifest{Name: "qshell", Mode: ModeBrownfield, Triage: triageQuarantine}
	tier0 := &Manifest{Name: "core_t0", Mode: ModeGreenfield, Triage: "tartarus_core", Compliance: CompliancePortable}
	adopted2 := &Manifest{Name: "legacy_app", Mode: ModeAdopted, Triage: "adopted"}
	for _, pair := range [][2]*Manifest{
		{adopted2, adopted},
		{qShell, adopted},
		{adopted2, tier0},
		{adopted2, qShell},
	} {
		if edges := CheckDepEdge(pair[0], pair[1]); len(edges) != 0 {
			t.Errorf("%s -> %s should be allowed, got %+v", pair[0].Name, pair[1].Name, edges)
		}
	}

	// End-to-end ResolveDeps on disk: a Tier 0 slice declaring an adopted project
	// in deps must be rejected with TierContagionError (Adopted=true).
	root := t.TempDir()
	adDir := filepath.Join(root, "ad_proj")
	if err := os.MkdirAll(adDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(adDir, "compile_commands.json"), []byte(`[{"directory":".","file":"a.c","arguments":["gcc","-c","a.c"]}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	adManifest := `{
  "schema_version": 2,
  "name": "ad_proj",
  "mode": "adopted",
  "triage": "adopted",
  "purpose": "Adopted legacy library",
  "env": "hosted",
  "adopted": {
    "compdb": "compile_commands.json",
    "test_cmd": "./test_ad"
  },
  "unverified_boundary": "Whole adopted project; not Tier 0"
}`
	if err := os.WriteFile(filepath.Join(adDir, ManifestFilename), []byte(adManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	// Verify LoadManifest accepts valid adopted manifest and rejects compliance on adopted.
	loadedAd, err := LoadManifest(adDir)
	if err != nil {
		t.Fatalf("LoadManifest(adopted) failed: %v", err)
	}
	if !loadedAd.IsAdopted() {
		t.Fatal("loadedAd.IsAdopted() = false, want true")
	}
	badAdDir := filepath.Join(root, "bad_ad")
	if err := os.MkdirAll(badAdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(badAdDir, "compile_commands.json"), []byte(`[{"directory":".","file":"a.c","arguments":["gcc","-c","a.c"]}]`), 0o644)
	_ = os.WriteFile(filepath.Join(badAdDir, ManifestFilename), []byte(`{
  "schema_version": 2,
  "name": "bad_ad",
  "mode": "adopted",
  "compliance": "portable",
  "purpose": "Invalid adopted with tier",
  "adopted": {"compdb": "compile_commands.json", "test_cmd": "./t"},
  "unverified_boundary": "none"
}`), 0o644)
	if _, err := LoadManifest(badAdDir); err == nil || !strings.Contains(err.Error(), "compliance") {
		t.Fatalf("expected adopted manifest with compliance to be rejected, got %v", err)
	}

	t0Dir := makeTestSlice(t, root, "t0_slice", []string{"../ad_proj"}, false)
	setTier(t, t0Dir, CompliancePortable)
	m, err := LoadManifest(t0Dir)
	if err != nil {
		t.Fatalf("LoadManifest(t0_slice) failed: %v", err)
	}
	_, err = ResolveDeps(t0Dir, m)
	var tc *TierContagionError
	if !errors.As(err, &tc) || len(tc.Edges) != 1 || !tc.Edges[0].Adopted || tc.Edges[0].From != "t0_slice" || tc.Edges[0].To != "ad_proj" {
		t.Fatalf("expected TierContagionError(Adopted=true) for t0_slice -> ad_proj, got %v", err)
	}
}
