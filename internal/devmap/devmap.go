// Package devmap reads arch/devices.json, the fixed-address device objects
// of lanes whose linker has no script language (CP 8.21c, Andrew 2026-12-17),
// and writes, per lane, a linker object that only declares each device symbol
// at its address. C reaches such a device as an extern volatile object, the
// same way it reaches LEON3's register blocks placed by arch/leon3/leon3.ld:
// no integer becomes a pointer in C (docs/misra/mechanisms.md,
// mech-mmio-windows).
//
// Open Watcom's wlink (the DOS lanes) has no directive that places a symbol
// at an address, but it links an absolute public from an OMF object. The
// object written here holds three records: THEADR (the module name), PUBDEF
// with group 0, segment 0 and an absolute frame (one public per device), and
// MODEND. No assembly source is involved.
package devmap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"

	"github.com/itsAndrewHolder/Tartarus/arch"
)

// Address is a device's place in one lane's address space: a real-mode
// frame (paragraph) and an offset. A flat lane uses frame 0.
type Address struct {
	Frame  string `json:"frame"`
	Offset string `json:"offset"`
}

// Device is one row of arch/devices.json.
type Device struct {
	Name   string             `json:"name"`
	CType  string             `json:"c_type"`
	Header string             `json:"header"`
	Doc    string             `json:"doc"`
	At     map[string]Address `json:"at"`
}

// Table is arch/devices.json.
type Table struct {
	Schema  int      `json:"schema"`
	Doc     string   `json:"doc"`
	Devices []Device `json:"devices"`
}

// Placed is a device resolved for one lane.
type Placed struct {
	Name   string
	Frame  uint16
	Offset uint32
}

var cName = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Parse decodes and validates a device table.
func Parse(raw []byte) (*Table, error) {
	var t Table
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("devmap: %w", err)
	}
	if t.Schema != 1 {
		return nil, fmt.Errorf("devmap: schema %d, want 1", t.Schema)
	}
	seen := make(map[string]bool)
	for _, d := range t.Devices {
		// C89 guarantees 31 significant characters for internal names; the
		// Watcom data name adds one underscore.
		if !cName.MatchString(d.Name) || len(d.Name) > 30 {
			return nil, fmt.Errorf("devmap: device name %q is not a short lower-case C identifier", d.Name)
		}
		if seen[d.Name] {
			return nil, fmt.Errorf("devmap: device %s listed twice", d.Name)
		}
		seen[d.Name] = true
		if d.CType == "" || d.Header == "" || len(d.At) == 0 {
			return nil, fmt.Errorf("devmap: device %s needs c_type, header and at least one lane", d.Name)
		}
		for lane, a := range d.At {
			if _, err := resolve(a); err != nil {
				return nil, fmt.Errorf("devmap: device %s on %s: %w", d.Name, lane, err)
			}
		}
	}
	return &t, nil
}

// Load returns the embedded arch/devices.json.
func Load() (*Table, error) {
	return Parse(arch.Devices)
}

func resolve(a Address) (Placed, error) {
	f, err := strconv.ParseUint(a.Frame, 0, 16)
	if err != nil {
		return Placed{}, fmt.Errorf("frame %q: %w", a.Frame, err)
	}
	o, err := strconv.ParseUint(a.Offset, 0, 32)
	if err != nil {
		return Placed{}, fmt.Errorf("offset %q: %w", a.Offset, err)
	}
	return Placed{Frame: uint16(f), Offset: uint32(o)}, nil
}

// ForLane returns the devices placed on lane, sorted by name.
func (t *Table) ForLane(lane string) []Placed {
	var out []Placed
	for _, d := range t.Devices {
		a, ok := d.At[lane]
		if !ok {
			continue
		}
		p, err := resolve(a) // validated by Parse
		if err != nil {
			continue
		}
		p.Name = d.Name
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Lanes returns every lane that places at least one device, sorted.
func (t *Table) Lanes() []string {
	seen := make(map[string]bool)
	for _, d := range t.Devices {
		for lane := range d.At {
			seen[lane] = true
		}
	}
	out := make([]string, 0, len(seen))
	for lane := range seen {
		out = append(out, lane)
	}
	sort.Strings(out)
	return out
}

// ObjectName is the file name of lane's device object, as the gates link it
// and the modular export ships it beside the cycle sources.
func ObjectName(lane string) string {
	return "t_devices_" + lane + ".obj"
}

// WatcomOMF returns the OMF object that declares each of lane's devices as an
// absolute public under its Open Watcom data name (a leading underscore). ok
// is false when the lane places no device.
func (t *Table) WatcomOMF(lane string) (obj []byte, ok bool, err error) {
	devs := t.ForLane(lane)
	if len(devs) == 0 {
		return nil, false, nil
	}
	var b bytes.Buffer
	module := "t_devices_" + lane
	writeRecord(&b, 0x80, append([]byte{byte(len(module))}, module...))
	// One PUBDEF per frame: group index 0, segment index 0, then the frame
	// number; each public is a name, an offset and type index 0. A 16-bit
	// offset uses record 90h, a wider one 91h.
	frames := make(map[uint16][]Placed)
	var order []uint16
	for _, d := range devs {
		if _, seen := frames[d.Frame]; !seen {
			order = append(order, d.Frame)
		}
		frames[d.Frame] = append(frames[d.Frame], d)
	}
	for _, f := range order {
		wide := false
		for _, d := range frames[f] {
			if d.Offset > 0xFFFF {
				wide = true
			}
		}
		body := []byte{0x00, 0x00, byte(f), byte(f >> 8)}
		for _, d := range frames[f] {
			name := "_" + d.Name
			body = append(body, byte(len(name)))
			body = append(body, name...)
			body = append(body, byte(d.Offset), byte(d.Offset>>8))
			if wide {
				body = append(body, byte(d.Offset>>16), byte(d.Offset>>24))
			}
			body = append(body, 0x00)
		}
		rec := byte(0x90)
		if wide {
			rec = 0x91
		}
		if len(body) > 1020 {
			return nil, false, fmt.Errorf("devmap: lane %s frame %#x: too many devices for one record", lane, f)
		}
		writeRecord(&b, rec, body)
	}
	writeRecord(&b, 0x8A, []byte{0x00})
	return b.Bytes(), true, nil
}

// writeRecord appends one OMF record: type, 16-bit length (body plus the
// checksum byte), body, and a checksum that makes the record's bytes sum to
// zero modulo 256.
func writeRecord(b *bytes.Buffer, typ byte, body []byte) {
	n := len(body) + 1
	rec := append([]byte{typ, byte(n), byte(n >> 8)}, body...)
	var sum byte
	for _, c := range rec {
		sum += c
	}
	rec = append(rec, -sum)
	b.Write(rec)
}
