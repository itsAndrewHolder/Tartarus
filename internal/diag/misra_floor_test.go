package diag

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFloorFor(t *testing.T) {
	t.Run("portable", func(t *testing.T) {
		ids, claim := FloorFor("portable")
		if claim != "misra_c2025_c90" {
			t.Fatalf("portable claim = %q, want misra_c2025_c90", claim)
		}
		if len(ids) != 173 {
			t.Fatalf("portable floor size = %d, want 173 (unchanged Tier 0 C90 floor)", len(ids))
		}
	})

	t.Run("c99", func(t *testing.T) {
		ids, claim := FloorFor("c99_strict")
		if claim != "misra_c2025_c99" {
			t.Fatalf("c99_strict claim = %q, want misra_c2025_c99", claim)
		}
		if len(ids) == 0 {
			t.Fatal("c99_strict floor must be non-empty")
		}
		has188 := false
		has81 := false
		for _, id := range ids {
			if id == "Rule 18.8" {
				has188 = true
			}
			if id == "Rule 8.1" {
				has81 = true
			}
		}
		if !has188 {
			t.Errorf("c99_strict floor should include C99 guideline Rule 18.8")
		}
		if has81 {
			t.Errorf("c99_strict floor must not include C90-only guideline Rule 8.1")
		}
	})

	t.Run("c11", func(t *testing.T) {
		ids, claim := FloorFor("c11_strict")
		if claim != "misra_c2025_c11" {
			t.Fatalf("c11_strict claim = %q, want misra_c2025_c11", claim)
		}
		if len(ids) == 0 {
			t.Fatal("c11_strict floor must be non-empty")
		}
	})

	t.Run("c17", func(t *testing.T) {
		c11, claim11 := FloorFor("c11_strict")
		c17, claim17 := FloorFor("c17_strict")
		if claim17 != claim11 || !reflect.DeepEqual(c17, c11) {
			t.Fatalf("c17_strict floor (%d, %q) != c11_strict floor (%d, %q)", len(c17), claim17, len(c11), claim11)
		}
		raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "floor_c17", "tartarus.json"))
		if err != nil {
			t.Fatalf("read testdata/floor_c17/tartarus.json: %v", err)
		}
		if !strings.Contains(string(raw), `"c17_strict"`) {
			t.Fatalf("testdata/floor_c17/tartarus.json must declare c17_strict")
		}
	})

	t.Run("c23", func(t *testing.T) {
		ids, claim := FloorFor("c23_strict")
		if claim != "none" || len(ids) != 0 {
			t.Fatalf("c23_strict = (%d guidelines, %q), want (0, \"none\")", len(ids), claim)
		}
		cov := BuildFloorCoverage("c23_strict", nil)
		if cov.Claim != "none" || cov.FloorSize != 0 || len(cov.Guidelines) != 0 {
			t.Fatalf("c23_strict coverage = %+v, want empty floor with claim=none", cov)
		}
	})

	t.Run("cxx23", func(t *testing.T) {
		for _, tier := range []string{"cxx17_strict", "cxx20_strict", "cxx23_strict"} {
			ids, claim := FloorFor(tier)
			if claim != "none" || len(ids) != 0 {
				t.Fatalf("%s = (%d guidelines, %q), want (0, \"none\")", tier, len(ids), claim)
			}
			cov := BuildFloorCoverage(tier, nil)
			if cov.Claim != "none" || cov.FloorSize != 0 || len(cov.Guidelines) != 0 {
				t.Fatalf("%s coverage = %+v, want empty floor with claim=none", tier, cov)
			}
		}
	})
}

func TestWaiverRequiresReason(t *testing.T) {
	if err := ValidateWaivers(DialectWaivers); err != nil {
		t.Fatalf("built-in DialectWaivers invalid: %v", err)
	}
	bad := []DialectWaiver{{Guideline: "Rule 8.1", Dialect: "c99_strict", Reason: ""}}
	if err := ValidateWaivers(bad); err == nil {
		t.Fatal("expected ValidateWaivers to fail on empty reason")
	}
	badWS := []DialectWaiver{{Guideline: "Rule 8.1", Dialect: "c99_strict", Reason: "   "}}
	if err := ValidateWaivers(badWS); err == nil {
		t.Fatal("expected ValidateWaivers to fail on whitespace-only reason")
	}
	badNL := []DialectWaiver{{Guideline: "Rule 8.1", Dialect: "c99_strict", Reason: "line1\nline2"}}
	if err := ValidateWaivers(badNL); err == nil {
		t.Fatal("expected ValidateWaivers to fail on multi-line reason")
	}
	good := []DialectWaiver{{Guideline: "Rule 8.1", Dialect: "c99_strict", Reason: "implicit int removed in C99"}}
	if err := ValidateWaivers(good); err != nil {
		t.Fatalf("expected valid waiver to pass, got %v", err)
	}
}

