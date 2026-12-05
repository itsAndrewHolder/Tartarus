package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// CP 2.4 (D4): a 16-bit DOS CPU fault is reported by the guest runtime as
// "T_DOS_FAULT:<NAME> cs=XXXX ip=XXXX base=XXXX" (arch/dos/tartarus_dos_runtime.c).
// The loader segment is base, so the fault's linear address is
// (cs-base)*16 + ip. wlink's map (option map=) names the module and symbol at
// that address; Watcom's OMF line records, read back with dmpobj, give the
// source line. Both are parsed here so layer2.go only has to build the
// diagnostic; nothing is guessed when a step is missing.

// dmpobjBin dumps an OMF object's records (THEADR, LINNUM, ...). A var, not a
// const, so unit tests can point it at a fake script.
var dmpobjBin = "dmpobj"

// dmpobjTimeout bounds one dmpobj invocation.
const dmpobjTimeout = 20 * time.Second

// dosFaultRe matches the guest's CPU-fault marker. cs/ip/base are printed as
// exactly four upper-case hex digits by com1_put_hex4.
var dosFaultRe = regexp.MustCompile(`T_DOS_FAULT:([A-Z_]+) cs=([0-9A-Fa-f]{4}) ip=([0-9A-Fa-f]{4}) base=([0-9A-Fa-f]{4})`)

// MapSegment is one row of the wlink map's Segments table. Linear is the
// 20-bit real-mode address (seg*16+off) of the segment start.
type MapSegment struct {
	Name   string
	Class  string
	Linear uint32
	Size   uint32
}

// MapSymbol is one row of the wlink map's Memory Map. Module is the object file
// the symbol came from (the text before "(" on the "Module:" line); Name keeps
// Watcom's trailing underscore.
type MapSymbol struct {
	Module string
	Name   string
	Linear uint32
}

// WatcomMap is the parsed wlink map: the Segments table plus the Memory Map's
// symbols, both flattened into linear addresses.
type WatcomMap struct {
	Segments []MapSegment
	Symbols  []MapSymbol
}

// mapAddrRe matches a real-mode "SSSS:OOOO" address; mapSegAddrRe is matched
// against the second-to-last column of a Segments row, mapSymAddrRe against the
// first column of a Memory Map row (where '*' and '+' reference flags may be
// glued to the address).
var (
	mapAddrRe    = regexp.MustCompile(`^([0-9A-Fa-f]{4}):([0-9A-Fa-f]{4})$`)
	mapSymbolRe  = regexp.MustCompile(`^([0-9A-Fa-f]{4}):([0-9A-Fa-f]{4})[*+]*$`)
	mapHexRe     = regexp.MustCompile(`^[0-9A-Fa-f]+$`)
	mapModuleRe  = regexp.MustCompile(`^Module:\s*(\S+)`)
	mapSegAddrRe = mapAddrRe
)

// parseMapAddr turns "SSSS:OOOO" into seg*16+off.
func parseMapAddr(s string) (uint32, bool) {
	m := mapAddrRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	seg, err := strconv.ParseUint(m[1], 16, 32)
	if err != nil {
		return 0, false
	}
	off, err := strconv.ParseUint(m[2], 16, 32)
	if err != nil {
		return 0, false
	}
	return uint32(seg)<<4 + uint32(off), true
}

// ParseWatcomMap parses the text of a wlink map produced for a DOS executable.
//
// Segments rows look like
//
//	dos16_TEXT             CODE           AUTO           0000:0000       0000004c
//	tartarus_dos_runtime_TEXT CODE        AUTO           0000:004c       00000596
//
// so a long name runs into the Class column: the name is fields[0], the class
// fields[1], and the last two fields are the address and size. Memory Map rows
// are an address plus a symbol name, grouped under "Module: <obj>(<name>)".
func ParseWatcomMap(text string) WatcomMap {
	var m WatcomMap
	module := ""
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		if line == "" {
			continue
		}
		if mm := mapModuleRe.FindStringSubmatch(line); mm != nil {
			module = mm[1]
			if i := strings.Index(module, "("); i > 0 {
				module = module[:i]
			}
			module = strings.TrimSpace(module)
			continue
		}
		fields := strings.Fields(line)
		// Memory Map row: address (with optional '*'/'+' flags) + symbol.
		if len(fields) == 2 {
			if sm := mapSymbolRe.FindStringSubmatch(fields[0]); sm != nil {
				if linear, ok := parseMapAddr(sm[1] + ":" + sm[2]); ok {
					m.Symbols = append(m.Symbols, MapSymbol{
						Module: module,
						Name:   fields[1],
						Linear: linear,
					})
				}
			}
			continue
		}
		// Segments row: Name Class Group SSSS:OOOO Size-hex.
		if len(fields) >= 4 && mapSegAddrRe.MatchString(fields[len(fields)-2]) && mapHexRe.MatchString(fields[len(fields)-1]) {
			linear, ok := parseMapAddr(fields[len(fields)-2])
			if !ok {
				continue
			}
			size, err := strconv.ParseUint(fields[len(fields)-1], 16, 32)
			if err != nil {
				continue
			}
			m.Segments = append(m.Segments, MapSegment{
				Name:   fields[0],
				Class:  fields[1],
				Linear: linear,
				Size:   uint32(size),
			})
		}
	}
	return m
}

