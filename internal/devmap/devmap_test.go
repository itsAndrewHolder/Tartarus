package devmap

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// omfRecord is one decoded OMF record.
type omfRecord struct {
	typ  byte
	body []byte
}

// decodeOMF splits obj into records, checking each length and checksum.
func decodeOMF(t *testing.T, obj []byte) []omfRecord {
	t.Helper()
	var recs []omfRecord
	for i := 0; i < len(obj); {
		if i+3 > len(obj) {
			t.Fatalf("truncated record header at %d", i)
		}
		n := int(obj[i+1]) | int(obj[i+2])<<8
		end := i + 3 + n
		if n < 1 || end > len(obj) {
			t.Fatalf("record at %d: length %d runs past the object", i, n)
		}
		var sum byte
		for _, c := range obj[i:end] {
			sum += c
		}
		if sum != 0 {
			t.Fatalf("record %#x at %d: checksum leaves %#x", obj[i], i, sum)
		}
		recs = append(recs, omfRecord{typ: obj[i], body: obj[i+3 : end-1]})
		i = end
	}
	return recs
}

// publics decodes a PUBDEF (90h) body with group 0, segment 0 and a frame.
func publics(t *testing.T, body []byte) (frame uint16, names []string, offsets []uint32) {
	t.Helper()
	if len(body) < 4 || body[0] != 0 || body[1] != 0 {
		t.Fatalf("PUBDEF %x: want group 0, segment 0 and a frame", body)
	}
	frame = uint16(body[2]) | uint16(body[3])<<8
	for i := 4; i < len(body); {
		n := int(body[i])
		if i+1+n+3 > len(body) {
			t.Fatalf("PUBDEF %x: truncated public", body)
		}
		names = append(names, string(body[i+1:i+1+n]))
		off := body[i+1+n:]
		offsets = append(offsets, uint32(off[0])|uint32(off[1])<<8)
		if off[2] != 0 {
			t.Fatalf("PUBDEF %x: type index %d, want 0", body, off[2])
		}
		i += 1 + n + 3
	}
	return frame, names, offsets
}

// TestTable (CP 8.21c): arch/devices.json loads, names only Open Watcom
// lanes (the one toolchain whose objects this package writes), and every
// device is declared extern volatile with its type in its header.
func TestTable(t *testing.T) {
	table, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Devices) == 0 {
		t.Fatal("arch/devices.json has no device")
	}
	for _, lane := range table.Lanes() {
		p, ok := lanes.Get(lane)
		if !ok {
			t.Errorf("arch/devices.json names unknown lane %q", lane)
			continue
		}
		if p.Toolchain != "wcc" && p.Toolchain != "wcc386" {
			t.Errorf("lane %s uses %s; devmap writes Open Watcom objects only", lane, p.Toolchain)
		}
	}
	for _, d := range table.Devices {
		raw, err := os.ReadFile(filepath.Join("..", "..", "arch", filepath.FromSlash(d.Header)))
		if err != nil {
			t.Fatalf("device %s: %v", d.Name, err)
		}
		decl := regexp.MustCompile(`(?m)^extern volatile ` + regexp.QuoteMeta(d.CType) + ` ` + regexp.QuoteMeta(d.Name) + `;$`)
		if !decl.Match(raw) {
			t.Errorf("%s does not declare \"extern volatile %s %s;\"", d.Header, d.CType, d.Name)
		}
	}
}

// TestBIOSTick pins the one device the DOS lanes read: the BIOS tick word,
// 0040:006C in real mode and linear 0x46C on the flat lane.
func TestBIOSTick(t *testing.T) {
	table, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Placed{
		lanes.LaneDOS16: {Name: "t_bios_tick", Frame: 0x40, Offset: 0x6C},
		lanes.LaneDOS32: {Name: "t_bios_tick", Frame: 0, Offset: 0x46C},
	}
	for lane, w := range want {
		got := table.ForLane(lane)
		if len(got) != 1 || got[0] != w {
			t.Errorf("%s places %+v; want [%+v]", lane, got, w)
		}
	}
}

