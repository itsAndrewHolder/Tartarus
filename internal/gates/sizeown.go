package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// The slice's own share of a link (CP 9.13g). The total of a lane holds the
// test program, the dependencies, the runtime and the libraries too, and each
// of them moves without a change of the slice. The share is taken from the
// objects of that same link: from the linker map where one compiler call
// builds and links, from the object files where they are at hand. Sections
// count as the compiler wrote them, before the linker merges strings into the
// first object or drops an object nothing calls.

// ownSourcePaths are the slice's own sources on a lane: the C sources
// (sliceSourcePaths), then its assembly.
func ownSourcePaths(sliceDir string, m *contract.Manifest, lane string) []string {
	out := sliceSourcePaths(sliceDir, m, lane)
	l := selectionLane(lane)
	for _, s := range m.AllSources() {
		if contract.IsAsmSource(s) && m.SourceOnLaneFacts(s, l) {
			out = append(out, filepath.Join(sliceDir, filepath.Clean(s)))
		}
	}
	return out
}

// sizeLaneGates are the gates that build what L4-size measures on a lane.
var sizeLaneGates = map[string]string{
	lanes.LaneX8664GCC:        "L4-gcc-O2",
	lanes.LaneX8664Clang:      "L4-clang-O2",
	lanes.LaneX8664Musl:       "L4-musl",
	lanes.LaneDOS16:           dosGate,
	lanes.LaneLeon3Bare:       "L3-sparc-leon3",
	lanes.LaneSPARCUser:       "L3-sparc-user",
	lanes.LaneSPARC64User:     sparc64UserGate,
	lanes.LaneWinLLP64MinGW:   lanes.GateWinLLP64,
	lanes.LaneWinLLP64ClangCL: lanes.GateWinLLP64,
}

// SizeLanes are the lanes L4-size must have a row for: the lanes the gate is
// registered for, less those whose own gate has nothing to build (CP 9.13i:
// the tier, a quarantined slice, no test program, no assembly for that CPU).
// DOS has one row: dos16, or dos32 for a program that does not fit 16 bits.
func SizeLanes(sliceDir string, m *contract.Manifest, sdk bool) []string {
	planners := lanePlanners(sliceDir, m, sdk)
	var out []string
	for _, lane := range lanes.ForGate(sizeGate, sdk) {
		if lane == lanes.LaneDOS32 {
			continue // the DOS row above
		}
		plan, ok := planners[sizeLaneGates[lane]]
		if !ok || plan().idle {
			continue
		}
		if lane == lanes.LaneWinLLP64ClangCL && len(sliceSourcePaths(sliceDir, m, lane)) == 0 {
			continue // it compiles the sources and no test
		}
		out = append(out, lane)
	}
	return out
}

// ownLink finds the slice's own objects in one compiler call that also links.
type ownLink struct {
	mapPath string
	args    []string
	sources []string // the slice's own sources
	objects []string // own objects the call takes as files (assembly)
}

func newOwnLink(mapPath string, sources, args []string) *ownLink {
	return &ownLink{mapPath: mapPath, args: slices.Clone(args), sources: sources}
}

// flag asks the linker for the map; it changes nothing in the program.
func (o *ownLink) flag() string { return "-Wl,-Map," + o.mapPath }

// size sums the own objects' sections, or returns nil when the map does not
// show every one of them.
func (o *ownLink) size() *diag.SectionBytes {
	if o == nil {
		return nil
	}
	raw, err := os.ReadFile(o.mapPath)
	if err != nil {
		return nil
	}
	size, err := ownFromMap(string(raw), o.args, o.sources, o.objects, os.TempDir())
	if err != nil {
		return nil
	}
	return size
}

// compiledInput says that a compiler argument is a source it turns into a
// temporary object of its own.
func compiledInput(arg string) bool {
	switch filepath.Ext(arg) {
	case ".c", ".S", ".s", ".cc", ".cpp", ".cxx", ".C":
		return !strings.HasPrefix(arg, "-")
	}
	return false
}

