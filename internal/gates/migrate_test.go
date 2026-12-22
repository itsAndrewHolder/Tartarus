package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func copyDirForMigrateTest(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatalf("copyDir(%s -> %s): %v", src, dst, err)
	}
}

func hashTreeForMigrateTest(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		out[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatalf("hashTree(%s): %v", root, err)
	}
	return out
}

func TestMigrateDryRunChangesNothing(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "migrate_c99")
	tmp := t.TempDir()
	copyDirForMigrateTest(t, src, tmp)

	before := hashTreeForMigrateTest(t, tmp)

	m, err := contract.LoadManifest(tmp)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	rep, plan, err := PlanMigrate(tmp, m, MigrateOptions{
		ToTier:  contract.CompliancePortable,
		DryRun:  true,
		Version: version.Number,
	})
	if err != nil {
		t.Fatalf("PlanMigrate: %v", err)
	}
	if rep.Status != diag.StatusPass {
		t.Fatalf("status = %q, want pass (diagnostics=%+v)", rep.Status, rep.Diagnostics)
	}
	if !rep.DryRun || rep.Applied || rep.Promoted {
		t.Fatalf("expected dry_run=true applied=false promoted=false, got dry_run=%t applied=%t promoted=%t",
			rep.DryRun, rep.Applied, rep.Promoted)
	}
	if len(rep.Edits) == 0 {
		t.Fatalf("expected edits > 0 for testdata/migrate_c99")
	}
	if rep.Blockers != 0 {
		t.Fatalf("expected 0 manual blockers for testdata/migrate_c99, got %d (edits=%+v)", rep.Blockers, rep.Edits)
	}
	if len(plan.Edits) == 0 || strings.TrimSpace(rep.Diff) == "" {
		t.Fatalf("expected non-empty mechanical plan and unified diff")
	}
	if rep.PortableRatioBefore != 0 || rep.PortableRatio != 0 {
		t.Fatalf("expected portable_ratio 0 before promotion, got before=%v cur=%v", rep.PortableRatioBefore, rep.PortableRatio)
	}

	after := hashTreeForMigrateTest(t, tmp)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("dry-run modified files!\nbefore=%v\nafter=%v", before, after)
	}
}

// TestPlanLinkageGuards (CP 9.13c): a portable file has no C++ linkage guard
// since CP 5.11, so migrate deletes the usual one and blocks on any other.
func TestPlanLinkageGuards(t *testing.T) {
	const usual = "#ifndef A_H\n#define A_H\n\n#ifdef __cplusplus\nextern \"C\" {\n#endif\n\nint a(void);\n\n#ifdef __cplusplus\n} /* extern \"C\" */\n#endif\n\n#endif\n"
	for _, tc := range []struct {
		name, in, want string
		blockers       int
	}{
		{"usual", usual, "#ifndef A_H\n#define A_H\n\nint a(void);\n\n#endif\n", 0},
		{"if defined", strings.ReplaceAll(usual, "#ifdef __cplusplus", "#if defined(__cplusplus)"), "#ifndef A_H\n#define A_H\n\nint a(void);\n\n#endif\n", 0},
		{"line comment", strings.ReplaceAll(usual, "/* extern \"C\" */", "// extern \"C\""), "#ifndef A_H\n#define A_H\n\nint a(void);\n\n#endif\n", 0},
		{"no blank lines", "#define A 1\n#ifdef __cplusplus\nextern \"C\" {\n#endif\nint a(void);\n", "#define A 1\nint a(void);\n", 0},
		{"with an else", "#ifdef __cplusplus\n#define X extern \"C\"\n#else\n#define X\n#endif\n", "", 1},
		{"bare", "extern \"C\" int a(void);\n", "", 1},
		{"in a comment", "/* extern \"C\" and __cplusplus */\nint a(void);\n", "", 0},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.h")
		if err := os.WriteFile(path, []byte(tc.in), 0o644); err != nil {
			t.Fatal(err)
		}
		m := &contract.Manifest{Name: "a", Compliance: contract.ComplianceC99Strict, Header: "a.h"}
		rep, plan, err := PlanMigrate(dir, m, MigrateOptions{ToTier: contract.CompliancePortable})
		if err != nil || rep.Blockers != tc.blockers {
			t.Errorf("%s: %d blockers, want %d (%v): %+v", tc.name, rep.Blockers, tc.blockers, err, rep.Edits)
			continue
		}
		if err := ApplyMigrateEdits(dir, plan); err != nil {
			t.Fatal(err)
		}
		want := tc.want
		if want == "" {
			want = tc.in // nothing to apply
		}
		if got, _ := os.ReadFile(path); string(got) != want {
			t.Errorf("%s: got\n%s\nwant\n%s", tc.name, got, want)
		}
	}
	// Tier 1 to 3 headers keep their guard.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.h"), []byte(usual), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, _, err := PlanMigrate(dir, &contract.Manifest{Name: "a", Compliance: contract.ComplianceC11Strict, Header: "a.h"}, MigrateOptions{ToTier: contract.ComplianceC99Strict})
	if err != nil || len(rep.Edits) != 0 {
		t.Errorf("a c99_strict target plans edits: %v %+v", err, rep.Edits)
	}
}

