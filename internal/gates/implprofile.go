package gates

// CP 2.10: the Dir 1.1 implementation-defined profile. One strict-C89 probe
// (implprobe/) is built and run by every lane that executes code, through
// that lane's own build and run path, and its T_DIFF lines become a typed
// profile. docs/impl/<lane>.md is rendered from the profile; no value is
// written by hand.

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

//go:embed implprobe/probe.c implprobe/probe_ext.c implprobe/probe_ext.h implprobe/probe_float.c implprobe/probe_nofloat.c
var implProbeFS embed.FS

// ImplProfileSchema is the version of the JSON that doctor --impl-profile prints.
const ImplProfileSchema = 1

// ExtNameDeclaration is the external-identifier limit every lane profile
// declares (decision Q40); the probe checks the toolchain honours it.
const ExtNameDeclaration = "External identifiers: 31 significant characters, case-sensitive (checked by probe)."

// ImplProfile is every lane's measured implementation-defined behaviour.
type ImplProfile struct {
	Schema int        `json:"schema"`
	Lanes  []ImplLane `json:"lanes"`
}

// ImplLane is one lane's result: Values when the probe ran, NotProbed with
// a reason otherwise. Error is set when a lane that should run failed.
type ImplLane struct {
	Lane      string `json:"lane"`
	Gate      string `json:"gate"`
	Toolchain string `json:"toolchain"`
	// Registry is the internal/lanes lane this profile describes and
	// U64Backend its t_u64 backend record (CP 6.5): a native backend is
	// allowed only where Values.LongWidth is 64 (TestU64BackendProfile).
	Registry   string `json:"registry_lane"`
	U64Backend string `json:"u64_backend"`
	// FpContract is the lane's float-contraction mechanism (CP 6.10, D10):
	// the GCC/Clang flag, or Open Watcom's record that it never fuses.
	FpContract string `json:"fp_contract"`
	// FloatEval is the registry's float_eval record (CP 6.10a): binary64 or
	// x87. TestFloatEvalProfile checks it against Values.FloatEval, which the
	// probe measures.
	FloatEval string `json:"float_eval"`
	// Paging is the lane's spill record (CP 7.19): set on the lane L4-spill
	// builds on, from the registry's page geometry and the spill store's
	// temporary-file and I/O-error behaviour.
	Paging    string      `json:"paging,omitempty"`
	Values    *ImplValues `json:"values,omitempty"`
	NotProbed string      `json:"not_probed,omitempty"`
	Error     string      `json:"error,omitempty"`
}

// DivRounding is the measured result of -7 / 2 and -7 % 2.
type DivRounding struct {
	Mode      string `json:"mode"`
	Quotient  int64  `json:"quotient"`
	Remainder int64  `json:"remainder"`
}

// ExtNames is the measured external-identifier significance.
type ExtNames struct {
	Significant   int  `json:"significant"` // 31 when names differing only at character 31 stay distinct, else 0
	CaseSensitive bool `json:"case_sensitive"`
}

// ImplValues are the probed values; widths are in bits, sizes and
// alignments in bytes.
type ImplValues struct {
	CharWidth        int         `json:"char_width"`
	CharSigned       bool        `json:"char_signed"`
	ShortWidth       int         `json:"short_width"`
	IntWidth         int         `json:"int_width"`
	LongWidth        int         `json:"long_width"`
	PointerWidth     int         `json:"pointer_width"`
	SizeTWidth       int         `json:"size_t_width"`
	ShiftRightSigned string      `json:"shift_right_signed"`
	DivRounding      DivRounding `json:"div_rounding"`
	LongAlign        int         `json:"long_align"`
	DoubleSize       int         `json:"double_size"`
	DoubleAlign      int         `json:"double_align"`
	LongDoubleSize   int         `json:"long_double_size"`
	LongDoubleAlign  int         `json:"long_double_align"`
	PointerAlign     int         `json:"pointer_align"`
	MaxAlign         int         `json:"max_align"`
	ByteOrder        string      `json:"byte_order"`
	FloatAvailable   bool        `json:"float_available"`
	FloatNote        string      `json:"float_note,omitempty"` // the lane's link error when it has no floating-point library
	FloatBinary32    bool        `json:"float_ieee754_binary32"`
	DoubleBinary64   bool        `json:"double_ieee754_binary64"`
	// CP 6.10a: the measured double evaluation. FloatEval is binary64 (one
	// binary64 rounding per operation), x87 (53-bit precision with a 15-bit
	// exponent: subnormal products round twice) or "unsupported: ..." for any
	// other combination of the three probe bits. MulAddUnrounded is set when
	// a*b + c kept the product unrounded (contraction or excess precision).
	F64AddSingleRound     bool     `json:"f64_add_single_round"`
	F64MulSubnormalSingle bool     `json:"f64_mul_subnormal_single"`
	F64MulAddUnrounded    bool     `json:"f64_mul_add_unrounded"`
	FloatEval             string   `json:"float_eval"`
	ExtNameSignificance   ExtNames `json:"ext_name_significance"`
}

