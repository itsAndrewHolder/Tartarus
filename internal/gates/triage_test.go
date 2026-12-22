package gates

import (
	"encoding/json"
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

	// CP 9.13c: the label of the file agrees with the advice below it.
	for _, tc := range []struct {
		flags      uint32
		label      string
		triage, to string
	}{
		{featCppHdr, "foreign_quarantine", "tartarus_core", "cxx17_strict"},
		{featCppKW | featLineComment, "foreign_quarantine", "tartarus_core", "cxx17_strict"},
		{featCppScopeOp | featWin32Hdr, "foreign_quarantine", "foreign_quarantine", ""},
		{featIconvLocale, "foreign_quarantine", "foreign_quarantine", ""},
		{featStdintStdbool, "extract_core", "extract_core", ""},
	} {
		if triage, to := triageRoute(tc.flags, tc.label); triage != tc.triage || to != tc.to {
			t.Errorf("triageRoute(0x%x, %s) = %q, %q, want %q, %q", tc.flags, tc.label, triage, to, tc.triage, tc.to)
		}
	}
	for path, want := range map[string]uint32{
		"a.cpp": featCppKW, "a.HPP": featCppKW, "a.c": 0, "a.h": 0,
	} {
		if got := triageFlags(path, 0); got != want {
			t.Errorf("triageFlags(%s, 0) = 0x%x, want 0x%x", path, got, want)
		}
	}
	if c, h := triageFlags("a.c", featCppScopeOp|featStdintStdbool), triageFlags("a.h", featCppScopeOp); c != featStdintStdbool || h != featCppScopeOp {
		t.Errorf("a \"::\" gives 0x%x in a .c file and 0x%x in a header", c, h)
	}
	rep := &TriageReport{Status: diag.StatusPass, Phase: "triage", Root: ".", Files: []TriageFileEntry{
		{Path: "a.cpp", TierName: "Tier 2", Triage: "tartarus_core", Compliance: "cxx17_strict"},
	}}
	human := rep.FormatHuman()
	if !strings.Contains(human, "[Tier 2  -> cxx17_strict") || strings.Contains(human, "-> foreign_quarantine") {
		t.Errorf("the human output does not propose cxx17_strict for a.cpp:\n%s", human)
	}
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

func TestTriageFormatHumanBackwardCompatible(t *testing.T) {
	plain := TriageReport{
		ReportSchema: diag.ReportSchemaVersion,
		Status:       diag.StatusPass,
		Phase:        diag.PhaseTriage,
		Root:         "/workspace/src",
		Summary:      TriageSummary{TotalFiles: 1, Tier0Core: 1},
		Files: []TriageFileEntry{{
			Path:           "calc.c",
			Tier:           0,
			TierName:       "Tier 0",
			Triage:         "tartarus_core",
			LogicalLines:   5,
			MigrationOrder: 1,
		}},
	}
	raw, err := json.Marshal(plain)
	if err != nil {
		t.Fatalf("marshal plain TriageReport: %v", err)
	}
	for _, forbidden := range []string{`"proposed_slices"`, `"written_drafts"`, `"diagnostics"`} {
		if strings.Contains(string(raw), forbidden) {
			t.Errorf("plain TriageReport JSON unexpectedly contains %s: %s", forbidden, raw)
		}
	}
	txt := plain.FormatHuman()
	if strings.Contains(txt, "Proposed slices") || strings.Contains(txt, "Written drafts") || strings.Contains(txt, "Findings") {
		t.Errorf("plain FormatHuman() emitted compdb-only headings:\n%s", txt)
	}
	if !strings.Contains(txt, "Tartarus [triage] status=PASS files=1 (Tier0=1 Tier1A=0 Tier1B=0 Tier1C=0 Tier2=0)\n  #01 [Tier 0  -> tartarus_core     ] (  5 LOC) calc.c\n") {
		t.Errorf("plain FormatHuman() header/row drifted:\n%s", txt)
	}

	comp := plain
	comp.ProposedSlices = []ProposedSlice{{
		Name:       "demo",
		Directory:  ".",
		Language:   "c",
		Compliance: contract.ComplianceC99Strict,
		Dialect:    "c99",
		Triage:     "extract_core",
		Sources:    []string{"calc.c"},
	}}
	comp.Diagnostics = []diag.Diagnostic{{
		RuleID:   "T-L0-COMPDB-DIALECT",
		Severity: "error",
		File:     "calc.c",
		Message:  "dialect mismatch",
	}}
	compTxt := comp.FormatHuman()
	if !strings.Contains(compTxt, "Proposed slices (1):") || !strings.Contains(compTxt, "Findings (1):") {
		t.Errorf("compdb FormatHuman() missing proposed slices or findings sections:\n%s", compTxt)
	}
}