func TestMigrateAppliesMechanicalC99Edits(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "migrate_c99")
	tmp := t.TempDir()
	copyDirForMigrateTest(t, src, tmp)

	m, err := contract.LoadManifest(tmp)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	rep, plan, err := PlanMigrate(tmp, m, MigrateOptions{
		ToTier:  contract.CompliancePortable,
		DryRun:  false,
		Version: version.Number,
	})
	if err != nil {
		t.Fatalf("PlanMigrate: %v", err)
	}
	if rep.Blockers != 0 {
		t.Fatalf("expected 0 blockers, got %d", rep.Blockers)
	}
	if err := ApplyMigrateEdits(tmp, plan); err != nil {
		t.Fatalf("ApplyMigrateEdits: %v", err)
	}

	// Verify no // comments remain and the migrated C compiles as strict C89.
	for _, f := range []string{"mc99.h", "mc99.c", "test_mc99.c"} {
		b, err := os.ReadFile(filepath.Join(tmp, f))
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if strings.Contains(string(b), "//") {
			t.Errorf("%s still contains // line comment:\n%s", f, string(b))
		}
		if strings.Contains(string(b), "__cplusplus") || strings.Contains(string(b), "extern") {
			t.Errorf("%s keeps its C++ linkage guard:\n%s", f, string(b))
		}
	}

	// Re-planning on the migrated files must yield zero edits.
	rep2, _, err := PlanMigrate(tmp, m, MigrateOptions{
		ToTier:  contract.CompliancePortable,
		DryRun:  true,
		Version: version.Number,
	})
	if err != nil {
		t.Fatalf("second PlanMigrate: %v", err)
	}
	if len(rep2.Edits) != 0 {
		t.Fatalf("expected 0 edits after apply, got %d: %+v", len(rep2.Edits), rep2.Edits)
	}

	// Compile with strict C89 (-std=c89 -pedantic-errors -Wall -Wextra -Werror).
	inc := resolvedIncludeDir(tmp)
	driver := driverForCompliance("gcc", contract.CompliancePortable)
	args := append([]string{}, stdArgsForDialect("c89")...)
	args = append(args, "-Wall", "-Wextra", "-Werror", "-fsyntax-only", "-I"+inc, "-I"+tmp,
		filepath.Join(tmp, "mc99.c"), filepath.Join(tmp, "test_mc99.c"))
	res := runCmd(context.Background(), CompileTimeout, nil, tmp, driver, args...)
	if res.ExitCode != 0 {
		t.Fatalf("strict C89 compile failed after migrate:\nstdout: %s\nstderr: %s", res.Stdout, res.Stderr)
	}
}