// implLaneSpec is one lane the probe runs on.
type implLaneSpec struct {
	Lane      string
	Registry  string // internal/lanes name
	Gate      string
	Toolchain string
	NotProbed string // fixed reason when the lane never executes code
	Arch      string // when set, the run must report this trace arch (no silent mode fallback)
	// FloatOptional lanes are re-probed without probe_float.c when the full
	// probe fails to link for want of a floating-point library.
	FloatOptional bool
	// FpContract is the lane's float-contraction record (CP 6.10).
	FpContract string
	// Spill marks the lane L4-spill runs on (CP 7.19): its profile gets the
	// paging record (implPagingRecord).
	Spill bool
	run   func(ctx context.Context, dir string, m *contract.Manifest) (gateOutput, TraceResult)
}

func implManifest(env string, float bool) *contract.Manifest {
	fp := "probe_float.c"
	if !float {
		fp = "probe_nofloat.c"
	}
	return &contract.Manifest{
		Name: "t_implprobe", Mode: "greenfield", Env: env, Concurrency: "single", Memory: "no_alloc",
		Sources: []string{"probe_ext.c", fp}, Tests: []string{"probe.c"},
	}
}

// implL4 runs the probe through runProfile with the named L4 lane's flags.
func implL4(gate string) func(ctx context.Context, dir string, m *contract.Manifest) (gateOutput, TraceResult) {
	return func(ctx context.Context, dir string, m *contract.Manifest) (gateOutput, TraceResult) {
		var prof *buildProfile
		for _, p := range layer4Profiles() {
			if p.Gate == gate {
				q := p
				prof = &q
			}
		}
		if prof == nil {
			return gateOutput{}, TraceResult{Gate: gate}
		}
		prof.RecordTrace = true
		prof.Arch = gate
		prof.AsmInputs = laneAsmPaths(dir, m, lanes.ForGate(gate, false)[0])
		if hasAsm(m) && len(prof.AsmInputs) == 0 {
			return asmSkip(gate, "x86_64", gate)
		}
		tmp, err := os.MkdirTemp("", "tartarus-impl-*")
		if err != nil {
			return gateOutput{}, TraceResult{Gate: gate}
		}
		defer os.RemoveAll(tmp)
		inputs := append(sliceSourcePaths(dir, m, lanes.ForGate(gate, false)[0]), sliceTestPaths(dir, m)...)
		inputs = append(inputs, rtMathSourcePath(m)...)
		inputs = append(inputs, runtimeSourcePath(), runtimeAssertSourcePath())
		return runProfile(ctx, dir, tmp, cIncludeRuntimeArgs(dir, m, lanes.ForGate(gate, false)[0]), inputs, *prof)
	}
}

// The CP 6.10 float-contraction records of the Dir 1.1 profile: which
// mechanism keeps each lane from fusing a multiply and an add.
const (
	fpContractRecordFlag   = "`-ffp-contract=off` on every compile: no fused multiply-add contraction"
	fpContractRecordWin    = "`-ffp-contract=off` (mingw-w64 gcc) and `/clang:-ffp-contract=off` (clang-cl) on every compile: no fused multiply-add contraction"
	fpContractRecordWatcom = "no FMA contraction (x87, no fused operations): Open Watcom has no contraction flag and emits no fused instruction; L4-asm-check refuses a fused op (T-L4-ASM-FUSED-OP) where a disassembly is available"
)

