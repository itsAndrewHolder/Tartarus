package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readWatcomSample reads a real wlink/dmpobj sample from testdata/.
func readWatcomSample(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read sample %s: %v", name, err)
	}
	return string(b)
}

// useDmpobj points the package at a fake dmpobj for one test.
func useDmpobj(t *testing.T, path string) {
	t.Helper()
	old := dmpobjBin
	dmpobjBin = path
	t.Cleanup(func() { dmpobjBin = old })
}

// TestWatcomMapLocate (CP 2.4): on a real wlink map, an address inside a CODE
// segment resolves to the nearest preceding public symbol and its module;
// data (DGROUP) and code before the segment's first public symbol (static
// functions are not in the map) are never located.
func TestWatcomMapLocate(t *testing.T) {
	m := ParseWatcomMap(readWatcomSample(t, "watcom_sample.map"))
	for _, tc := range []struct {
		linear       uint32
		fn, mod, seg string
		off          uint32
	}{
		{0x05e2 + 0x10, "t_dos_user_main", "test_dos16.obj", "test_dos16_TEXT", 0x10},
		{0x027b + 0x04, "t_assert_fail", "dosrt.obj", "tartarus_dos_runtime_TEXT", 0x027b + 0x04 - 0x4c},
		{0x0000 + 0x20, "dos16_scale", "dos16.obj", "dos16_TEXT", 0x20},
	} {
		lo, ok := m.Locate(tc.linear)
		if !ok || lo.Func != tc.fn || lo.Module != tc.mod || lo.Segment != tc.seg || lo.SegOffset != tc.off {
			t.Fatalf("Locate(0x%x) = %+v ok=%v, want %s in %s (%s+0x%x)", tc.linear, lo, ok, tc.fn, tc.mod, tc.seg, tc.off)
		}
	}
	if lo, ok := m.Locate(0x014c); ok {
		t.Fatalf("0x14c precedes the runtime's first public symbol, want not located, got %+v", lo)
	}
	if lo, ok := m.Locate(0xb80); ok {
		t.Fatalf("0xb80 is in DGROUP, want not located, got %+v", lo)
	}
}

// TestParseDosFault (CP 2.4): linear = (cs-base)*16 + ip; cs below base is not
// inside the loaded image and is rejected.
func TestParseDosFault(t *testing.T) {
	name, linear, cs, ip, ok := ParseDosFault("... T_DOS_FAULT:DIV_BY_ZERO cs=1235 ip=002E base=1234\r\n")
	if !ok || name != "DIV_BY_ZERO" || linear != 0x3E || cs != 0x1235 || ip != 0x2E {
		t.Fatalf("got %q linear=0x%x cs=%04X ip=%04X ok=%v", name, linear, cs, ip, ok)
	}
	if _, _, _, _, ok := ParseDosFault("T_DOS_FAULT:DIV_BY_ZERO cs=0100 ip=002E base=0200"); ok {
		t.Fatalf("cs below base reported ok, want false")
	}
	if _, _, _, _, ok := ParseDosFault("no marker here"); ok {
		t.Fatalf("missing marker reported ok, want false")
	}
}

// TestDosFaultLinnum (CP 2.4): THEADR names the source, LINNUM pairs give the
// line covering an offset, and nothing is invented without pairs.
func TestDosFaultLinnum(t *testing.T) {
	src, pairs := parseLinnum(readWatcomSample(t, "watcom_sample.dmpobj"))
	if src != "/workspace/src/divz.c" {
		t.Fatalf("src = %q, want /workspace/src/divz.c", src)
	}
	for off, want := range map[uint32]int{0x2E: 6, 0x30: 7, 0: 3} {
		if got := lineAt(pairs, off); got != want {
			t.Fatalf("lineAt(0x%x) = %d, want %d", off, got, want)
		}
	}
	if got := lineAt(nil, 0x2E); got != 0 {
		t.Fatalf("lineAt(no pairs) = %d, want 0", got)
	}
}

// TestDosFaultDiagnostic (CP 2.4): the map names the function, dmpobj's line
// records give file:line; with no map the message is the raw serial line.
func TestDosFaultDiagnostic(t *testing.T) {
	dir := t.TempDir()
	dumpPath := filepath.Join(dir, "s0.dmpobj")
	if err := os.WriteFile(dumpPath, []byte(readWatcomSample(t, "watcom_sample.dmpobj")), 0o644); err != nil {
		t.Fatal(err)
	}
	useDmpobj(t, writeFakeTool(t, dir, "fake-dmpobj", "#!/bin/sh\ncat '"+dumpPath+"'\n"))

	obj := filepath.Join(dir, "s0.obj")
	mapPath := filepath.Join(dir, "TEST.MAP")
	mapText := `Segment                Class          Group          Address         Size
=======                =====          =====          =======         ====
divz_TEXT              CODE           AUTO           0000:0000       00000035
_DATA                  DATA           DGROUP         0004:0000       00000010

Address        Symbol
=======        ======

Module: ` + obj + `(s0.obj)
0000:0000      divz_ratio_
`
	if err := os.WriteFile(mapPath, []byte(mapText), 0o644); err != nil {
		t.Fatal(err)
	}

	serial := "T_DOS_FAULT:DIV_BY_ZERO cs=0800 ip=002E base=0800\r\n"
	d := dosFaultDiagnostic(context.Background(), serial, mapPath)
	if d.Gate != "L2-dos" || d.Tool != "qemu-system-i386" || d.RuleID != "T-L2-DOS-FAULT" || d.Severity != "error" {
		t.Fatalf("gate/tool/rule/sev = %s/%s/%s/%s", d.Gate, d.Tool, d.RuleID, d.Severity)
	}
	if d.File != "divz.c" || d.Line != 6 {
		t.Fatalf("file:line = %q:%d, want divz.c:6", d.File, d.Line)
	}
	for _, want := range []string{"divz_ratio", "divz.c", "cs:ip=0800:002E"} {
		if !strings.Contains(d.Message, want) {
			t.Fatalf("message = %q, want %q", d.Message, want)
		}
	}

	missing := dosFaultDiagnostic(context.Background(), serial, filepath.Join(dir, "nope.map"))
	if missing.File != "" || missing.Line != 0 || missing.Message != "T_DOS_FAULT:DIV_BY_ZERO cs=0800 ip=002E base=0800" {
		t.Fatalf("missing map: got %q:%d %q, want the raw line and no location", missing.File, missing.Line, missing.Message)
	}
}

// TestDosFaultLinnumMultiSeg: LINNUM offsets are segment-relative, so an
// object with line records for two segments yields no line (never a guess).
func TestDosFaultLinnumMultiSeg(t *testing.T) {
	out := "THEADR(80) recnum:1\n    '/workspace/src/a.c'\n" +
		"LINNUM(94) recnum:9\n    Group: 0, Seg: 1\n         3:00000000h       5:00000012h\n" +
		"LINNUM(94) recnum:12\n    Group: 0, Seg: 3\n         9:00000000h\n"
	if _, pairs := parseLinnum(out); lineAt(pairs, 0x12) != 0 {
		t.Fatalf("two-segment LINNUM gave line %d, want 0", lineAt(pairs, 0x12))
	}
}