// DosFaultLoc is where a DOS CPU fault landed: the nearest preceding symbol, the
// object file it came from, the segment that contains it and the offset into
// that segment (what OMF line records are keyed by).
type DosFaultLoc struct {
	Func      string
	Module    string
	Segment   string
	SegOffset uint32
	// FuncOffset is the address minus the symbol's: a fault in a static
	// function (not in the map) shows as an offset past the public one.
	FuncOffset uint32
}

// Locate maps a linear (seg*16+off) address to a code location. Only segments
// whose class is CODE are considered, the symbol must precede the address and
// live in that same segment, and a segment with no symbol before the address is
// reported as not located rather than attributed to another segment.
func (m WatcomMap) Locate(linear uint32) (DosFaultLoc, bool) {
	a := uint64(linear)
	for _, seg := range m.Segments {
		if !strings.EqualFold(seg.Class, "CODE") {
			continue
		}
		start := uint64(seg.Linear)
		end := start + uint64(seg.Size)
		if a < start || a >= end {
			continue
		}
		best := -1
		for i, sym := range m.Symbols {
			s := uint64(sym.Linear)
			if s < start || s >= end || s > a {
				continue
			}
			if best < 0 || sym.Linear > m.Symbols[best].Linear {
				best = i
			}
		}
		if best < 0 {
			return DosFaultLoc{}, false
		}
		return DosFaultLoc{
			Func:       strings.TrimSuffix(m.Symbols[best].Name, "_"),
			Module:     m.Symbols[best].Module,
			FuncOffset: linear - m.Symbols[best].Linear,
			Segment:    seg.Name,
			SegOffset:  uint32(a - start),
		}, true
	}
	return DosFaultLoc{}, false
}

// ParseDosFault pulls the marker out of serial and turns it into a linear
// address. cs below base is impossible for the load segment, so it is rejected
// instead of producing a wrapped address.
func ParseDosFault(serial string) (name string, linear uint32, cs, ip uint16, ok bool) {
	m := dosFaultRe.FindStringSubmatch(serial)
	if m == nil {
		return "", 0, 0, 0, false
	}
	csv, err1 := strconv.ParseUint(m[2], 16, 16)
	ipv, err2 := strconv.ParseUint(m[3], 16, 16)
	basev, err3 := strconv.ParseUint(m[4], 16, 16)
	if err1 != nil || err2 != nil || err3 != nil {
		return "", 0, 0, 0, false
	}
	if csv < basev {
		return "", 0, 0, 0, false
	}
	linear = (uint32(csv)-uint32(basev))*16 + uint32(ipv)
	return m[1], linear, uint16(csv), uint16(ipv), true
}

// linePair is one OMF LINNUM entry: code at segment offset >= Offset belongs to
// source line Line.
type linePair struct {
	Offset uint32
	Line   int
}

// dmpobjHeaderRe matches a record header line: dmpobj prints them at column 0
// ("THEADR(80) recnum:1, ..."), while record payload lines are indented.
var dmpobjHeaderRe = regexp.MustCompile(`^[A-Z][A-Z0-9]*\(`)

// linnumPairRe matches one "line:offseth" pair inside a LINNUM record.
var linnumPairRe = regexp.MustCompile(`(\d+):([0-9a-fA-F]+)h`)

// parseLinnum reads dmpobj output: the source path from THEADR (quoted, on the
// line after the header) and every line/offset pair of every LINNUM record.
// Pairs are only collected inside a LINNUM record, i.e. after a "LINNUM(" header
// until the next record header at column 0, so offsets printed by other records
// are never mistaken for line numbers.
func parseLinnum(out string) (src string, pairs []linePair) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	inLinnum, haveTheadr := false, false
	segs := map[string]bool{}
	for i, raw := range lines {
		if dmpobjHeaderRe.MatchString(raw) {
			inLinnum = strings.HasPrefix(raw, "LINNUM(")
			if !haveTheadr && strings.HasPrefix(raw, "THEADR(") {
				haveTheadr = true
				if i+1 < len(lines) {
					src = quotedRecordPath(lines[i+1])
				}
			}
			continue
		}
		if !inLinnum {
			continue
		}
		if sm := linnumSegRe.FindStringSubmatch(raw); sm != nil {
			segs[sm[1]] = true
			continue
		}
		for _, m := range linnumPairRe.FindAllStringSubmatch(raw, -1) {
			line, err := strconv.Atoi(m[1])
			if err != nil {
				continue
			}
			off, err := strconv.ParseUint(m[2], 16, 32)
			if err != nil {
				continue
			}
			pairs = append(pairs, linePair{Offset: uint32(off), Line: line})
		}
	}
	// LINNUM offsets are segment-relative. With more than one code segment
	// in the object, an offset could match another segment's pair, so give
	// no line rather than a possibly wrong one (CP 2.4 review).
	if len(segs) > 1 {
		return src, nil
	}
	return src, pairs
}

