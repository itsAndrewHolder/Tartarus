package contract

import (
	"strings"
	"testing"
)

func TestStdFlagTotal(t *testing.T) {
	want := map[string]struct {
		flag     string
		pedantic bool
	}{
		CompliancePortable:     {"-std=c89", true},
		ComplianceC89LP64:      {"-std=c89", true},
		ComplianceC99Strict:    {"-std=c99", true},
		ComplianceC11Strict:    {"-std=c11", true},
		ComplianceC17Strict:    {"-std=c17", true},
		ComplianceC23Strict:    {"-std=c23", true},
		ComplianceGNU99Linux:   {"-std=gnu99", false},
		ComplianceGNU11Linux:   {"-std=gnu11", false},
		ComplianceGNU17Linux:   {"-std=gnu17", false},
		ComplianceGNU11Kernel:  {"-std=gnu11", false},
		ComplianceCxx17Strict:  {"-std=c++17", true},
		ComplianceCxx20Strict:  {"-std=c++20", true},
		ComplianceCxx23Strict:  {"-std=c++23", true},
		ComplianceGnuxx17Linux: {"-std=gnu++17", false},
		ComplianceGnuxx20Linux: {"-std=gnu++20", false},
		ComplianceGnuxx23Linux: {"-std=gnu++23", false},
	}

	if len(ComplianceNames) != len(want) {
		t.Errorf("%d compliance names, want %d", len(ComplianceNames), len(want))
	}
	for _, name := range ComplianceNames {
		m := &Manifest{Compliance: name}
		flag, pedantic := StdFlag(m)
		if flag == "" || !strings.HasPrefix(flag, "-std=") {
			t.Errorf("StdFlag(%q) returned malformed flag %q", name, flag)
		}
		exp, ok := want[name]
		if !ok {
			t.Fatalf("ComplianceNames contains %q not covered by TestStdFlagTotal", name)
		}
		if flag != exp.flag || pedantic != exp.pedantic {
			t.Errorf("StdFlag(%q) = (%q, %v), want (%q, %v)", name, flag, pedantic, exp.flag, exp.pedantic)
		}
	}

	if flag, pedantic := StdFlag(nil); flag != "-std=c89" || !pedantic {
		t.Errorf("StdFlag(nil) = (%q, %v), want (-std=c89, true)", flag, pedantic)
	}
}
