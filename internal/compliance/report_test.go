package compliance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/compliance"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func cliOptions() compliance.Options {
	return compliance.Options{
		Gates: gates.AllGateNames(),
		Classify: func(g, tier string) (bool, string) {
			c := gates.Classify(g, tier)
			return c.Mode == gates.ModeSkip, c.Reason
		},
	}
}

func human(cr *diag.ComplianceReport) string {
	r := diag.Report{ReportSchema: 2, Status: diag.StatusPass, Phase: diag.PhaseVerify, Slice: cr.Slice, ComplianceReport: cr}
	return r.FormatHuman()
}

// stampedSlice writes header + one source + test, each stamped with tier.
func stampedSlice(t *testing.T, name, tier, body string) (string, *contract.Manifest) {
	t.Helper()
	dir := t.TempDir()
	st := "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=portable */"
	if tier != contract.CompliancePortable {
		st = "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=" + tier + " reason=needs " + tier + " */"
	}
	for f, b := range map[string]string{name + ".h": "int f(void);\n", name + ".c": body, "test_" + name + ".c": "int main(void) { return 0; }\n"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(st+"\n"+b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, &contract.Manifest{Name: name, Compliance: tier, ComplianceReason: "slice declared " + tier,
		Header: name + ".h", Sources: []string{name + ".c"}, Tests: []string{"test_" + name + ".c"}}
}

// TestBannerForNonPortable (CP 3.11): the c99_strict fixture prints the
// banner first, lists its non-portable files and the gates the matrix skips,
// and scores portable_ratio below 1. Extra shapes: c23_strict (expected
// constructs, no construct warnings, ratio from stamps alone), C++ (claim
// none), GNU C (claim from the extension inventory, fail closed without it).
func TestGnuClaimFollowsInventory(t *testing.T) {
	zero := compliance.Claim(contract.ComplianceGNU11Linux, &compliance.GNUInventory{Kinds: nil})
	if zero != "MISRA C:2025" {
		t.Fatalf("gnu11_linux with 0 extensions: compliance.Claim = %q, want \"MISRA C:2025\"", zero)
	}
	one := compliance.Claim(contract.ComplianceGNU11Linux, &compliance.GNUInventory{Kinds: []string{"__attribute__"}})
	if !strings.HasPrefix(one, "none (uses GNU extensions:") || !strings.Contains(one, "__attribute__") {
		t.Fatalf("gnu11_linux with __attribute__: compliance.Claim = %q, want none naming __attribute__", one)
	}
}

func TestBannerForNonPortable(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "nonportable_c99")
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	cr := compliance.Compute(dir, m, cliOptions())
	if cr.Portable || cr.PortableRatio >= 1 || len(cr.NonPortableFiles) != 2 || len(cr.SkippedGates) == 0 {
		t.Fatalf("c99_strict report: %+v", cr)
	}
	out := human(cr)
	if !strings.HasPrefix(out, "⚠ NON-PORTABLE COMPLIANT: npc99 is tier c99_strict (") ||
		!strings.Contains(out, "portable_ratio=0%") || !strings.Contains(out, "npc99.c (c99_strict)") ||
		!strings.Contains(out, "L2-dos:") || strings.Contains(out, "test_npc99.c") {
		t.Fatalf("banner:\n%s", out)
	}

	// c23_strict: tier banner, expected constructs, no construct-class
	// warnings, ratio from stamps alone (2 non-portable of 2 = 0%).
	d23, m23 := stampedSlice(t, "c23s", "c23_strict", "int *p = nullptr;\n")
	cr = compliance.Compute(d23, m23, cliOptions())
	out = human(cr)
	if !strings.Contains(out, "is tier c23_strict (slice declared c23_strict)") || !strings.Contains(out, "expected for this tier: nullptr, constexpr") ||
		!strings.Contains(out, "claim: none (C23 is outside MISRA C:2025 scope)") || strings.Contains(out, "(MODERN_C)") || strings.Contains(out, "(GNU_EXT)") ||
		cr.PortableRatio != 0 || len(cr.NonPortableFiles) != 2 {
		t.Fatalf("c23_strict banner:\n%s\n%+v", out, cr)
	}
	for _, f := range cr.NonPortableFiles {
		if f.Profile != "c23_strict" {
			t.Fatalf("a c23 file is listed by its stamp, never by a scanner class: %+v", f)
		}
	}

	// C++: no MISRA C claim (tier not loadable before CP 4.6a, built in memory).
	dx, mx := stampedSlice(t, "cx", "cxx17_strict", "int f(void) { return 0; }\n")
	if out = human(compliance.Compute(dx, mx, cliOptions())); !strings.Contains(out, "claim: none (MISRA C:2025 does not cover C++)") {
		t.Fatalf("C++ banner:\n%s", out)
	}

	// GNU C: claim only while the inventory counts zero uses.
	dg, mg := stampedSlice(t, "gn", "gnu11_linux", "int f(void) { return 0; }\n")
	for _, tc := range []struct {
		inv  *compliance.GNUInventory
		want string
	}{
		{nil, "claim: none (GNU extension inventory not run"},
		{&compliance.GNUInventory{}, "claim: MISRA C:2025"},
		{&compliance.GNUInventory{Kinds: []string{"statement expressions", "typeof"}}, "claim: none (uses GNU extensions: statement expressions, typeof)"},
	} {
		opt := cliOptions()
		opt.GNU = tc.inv
		if out = human(compliance.Compute(dg, mg, opt)); !strings.Contains(out, tc.want) {
			t.Fatalf("GNU banner want %q:\n%s", tc.want, out)
		}
	}
}

// TestNoBannerForPortable (CP 3.11): examples/ringbuf (v1 stamps) is fully
// portable: one quiet portable_ratio=100% line and no banner.
func TestNoBannerForPortable(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "ringbuf")
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	cr := compliance.Compute(dir, m, cliOptions())
	out := human(cr)
	if !cr.Portable || cr.PortableRatio != 1 || len(cr.NonPortableFiles) != 0 || len(cr.SkippedGates) != 0 ||
		strings.Contains(out, "NON-PORTABLE") || !strings.Contains(out, "  portable_ratio=100%\n") {
		t.Fatalf("portable report %+v:\n%s", cr, out)
	}
}