func TestMigrateRejectsDowngrade(t *testing.T) {
	tmp := t.TempDir()
	// Record a portable TierRatchet and attempt to migrate to c99_strict.
	m := &contract.Manifest{
		SchemaVersion:      contract.ManifestSchemaV2,
		TartarusVersion:    version.Number,
		Name:               "strict_slice",
		Purpose:            "portable slice that must reject tier downgrade",
		UnverifiedBoundary: "none",
		Mode:               "greenfield",
		Triage:             "tartarus_core",
		Compliance:         contract.CompliancePortable,
		Concurrency:        "pure",
		Env:                "freestanding",
		Memory:             "no_alloc",
		Header:             "s.h",
		Sources:            []string{"s.c"},
		Tests:              []string{"test_s.c"},
	}
	if _, _, err := contract.RecordTierRatchet(tmp, m.Name, contract.CompliancePortable, time.Now().UTC()); err != nil {
		t.Fatalf("RecordTierRatchet: %v", err)
	}
	rep, _, err := PlanMigrate(tmp, m, MigrateOptions{
		ToTier:  contract.ComplianceC99Strict,
		DryRun:  true,
		Version: version.Number,
	})
	if err != nil {
		t.Fatalf("unexpected hard error: %v", err)
	}
	if rep.Status != diag.StatusFail {
		t.Fatalf("expected fail status on tier downgrade, got %q", rep.Status)
	}
	found := false
	for _, d := range rep.Diagnostics {
		if d.RuleID == contract.TierRegressionRuleID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected %s diagnostic, got %+v", contract.TierRegressionRuleID, rep.Diagnostics)
	}
}

func TestMigrateExtractCxx(t *testing.T) {
	src := filepath.Join("..", "..", "testdata", "migrate_cxx_extract")
	tmp := t.TempDir()
	copyDirForMigrateTest(t, src, tmp)

	before := hashTreeForMigrateTest(t, tmp)

	m, err := contract.LoadManifest(tmp)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	rep := RunMigrateExtract(context.Background(), tmp, m, MigrateOptions{
		ToTier:  contract.CompliancePortable,
		DryRun:  true,
		Extract: true,
		Version: version.Number,
	})
	if rep.Status != diag.StatusPass {
		t.Fatalf("status = %q, want pass (diagnostics=%+v)", rep.Status, rep.Diagnostics)
	}
	if !rep.Extract || rep.Applied || rep.Promoted {
		t.Fatalf("expected extract=true applied=false promoted=false, got extract=%t applied=%t promoted=%t",
			rep.Extract, rep.Applied, rep.Promoted)
	}
	if len(rep.ExtractableFunctions) != 1 {
		t.Fatalf("expected exactly 1 extractable function, got %d: %+v", len(rep.ExtractableFunctions), rep.ExtractableFunctions)
	}
	if rep.ExtractableFunctions[0].Name != "mcxx_add_clamped" {
		t.Fatalf("extractable function = %q, want mcxx_add_clamped", rep.ExtractableFunctions[0].Name)
	}
	if rep.NonExtractableCount < 2 {
		t.Fatalf("expected non_extractable_count >= 2 (template + template user rejected), got %d", rep.NonExtractableCount)
	}
	if rep.PortableRatioBefore != 0 || rep.PortableRatio != 0 || rep.PortableRatioDelta <= 0 {
		t.Fatalf("expected portable_ratio_before=0 portable_ratio=0 portable_ratio_delta>0, got before=%v cur=%v delta=%v",
			rep.PortableRatioBefore, rep.PortableRatio, rep.PortableRatioDelta)
	}
	if rep.ExtractBlueprint == nil {
		t.Fatalf("expected non-nil extract_blueprint")
	}
	bp := rep.ExtractBlueprint
	if bp.SiblingTier != contract.CompliancePortable {
		t.Errorf("sibling_tier = %q, want portable", bp.SiblingTier)
	}
	if !strings.HasSuffix(bp.SiblingHpp, ".hpp") {
		t.Errorf("sibling_hpp = %q, want .hpp wrapper", bp.SiblingHpp)
	}
	if !bp.LegalUnderU9 || bp.TierRegression {
		t.Errorf("expected legal_under_u9=true tier_regression=false, got %+v", bp)
	}

	// Verify --extract never edits any file on disk.
	after := hashTreeForMigrateTest(t, tmp)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("--extract modified files!\nbefore=%v\nafter=%v", before, after)
	}

	// Verify that a C++ slice gaining a portable dependency is legal under U9
	// and is NOT a T-TIER-REGRESSION.
	if _, _, err := contract.RecordTierRatchet(tmp, m.Name, contract.ComplianceCxx17Strict, time.Now().UTC()); err != nil {
		t.Fatalf("RecordTierRatchet(cxx17_strict): %v", err)
	}
	mWithDep := *m
	mWithDep.Deps = []string{"../" + bp.SiblingSlice}
	if err := contract.CheckTierRatchet(tmp, &mWithDep); err != nil {
		t.Fatalf("adding portable dep to cxx17_strict must not trigger T-TIER-REGRESSION: %v", err)
	}
	portableSib := &contract.Manifest{
		SchemaVersion: contract.ManifestSchemaV2,
		Name:          bp.SiblingSlice,
		Triage:        "tartarus_core",
		Compliance:    contract.CompliancePortable,
	}
	if edge := contract.CheckDepEdge(&mWithDep, portableSib); edge != nil {
		t.Fatalf("C++ slice depending on portable sibling must be legal under U9, got: %+v", edge)
	}
}