// linnumSegRe matches a LINNUM record's "Group: 0, Seg: 1" line.
var linnumSegRe = regexp.MustCompile(`^\s*Group:\s*\d+,\s*Seg:\s*(\d+)`)

// quotedRecordPath extracts the single-quoted path dmpobj prints under THEADR.
func quotedRecordPath(line string) string {
	i := strings.Index(line, "'")
	if i < 0 {
		return ""
	}
	j := strings.LastIndex(line, "'")
	if j <= i {
		return ""
	}
	return strings.TrimSpace(line[i+1 : j])
}

// lineAt returns the source line owning offset off: the largest LINNUM offset
// that is <= off, or 0 when the object carries no such record (never a guess).
func lineAt(pairs []linePair, off uint32) int {
	line, best := 0, uint32(0)
	found := false
	for _, p := range pairs {
		if p.Offset > off {
			continue
		}
		if !found || p.Offset >= best {
			line, best, found = p.Line, p.Offset, true
		}
	}
	return line
}

// dosFaultLine returns the trimmed serial line carrying the fault marker, which
// is the diagnostic message whenever the fault cannot be located.
func dosFaultLine(serial string) string {
	for _, raw := range strings.Split(strings.ReplaceAll(serial, "\r\n", "\n"), "\n") {
		if strings.Contains(raw, "T_DOS_FAULT:") {
			return strings.TrimSpace(raw)
		}
	}
	return strings.TrimSpace(serial)
}

// dosFaultDiagnostic builds the T-L2-DOS-FAULT finding for one 16-bit DOS CPU
// fault. When the marker parses and the map locates it, the message names the
// function, the object (or the source file dmpobj resolved through the OMF line
// records) and the faulting cs:ip; File/Line are set only from a real LINNUM
// record. Any failure keeps the raw serial line, exactly as before.
func dosFaultDiagnostic(ctx context.Context, serial, mapPath string) diag.Diagnostic {
	d := diag.Diagnostic{
		Gate:     "L2-dos",
		Tool:     "qemu-system-i386",
		RuleID:   "T-L2-DOS-FAULT",
		Severity: "error",
		Hint:     "Guard the faulting operation in the named 16-bit function; the chain of calls that reaches it must not pass an out-of-range divisor, pointer or index.",
	}
	raw := dosFaultLine(serial)
	name, linear, cs, ip, ok := ParseDosFault(serial)
	if !ok {
		d.Message = raw
		return d
	}
	mapText, err := os.ReadFile(mapPath)
	if err != nil {
		d.Message = raw
		return d
	}
	loc, found := ParseWatcomMap(string(mapText)).Locate(linear)
	if !found {
		d.Message = raw
		return d
	}

	what := "divide error (INT 0)"
	if name != "DIV_BY_ZERO" {
		what = "CPU fault " + name
	}
	moduleLabel := filepath.Base(loc.Module)
	if src, line := dosFaultSource(ctx, mapPath, loc); line > 0 {
		d.File, d.Line = diag.CleanSlicePath(src), line
		moduleLabel = filepath.Base(src)
	}
	d.Message = fmt.Sprintf("%s in %s+0x%X (%s) at cs:ip=%04X:%04X", what, loc.Func, loc.FuncOffset, moduleLabel, cs, ip)
	return d
}

// dosFaultSource runs dmpobj on the object that owns the symbol and asks the OMF
// line records which source line covers the fault offset. It returns the
// THEADR source path dmpobj printed and 0 when no record covers the offset.
func dosFaultSource(ctx context.Context, mapPath string, loc DosFaultLoc) (src string, line int) {
	if !strings.HasSuffix(strings.ToLower(loc.Module), ".obj") {
		return "", 0
	}
	objPath := loc.Module
	if !filepath.IsAbs(objPath) {
		objPath = filepath.Join(filepath.Dir(mapPath), objPath)
	}
	res := runCmd(ctx, dmpobjTimeout, nil, "", dmpobjBin, objPath)
	if res.ExitCode != 0 {
		return "", 0
	}
	src, pairs := parseLinnum(res.Stdout)
	if src == "" {
		return "", 0
	}
	return src, lineAt(pairs, loc.SegOffset)
}