// TestWatcomOMF: the object holds only THEADR, absolute PUBDEFs and MODEND
// (no code, no data, no segment), every public is the device's Watcom data
// name at its frame and offset, and the bytes are stable.
func TestWatcomOMF(t *testing.T) {
	table, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, lane := range table.Lanes() {
		obj, ok, err := table.WatcomOMF(lane)
		if err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", lane, ok, err)
		}
		again, _, _ := table.WatcomOMF(lane)
		if !bytes.Equal(obj, again) {
			t.Fatalf("%s: object bytes differ between runs", lane)
		}
		recs := decodeOMF(t, obj)
		if len(recs) < 3 || recs[0].typ != 0x80 || recs[len(recs)-1].typ != 0x8A {
			t.Fatalf("%s: records %v; want THEADR, PUBDEF..., MODEND", lane, recs)
		}
		if name := string(recs[0].body[1:]); name != "t_devices_"+lane || int(recs[0].body[0]) != len(name) {
			t.Errorf("%s: module name %q", lane, recs[0].body)
		}
		got := map[string]Placed{}
		for _, r := range recs[1 : len(recs)-1] {
			if r.typ != 0x90 {
				t.Fatalf("%s: record %#x; only 16-bit PUBDEF (90h) is expected for these offsets", lane, r.typ)
			}
			frame, names, offs := publics(t, r.body)
			for i, n := range names {
				if !strings.HasPrefix(n, "_") {
					t.Errorf("%s: public %q lacks the Watcom data-name underscore", lane, n)
				}
				got[strings.TrimPrefix(n, "_")] = Placed{Name: strings.TrimPrefix(n, "_"), Frame: frame, Offset: offs[i]}
			}
		}
		for _, p := range table.ForLane(lane) {
			if got[p.Name] != p {
				t.Errorf("%s: object places %+v; want %+v", lane, got[p.Name], p)
			}
		}
		if len(got) != len(table.ForLane(lane)) {
			t.Errorf("%s: object has %d publics; table has %d", lane, len(got), len(table.ForLane(lane)))
		}
	}
	if _, ok, err := table.WatcomOMF("leon3-bare"); ok || err != nil {
		t.Errorf("a lane with no device gets an object (ok=%v err=%v)", ok, err)
	}
}

// TestWideOffset: an offset past 64 KiB uses the 32-bit PUBDEF (91h).
func TestWideOffset(t *testing.T) {
	table, err := Parse([]byte(`{"schema":1,"doc":"","devices":[{"name":"t_far_dev","c_type":"t_u32","header":"dos/x.h","doc":"","at":{"dos32":{"frame":"0","offset":"0x100000"}}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	obj, ok, err := table.WatcomOMF("dos32")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	recs := decodeOMF(t, obj)
	if recs[1].typ != 0x91 {
		t.Fatalf("record %#x; want 91h", recs[1].typ)
	}
	b := recs[1].body
	off := b[4+1+len("_t_far_dev"):]
	if got := uint32(off[0]) | uint32(off[1])<<8 | uint32(off[2])<<16 | uint32(off[3])<<24; got != 0x100000 {
		t.Errorf("offset %#x", got)
	}
}

// TestParseRejects: a malformed table never reaches a link.
func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"schema":    `{"schema":2,"doc":"","devices":[]}`,
		"unknown":   `{"schema":1,"doc":"","devices":[],"extra":1}`,
		"name":      `{"schema":1,"doc":"","devices":[{"name":"Bad-Name","c_type":"t_u16","header":"dos/x.h","doc":"","at":{"dos16":{"frame":"0","offset":"0"}}}]}`,
		"duplicate": `{"schema":1,"doc":"","devices":[{"name":"t_a","c_type":"t_u16","header":"dos/x.h","doc":"","at":{"dos16":{"frame":"0","offset":"0"}}},{"name":"t_a","c_type":"t_u16","header":"dos/x.h","doc":"","at":{"dos16":{"frame":"0","offset":"2"}}}]}`,
		"no lane":   `{"schema":1,"doc":"","devices":[{"name":"t_a","c_type":"t_u16","header":"dos/x.h","doc":"","at":{}}]}`,
		"frame":     `{"schema":1,"doc":"","devices":[{"name":"t_a","c_type":"t_u16","header":"dos/x.h","doc":"","at":{"dos16":{"frame":"0x10000","offset":"0"}}}]}`,
		"offset":    `{"schema":1,"doc":"","devices":[{"name":"t_a","c_type":"t_u16","header":"dos/x.h","doc":"","at":{"dos16":{"frame":"0","offset":"x"}}}]}`,
	}
	for name, raw := range cases {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("%s: accepted %s", name, raw)
		}
	}
}