func TestMigrateDisallowedFlagsAndLiteralMasking(t *testing.T) {
	// C99 target allows C99 features (line comments, stdint/stdbool, inline/restrict, designated init).
	c99Disallowed := disallowedFlags(contract.ComplianceC99Strict)
	for _, allowed := range []uint32{featLineComment, featStdintStdbool, featInlineRestrict, featDesignatedInit} {
		if c99Disallowed&allowed != 0 {
			t.Errorf("c99_strict must allow %s", featureName(allowed))
		}
	}
	if c99Disallowed&featStaticAssertKW == 0 || c99Disallowed&featC23KW == 0 {
		t.Errorf("c99_strict must forbid C11 _Static_assert and C23 keywords")
	}

	// String literals and identifier substrings must never false-positive.
	lines := scanLines("const char *s = \"signal.h locale.h asm(\";\nt_u32 restrict_count = 0U;\nt_u32 inline_hook = 1U;\n")
	for i, sl := range lines {
		if got := detectedFlags(sl.code, sl.mask); got != 0 {
			t.Errorf("line %d (%q) false-positive flags: 0x%x", i+1, sl.raw, got)
		}
	}

	// Actual #include and C++/designated-init constructs must be detected.
	check := []struct {
		line string
		want uint32
	}{
		{"#include <signal.h>", featSignalHdr},
		{"#include <vector>", featCppHdr},
		{"struct s v = { .x = 1 };", featDesignatedInit},
		{"static inline int * restrict p;", featInlineRestrict},
		{"namespace foo {", featCppKW},
		{"int v = foo::bar();", featCppScopeOp},
	}
	for _, tc := range check {
		sl := scanLines(tc.line)[0]
		if got := detectedFlags(sl.code, sl.mask); got&tc.want == 0 {
			t.Errorf("detectedFlags(%q) = 0x%x, want bit 0x%x", tc.line, got, tc.want)
		}
	}
}

// TestAmendmentCountCarriedByMigrate (CP 9.13a): a mechanical promotion
// re-locks the slice and keeps its spent amendments.
func TestAmendmentCountCarriedByMigrate(t *testing.T) {
	tmp := t.TempDir()
	copyDirForMigrateTest(t, filepath.Join("..", "..", "testdata", "migrate_c99"), tmp)
	m, err := contract.LoadManifest(tmp)
	if err != nil {
		t.Fatal(err)
	}
	old, err := contract.ComputeLock(tmp, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(tmp, contract.LockFilename)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	old.SetAmendments(2)
	if err := contract.WriteLock(tmp, old); err != nil {
		t.Fatal(err)
	}
	if _, err := PromoteSliceMetadata(tmp, m, contract.CompliancePortable, version.Number); err != nil {
		t.Fatalf("PromoteSliceMetadata: %v", err)
	}
	lf, err := contract.LoadLock(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if lf.LockDigest == old.LockDigest {
		t.Fatal("the promotion did not re-lock the slice")
	}
	if lf.AmendmentsSpent == nil || *lf.AmendmentsSpent != 2 {
		t.Fatalf("amendments_spent = %v, want 2", lf.AmendmentsSpent)
	}
}
