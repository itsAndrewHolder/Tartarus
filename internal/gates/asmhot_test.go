package gates

import (
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"reflect"
	"testing"
)

func TestParseAsmCalls(t *testing.T) {
	for _, tc := range []struct {
		name string
		omf  bool
		text string
		want map[string][]string
	}{
		{
			name: "i386 relocation",
			text: `00000000 <hot>:
   0: call 1 <hot+0x1>
        1: R_386_PLT32 __udivdi3
   5: mov 0x0,%eax
        6: R_386_32 memcpy
   a: ret
00000010 <cold>:
  10: jmp 11 <cold+0x1>
        11: R_386_PC32 memmove-0x4`,
			want: map[string][]string{"hot": {"__udivdi3"}, "cold": {"memmove"}},
		},
		{
			name: "SPARC relocation and resolved call",
			text: `00000000 <hot>:
   0: call 0 <hot>
        0: R_SPARC_WDISP30 .udiv
   4: nop
   8: call 20 <__addsf3>
   c: nop`,
			want: map[string][]string{"hot": {".udiv", "__addsf3"}},
		},
		{
			name: "Watcom local labels and tail branch",
			omf:  true,
			text: `0000          hot_:
0000  74 05   je L$1
0002  9A 00 00 00 00   call __STK
0007          L$1:
0007  EA 00 00 00 00   jmp memcpy_
Routine Size: 12 bytes,    Routine Base: probe_TEXT + 0000
000C          inline_:
000C  01 D0   add ax,dx
000E  CB      retf`,
			want: map[string][]string{"hot_": {"memcpy_"}, "inline_": nil},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseAsmCalls(tc.text, tc.omf); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDOS16FallbackSkip(t *testing.T) {
	both := []string{lanes.LaneX8664GCC, lanes.LaneDOS16, lanes.LaneDOS32}
	overflow := "test.c(3): Error! E1098: Maximum struct size is 64K"
	cases := []struct {
		name     string
		lane     string
		selected []string
		msg      string
		want     bool
	}{
		{"fallback error with dos32", lanes.LaneDOS16, both, overflow, true},
		{"64-bit helper only", lanes.LaneDOS16, both, "Error! E2028: __U8M is an undefined reference", true},
		{"real compile error", lanes.LaneDOS16, both, "test.c(3): Error! E1011: Symbol 'x' has not been declared", false},
		{"no dos32 lane", lanes.LaneDOS16, []string{lanes.LaneDOS16}, overflow, false},
		{"other lane", lanes.LaneDOS32, both, overflow, false},
	}
	for _, tc := range cases {
		if got := dos16FallbackSkip(tc.lane, tc.selected, tc.msg); got != tc.want {
			t.Errorf("%s: dos16FallbackSkip = %v, want %v", tc.name, got, tc.want)
		}
	}
}
