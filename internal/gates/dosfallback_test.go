package gates

import "testing"

// TestDOS16FallbackRule (CP 2.10a): the 16->32-bit fallback follows the
// stored Layer 2 rule: size/segment overflow or Watcom 64-bit integer helpers
// only. Any other undefined reference fails the 16-bit lane.
func TestDOS16FallbackRule(t *testing.T) {
	for msg, want := range map[string]bool{
		"Error! E2028: __I8M is an undefined reference":                                                                              true,
		"Error! E2028: __U8D is an undefined reference\nError! E2028: __I8LS is an undefined reference":                              true,
		"Error! E2028: t_missing_symbol_ is an undefined reference":                                                                  false,
		"Warning! W1008: cannot open math87l.lib : No such file or directory\nError! E2028: __EFG_Format_ is an undefined reference": false,
		"Error! E2028: __U8M is an undefined reference\nError! E2028: foo_ is an undefined reference":                                false,
		"Error! E2020: segment _DATA exceeds 64K":                                                                                    true,
		"Error! E1098: 'buf' object size too large":                                                                                  true,
		"Error! E2030: multiple starting addresses found":                                                                            false,
	} {
		if got := is16BitOverflowOr64BitErr(msg); got != want {
			t.Errorf("fallback(%q) = %v, want %v", msg, got, want)
		}
	}
	if got := dosUndefinedNon64("Error! E2028: __I8M is an undefined reference\nError! E2028: t_x_ is an undefined reference"); len(got) != 1 || got[0] != "t_x_" {
		t.Errorf("dosUndefinedNon64 = %v", got)
	}
}