// ownFromMap reads a GNU ld map. The compiler driver hands the linker one
// temporary object for each source, in the order of its command line, and the
// map lists them in that order as LOAD lines.
func ownFromMap(linkMap string, args, sources, objects []string, tempDir string) (*diag.SectionBytes, error) {
	var inputs, temps []string
	for _, a := range args {
		if compiledInput(a) {
			inputs = append(inputs, a)
		}
	}
	for _, line := range strings.Split(linkMap, "\n") {
		if p, ok := strings.CutPrefix(line, "LOAD "); ok && filepath.Ext(p) == ".o" &&
			filepath.Dir(p) == filepath.Clean(tempDir) && !slices.Contains(args, p) {
			temps = append(temps, p)
		}
	}
	if len(temps) != len(inputs) {
		return nil, fmt.Errorf("the map loads %d temporary objects for %d sources", len(temps), len(inputs))
	}
	own := map[string]bool{}
	for _, o := range objects {
		own[o] = true
	}
	for _, s := range sources {
		if i := slices.Index(inputs, s); i >= 0 {
			own[temps[i]] = true
		}
	}
	if len(own) != len(sources) {
		return nil, fmt.Errorf("the map shows %d of %d own sources", len(own), len(sources))
	}
	var size diag.LaneSize
	shown := map[string]bool{}
	for _, s := range mapSections(linkMap) {
		if own[s.object] {
			shown[s.object] = true
			if s.name == "COMMON" {
				s.name = ".bss"
			}
			addSection(&size, s.name, s.size)
		}
	}
	if len(shown) != len(own) {
		return nil, fmt.Errorf("the map lists sections of %d of %d own objects", len(shown), len(own))
	}
	return ownBytes(size), nil
}

type mapSection struct {
	name, object string
	size         uint64
}

var (
	mapSectionRE = regexp.MustCompile(`^ (\S+)?\s+0x[0-9a-f]+\s+0x([0-9a-f]+)\s+(\S.*)$`)
	mapNameRE    = regexp.MustCompile(`^ (\S+)$`)
	mapRawRE     = regexp.MustCompile(`^\s+0x([0-9a-f]+) \(size before relaxing\)$`)
)

// mapSections lists every input section of a GNU ld map, the discarded ones
// included, at its size before the linker relaxed or merged it. A long section
// name stands on a line of its own.
func mapSections(linkMap string) []mapSection {
	var out []mapSection
	pending, last := "", false
	for _, line := range strings.Split(linkMap, "\n") {
		if m := mapRawRE.FindStringSubmatch(line); m != nil {
			if last {
				out[len(out)-1].size, _ = strconv.ParseUint(m[1], 16, 64)
			}
			pending, last = "", false
			continue
		}
		if m := mapSectionRE.FindStringSubmatch(line); m != nil {
			name := m[1]
			if name == "" {
				name = pending
			}
			pending, last = "", false
			if name != "" {
				n, _ := strconv.ParseUint(m[2], 16, 64)
				out = append(out, mapSection{name: name, object: m[3], size: n})
				last = true
			}
			continue
		}
		pending, last = "", false
		if m := mapNameRE.FindStringSubmatch(line); m != nil {
			pending = m[1]
		}
	}
	return out
}

func ownBytes(s diag.LaneSize) *diag.SectionBytes {
	return &diag.SectionBytes{Text: s.Text, ROData: s.ROData, Data: s.Data, BSS: s.BSS}
}

// sumObjects adds up the sections of object files; nil when one cannot be
// read, or when there is none.
func sumObjects(paths []string, read func(string) (diag.LaneSize, error)) *diag.SectionBytes {
	if len(paths) == 0 {
		return nil
	}
	var sum diag.LaneSize
	for _, p := range paths {
		s, err := read(p)
		if err != nil {
			return nil
		}
		sum.Text += s.Text
		sum.ROData += s.ROData
		sum.Data += s.Data
		sum.BSS += s.BSS
	}
	return ownBytes(sum)
}