func implLanes() []implLaneSpec {
	return []implLaneSpec{
		{Lane: "l4-gcc", Registry: lanes.LaneX8664GCC, Gate: "L4-gcc-O2", FpContract: fpContractRecordFlag, Toolchain: "gcc, x86_64 Linux (LP64), glibc", Spill: true, run: implL4("L4-gcc-O2")},
		{Lane: "l4-clang", Registry: lanes.LaneX8664Clang, Gate: "L4-clang-O2", FpContract: fpContractRecordFlag, Toolchain: "clang-20, x86_64 Linux (LP64), glibc", run: implL4("L4-clang-O2")},
		{Lane: "l4-musl", Registry: lanes.LaneX8664Musl, Gate: "L4-musl", FpContract: fpContractRecordFlag, Toolchain: "musl-gcc, x86_64 Linux (LP64), musl", run: implL4("L4-musl")},
		{Lane: "l4-win-llp64", Registry: lanes.LaneWinLLP64MinGW, Gate: "L4-win-llp64", FpContract: fpContractRecordWin, Toolchain: "mingw-w64 gcc / clang-cl, Windows x64 (LLP64)",
			NotProbed: "compile-only lane: the image has no Windows runtime to execute the probe"},
		{Lane: "l2-dos16", Registry: lanes.LaneDOS16, Gate: "L2-dos", Arch: "dos16", FloatOptional: true, FpContract: fpContractRecordWatcom,
			Toolchain: "Open Watcom wcc, 16-bit DOS large model, FreeDOS under QEMU",
			run: func(ctx context.Context, dir string, m *contract.Manifest) (gateOutput, TraceResult) {
				return runLayer2DOS(ctx, dir, m, dosModeOnly16, nil, soleProgram(dir, m))
			}},
		{Lane: "l2-dos32", Registry: lanes.LaneDOS32, Gate: "L2-dos", Arch: "dos32", FloatOptional: true, FpContract: fpContractRecordWatcom,
			Toolchain: "Open Watcom wcc386, 32-bit DOS/32A extender, FreeDOS under QEMU",
			run: func(ctx context.Context, dir string, m *contract.Manifest) (gateOutput, TraceResult) {
				return runLayer2DOS(ctx, dir, m, dosModeOnly32, nil, soleProgram(dir, m))
			}},
		{Lane: "l3-sparc-leon3", Registry: lanes.LaneLeon3Bare, Gate: "L3-sparc-leon3", FpContract: fpContractRecordFlag, Toolchain: "sparc64-linux-gnu-gcc -m32 -mcpu=v8, bare-metal LEON3 under QEMU",
			run: func(ctx context.Context, dir string, m *contract.Manifest) (gateOutput, TraceResult) {
				m.Env = "freestanding"
				return runSPARCLeon3(ctx, dir, m, nil, soleProgram(dir, m), "")
			}},
		{Lane: "l3-sparc-user", Registry: lanes.LaneSPARCUser, Gate: "L3-sparc-user", FpContract: fpContractRecordFlag, Toolchain: "sparc64-linux-gnu-gcc -m32 -mcpu=v8, 32-bit SPARC glibc under qemu-sparc32plus",
			run: func(ctx context.Context, dir string, m *contract.Manifest) (gateOutput, TraceResult) {
				return runSPARCUser(ctx, dir, m, nil, soleProgram(dir, m), "")
			}},
		{Lane: "l3-sparc64-user", Registry: lanes.LaneSPARC64User, Gate: sparc64UserGate, FpContract: fpContractRecordFlag, Toolchain: "sparc64-linux-gnu-gcc -m64, 64-bit SPARC glibc (LP64, big-endian) under qemu-sparc64",
			run: func(ctx context.Context, dir string, m *contract.Manifest) (gateOutput, TraceResult) {
				return runSPARC64User(ctx, dir, m, nil, soleProgram(dir, m), "")
			}},
	}
}

