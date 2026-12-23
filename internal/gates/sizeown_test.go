package gates

import (
	"reflect"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const ownMapSample = `Discarded input sections

 .text          0x0000000000000000        0x0 /usr/lib/crt1.o
 .text.unused   0x0000000000000000       0x30 /tmp/ccAAAA.o
 .data          0x0000000000000000        0x4 /tmp/ccBBBB.o

Memory Configuration

Name             Origin             Length             Attributes
*default*        0x0000000000000000 0xffffffffffffffff

Linker script and memory map

LOAD /usr/lib/crt1.o
LOAD /tmp/ccAAAA.o
LOAD /tmp/ccBBBB.o
LOAD /work/own-asm.o
LOAD /usr/lib/libc.a

.text           0x0000000000401000      0x300
 *(.text .stub .text.*)
 .text          0x0000000000401000      0x100 /tmp/ccAAAA.o
                0x0000000000401000                t_a
 .text          0x0000000000401100      0x180 /tmp/ccBBBB.o
 .text          0x0000000000401280       0x20 /work/own-asm.o
 *fill*         0x00000000004012a0        0x8

.rodata         0x0000000000402000       0x40
 .rodata.str1.1
                0x0000000000402000       0x1a /tmp/ccAAAA.o
                                         0x20 (size before relaxing)
 .rodata.str1.1
                0x000000000040201a        0x0 /tmp/ccBBBB.o
                                         0x12 (size before relaxing)
 .rodata        0x0000000000402020        0x8 /tmp/ccAAAA.o

.bss            0x0000000000403000       0x10
 .bss           0x0000000000403000        0x4 /tmp/ccAAAA.o
 COMMON         0x0000000000403004        0x8 /tmp/ccAAAA.o
`

func TestOwnFromMap(t *testing.T) {
	args := []string{"-std=c89", "-I.", "/s/t_a.c", "/s/test_t_a.c", "/work/own-asm.o", "-o", "/work/a"}
	got, err := ownFromMap(ownMapSample, args, []string{"/s/t_a.c", "/s/t_a_x86_64.S"}, []string{"/work/own-asm.o"}, "/tmp")
	// Merged strings count as the compiler wrote them, dropped sections too,
	// and nothing of the test, the C library or the padding.
	want := &diag.SectionBytes{Text: 0x100 + 0x30 + 0x20, ROData: 0x20 + 0x8, BSS: 0x4 + 0x8}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("own share %+v (%v), want %+v", got, err, want)
	}
	for name, c := range map[string]struct {
		m       string
		args    []string
		sources []string
		objects []string
	}{
		"fewer objects than sources": {strings.Replace(ownMapSample, "LOAD /tmp/ccBBBB.o\n", "", 1), args, []string{"/s/t_a.c"}, nil},
		"own source not in the call": {ownMapSample, args, []string{"/s/t_b.c"}, nil},
		"no section of the assembly": {strings.Replace(ownMapSample, "0x20 /work/own-asm.o\n", "0x20 /work/other.o\n", 1), args, []string{"/s/t_a.c", "/s/t_a_x86_64.S"}, []string{"/work/own-asm.o"}},
		"own assembly not named":     {ownMapSample, args, []string{"/s/t_a.c", "/s/t_a_x86_64.S"}, nil},
	} {
		if got, err := ownFromMap(c.m, c.args, c.sources, c.objects, "/tmp"); err == nil {
			t.Errorf("%s: got %+v, want an error", name, got)
		}
	}
}

func omfRecord(kind byte, body ...byte) []byte {
	n := len(body) + 1
	return append(append([]byte{kind, byte(n), byte(n >> 8)}, body...), 0)
}

func TestOMFSize(t *testing.T) {
	names := omfRecord(0x96, []byte("\x00\x07_a_TEXT\x04CODE\x05CONST\x04DATA\x04_BSS\x03BSS\x03FOO\x06DEBSYM")...)
	module := func(records ...[]byte) []byte {
		out := append(omfRecord(0x80, []byte("\x01a")...), names...)
		for _, r := range records {
			out = append(out, r...)
		}
		return append(out, omfRecord(0x8a, 0)...)
	}
	good := module(
		omfRecord(0x98, 0x28, 0x34, 0x12, 2, 3, 1),       // _a_TEXT CODE 0x1234
		omfRecord(0x98, 0x48, 0x07, 0x00, 4, 5, 1),       // CONST DATA 7
		omfRecord(0x99, 0x48, 0x10, 0, 0, 0, 6, 7, 1),    // _BSS BSS 16, 32-bit form
		omfRecord(0x98, 0x2a, 0x00, 0x00, 2, 3, 1),       // a full 64 KiB of code
		omfRecord(0x98, 0x48, 0x03, 0x00, 5, 0x80, 5, 1), // DATA DATA 3, two-byte index
		omfRecord(0x98, 0x48, 0x09, 0x00, 2, 9, 1))       // debug information, not loaded
	got, err := omfSize(good)
	if want := (diag.LaneSize{Text: 0x1234 + 0x10000, ROData: 7, Data: 3, BSS: 16}); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("sizes %+v (%v), want %+v", got, err, want)
	}
	for name, raw := range map[string][]byte{
		"no segment":        module(),
		"cut record":        good[:len(good)-1],
		"name out of range": module(omfRecord(0x98, 0x28, 1, 0, 20, 3, 1)),
		"cut segment":       module(omfRecord(0x98, 0x28, 1)),
		"unknown class":     module(omfRecord(0x98, 0x28, 1, 0, 2, 8, 1)),
		"communal data":     module(omfRecord(0x98, 0x28, 1, 0, 2, 3, 1), omfRecord(0xb0, 1, 'x', 0, 0x62, 4)),
	} {
		if got, err := omfSize(raw); err == nil {
			t.Errorf("%s: got %+v, want an error", name, got)
		}
	}
}

func TestVersionLine(t *testing.T) {
	const banner = "Open Watcom C x86 16-bit Optimizing Compiler\nVersion 2.0 beta Nov  1 2026 06:46:01 (64-bit)\nCopyright (c) 2002-2026\n"
	for _, c := range []struct{ tool, out, want string }{
		{"wcc", banner, "Open Watcom C x86 16-bit Optimizing Compiler, Version 2.0 beta Nov  1 2026 06:46:01 (64-bit)"},
		{"/opt/watcom/binl64/wcc386", "\n" + banner, "Open Watcom C x86 16-bit Optimizing Compiler, Version 2.0 beta Nov  1 2026 06:46:01 (64-bit)"},
		{"gcc", "gcc (Debian 14.2.0-19) 14.2.0\nCopyright (C) 2024\n", "gcc (Debian 14.2.0-19) 14.2.0"},
		{"wcc", "", ""},
	} {
		if got := versionLine(c.tool, c.out); got != c.want {
			t.Errorf("%s: %q, want %q", c.tool, got, c.want)
		}
	}
}