// OMF record types (Tool Interface Standard, Relocatable Object Module Format
// 1.1); an odd type is the 32-bit form.
const (
	omfLNAMES  = 0x96
	omfLLNAMES = 0xca
	omfSEGDEF  = 0x98
	omfCOMDEF  = 0xb0
	omfCOMDAT  = 0xc2
	omfLCOMDEF = 0xb8
)

// omfDebugClass are the classes of debug information, which no program loads.
var omfDebugClass = map[string]bool{"DEBSYM": true, "DEBTYP": true, "DWARF": true}

// readOMFSize adds up the segments an Open Watcom object defines.
func readOMFSize(path string) (diag.LaneSize, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return diag.LaneSize{}, err
	}
	return omfSize(raw)
}

func omfSize(raw []byte) (diag.LaneSize, error) {
	var size diag.LaneSize
	names := []string{""}
	segments := 0
	for len(raw) > 0 {
		if len(raw) < 3 {
			return size, fmt.Errorf("OMF: cut record header")
		}
		n := int(raw[1]) | int(raw[2])<<8
		if n < 1 || len(raw) < 3+n {
			return size, fmt.Errorf("OMF: cut record %#x", raw[0])
		}
		kind, body := raw[0], raw[3:3+n-1] // the last byte is the checksum
		raw = raw[3+n:]
		switch kind &^ 1 {
		case omfLNAMES, omfLLNAMES:
			for len(body) > 0 {
				l := int(body[0])
				if len(body) < 1+l {
					return size, fmt.Errorf("OMF: cut name")
				}
				names = append(names, string(body[1:1+l]))
				body = body[1+l:]
			}
		case omfSEGDEF:
			length, name, class, err := omfSegment(kind, body)
			if err != nil {
				return size, err
			}
			if name >= len(names) || class >= len(names) {
				return size, fmt.Errorf("OMF: segment name %d of %d", max(name, class), len(names)-1)
			}
			segments++
			if !addDOSSegment(&size, names[name], names[class], length) && length > 0 && !omfDebugClass[names[class]] {
				return size, fmt.Errorf("OMF: %d bytes in segment %q of the unknown class %q", length, names[name], names[class])
			}
		case omfCOMDEF, omfCOMDAT, omfLCOMDEF:
			// Bytes outside every segment: a sum without them would be
			// too small in silence.
			return size, fmt.Errorf("OMF: communal record %#x", kind)
		}
	}
	if segments == 0 {
		return size, fmt.Errorf("OMF: no segment")
	}
	return size, nil
}

func omfSegment(kind byte, body []byte) (length uint64, name, class int, err error) {
	cut := fmt.Errorf("OMF: cut segment")
	if len(body) < 1 {
		return 0, 0, 0, cut
	}
	attr := body[0]
	body = body[1:]
	if attr>>5 == 0 { // an absolute segment names its frame
		if len(body) < 3 {
			return 0, 0, 0, cut
		}
		body = body[3:]
	}
	width := 2
	if kind&1 == 1 {
		width = 4
	}
	if len(body) < width {
		return 0, 0, 0, cut
	}
	for i := width - 1; i >= 0; i-- {
		length = length<<8 | uint64(body[i])
	}
	if attr&2 != 0 && length == 0 { // the big bit: a full 64 KiB (or 4 GiB)
		length = 1 << (8 * width)
	}
	body = body[width:]
	for _, index := range []*int{&name, &class} {
		if len(body) < 1 {
			return 0, 0, 0, cut
		}
		*index = int(body[0])
		if body[0]&0x80 != 0 {
			if len(body) < 2 {
				return 0, 0, 0, cut
			}
			*index = int(body[0]&0x7f)<<8 | int(body[1])
			body = body[1:]
		}
		body = body[1:]
	}
	return length, name, class, nil
}