// RunImplProfile builds and runs the probe on every lane (inside the image).
func RunImplProfile(ctx context.Context) ImplProfile {
	prof := ImplProfile{Schema: ImplProfileSchema}
	dir, err := os.MkdirTemp("", "tartarus-implprobe-*")
	if err == nil {
		defer os.RemoveAll(dir)
		err = writeImplProbe(dir)
	}
	for _, spec := range implLanes() {
		lane := ImplLane{Lane: spec.Lane, Gate: spec.Gate, Toolchain: spec.Toolchain, Registry: spec.Registry, FpContract: spec.FpContract}
		if reg, ok := lanes.Get(spec.Registry); ok {
			lane.U64Backend = reg.U64Backend
			lane.FloatEval = reg.FloatEval
			if spec.Spill {
				lane.Paging = implPagingRecord(reg.Paging)
			}
		}
		switch {
		case spec.NotProbed != "":
			lane.NotProbed = spec.NotProbed
		case err != nil:
			lane.Error = "probe setup: " + err.Error()
		default:
			lane.Values, lane.Error = runImplLane(ctx, spec, dir)
		}
		if lane.Error != "" {
			lane.NotProbed = "probe failed (see error)"
		}
		prof.Lanes = append(prof.Lanes, lane)
	}
	return prof
}

// runImplLane runs the full probe on one lane; a FloatOptional lane whose
// link lacks a floating-point library is probed again without probe_float.c
// and keeps that link error as the evidence.
func runImplLane(ctx context.Context, spec implLaneSpec, dir string) (*ImplValues, string) {
	once := func(float bool) (*ImplValues, gateOutput, TraceResult, error) {
		out, tr := spec.run(ctx, dir, implManifest("hosted", float))
		if spec.Arch != "" && tr.Arch != spec.Arch {
			return nil, out, tr, fmt.Errorf("ran as %q, want %q", tr.Arch, spec.Arch)
		}
		v, err := ParseImplTrace(tr.DiffLines)
		return v, out, tr, err
	}
	v, out, tr, err := once(true)
	if err == nil {
		return v, ""
	}
	if note := floatLinkNote(out); spec.FloatOptional && note != "" {
		v2, out2, tr2, err2 := once(false)
		if err2 != nil {
			return nil, implFailure(out2, tr2, err2)
		}
		v2.FloatNote = note
		return v2, ""
	}
	return nil, implFailure(out, tr, err)
}

// floatLinkNote returns the linker's missing floating-point library line
// when a build failed for that reason, else "".
func floatLinkNote(out gateOutput) string {
	for _, d := range out.Diags {
		for _, line := range strings.Split(d.Message, "\n") {
			l := strings.ToLower(line)
			if strings.Contains(l, "cannot open") && strings.Contains(l, "math") && strings.Contains(l, ".lib") {
				return strings.TrimSpace(line)
			}
		}
	}
	return ""
}

