package slicetest

import (
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestCxxContagion(t *testing.T) {
	// C++ (rank 4) depending on C (rank 0..3) is allowed.
	for _, depTier := range []string{
		contract.CompliancePortable,
		contract.ComplianceC89LP64,
		contract.ComplianceC11Strict,
		contract.ComplianceGNU11Linux,
		contract.ComplianceGNU11Kernel,
	} {
		from := &contract.Manifest{Name: "app_cxx", Compliance: contract.ComplianceCxx17Strict}
		to := &contract.Manifest{Name: "dep_c", Compliance: depTier}
		if edges := contract.CheckDepEdge(from, to); len(edges) != 0 {
			t.Errorf("cxx17_strict depending on %s should be allowed, got %v", depTier, edges)
		}
	}

	// GNU C++ (rank 5) depending on ISO C++ (rank 4) is allowed.
	if edges := contract.CheckDepEdge(
		&contract.Manifest{Name: "app_gnuxx", Compliance: contract.ComplianceGnuxx20Linux},
		&contract.Manifest{Name: "dep_cxx", Compliance: contract.ComplianceCxx20Strict},
	); len(edges) != 0 {
		t.Errorf("gnu++20_linux depending on cxx20_strict should be allowed, got %v", edges)
	}

	// Any C tier depending on a C++ tier must be refused.
	for _, cTier := range []string{
		contract.CompliancePortable,
		contract.ComplianceC89LP64,
		contract.ComplianceC11Strict,
		contract.ComplianceGNU11Linux,
	} {
		from := &contract.Manifest{Name: "app_c", Compliance: cTier}
		to := &contract.Manifest{Name: "dep_cxx", Compliance: contract.ComplianceCxx17Strict}
		if edges := contract.CheckDepEdge(from, to); len(edges) == 0 {
			t.Errorf("%s depending on cxx17_strict must be refused", cTier)
		}
	}

	// ISO C++ (rank 4) depending on GNU C++ (rank 5) must be refused.
	if edges := contract.CheckDepEdge(
		&contract.Manifest{Name: "app_cxx", Compliance: contract.ComplianceCxx23Strict},
		&contract.Manifest{Name: "dep_gnuxx", Compliance: contract.ComplianceGnuxx23Linux},
	); len(edges) == 0 {
		t.Errorf("cxx23_strict depending on gnu++23_linux must be refused")
	}
}
