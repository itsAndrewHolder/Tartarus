package stamp

import (
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// Canned t_cscan results.
var (
	evCore    = Evidence{Class: ClassCore}
	evModern  = Evidence{Class: ClassModernC, Flags: 0x00000001}                                     // // comment
	evC23     = Evidence{Class: ClassModernC, Flags: 0x00000001 | FeatC23Keyword, C23Spelling: true} // nullptr (t_cscan_lex.c cscan_kw_plain)
	evC11Only = Evidence{Class: ClassModernC, Flags: FeatC23Keyword}                                 // _Alignas / <stdalign.h> set the same bit
	evGNU     = Evidence{Class: ClassGNUExt, Flags: 0x00000100}                                      // __attribute__
	evGNUMod  = Evidence{Class: ClassGNUExt, Flags: 0x00000100 | 0x00000001}
	evPOSIX   = Evidence{Class: ClassQuarantine, Flags: 0x00010000, ForeignIncludes: 1} // small file with <unistd.h>
	evMixedIO = Evidence{Class: ClassMixedIO, Flags: 0x00010000, ForeignIncludes: 2}
	evCpp     = Evidence{Class: ClassQuarantine, Flags: 0x02000000}
	evU64     = Evidence{Class: ClassCore, U64Marker: true}
)

// TestUnjustifiedProfiles (CP 3.9): every compliance profile, with canned
// scanner output, is justified only by its listed minimum evidence. Strict
// profiles reject GNU/OS evidence (it fails the dialect instead), and
// c23_strict rejects MODERN_C without a C23-only keyword.
func TestUnjustifiedProfiles(t *testing.T) {
	cases := []struct {
		profile string
		ev      Evidence
		want    bool
	}{
		{"c89_lp64", evU64, true},
		{"c89_lp64", evCore, false},
		{"c89_lp64", evModern, false},

		{"c99_strict", evModern, true},
		{"c99_strict", evCore, false},
		{"c99_strict", evGNU, false},
		{"c99_strict", evGNUMod, false},
		{"c99_strict", evPOSIX, false},
		{"c11_strict", evModern, true},
		{"c11_strict", evMixedIO, false},
		{"c17_strict", evModern, true},
		{"c17_strict", evCore, false},
		{"c17_strict", evCpp, false},

		{"c23_strict", evC23, true},
		{"c23_strict", evModern, false},
		{"c23_strict", evC11Only, false},
		{"c23_strict", Evidence{Class: ClassMixedIO, Flags: FeatC23Keyword | 0x00010000, ForeignIncludes: 1, C23Spelling: true}, false},
		{"c23_strict", evCore, false},
		{"c23_strict", Evidence{Class: ClassGNUExt, Flags: 0x00000100 | FeatC23Keyword}, false},

		{"gnu99_linux", evGNU, true},
		{"gnu99_linux", evModern, true},
		{"gnu99_linux", evPOSIX, true},
		{"gnu99_linux", evCore, false},
		{"gnu11_linux", evMixedIO, true},
		{"gnu11_linux", evCpp, false},
		{"gnu17_linux", evGNUMod, true},
		{"gnu17_linux", evCore, false},
		{"gnu11_kernel", evGNU, true},
		{"gnu11_kernel", evCore, false},

		{"cxx17_strict", evCpp, true},
		{"cxx17_strict", evModern, false},
		{"cxx17_strict", evCore, false},
		{"cxx20_strict", evCpp, true},
		{"cxx20_strict", evModern, false},
		{"cxx20_strict", evCore, false},
		{"cxx23_strict", evCpp, true},
		{"cxx23_strict", evModern, false},
		{"cxx23_strict", evCore, false},
		{"gnu++17_linux", evCpp, true},
		{"gnu++17_linux", evGNU, true},
		{"gnu++17_linux", evCore, false},
		{"gnu++20_linux", evCpp, true},
		{"gnu++20_linux", evGNU, true},
		{"gnu++20_linux", evCore, false},
		{"gnu++23_linux", evCpp, true},
		{"gnu++23_linux", evGNU, true},
		{"gnu++23_linux", evCore, false},
	}
	for _, tc := range cases {
		got, found := Justify(tc.profile, tc.ev)
		if got != tc.want {
			t.Errorf("Justify(%s, %+v) = %v (%s), want %v", tc.profile, tc.ev, got, found, tc.want)
		}
		if found == "" {
			t.Errorf("Justify(%s) gave no account of the evidence", tc.profile)
		}
	}
	// CP 3.9: every profile has a row that earns the stamp and one that does not.
	seen := map[string]map[bool]bool{}
	for _, tc := range cases {
		if seen[tc.profile] == nil {
			seen[tc.profile] = map[bool]bool{}
		}
		seen[tc.profile][tc.want] = true
	}
	for _, c := range contract.ComplianceNames {
		if c != contract.CompliancePortable && len(seen[c]) != 2 {
			t.Errorf("%s needs a row that is justified and one that is not, has %v", c, seen[c])
		}
	}
	// Every non-portable compliance tier has a stated minimum evidence.
	for _, c := range contract.ComplianceNames {
		if c == contract.CompliancePortable {
			continue
		}
		if strings.Contains(MinimumEvidence(c), "no evidence rule") {
			t.Errorf("compliance %s has no evidence rule", c)
		}
	}
}

func TestParseLine(t *testing.T) {
	st, ok := ParseLine("/* @tartarus-file version=" + version.Number + " schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c99_strict reason=uses profile=x here */\r")
	if !ok || st.Schema != 2 || !st.NonPortable || st.Profile != "c99_strict" {
		t.Fatalf("non-portable: %+v %v", st, ok)
	}
	st, ok = ParseLine("/* @tartarus-file version=" + version.Number + " schema=2 env=hosted mem=no_alloc compliance=portable */")
	if !ok || st.NonPortable {
		t.Fatalf("portable: %+v %v", st, ok)
	}
	st, ok = ParseLine("/* @tartarus-file version=" + version.Number + " schema=1 env=hosted mem=no_alloc */")
	if !ok || st.Schema != 1 || st.NonPortable {
		t.Fatalf("schema 1: %+v %v", st, ok)
	}
	if _, ok := ParseLine("int x;"); ok {
		t.Fatal("non-stamp parsed")
	}
}

func TestHasU64Marker(t *testing.T) {
	if !HasU64Marker([]byte("#include \"tartarus_u64opt.h\"\n")) || !HasU64Marker([]byte("t_u64n x;")) {
		t.Fatal("markers not found")
	}
	if HasU64Marker([]byte("unsigned long long x; t_u64nope y;")) {
		t.Fatal("must not guess from integer widths")
	}
	for _, src := range []string{
		"/* @tartarus-file version=x schema=2 compliance=non_portable profile=c89_lp64 reason=needs t_u64n */\nint x;\n",
		"/* uses t_u64n later */ int x;\n",
		"// #include \"tartarus_u64opt.h\"\nint x;\n",
		"const char *s = \"t_u64n\";\n",
	} {
		if HasU64Marker([]byte(src)) {
			t.Errorf("marker in prose counted as evidence: %q", src)
		}
	}
	if !HasU64Marker([]byte("/* c */\n#include \"tartarus_u64opt.h\"\n")) {
		t.Error("quoted include after a comment not found")
	}
	if !HasC23Spelling([]byte("int *p = nullptr;")) || HasC23Spelling([]byte("/* nullptr */ _Alignas(8) char b;")) {
		t.Error("C23 spelling detection wrong")
	}
}