func writeImplProbe(dir string) error {
	for _, name := range []string{"probe.c", "probe_ext.c", "probe_ext.h", "probe_float.c", "probe_nofloat.c"} {
		b, err := implProbeFS.ReadFile("implprobe/" + name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func implFailure(out gateOutput, tr TraceResult, perr error) string {
	msg := perr.Error()
	if out.Gate.Summary != "" {
		msg = out.Gate.Summary + ": " + msg
	}
	for _, d := range out.Diags {
		m := strings.TrimSpace(d.Message)
		if len(m) > 400 {
			m = m[:400]
		}
		msg += " | " + d.RuleID + ": " + m
	}
	if tr.Ran && tr.ExitCode != 0 {
		msg += fmt.Sprintf(" | exit %d", tr.ExitCode)
	}
	return msg
}

// implKeys are the probe's raw keys; ParseImplTrace needs every one.
var implKeys = []string{
	"char_bits", "char_min", "short_size", "int_size", "long_size", "pointer_size", "size_t_size",
	"shift_neg8_right1", "div_neg7_by2", "mod_neg7_by2", "long_align", "pointer_align",
	"first_byte_of_0x01020304", "float_available", "ext_name_31_distinct", "ext_name_31_case_distinct",
}

// implFloatKeys are needed when the lane reports float_available=1.
var implFloatKeys = []string{
	"float_size", "double_size", "double_align", "long_double_size", "long_double_align",
	"float_binary32", "double_binary64",
	"f64_add_single_round", "f64_mul_subnormal_single", "f64_mul_add_unrounded",
}

// ParseImplTrace turns the probe's T_DIFF:key=value lines into values.
func ParseImplTrace(lines []string) (*ImplValues, error) {
	raw := map[string]int64{}
	for _, l := range lines {
		kv := strings.TrimPrefix(strings.TrimSpace(l), "T_DIFF:")
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("probe line %q: %w", l, err)
		}
		raw[k] = n
	}
	keys := implKeys
	if raw["float_available"] == 1 {
		keys = append(append([]string{}, implKeys...), implFloatKeys...)
	}
	for _, k := range keys {
		if _, ok := raw[k]; !ok {
			return nil, fmt.Errorf("probe output lacks %s (%d lines)", k, len(lines))
		}
	}
	bits := func(k string) int { return int(raw[k] * raw["char_bits"]) }
	v := &ImplValues{
		CharWidth:       int(raw["char_bits"]),
		CharSigned:      raw["char_min"] < 0,
		ShortWidth:      bits("short_size"),
		IntWidth:        bits("int_size"),
		LongWidth:       bits("long_size"),
		PointerWidth:    bits("pointer_size"),
		SizeTWidth:      bits("size_t_size"),
		LongAlign:       int(raw["long_align"]),
		DoubleSize:      int(raw["double_size"]),
		DoubleAlign:     int(raw["double_align"]),
		LongDoubleSize:  int(raw["long_double_size"]),
		LongDoubleAlign: int(raw["long_double_align"]),
		PointerAlign:    int(raw["pointer_align"]),
		FloatAvailable:  raw["float_available"] == 1,
		FloatBinary32:   raw["float_binary32"] == 1 && raw["float_size"] == 4,
		DoubleBinary64:  raw["double_binary64"] == 1,
	}
	if v.FloatAvailable {
		v.F64AddSingleRound = raw["f64_add_single_round"] == 1
		v.F64MulSubnormalSingle = raw["f64_mul_subnormal_single"] == 1
		v.F64MulAddUnrounded = raw["f64_mul_add_unrounded"] == 1
		v.FloatEval = floatEvalFrom(v.F64AddSingleRound, v.F64MulSubnormalSingle, v.F64MulAddUnrounded)
	}
	for _, a := range []int{v.LongAlign, v.PointerAlign, v.DoubleAlign, v.LongDoubleAlign} {
		if a > v.MaxAlign {
			v.MaxAlign = a
		}
	}
	switch raw["shift_neg8_right1"] {
	case -4:
		v.ShiftRightSigned = "arithmetic (sign-extending)"
	default:
		v.ShiftRightSigned = fmt.Sprintf("not sign-extending (-8 >> 1 = %d)", raw["shift_neg8_right1"])
	}
	q, r := raw["div_neg7_by2"], raw["mod_neg7_by2"]
	v.DivRounding = DivRounding{Quotient: q, Remainder: r, Mode: "other"}
	switch {
	case q == -3 && r == -1:
		v.DivRounding.Mode = "toward zero"
	case q == -4 && r == 1:
		v.DivRounding.Mode = "toward negative infinity"
	}
	switch raw["first_byte_of_0x01020304"] {
	case 1:
		v.ByteOrder = "big-endian"
	case 4:
		v.ByteOrder = "little-endian"
	default:
		v.ByteOrder = fmt.Sprintf("mixed (first byte of 0x01020304 is %d)", raw["first_byte_of_0x01020304"])
	}
	if raw["ext_name_31_distinct"] == 1 {
		v.ExtNameSignificance.Significant = 31
	}
	v.ExtNameSignificance.CaseSensitive = raw["ext_name_31_case_distinct"] == 1
	return v, nil
}

// floatEvalFrom names the lane's double evaluation from the three CP 6.10a
// probe bits (see implprobe/probe_float.c).
func floatEvalFrom(addSingle, mulSubSingle, mulAddUnrounded bool) string {
	switch {
	case addSingle && mulSubSingle && !mulAddUnrounded:
		return lanes.FloatEvalBinary64
	case addSingle && !mulSubSingle && !mulAddUnrounded:
		return lanes.FloatEvalX87
	}
	return fmt.Sprintf("unsupported: add_single_round=%t mul_subnormal_single=%t mul_add_unrounded=%t",
		addSingle, mulSubSingle, mulAddUnrounded)
}

// implItem is one documented row: its slug, what it is, the C90 (ISO/IEC
// 9899:1990) clause where Tartarus is certain of it, and the rendered value.
type implItem struct {
	Slug   string
	What   string
	Clause string
	Value  func(v *ImplValues) string
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func bitsStr(n int) string  { return fmt.Sprintf("%d bits", n) }
func bytesStr(n int) string { return fmt.Sprintf("%d bytes", n) }

// floatVal renders a floating-point item, or why the lane has none.
func floatVal(v *ImplValues, f func() string) string {
	if !v.FloatAvailable {
		return "n/a (no floating-point support in this lane)"
	}
	return f()
}

// ImplItems lists the documented items in document order.
func implItems() []implItem {
	return []implItem{
		{"char_width", "Bits in a char (CHAR_BIT)", "5.2.4.2.1", func(v *ImplValues) string { return bitsStr(v.CharWidth) }},
		{"char_signed", "Plain char is signed", "6.1.2.5", func(v *ImplValues) string { return yesNo(v.CharSigned) }},
		{"short_width", "Width of short", "5.2.4.2.1", func(v *ImplValues) string { return bitsStr(v.ShortWidth) }},
		{"int_width", "Width of int", "5.2.4.2.1", func(v *ImplValues) string { return bitsStr(v.IntWidth) }},
		{"long_width", "Width of long", "5.2.4.2.1", func(v *ImplValues) string { return bitsStr(v.LongWidth) }},
		{"pointer_width", "Width of an object pointer", "", func(v *ImplValues) string { return bitsStr(v.PointerWidth) }},
		{"size_t_width", "Width of size_t, the type of sizeof", "6.3.3.4", func(v *ImplValues) string { return bitsStr(v.SizeTWidth) }},
		{"shift_right_signed", "Right shift of a negative signed value", "6.3.7", func(v *ImplValues) string { return v.ShiftRightSigned }},
		{"div_rounding", "Integer division with a negative operand", "6.3.5", func(v *ImplValues) string {
			return fmt.Sprintf("%s (-7 / 2 = %d, -7 %% 2 = %d)", v.DivRounding.Mode, v.DivRounding.Quotient, v.DivRounding.Remainder)
		}},
		{"long_align", "Alignment of long", "", func(v *ImplValues) string { return bytesStr(v.LongAlign) }},
		{"double_size", "Size of double", "", func(v *ImplValues) string {
			return floatVal(v, func() string { return bytesStr(v.DoubleSize) })
		}},
		{"double_align", "Alignment of double", "", func(v *ImplValues) string {
			return floatVal(v, func() string { return bytesStr(v.DoubleAlign) })
		}},
		{"long_double_size", "Size of long double", "", func(v *ImplValues) string {
			return floatVal(v, func() string { return bytesStr(v.LongDoubleSize) })
		}},
		{"long_double_align", "Alignment of long double", "", func(v *ImplValues) string {
			return floatVal(v, func() string { return bytesStr(v.LongDoubleAlign) })
		}},
		{"pointer_align", "Alignment of an object pointer", "", func(v *ImplValues) string { return bytesStr(v.PointerAlign) }},
		{"max_align", "Largest alignment of the scalar types above that the lane has", "", func(v *ImplValues) string { return bytesStr(v.MaxAlign) }},
		{"byte_order", "Byte order of multi-byte integers", "", func(v *ImplValues) string { return v.ByteOrder }},
		{"float_available", "Programs using float or double link and run", "", func(v *ImplValues) string {
			if v.FloatAvailable {
				return "yes"
			}
			return "no: the link reports " + strings.ReplaceAll(v.FloatNote, "|", "/")
		}},
		{"float_ieee754_binary32", "float has the IEEE 754 binary32 layout", "5.2.4.2.2", func(v *ImplValues) string {
			return floatVal(v, func() string { return yesNo(v.FloatBinary32) })
		}},
		{"double_ieee754_binary64", "double has the IEEE 754 binary64 layout", "5.2.4.2.2", func(v *ImplValues) string {
			return floatVal(v, func() string { return yesNo(v.DoubleBinary64) })
		}},
		{"float_eval", "Evaluation of double operations (CP 6.10a): binary64 rounds once per operation; x87 (53-bit precision, 15-bit exponent) rounds subnormal products twice", "", func(v *ImplValues) string {
			return floatVal(v, func() string { return v.FloatEval })
		}},
		{"f64_mul_add_unrounded", "a*b + c keeps the product unrounded (fused multiply-add or excess precision)", "", func(v *ImplValues) string {
			return floatVal(v, func() string { return yesNo(v.F64MulAddUnrounded) })
		}},
		{"ext_name_significance", "External identifiers that differ only at character 31 stay distinct", "6.1.2", func(v *ImplValues) string {
			if v.ExtNameSignificance.Significant < 31 {
				return "no: fewer than 31 significant characters"
			}
			return fmt.Sprintf("yes: at least %d significant characters, case-sensitive: %s",
				v.ExtNameSignificance.Significant, yesNo(v.ExtNameSignificance.CaseSensitive))
		}},
	}
}

// contractionProbed renders the measured a*b + c behaviour (CP 6.10a).
func contractionProbed(v *ImplValues) string {
	switch {
	case v == nil || !v.FloatAvailable:
		return "n/a (no floating-point support in this lane)"
	case v.F64MulAddUnrounded:
		return "**a*b + c kept the product unrounded**"
	}
	return "a*b + c rounds the product first (no contraction, no excess precision)"
}

// ImplDocName is the generated file for a lane: docs/impl/<lane>.md.
func ImplDocName(lane string) string { return lane + ".md" }

// RenderImplDoc renders docs/impl/<lane>.md from a probed lane.
func RenderImplDoc(l ImplLane) string {
	var b strings.Builder
	if l.Values == nil {
		fmt.Fprintf(&b, "# Implementation-defined profile: %s\n\nNot probed: %s\n", l.Lane, l.NotProbed)
		return b.String()
	}
	fmt.Fprintf(&b, "# Implementation-defined profile: %s\n\n", l.Lane)
	b.WriteString("Generated by `tartarus doctor --impl-profile --write-docs docs/impl` from a live probe (`internal/gates/implprobe`); do not edit by hand. ")
	b.WriteString("This is the Dir 1.1 record for this lane: every value was measured by building and running the probe through the lane's own build and run path.\n\n")
	fmt.Fprintf(&b, "- Lane gate: `%s`\n- Toolchain: %s\n", l.Gate, l.Toolchain)
	fmt.Fprintf(&b, "- Registry lane: `%s`; `t_u64` backend: `%s` (native needs a 64-bit `unsigned long` below, CP 6.5)\n", l.Registry, l.U64Backend)
	fmt.Fprintf(&b, "- Float contraction (CP 6.10): %s; probed (CP 6.10a): %s\n", l.FpContract, contractionProbed(l.Values))
	fmt.Fprintf(&b, "- Registry `float_eval`: `%s` (selects the `core/t_f64` target; the probed `float_eval` below must agree, CP 6.10a)\n", l.FloatEval)
	if l.Paging != "" {
		fmt.Fprintf(&b, "- Paging (CP 7.19, gate `%s`, doctor probe `%s`): %s\n", spillGate, spillDoctorGate, l.Paging)
	}
	b.WriteString("\n")
	verdict := "the probe confirms it"
	if l.Values == nil || l.Values.ExtNameSignificance.Significant < 31 || !l.Values.ExtNameSignificance.CaseSensitive {
		verdict = "**the probe found this lane does NOT meet it**"
	}
	fmt.Fprintf(&b, "%s Rule 5.1 judges external-name distinctness against this limit; %s.\n\n", ExtNameDeclaration, verdict)
	b.WriteString("| Item | Slug | Value | C90 clause |\n| --- | --- | --- | --- |\n")
	for _, it := range implItems() {
		clause := it.Clause
		if clause == "" {
			clause = "—"
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s | %s |\n", it.What, it.Slug, it.Value(l.Values), clause)
	}
	b.WriteString("\nClause numbers refer to ISO/IEC 9899:1990 and are given only where Tartarus is certain of them.\n")
	return b.String()
}

// implPagingRecord is the Dir 1.1 paging record of the L4-spill lane.
func implPagingRecord(p lanes.Paging) string {
	return fmt.Sprintf("%d resident frames of %d bytes (registry); pages spill to an anonymous temporary file "+
		"(open of /tmp with O_TMPFILE, no named fallback, gone when closed); a short read or write is retried, "+
		"8 tries in all, and any other I/O error or a transfer still short fails the page operation with "+
		"T_PAGE_BACKEND_FAULT and leaves the page as it was (a dirty victim stays resident, a failed load leaves "+
		"the page absent); the generated spill glue degrades the lane policy to DEGRADED_RESIDENT_ONLY when the "+
		"store cannot be opened, and a program degrades it itself after a fault outlasts its retries, as every "+
		"L4-spill workload does", p.Frames, p.PageBytes)
}
