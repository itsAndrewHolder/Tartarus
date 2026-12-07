package gates

import (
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
