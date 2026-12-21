package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func intPtr(v int) *int { return &v }

func baseV2ManifestForStack(env, compliance string) Manifest {
	m := Manifest{
		SchemaVersion:      ManifestSchemaV2,
		Name:               "stack_test",
		Mode:               ModeGreenfield,
		Triage:             "tartarus_core",
		Purpose:            "test stack_budget validation",
		Env:                env,
		Concurrency:        "pure",
		Memory:             MemoryNoAlloc,
		Compliance:         compliance,
		Header:             "stack_test.h",
		Sources:            []string{"stack_test.c"},
		Tests:              []string{"test_stack_test.c"},
		UnverifiedBoundary: "unit test fixture",
		MaxRetries:         10,
		MaxAmendments:      3,
	}
	if compliance != "" && compliance != CompliancePortable {
		m.ComplianceReason = "non-portable unit test fixture for stack_budget"
	}
	return m
}

func TestStackCeilingAndEffectiveBudget(t *testing.T) {
	cases := []struct {
		name       string
		env        string
		compliance string
		budget     *int
		wantCeil   int
		wantEff    int
	}{
		{"freestanding default", "freestanding", CompliancePortable, nil, 4096, 4096},
		{"freestanding lowered", "freestanding", CompliancePortable, intPtr(2048), 4096, 2048},
		{"kernel env default", "kernel", CompliancePortable, nil, 4096, 4096},
		{"gnu11_kernel default", "hosted", ComplianceGNU11Kernel, nil, 4096, 4096},
		{"hosted default", "hosted", CompliancePortable, nil, 16384, 16384},
		{"hosted lp64 lowered", "hosted", ComplianceC89LP64, intPtr(12000), 16384, 12000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := baseV2ManifestForStack(tc.env, tc.compliance)
			m.StackBudget = tc.budget
			if got := m.StackCeiling(); got != tc.wantCeil {
				t.Fatalf("StackCeiling() = %d, want %d", got, tc.wantCeil)
			}
			if got := m.EffectiveStackBudget(); got != tc.wantEff {
				t.Fatalf("EffectiveStackBudget() = %d, want %d", got, tc.wantEff)
			}
		})
	}
}

func TestValidateStackBudget(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"stack_test.h", "stack_test.c", "test_stack_test.c"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("/* stub */\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	validCases := []struct {
		name       string
		env        string
		compliance string
		budget     *int
	}{
		{"freestanding exact ceiling", "freestanding", CompliancePortable, intPtr(4096)},
		{"freestanding lower", "freestanding", CompliancePortable, intPtr(1024)},
		{"hosted exact ceiling", "hosted", ComplianceC89LP64, intPtr(16384)},
		{"kernel exact ceiling", "kernel", ComplianceGNU11Kernel, intPtr(4096)},
	}
	for _, tc := range validCases {
		t.Run("ok_"+tc.name, func(t *testing.T) {
			m := baseV2ManifestForStack(tc.env, tc.compliance)
			m.StackBudget = tc.budget
			if err := m.Validate(dir); err != nil {
				t.Fatalf("expected valid manifest, got error: %v", err)
			}
		})
	}

	invalidCases := []struct {
		name       string
		schema     int
		env        string
		compliance string
		budget     *int
		wantSub    string
	}{
		{"zero budget", ManifestSchemaV2, "freestanding", CompliancePortable, intPtr(0), "positive integer"},
		{"negative budget", ManifestSchemaV2, "freestanding", CompliancePortable, intPtr(-128), "positive integer"},
		{"freestanding over ceiling", ManifestSchemaV2, "freestanding", CompliancePortable, intPtr(4097), "exceeds freestanding profile ceiling"},
		{"kernel over ceiling", ManifestSchemaV2, "kernel", ComplianceGNU11Kernel, intPtr(8192), "exceeds kernel profile ceiling"},
		{"gnu11_kernel hosted over ceiling", ManifestSchemaV2, "hosted", ComplianceGNU11Kernel, intPtr(8192), "exceeds kernel profile ceiling"},
		{"hosted over ceiling", ManifestSchemaV2, "hosted", ComplianceC89LP64, intPtr(16385), "exceeds hosted profile ceiling"},
		{"schema v1 rejects stack_budget", ManifestSchemaV1, "freestanding", "", intPtr(2048), "requires schema_version 2"},
	}
	for _, tc := range invalidCases {
		t.Run("bad_"+tc.name, func(t *testing.T) {
			m := baseV2ManifestForStack(tc.env, tc.compliance)
			m.SchemaVersion = tc.schema
			m.StackBudget = tc.budget
			err := m.Validate(dir)
			if err == nil {
				t.Fatalf("expected validation error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantSub)
			}
			if got := ManifestRuleID(err); got != "T-L0-MANIFEST" {
				t.Fatalf("ManifestRuleID = %q, want T-L0-MANIFEST", got)
			}
		})
	}
}
