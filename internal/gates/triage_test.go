package gates

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/compliance"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func TestBuildRewriteChecklist(t *testing.T) {
	flags := featLineComment | featStdintStdbool | featDesignatedInit | featGNUAttr | featPOSIXHdr
	items, boundary := BuildRewriteChecklist(flags, 3)
	if len(items) < 5 {
		t.Fatalf("expected >= 5 checklist items, got %d (%v)", len(items), items)
	}
	if boundary == "" {
		t.Fatalf("expected non-empty unverified_boundary suggestion")
	}

	items0, b0 := BuildRewriteChecklist(0, 0)
	if len(items0) != 0 || b0 == "" {
		t.Fatalf("unexpected Tier 0 checklist: items=%v boundary=%q", items0, b0)
	}
}

func TestCxxTriageProposesStrictTier(t *testing.T) {
	for _, flag := range []uint32{featCppHdr, featCppKW, featCppScopeOp} {
		items, boundary := BuildRewriteChecklist(flag, 4)
		joined := strings.Join(items, "\n")
		if !strings.Contains(joined, "cxx17_strict") {
			t.Fatalf("expected cxx17_strict proposal for flag 0x%x, got %v", flag, items)
		}
		if !strings.Contains(joined, "cxx20_strict") || !strings.Contains(joined, "cxx23_strict") {
			t.Fatalf("expected cxx20_strict/cxx23_strict mention for flag 0x%x, got %v", flag, items)
		}
		if strings.Contains(joined, "Isolate C++ STL/classes behind extern \"C\"") {
			t.Fatalf("old quarantine-by-default advice still present: %v", items)
		}
		if !strings.Contains(boundary, "cxx17_strict") {
			t.Fatalf("expected cxx17_strict in boundary, got %q", boundary)
		}
	}

	rep := &TriageReport{Status: diag.StatusPass, Phase: "triage", Root: "."}
	human := rep.FormatHuman()
	if !strings.Contains(human, "full Tartarus QC") || !strings.Contains(human, "migrate --extract") {
		t.Fatalf("expected C++ QC and migrate --extract guidance in triage human output, got:\n%s", human)
	}
}

func TestCxxNoClaimBanner(t *testing.T) {
	for _, tier := range []string{
		contract.ComplianceCxx17Strict,
		contract.ComplianceCxx20Strict,
		contract.ComplianceCxx23Strict,
		contract.ComplianceGnuxx17Linux,
	} {
		claim := compliance.Claim(tier, nil)
		if claim != "none (MISRA C:2025 does not cover C++)" {
			t.Fatalf("tier %s: got claim %q, want MISRA C++ no-claim", tier, claim)
		}
		cr := &diag.ComplianceReport{
			Slice:    "cxx_ringbuf",
			Tier:     tier,
			Portable: false,
			Claim:    claim,
		}
		banner := strings.Join(cr.BannerLines(), "\n")
		if !strings.Contains(banner, "claim: none (MISRA C:2025 does not cover C++)") {
			t.Fatalf("tier %s: banner missing expected claim line:\n%s", tier, banner)
		}
		cov := diag.BuildFloorCoverage(tier, nil)
		if cov == nil || cov.Claim != "none" {
			t.Fatalf("tier %s: expected coverage claim=none, got %+v", tier, cov)
		}
		if cov.FloorSize != 0 || len(cov.Guidelines) != 0 {
			t.Fatalf("tier %s: expected no MISRA floor rows, got %+v", tier, cov)
		}
	}
}