func TestC11ThreadRulesFloorAndSeverity(t *testing.T) {
	rules := []struct {
		ruleID    string
		guideline string
		category  string
	}{
		{"T-L1-MISRA-22-11", "Rule 22.11", "required"},
		{"T-L1-MISRA-22-12", "Rule 22.12", "mandatory"},
		{"T-L1-MISRA-22-13", "Rule 22.13", "required"},
		{"T-L1-MISRA-22-14", "Rule 22.14", "mandatory"},
		{"T-L1-MISRA-22-15", "Rule 22.15", "required"},
		{"T-L1-MISRA-21-26", "Rule 21.26", "required"},
		{"T-L1-MISRA-12-6", "Rule 12.6", "required"},
		{"T-L1-MISRA-11-10", "Rule 11.10", "required"},
		{"T-L1-MISRA-21-25", "Rule 21.25", "required"},
		{"T-L1-MISRA-22-20", "Rule 22.20", "mandatory"},
		{"T-L1-MISRA-22-19", "Rule 22.19", "required"},
		{"T-L1-MISRA-22-18", "Rule 22.18", "required"},
		{"T-L1-MISRA-22-17", "Rule 22.17", "required"},
		{"T-L1-MISRA-22-16", "Rule 22.16", "required"},
	}
	for _, tc := range rules {
		doc, ok := LookupRule(tc.ruleID)
		if !ok {
			t.Fatalf("%s not registered", tc.ruleID)
		}
		if doc.Claim != ClaimMisra {
			t.Errorf("%s claim = %q, want %q", tc.ruleID, doc.Claim, ClaimMisra)
		}
		if !reflect.DeepEqual(doc.Dialects, []string{"c11", "c17"}) {
			t.Errorf("%s dialects = %v, want [c11 c17]", tc.ruleID, doc.Dialects)
		}
		cat, ok := MisraCategoryForCompliance(tc.ruleID, "c11_strict")
		if !ok || cat != tc.category {
			t.Errorf("%s category on c11_strict = (%q, %v), want (%q, true)", tc.ruleID, cat, ok, tc.category)
		}
	}

	cov := BuildFloorCoverage("c11_strict", []Diagnostic{{RuleID: "T-L1-MISRA-22-11"}})
	byID := map[GuidelineID]string{}
	for _, g := range cov.Guidelines {
		byID[g.ID] = g.Status
	}
	if byID["Rule 22.11"] != "finding" {
		t.Errorf("Rule 22.11 status with finding = %q, want finding", byID["Rule 22.11"])
	}
	for _, id := range []GuidelineID{"Rule 22.12", "Rule 22.13", "Rule 22.14", "Rule 22.15", "Rule 22.16", "Rule 22.17", "Rule 22.18", "Rule 22.19", "Rule 22.20", "Rule 21.26", "Rule 12.6", "Rule 11.10", "Rule 21.25"} {
		if byID[id] != "enforced" {
			t.Errorf("%s status on c11_strict floor = %q, want enforced", id, byID[id])
		}
	}
}

func TestThreadCreateFloor(t *testing.T) {
	const id = "T-L1-THREAD-CREATE"
	for _, c := range []string{"portable", "c89_lp64", "c99_strict",
		"gnu99_linux", "c11_strict", "c17_strict", "gnu11_linux",
		"gnu17_linux", "gnu11_kernel", "c23_strict", "cxx17_strict"} {
		for _, sev := range []string{"", "error", "info"} {
			var ds []Diagnostic
			if sev != "" {
				ds = []Diagnostic{{RuleID: id, Severity: sev}}
			}
			cov := BuildFloorCoverage(c, ds)
			got, want := "", ""
			for _, g := range cov.Guidelines {
				if g.ID == "Dir 5.3" {
					got = g.Status
				}
			}
			if cov.Claim == "misra_c2025_c11" {
				want = "enforced"
				if sev == "error" {
					want = "finding"
				}
			}
			if got != want || (c == "portable" && cov.FloorSize != 173) {
				t.Errorf("%s/%s: Dir 5.3=%q want %q, size=%d",
					c, sev, got, want, cov.FloorSize)
			}
		}
	}
}
