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
		"typedef struct { unsigned int pos; unsigned int toknext; int toksuper; } jsmn_parser;\nstatic void jsmn_alloc_token(void) {}\n",
	})
	if !deny["toksuper"] || !deny["jsmn_alloc_token"] {
		t.Fatalf("expected coined upstream identifiers in denylist, got %v", deny)
	}
	if findings := ValidateSpec(goodSpec, deny); len(findings) != 0 {
		t.Fatalf("expected clean spec to pass, got %+v", findings)
	}

	badSpec := goodSpec + "\n```c\nint x = 1;\n```\nMentions toksuper and #include <stdio.h>\n"
	findings := ValidateSpec(badSpec, deny)
	if len(findings) < 3 {
		t.Fatalf("expected >= 3 findings (fenced c, preprocessor, toksuper), got %+v", findings)
	}

	missingSection := "# Short\n\n## Purpose\nOnly one section.\n"
	if mf := ValidateSpec(missingSection, nil); len(mf) != 4 {
		t.Fatalf("expected 4 missing-section findings, got %+v", mf)
	}
}

func TestCleanRoomSimilarityCalibrated(t *testing.T) {
	// Locate repo root relative to internal/cleanroom.
	repoRoot := filepath.Join("..", "..")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	jsmnPath := filepath.Join(home, "Reference", "jsmn", "jsmn.h")
	if _, err := os.Stat(jsmnPath); err != nil {
		t.Skipf("skipping host calibration: %s not present (%v)", jsmnPath, err)
	}

	upSrcs, err := ReadCSources(jsmnPath)
	if err != nil {
		t.Fatalf("read jsmn: %v", err)
	}

	// 1. Pre-redo core/t_json vs jsmn.h MUST fail similarity (until CP 4.0c replaces it).
	// If core/t_json already carries a clean_room block (after CP 4.0c), test against a synthetic clone instead.
	tjsonManifest, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_json", "tartarus.json"))
	if err != nil {
		t.Fatalf("read core/t_json/tartarus.json: %v", err)
	}
	tjsonH, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_json", "t_json.h"))
	if err != nil {
		t.Fatalf("read core/t_json/t_json.h: %v", err)
	}
	tjsonC, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_json", "t_json.c"))
	if err != nil {
		t.Fatalf("read core/t_json/t_json.c: %v", err)
	}
	resJSON := CompareSources([]string{string(tjsonH), string(tjsonC)}, upSrcs, DefaultThresholds())
	t.Logf("core/t_json vs jsmn.h: tok_cont=%.3f tok_jac=%.3f id_jac=%.3f shared=%v passed=%v reason=%s",
		resJSON.TokenContainment, resJSON.TokenJaccard, resJSON.IdentJaccard, resJSON.SharedIdentifiers, resJSON.Passed, resJSON.Reason)
	if !containsCleanRoomBlock(string(tjsonManifest)) && resJSON.Passed {
		t.Fatalf("expected pre-redo core/t_json vs jsmn.h to FAIL similarity, got PASS: %+v", resJSON)
	}

	// 2. Independent C slice (core/t_rtmath) vs jsmn.h MUST pass similarity.
	rtH, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_rtmath", "t_rtmath.h"))
	if err != nil {
		t.Fatalf("read t_rtmath.h: %v", err)
	}
	rtC, err := os.ReadFile(filepath.Join(repoRoot, "core", "t_rtmath", "t_rtmath.c"))
	if err != nil {
		t.Fatalf("read t_rtmath.c: %v", err)
	}
	resRT := CompareSources([]string{string(rtH), string(rtC)}, upSrcs, DefaultThresholds())
	t.Logf("core/t_rtmath vs jsmn.h: tok_cont=%.3f tok_jac=%.3f id_jac=%.3f shared=%v passed=%v",
		resRT.TokenContainment, resRT.TokenJaccard, resRT.IdentJaccard, resRT.SharedIdentifiers, resRT.Passed)
	if !resRT.Passed {
		t.Fatalf("expected independent core/t_rtmath vs jsmn.h to PASS similarity, got FAIL: %+v", resRT)
	}
}

func containsCleanRoomBlock(manifestJSON string) bool {
	return len(manifestJSON) > 0 && (filepath.Base(manifestJSON) != "") && (func() bool {
		for i := 0; i+12 <= len(manifestJSON); i++ {
			if manifestJSON[i:i+12] == `"clean_room"` {
				return true
			}
		}
		return false
	})()
}

func TestCleanRoomVisibility(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	if v := CheckVisibility(ws, []string{filepath.Join(outside, "jsmn")}); len(v) != 0 {
		t.Fatalf("expected outside path to pass, got %v", v)
	}
	if v := CheckVisibility(ws, []string{filepath.Join(ws, "jsmn")}); len(v) == 0 {
		t.Fatalf("expected inside path to fail")
	}
	if err := os.MkdirAll(filepath.Join(ws, "tries", "xr0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if v := CheckVisibility(ws, nil); len(v) == 0 {
		t.Fatalf("expected nested xr0 clone inside workspace to fail")
	}
}

func TestCleanRoomEvidenceValidation(t *testing.T) {
	up := UpstreamRef{Name: "jsmn", URL: "https://github.com/zserge/jsmn", Commit: "25647e6", License: "MIT"}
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