// TestPortableRatioMixed: mixed stamps, an unstamped file, assembly and
// tests excluded, rounding down.
func TestPortableRatioMixed(t *testing.T) {
	dir := t.TempDir()
	v := version.Number
	files := map[string]string{
		"m.h":      "/* @tartarus-file version=" + v + " schema=2 env=freestanding mem=no_alloc compliance=portable */\n",
		"a.c":      "/* @tartarus-file version=" + v + " schema=1 env=freestanding mem=no_alloc */\n",
		"b.c":      "/* @tartarus-file version=" + v + " schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=x y */\n",
		"c.c":      "int c;\n",
		"k.S":      "/* @tartarus-asm arch=x86_64 */\n",
		"test_m.c": "int main(void) { return 0; }\n",
	}
	for f, b := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := &contract.Manifest{Name: "m", Header: "m.h", Sources: []string{"a.c", "b.c", "c.c", "k.S"}, Tests: []string{"test_m.c"}}
	cr := compliance.Compute(dir, m, compliance.Options{})
	if cr.PortableRatio != 0.5 || len(cr.NonPortableFiles) != 2 || cr.RatioPercent() != 50 {
		t.Fatalf("ratio %+v", cr)
	}
	if cr.NonPortableFiles[0].Reason != "x y" || cr.NonPortableFiles[1].Profile != "unstamped" {
		t.Fatalf("files %+v", cr.NonPortableFiles)
	}
	if got := (&diag.ComplianceReport{PortableRatio: 2.0 / 3.0}).RatioPercent(); got != 66 {
		t.Fatalf("2/3 must print 66%%, got %d", got)
	}
	if compliance.Ratio(0, 0) != 1 {
		t.Fatal("no sources scores 1")
	}
}
