package cleanroom

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func TestCleanRoomSpecGate(t *testing.T) {
	goodSpec := `# Widget Behavioural Spec

## Purpose
Describe a bounded widget parser without revealing any implementation code.

## Public Contract & Invariants
- Accepts a byte slice and returns a non-negative status enum.
- Never allocates heap memory and never recurses.

## Edge Cases & Error Semantics
- Empty input returns partial status.
- Control bytes in strings are rejected with invalid status.

## Black-Box Test Vectors
- Valid empty object produces one container token.
- Truncated string returns partial status.

## Out-of-Scope / Upstream Gaps
- Upstream ignores raw control bytes in strings; this slice rejects them.
`
	deny := ExtractUpstreamSpecDenylist([]string{
		"typedef struct { unsigned int cur; unsigned int nextslot; int parentidx; } ref_parser;\nstatic void ref_alloc_slot(void) {}\n",
	})
	if !deny["parentidx"] || !deny["ref_alloc_slot"] {
		t.Fatalf("expected coined upstream identifiers in denylist, got %v", deny)
	}
	if findings := ValidateSpec(goodSpec, deny); len(findings) != 0 {
		t.Fatalf("expected clean spec to pass, got %+v", findings)
	}

	badSpec := goodSpec + "\n```c\nint x = 1;\n```\nMentions parentidx and #include <stdio.h>\n"
	findings := ValidateSpec(badSpec, deny)
	if len(findings) < 3 {
		t.Fatalf("expected >= 3 findings (fenced c, preprocessor, parentidx), got %+v", findings)
	}

	missingSection := "# Short\n\n## Purpose\nOnly one section.\n"
	if mf := ValidateSpec(missingSection, nil); len(mf) != 4 {
		t.Fatalf("expected 4 missing-section findings, got %+v", mf)
	}
}

func TestCleanRoomSimilarityCalibrated(t *testing.T) {
	// Locate repo root relative to internal/cleanroom.
	repoRoot := filepath.Join("..", "..")
	// The reference header lives in the private clean-room records; point
	// TARTARUS_CLEANROOM_CALIBRATION_HEADER at it to run this calibration.
	refPath := os.Getenv("TARTARUS_CLEANROOM_CALIBRATION_HEADER")
	if refPath == "" {
		t.Skip("skipping host calibration: TARTARUS_CLEANROOM_CALIBRATION_HEADER not set")
	}
	if _, err := os.Stat(refPath); err != nil {
		t.Skipf("skipping host calibration: reference header not present (%v)", err)
	}

	upSrcs, err := ReadCSources(refPath)
	if err != nil {
		t.Fatalf("read reference header: %v", err)
	}

	// 1. core/t_json vs the reference header MUST pass similarity; a copy of the header MUST fail.
	tjsonH, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_json", "t_json.h"))
	if err != nil {
		t.Fatalf("read core/t_json/t_json.h: %v", err)
	}
	tjsonC, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_json", "t_json.c"))
	if err != nil {
		t.Fatalf("read core/t_json/t_json.c: %v", err)
	}
	resJSON := CompareSources([]string{string(tjsonH), string(tjsonC)}, upSrcs, DefaultThresholds())
	t.Logf("core/t_json vs reference: tok_cont=%.3f tok_jac=%.3f id_jac=%.3f shared=%v passed=%v reason=%s",
		resJSON.TokenContainment, resJSON.TokenJaccard, resJSON.IdentJaccard, resJSON.SharedIdentifiers, resJSON.Passed, resJSON.Reason)
	if !resJSON.Passed {
		t.Fatalf("expected core/t_json vs the reference header to PASS similarity, got FAIL: %+v", resJSON)
	}
	resClone := CompareSources(upSrcs, upSrcs, DefaultThresholds())
	if resClone.Passed {
		t.Fatalf("expected a direct copy of the reference header to FAIL similarity, got PASS: %+v", resClone)
	}

	// 2. Independent C slice (core/t_rtmath) vs the reference header MUST pass similarity.
	rtH, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_rtmath", "t_rtmath.h"))
	if err != nil {
		t.Fatalf("read t_rtmath.h: %v", err)
	}
	rtC, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_rtmath", "t_rtmath.c"))
	if err != nil {
		t.Fatalf("read t_rtmath.c: %v", err)
	}
	resRT := CompareSources([]string{string(rtH), string(rtC)}, upSrcs, DefaultThresholds())
	t.Logf("core/t_rtmath vs reference: tok_cont=%.3f tok_jac=%.3f id_jac=%.3f shared=%v passed=%v",
		resRT.TokenContainment, resRT.TokenJaccard, resRT.IdentJaccard, resRT.SharedIdentifiers, resRT.Passed)
	if !resRT.Passed {
		t.Fatalf("expected independent core/t_rtmath vs the reference header to PASS similarity, got FAIL: %+v", resRT)
	}
}

func TestCleanRoomVisibility(t *testing.T) {
	// A synthetic upstream name, registered by hash for this test only.
	const demo = "demo-upstream"
	upstreamDirHashes[hashWord(demo)] = true
	defer delete(upstreamDirHashes, hashWord(demo))
	ws := t.TempDir()
	outside := t.TempDir()
	if v := CheckVisibility(ws, []string{filepath.Join(outside, demo)}); len(v) != 0 {
		t.Fatalf("expected outside path to pass, got %v", v)
	}
	if v := CheckVisibility(ws, []string{filepath.Join(ws, demo)}); len(v) == 0 {
		t.Fatalf("expected inside path to fail")
	}
	if err := os.MkdirAll(filepath.Join(ws, "tries", "Demo-Upstream"), 0o755); err != nil {
		t.Fatal(err)
	}
	if v := CheckVisibility(ws, nil); len(v) == 0 {
		t.Fatalf("expected nested upstream clone inside workspace to fail")
	}
}

func TestCleanRoomEvidenceValidation(t *testing.T) {
	up := UpstreamRef{Name: "demo-lib", URL: "https://example.invalid/demo-lib", Commit: "25647e6", License: "MIT"}
	good := &EvidenceLog{
		SchemaVersion:            1,
		Slice:                    "t_demo",
		SpecPath:                 "spec.md",
		SpecSHA256:               "abc123",
		Upstream:                 up,
		SpecRole:                 RoleSession{Agent: "spec-agent", SessionID: "s1", Date: "2026-12-06"},
		ImplementerRole:          RoleSession{Agent: "impl-agent", SessionID: "s2", Date: "2026-12-06"},
		UpstreamOutsideWorkspace: true,
		SimilarityCheck:          SimilarityRecord{ToolVersion: version.Number, UpstreamCommit: "25647e6", TokenContainment: 0.05, IdentJaccard: 0.02, Status: "pass"},
		ParityAndBench:           ParityBenchRecord{ParityPassed: true, UpstreamFailingPass: true, MinThroughputRatio: 1.05},
	}
	if errs := ValidateEvidenceLog(good, "t_demo", "abc123", up); len(errs) != 0 {
		t.Fatalf("expected valid evidence log, got %v", errs)
	}
	bad := *good
	bad.UpstreamOutsideWorkspace = false
	bad.ParityAndBench.MinThroughputRatio = 0.95
	if errs := ValidateEvidenceLog(&bad, "t_demo", "wrongsha", up); len(errs) < 3 {
		t.Fatalf("expected >= 3 errors, got %v", errs)
	}
}
