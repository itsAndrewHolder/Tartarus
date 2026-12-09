package gates

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestCxxGates(t *testing.T) {
	cxxTiers := []string{
		contract.ComplianceCxx17Strict,
		contract.ComplianceCxx20Strict,
		contract.ComplianceCxx23Strict,
		contract.ComplianceGnuxx17Linux,
		contract.ComplianceGnuxx20Linux,
		contract.ComplianceGnuxx23Linux,
	}
	mustSkip := []string{
		"L1-cppcheck-misra",
		"L1-c23-forward",
		"L2-dos",
		"L3-sparc-leon3",
		"L3-sparc-user",
		"L4-musl",
	}
	mustRun := []string{
		"L0-polyglot-header",
		"L0-contract-compile",
		"L1-gcc",
		"L1-clang",
		"L1-clang-tidy",
		"L1-tartarus-lint",
		"L1-no-suppress",
		"L4-gcc-O0",
		"L4-gcc-O2",
		"L4-clang-O0",
		"L4-clang-O2",
		"L4-asan-ubsan",
		"L4-msan",
		"L4-tysan",
		"L4-coverage",
		"L4-size",
	}

	known := make(map[string]bool)
	for _, g := range AllGateNames() {
		known[g] = true
	}
	for _, g := range append(append([]string{}, mustSkip...), mustRun...) {
		if !known[g] {
			t.Fatalf("test gate %q is not in AllGateNames()", g)
		}
	}

	for _, comp := range cxxTiers {
		for _, g := range mustSkip {
			cell := Classify(g, comp)
			if cell.Mode != ModeSkip || cell.Reason == "" {
				t.Errorf("%s @ %s: want ModeSkip with reason, got %+v", g, comp, cell)
			}
		}
		for _, g := range mustRun {
			cell := Classify(g, comp)
			if cell.Mode != ModeRequired {
				t.Errorf("%s @ %s: want ModeRequired, got %+v", g, comp, cell)
			}
		}
		if strings.HasPrefix(comp, "gnu++") {
			if cell := Classify("L4-win-llp64", comp); cell.Mode != ModeSkip {
				t.Errorf("L4-win-llp64 @ %s: want ModeSkip, got %+v", comp, cell)
			}
		}
	}

	if got := cxxDriverForTool("gcc"); got != "g++" {
		t.Errorf("cxxDriverForTool(gcc) = %q, want g++", got)
	}
	if got := cxxDriverForTool("clang-20"); got != "clang++-20" {
		t.Errorf("cxxDriverForTool(clang-20) = %q, want clang++-20", got)
	}
	if got := cxxDriverForTool("tartarus-lint"); got != "tartarus-lint" {
		t.Errorf("cxxDriverForTool(tartarus-lint) = %q, want tartarus-lint", got)
	}
}

func TestCxxDialectRouting(t *testing.T) {
	cases := []struct {
		comp         string
		wantStd      string
		wantPedantic bool
		wantGCC      string
		wantClang    string
	}{
		{contract.ComplianceCxx17Strict, "-std=c++17", true, "g++", "clang++-20"},
		{contract.ComplianceCxx20Strict, "-std=c++20", true, "g++", "clang++-20"},
		{contract.ComplianceCxx23Strict, "-std=c++23", true, "g++", "clang++-20"},
		{contract.ComplianceGnuxx17Linux, "-std=gnu++17", false, "g++", "clang++-20"},
		{contract.ComplianceGnuxx20Linux, "-std=gnu++20", false, "g++", "clang++-20"},
		{contract.ComplianceGnuxx23Linux, "-std=gnu++23", false, "g++", "clang++-20"},
		{contract.CompliancePortable, "-std=c89", true, "gcc", "clang-20"},
		{contract.ComplianceC17Strict, "-std=c17", true, "gcc", "clang-20"},
	}

	for _, tc := range cases {
		m := &contract.Manifest{SchemaVersion: contract.ManifestSchemaV2, Compliance: tc.comp}
		stdFlag, pedantic := contract.StdFlag(m)
		if stdFlag != tc.wantStd || pedantic != tc.wantPedantic {
			t.Errorf("StdFlag(%s) = (%q, %v), want (%q, %v)", tc.comp, stdFlag, pedantic, tc.wantStd, tc.wantPedantic)
		}
		if got := driverForCompliance("gcc", tc.comp); got != tc.wantGCC {
			t.Errorf("driverForCompliance(gcc, %s) = %q, want %q", tc.comp, got, tc.wantGCC)
		}
		if got := driverForCompliance("clang", tc.comp); got != tc.wantClang {
			t.Errorf("driverForCompliance(clang, %s) = %q, want %q", tc.comp, got, tc.wantClang)
		}

		profs := layer4ProfilesFor(m)
		for _, p := range profs {
			if p.Gate == "L4-musl" {
				if contract.IsCxxTier(tc.comp) {
					if cell := Classify("L4-musl", tc.comp); cell.Mode != ModeSkip {
						t.Errorf("L4-musl @ %s: want ModeSkip, got %+v", tc.comp, cell)
					}
				} else {
					if cell := Classify("L4-musl", tc.comp); cell.Mode != ModeRequired {
						t.Errorf("L4-musl @ %s: want ModeRequired, got %+v", tc.comp, cell)
					}
				}
				continue
			}
			if contract.IsCxxTier(tc.comp) {
				if p.Compiler != "g++" && p.Compiler != "clang++-20" {
					t.Errorf("%s @ %s: compiler = %q, want C++ driver", p.Gate, tc.comp, p.Compiler)
				}
				joined := strings.Join(p.CompileArgs, " ")
				if strings.Contains(joined, "-std=c89") {
					t.Errorf("%s @ %s: C++ profile must never carry -std=c89: %s", p.Gate, tc.comp, joined)
				}
				if !strings.Contains(joined, tc.wantStd) {
					t.Errorf("%s @ %s: missing %s in %s", p.Gate, tc.comp, tc.wantStd, joined)
				}
			}
		}
	}
}
