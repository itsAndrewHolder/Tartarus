package export

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/compliance"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gen"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

// Options configures standalone export of a verified Tartarus C89 slice.
type Options struct {
	SliceDir string
	OutDir   string
	Version  string
	Modular  bool
	Verify   bool
	// Std picks the C consumer header: "c89" (default) keeps prototypes in
	// <slice>.h and definitions in <slice>.c; "c99" emits @tartarus-inline
	// functions as static inline definitions in <slice>.h instead (CP 5.11).
	// Every C export also writes <slice>.hpp, the C++ consumer header.
	Std string
	// Lane is the registry lane the export targets (CP 5.12): it picks the
	// generated tartarus_types.h and the sync backend. Empty means the host
	// lane.
	Lane string
	// Restrict (CP 6.7, only with Std "c99") writes the C99 restrict
	// qualifier on every parameter annotated /* @tartarus-restrict */ in the
	// exported <slice>.c and labels the export a C99 consumer build, not a
	// Tier 0 artifact (Rule 8.14). The source and every other export keep
	// only the comment.
	Restrict bool
	// ReleaseHotpath (CP 6.8) deletes from the exported copy every
	// t_hot_assert statement that HotProofs (a fresh L5-cbmc run on this
	// exact input) records as proven under a matching key, unless deletion
	// would leave a declaration unused; every other site is kept.
	ReleaseHotpath bool
	HotProofs      func() ([]diag.ProvenAssert, error)
	HotpathOverlay func(del []string) (opencode.Overlay, error)
	// PreconditionsOut, when set with ReleaseHotpath, also writes the
	// precondition table there (docs/zeus/preconditions.json).
	PreconditionsOut string
	OpenCode         func() (opencode.Overlay, error)
	InlineScan       func() ([]InlineFunc, error)
	assertOverlay    opencode.Overlay
}

// Result reports the exported files, pinned lock digest, and standalone compile check status.
type Result struct {
	// Status is "pass" on a successful export (CP 6.8).
	Status   string `json:"status"`
	Slice    string `json:"slice"`
	Mode     string `json:"mode"`
	Std      string `json:"std"`
	Restrict bool   `json:"restrict,omitempty"`
	// CP 6.8 --release-hotpath outcome.
	ReleaseHotpath bool          `json:"release_hotpath,omitempty"`
	RemovedSites   []RemovedSite `json:"removed_sites,omitempty"`
	KeptSites      []KeptSite    `json:"kept_sites,omitempty"`
	Lane           string        `json:"lane"`
	OutDir         string        `json:"out_dir"`
	LockDigest     string        `json:"lock_digest"`
	Deps           []string      `json:"deps,omitempty"`
	Files          []string      `json:"files"`
	Evidence       []string      `json:"evidence,omitempty"`
	Verified       bool          `json:"verified"`
	VerifyLog      string        `json:"verify_log,omitempty"`
}

// ExportError tags export failures with a registered T-EXPORT-* rule ID.
type ExportError struct {
	RuleID string
	Err    error
}

func (e *ExportError) Error() string { return e.Err.Error() }
func (e *ExportError) Unwrap() error { return e.Err }

// depRuleError keeps the tier firewall's rule id when lock or dependency
// resolution fails on a contagion edge (CP 3.10).
func depRuleError(fallback string, err error) error {
	var tc *contract.TierContagionError
	if errors.As(err, &tc) {
		rule := "T-L0-MEMORY-POLICY"
		for _, e := range tc.Edges {
			if e.RuleID() != rule {
				rule = e.RuleID()
				break
			}
		}
		return &ExportError{RuleID: rule, Err: err}
	}
	return &ExportError{RuleID: fallback, Err: err}
}

type parsedHeader struct {
	GuardName     string
	Includes      []string
	TypeSection   string
	ProtoSection  string
	ExportedFuncs []string
}

var (
	reIncludeQuoted = regexp.MustCompile(`^\s*#\s*include\s+"([^"]+)"`)
	reFuncProtoName = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
)

func parseSliceHeader(raw string) parsedHeader {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(norm, "\n")

	// 1. Strip line-1 @tartarus-file stamp, outer include guard (#ifndef/#define/#endif),
	//    and #ifdef __cplusplus extern "C" { / } #endif wrappers.
	var body []string
	guardName := ""
	firstGuardSeen := false
	firstDefineSeen := false

	// Find last non-empty #endif for outer guard.
	lastEndif := -1
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "#endif") {
			lastEndif = i
		}
		break
	}

	inCplusplusBlock := false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if i == 0 && strings.HasPrefix(t, "/* @tartarus-file") {
			continue
		}
		if !firstGuardSeen && strings.HasPrefix(t, "#ifndef ") {
			guardName = strings.TrimSpace(strings.TrimPrefix(t, "#ifndef "))
			firstGuardSeen = true
			continue
		}
		if firstGuardSeen && !firstDefineSeen && strings.HasPrefix(t, "#define "+guardName) {
			firstDefineSeen = true
			continue
		}
		if i == lastEndif {
			continue
		}
		if t == "#ifdef __cplusplus" {
			inCplusplusBlock = true
			continue
		}
		if inCplusplusBlock {
			if t == `extern "C" {` || t == "}" {
				continue
			}
			if t == "#endif" {
				inCplusplusBlock = false
				continue
			}
			inCplusplusBlock = false
		}
		body = append(body, line)
	}

	// 2. Partition body into includes, TypeSection (#define / typedef / struct / enum),
	//    and ProtoSection (function prototypes) while keeping attached doc comments.
	var includes []string
	var typeLines []string
	var protoLines []string
	var funcs []string

	var pendingComments []string
	inComment := false
	braceDepth := 0
	inProto := false
	var protoBuf []string

	flushPendingTo := func(dst *[]string) {
		if len(pendingComments) > 0 {
			*dst = append(*dst, pendingComments...)
			pendingComments = nil
		}
	}

	for _, line := range body {
		t := strings.TrimSpace(line)

		if !inComment && braceDepth == 0 && !inProto {
			if m := reIncludeQuoted.FindStringSubmatch(t); m != nil {
				includes = append(includes, m[1])
				pendingComments = nil
				continue
			}
			if t == "" {
				if len(pendingComments) > 0 {
					pendingComments = append(pendingComments, line)
				} else if len(typeLines) > 0 && typeLines[len(typeLines)-1] != "" {
					typeLines = append(typeLines, "")
				}
				continue
			}
			if strings.HasPrefix(t, "/*") {
				pendingComments = append(pendingComments, line)
				if !strings.Contains(t, "*/") {
					inComment = true
				}
				continue
			}
		}

		if inComment {
			pendingComments = append(pendingComments, line)
			if strings.Contains(t, "*/") {
				inComment = false
			}
			continue
		}

		if braceDepth > 0 || strings.HasPrefix(t, "#") ||
			strings.HasPrefix(t, "typedef ") || strings.HasPrefix(t, "struct ") ||
			strings.HasPrefix(t, "enum ") {
			flushPendingTo(&typeLines)
			typeLines = append(typeLines, line)
			braceDepth += strings.Count(line, "{") - strings.Count(line, "}")
			if braceDepth < 0 {
				braceDepth = 0
			}
			continue
		}

		// Otherwise it's a function prototype (possibly spanning multiple lines until ';').
		if !inProto {
			flushPendingTo(&protoLines)
			inProto = true
			protoBuf = []string{line}
		} else {
			protoBuf = append(protoBuf, line)
		}
		if strings.Contains(t, ";") {
			joined := strings.Join(protoBuf, " ")
			if m := reFuncProtoName.FindStringSubmatch(joined); m != nil {
				funcs = append(funcs, m[1])
			}
			protoLines = append(protoLines, protoBuf...)
			protoLines = append(protoLines, "")
			inProto = false
			protoBuf = nil
		}
	}

	return parsedHeader{
		GuardName:     guardName,
		Includes:      includes,
		TypeSection:   strings.TrimSpace(strings.Join(typeLines, "\n")),
		ProtoSection:  strings.TrimSpace(strings.Join(protoLines, "\n")),
		ExportedFuncs: funcs,
	}
}

func stripSourceIncludes(raw string, stripHeaders map[string]bool) string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	var out []string
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if i == 0 && strings.HasPrefix(t, "/* @tartarus-file") {
			continue
		}
		if m := reIncludeQuoted.FindStringSubmatch(t); m != nil {
			inc := filepath.Base(m[1])
			if stripHeaders[inc] {
				continue
			}
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// reDepConstObjectDef matches a column-0 external const object definition
// with an initializer, e.g. "const t_u32 T_JSON_MAX_LIMIT = 0x7FFFFFFFU;".
var reDepConstObjectDef = regexp.MustCompile(`^const\s+[A-Za-z_]\w*(?:\s+[A-Za-z_]\w*)*\s+[A-Za-z_]\w*\s*(?:\[[^\]]*\])?\s*=`)

func makeDepSourceStatic(src string, exportedFuncs []string) string {
	expSet := make(map[string]bool, len(exportedFuncs))
	for _, fn := range exportedFuncs {
		expSet[fn] = true
	}
	lines := strings.Split(src, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(line, "static ") {
			out = append(out, line)
			continue
		}
		matched := false
		// A dependency's external typed constant (CP 5.12a: extern const in
		// its header, defined in its .c) becomes internal to the embedding
		// library exactly like its functions, so two exported libraries that
		// embed the same dependency link without a duplicate symbol.
		if reDepConstObjectDef.MatchString(line) {
			out = append(out, "static "+line)
			continue
		}
		if len(line) > 0 && line[0] != ' ' && line[0] != '\t' && line[0] != '/' && line[0] != '#' && line[0] != '{' && line[0] != '}' {
			if m := reFuncProtoName.FindStringSubmatch(line); m != nil && expSet[m[1]] {
				out = append(out, "static "+line)
				matched = true
			}
		}
		if !matched {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func makeStaticProtos(protoSection string) string {
	if strings.TrimSpace(protoSection) == "" {
		return ""
	}
	lines := strings.Split(protoSection, "\n")
	out := make([]string, 0, len(lines))
	inComment := false
	inProto := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			inProto = false
			out = append(out, line)
			continue
		}
		if !inComment && strings.HasPrefix(t, "/*") {
			if !strings.Contains(t, "*/") {
				inComment = true
			}
			out = append(out, line)
			continue
		}
		if inComment {
			if strings.Contains(t, "*/") {
				inComment = false
			}
			out = append(out, line)
			continue
		}
		if !inProto {
			inProto = true
			out = append(out, "static "+line)
		} else {
			out = append(out, line)
		}
		if strings.Contains(t, ";") {
			inProto = false
		}
	}
	return strings.Join(out, "\n")
}

// secureZeroByteCall matches the byte-wise t_secure_zero but not
// t_secure_zero_u32 (CP 6.9), so an export copies only the wipes it calls.
var secureZeroByteCall = regexp.MustCompile(`\bt_secure_zero\s*\(`)
var secureZeroU32Call = regexp.MustCompile(`\bt_secure_zero_u32\s*\(`)

// sumF64Call matches a call of t_f64_sum or t_f64_sum_lanes (CP 6.11).
var sumF64Call = regexp.MustCompile(`\bt_f64_sum(_lanes)?\s*\(`)

func buildRuntimeSection(combinedCode string, sliceName string, secIdx, totalSecs int) string {
	usesSecureZero := secureZeroByteCall.MatchString(combinedCode)
	usesSecureZeroU32 := secureZeroU32Call.MatchString(combinedCode)
	usesAssert := usesSecureZero || usesSecureZeroU32 || strings.Contains(combinedCode, "t_assert(") ||
		strings.Contains(combinedCode, "t_hot_assert(") ||
		strings.Contains(combinedCode, "t_assert_fail(")
	usesWrapMul := strings.Contains(combinedCode, "t_wrap_mul_u32")
	usesWrapAdd := strings.Contains(combinedCode, "t_wrap_add_u32") || usesWrapMul
	usesWrapSub := strings.Contains(combinedCode, "t_wrap_sub_u32")
	usesRotR := strings.Contains(combinedCode, "t_rotr_u32")
	usesRotL := strings.Contains(combinedCode, "t_rotl_u32") || usesRotR

	var b strings.Builder
	fmt.Fprintf(&b, "/* === [%d/%d] Tartarus Runtime === */\n", secIdx, totalSecs)
	if usesAssert {
		b.WriteString(strings.ReplaceAll(ExportSiteRuntime, "\nvoid t_", "\nstatic void t_"))
	}
	if usesSecureZero {
		b.WriteString(`
static void t_secure_zero(void *ptr, size_t len)
{
    volatile unsigned char *p;
    size_t i;

    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((ptr != NULL) || (len == 0U));
    if (ptr == NULL) {
        return;
    }
    p = (volatile unsigned char *)ptr;
    for (i = 0U; i < len; ++i) {
        p[i] = 0U;
    }
}
`)
	}
	if usesSecureZeroU32 {
		b.WriteString(`
static void t_secure_zero_u32(volatile t_u32 *p, t_u32 n_words)
{
    t_u32 i;

    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((p != NULL) || (n_words == 0U));
    if (p == NULL) {
        return;
    }
    for (i = 0U; i < n_words; ++i) {
        p[i] = 0U;
    }
}
`)
	}
	if sliceName != "t_rtmath" {
		if usesWrapAdd {
			b.WriteString(`
static t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)
{
    t_u32 rem = (t_u32)0xFFFFFFFFUL - a;
    if (b > rem) {
        return (b - rem) - (t_u32)1U;
    }
    return a + b;
}
`)
		}
		if usesWrapSub {
			b.WriteString(`
static t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)
{
    if (a >= b) {
        return a - b;
    }
    return ((t_u32)0xFFFFFFFFUL - (b - a)) + (t_u32)1U;
}
`)
		}
		if usesWrapMul {
			b.WriteString(`
static t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)
{
    t_u32 a_lo = a & (t_u32)0xFFFFU;
    t_u32 a_hi = (a >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 b_lo = b & (t_u32)0xFFFFU;
    t_u32 b_hi = (b >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 lo = a_lo * b_lo;
    t_u32 mid = t_wrap_add_u32(a_hi * b_lo, a_lo * b_hi);
    t_u32 mid_hi = (mid & (t_u32)0xFFFFU) << (t_u32)16U;
    return t_wrap_add_u32(lo, mid_hi);
}
`)
		}
		if usesRotL {
			b.WriteString(`
static t_u32 t_rotl_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    t_u32 shift_r;
    if (s == (t_u32)0U) {
        return x;
    }
    shift_r = (t_u32)32U - s;
    return (t_u32)(((x & (((t_u32)1U << shift_r) - (t_u32)1U)) << s) | (x >> shift_r));
}
`)
		}
		if usesRotR {
			b.WriteString(`
static t_u32 t_rotr_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    if (s == (t_u32)0U) {
        return x;
    }
    return t_rotl_u32(x, (t_u32)32U - s);
}
`)
		}
	}
	return b.String()
}

// Export writes a standalone zero-dependency amalgamated (default) or modular distribution
// of a contract-locked Tartarus slice, and verifies compilation under strict C89 and C++17.
func Export(opts Options) (Result, error) {
	if opts.Version == "" {
		opts.Version = version.Number
	}
	ver := strings.TrimPrefix(opts.Version, "v")
	if opts.Std == "" {
		opts.Std = "c89"
	}
	if opts.Std != "c89" && opts.Std != "c99" {
		return Result{}, &ExportError{RuleID: "T-EXPORT-STD", Err: fmt.Errorf("--std must be c89 or c99, got %q", opts.Std)}
	}
	if opts.Lane == "" {
		opts.Lane = lanes.HostLane
	}
	if _, ok := lanes.Get(opts.Lane); !ok {
		return Result{}, &ExportError{RuleID: "T-EXPORT-LANE", Err: fmt.Errorf("--lane %q is not a registry lane (valid lanes: %s)", opts.Lane, strings.Join(lanes.Names(), ", "))}
	}
	if opts.Restrict && opts.Std != "c99" {
		return Result{}, &ExportError{RuleID: "T-EXPORT-STD", Err: errors.New("--restrict needs --std c99 (C89 has no restrict qualifier)")}
	}
	if opts.Std == "c99" && opts.Modular {
		return Result{}, &ExportError{RuleID: "T-EXPORT-STD", Err: errors.New("--std c99 applies to the amalgamated export; drop --modular")}
	}

	m, err := contract.LoadManifest(opts.SliceDir)
	if err != nil {
		return Result{}, &ExportError{RuleID: "T-EXPORT-MANIFEST", Err: err}
	}
	if err := contract.VerifyLock(opts.SliceDir, m); err != nil {
		return Result{}, depRuleError("T-EXPORT-LOCK", err)
	}
	lf, err := contract.LoadLock(opts.SliceDir)
	if err != nil {
		return Result{}, &ExportError{RuleID: "T-EXPORT-LOCK", Err: err}
	}
	deps, err := contract.ResolveDeps(opts.SliceDir, m)
	if err != nil {
		return Result{}, depRuleError("T-EXPORT-DEPS", err)
	}
	if err := contract.VerifyDepsLocked(deps); err != nil {
		return Result{}, &ExportError{RuleID: "T-EXPORT-DEPS", Err: err}
	}
	// CP 3.4: export emits C only; it cannot carry isolated assembly yet.
	asmSlices := []string{}
	if m.HasAsmSources() {
		asmSlices = append(asmSlices, m.Name)
	}
	for _, d := range deps {
		if d.Manifest != nil && d.Manifest.HasAsmSources() {
			asmSlices = append(asmSlices, d.Manifest.Name)
		}
	}
	if len(asmSlices) > 0 {
		return Result{}, &ExportError{RuleID: "T-EXPORT-ASM", Err: fmt.Errorf("export emits C only and cannot carry isolated assembly (.S/.asm) yet: %s", strings.Join(asmSlices, ", "))}
	}

	var hot *hotpathOutcome
	if opts.ReleaseHotpath {
		// Fixed order (CP 6.8): fresh L5 on this input -> delete proven
		// statements -> open-code the survivors -> emit -> re-gate.
		opts.Verify = true
		if hot, err = opts.planHotpath(m, deps); err != nil {
			return Result{}, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
	} else if err := opts.openCodeAssertions(m, deps); err != nil {
		return Result{}, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	// CP 5.11 (U5): a C++ slice's .hpp already is its public API; it is
	// copied with its provenance stamp, never wrapped or turned into a .h.
	cxx := contract.IsCxxTier(m.EffectiveCompliance())
	if cxx {
		if opts.Std != "c89" {
			return Result{}, &ExportError{RuleID: "T-EXPORT-STD", Err: errors.New("--std applies to C slices; a C++ slice exports its own .hpp")}
		}
		opts.Modular = true
	}
	inline, err := opts.scanInline(m, deps)
	if err != nil {
		return Result{}, &ExportError{RuleID: "T-EXPORT-INLINE", Err: err}
	}

	if err := os.MkdirAll(opts.OutDir, 0755); err != nil {
		return Result{}, &ExportError{RuleID: "T-EXPORT-IO", Err: fmt.Errorf("create out dir: %w", err)}
	}

	depNames := make([]string, 0, len(deps))
	for _, d := range deps {
		depNames = append(depNames, d.Name)
	}

	var emittedFiles []string
	var cFilesToCompile []string
	headerFile := m.Name + ".h"

	if opts.Modular {
		files, cFiles, eerr := exportModular(opts, ver, m, lf, deps, cxx)
		if eerr != nil {
			return Result{}, eerr
		}
		emittedFiles = files
		cFilesToCompile = cFiles
		headerFile = filepath.Base(m.Header)
	} else {
		files, cFiles, eerr := exportAmalgamated(opts, ver, m, lf, deps, inline)
		if eerr != nil {
			return Result{}, eerr
		}
		emittedFiles = files
		cFilesToCompile = cFiles
	}

	if applyComplianceBanner {
		extra, berr := writeNonPortableBanner(opts.OutDir, emittedFiles, opts.SliceDir, m, deps)
		if berr != nil {
			return Result{}, berr
		}
		emittedFiles = append(emittedFiles, extra...)
	}

	tableFile, err := opts.writeAssertionTable()
	if err != nil {
		return Result{}, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}

	res := Result{
		Slice:      m.Name,
		Mode:       map[bool]string{true: "modular", false: "amalgamated"}[opts.Modular],
		Std:        opts.Std,
		Lane:       opts.Lane,
		OutDir:     opts.OutDir,
		LockDigest: lf.LockDigest,
		Deps:       depNames,
		Files:      emittedFiles,
		Evidence:   []string{tableFile},
		Restrict:   opts.Restrict,
	}
	if opts.Restrict {
		res.Evidence = append(res.Evidence, filepath.Join("evidence", RestrictEvidenceFile))
	}
	if hot != nil {
		res.ReleaseHotpath = true
		res.RemovedSites = hot.removed
		res.KeptSites = hot.kept
		pre, perr := opts.writePreconditions(hot.preconditions)
		if perr != nil {
			return Result{}, &ExportError{RuleID: "T-EXPORT-IO", Err: perr}
		}
		res.Evidence = append(res.Evidence, pre)
	}

	if opts.Verify && !laneBuildsOnHost(opts.Lane) {
		// The standalone check compiles with the host's compiler, which cannot
		// build another data model's types or sync backend.
		res.VerifyLog = "skipped: lane " + opts.Lane + " is not built by the host compiler"
	} else if opts.Verify {
		cxxStd := ""
		if cxx {
			cxxStd, _ = contract.StdFlag(m)
		}
		hppFile := ""
		if !cxx {
			hppFile = m.Name + ".hpp"
		}
		logOut, verr := verifyExportedBuild(opts.OutDir, headerFile, hppFile, cFilesToCompile,
			contract.UsesSync(m, deps) && laneSync(opts.Lane) == lanes.SyncPthreads, opts.Std, cxxStd)
		res.VerifyLog = logOut
		if verr != nil {
			return res, verr
		}
		res.Verified = true
	}

	res.Status = diag.StatusPass
	return res, nil
}

func exportAmalgamated(opts Options, ver string, m *contract.Manifest, lf *contract.Lockfile, deps []contract.ResolvedDep, inline []InlineFunc) ([]string, []string, error) {
	sliceHdrRaw, err := opts.readSource(opts.SliceDir, m.Name, m.Header)
	if err != nil {
		return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	sliceHdr := parseSliceHeader(string(sliceHdrRaw))

	depParsed := make(map[string]parsedHeader, len(deps))
	stripHeaders := map[string]bool{
		"tartarus.h":            true,
		"tartarus_types.h":      true,
		"tartarus_sys.h":        true,
		"tartarus_thread.h":     true,
		"tartarus_sync.h":       true,
		"tartarus_wire.h":       true,
		filepath.Base(m.Header): true,
	}
	for _, d := range deps {
		raw, rerr := opts.readSource(d.Dir, d.Name, d.Manifest.Header)
		if rerr != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: rerr}
		}
		depParsed[d.Name] = parseSliceHeader(string(raw))
		stripHeaders[filepath.Base(d.Manifest.Header)] = true
	}

	// Determine which dep types are referenced in the public exported header.
	embeddedDepInHeader := make(map[string]bool)
	for _, inc := range sliceHdr.Includes {
		base := filepath.Base(inc)
		for _, d := range deps {
			if filepath.Base(d.Manifest.Header) == base {
				embeddedDepInHeader[d.Name] = true
			}
		}
	}
	// Propagate transitively among headers.
	for i := len(deps) - 1; i >= 0; i-- {
		d := deps[i]
		if !embeddedDepInHeader[d.Name] {
			continue
		}
		for _, inc := range depParsed[d.Name].Includes {
			base := filepath.Base(inc)
			for _, sub := range deps {
				if filepath.Base(sub.Manifest.Header) == base {
					embeddedDepInHeader[sub.Name] = true
				}
			}
		}
	}

	banner := fmt.Sprintf("/* @tartarus-export version=%s slice=%s lock=%s */\n", ver, m.Name, lf.LockDigest)
	guard := "TARTARUS_EXPORT_" + strings.ToUpper(m.Name) + "_H"

	// The slice's own @tartarus-inline functions, callees first (CP 5.11).
	var own []InlineFunc
	for _, f := range inline {
		if f.Slice == m.Name {
			own = append(own, f)
		}
	}
	own, err = OrderInline(own)
	if err != nil {
		return nil, nil, &ExportError{RuleID: "T-EXPORT-INLINE", Err: err}
	}
	declared := make(map[string]bool, len(sliceHdr.ExportedFuncs))
	for _, fn := range sliceHdr.ExportedFuncs {
		declared[fn] = true
	}
	var undeclared []InlineFunc
	inlineNames := make(map[string]bool, len(own))
	for _, f := range own {
		inlineNames[f.Name] = true
		if !declared[f.Name] {
			undeclared = append(undeclared, f)
		}
	}

	var tb strings.Builder
	typesBody, err := laneTypesBody(opts.Lane)
	if err != nil {
		return nil, nil, err
	}
	tb.WriteString("#ifndef TARTARUS_TYPES_H\n#define TARTARUS_TYPES_H\n")
	tb.WriteString(typesBody)
	tb.WriteString("\n#endif /* TARTARUS_TYPES_H */\n\n")
	sysBody, err := laneSysBody(opts.Lane)
	if err != nil {
		return nil, nil, err
	}
	tb.WriteString("#ifndef TARTARUS_SYS_H\n#define TARTARUS_SYS_H\n")
	tb.WriteString(sysBody)
	tb.WriteString("\n#endif /* TARTARUS_SYS_H */\n\n")
	threadBody, err := laneThreadBody(opts.Lane)
	if err != nil {
		return nil, nil, err
	}
	tb.WriteString("#ifndef TARTARUS_THREAD_H\n#define TARTARUS_THREAD_H\n")
	tb.WriteString(threadBody)
	tb.WriteString("\n#endif /* TARTARUS_THREAD_H */\n\n")
	for _, d := range deps {
		if !embeddedDepInHeader[d.Name] {
			continue
		}
		ph := depParsed[d.Name]
		if ph.TypeSection == "" {
			continue
		}
		dg := "TARTARUS_TYPES_" + strings.ToUpper(d.Name) + "_H"
		fmt.Fprintf(&tb, "#ifndef %s\n#define %s\n%s\n#endif /* %s */\n\n", dg, dg, ph.TypeSection, dg)
	}
	if sliceHdr.TypeSection != "" {
		sg := "TARTARUS_TYPES_" + strings.ToUpper(m.Name) + "_H"
		fmt.Fprintf(&tb, "#ifndef %s\n#define %s\n%s\n#endif /* %s */\n\n", sg, sg, sliceHdr.TypeSection, sg)
	}
	typesText := tb.String()

	protoSection := sliceHdr.ProtoSection
	if opts.Std == "c99" {
		protoSection = removeProtoBlocks(protoSection, inlineNames)
	}

	var hb strings.Builder
	hb.WriteString(banner)
	fmt.Fprintf(&hb, "#ifndef %s\n#define %s\n\n", guard, guard)
	hb.WriteString("#include <stddef.h>\n#include <limits.h>\n\n")
	hb.WriteString(typesText)
	if protoSection != "" {
		hb.WriteString(protoSection)
		hb.WriteString("\n\n")
	}
	if opts.Std == "c99" {
		hb.WriteString(inlineDefinitions(own))
	} else {
		hb.WriteString(inlinePrototypes(undeclared))
	}
	fmt.Fprintf(&hb, "#endif /* %s */\n", guard)

	// The .hpp carries the static inline definitions itself when the C89
	// header has only prototypes, so C++ consumers keep the inlined code.
	hppPrelude := ""
	if opts.Std == "c89" && len(own) > 0 {
		hppPrelude = typesText + inlineDefinitions(own)
	}
	hpp := CppConsumerHeader(banner, m.Name, m.Name+".h", guard, []string{"stddef.h", "limits.h"}, hppPrelude)

	// Read all dep and slice .c sources to detect required runtime primitives.
	var depCodeBlocks []string
	var combinedRaw strings.Builder
	for _, d := range deps {
		ph := depParsed[d.Name]
		var depSrcBuf strings.Builder
		if !embeddedDepInHeader[d.Name] && ph.TypeSection != "" {
			dg := "TARTARUS_TYPES_" + strings.ToUpper(d.Name) + "_H"
			fmt.Fprintf(&depSrcBuf, "#ifndef %s\n#define %s\n%s\n#endif /* %s */\n\n", dg, dg, ph.TypeSection, dg)
		}
		if ph.ProtoSection != "" {
			depSrcBuf.WriteString(makeStaticProtos(ph.ProtoSection))
			depSrcBuf.WriteString("\n\n")
		}
		for _, sf := range d.Manifest.SourcesForLane(opts.Lane) {
			raw, rerr := opts.readSource(d.Dir, d.Name, sf)
			if rerr != nil {
				return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: rerr}
			}
			stripped := stripSourceIncludes(string(raw), stripHeaders)
			combinedRaw.WriteString(stripped)
			combinedRaw.WriteByte('\n')
			depSrcBuf.WriteString(makeDepSourceStatic(stripped, ph.ExportedFuncs))
			depSrcBuf.WriteString("\n\n")
		}
		depCodeBlocks = append(depCodeBlocks, strings.TrimSpace(depSrcBuf.String()))
	}

	var sliceCodeBuf strings.Builder
	// CP 6.5: only the backend sources the target lane selects (source_when).
	for _, sf := range m.SourcesForLane(opts.Lane) {
		raw, rerr := opts.readSource(opts.SliceDir, m.Name, sf)
		if rerr != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: rerr}
		}
		stripped := stripSourceIncludes(string(raw), stripHeaders)
		combinedRaw.WriteString(stripped)
		combinedRaw.WriteByte('\n')
		sliceCodeBuf.WriteString(stripped)
		sliceCodeBuf.WriteString("\n\n")
	}

	totalSecs := 2 + len(deps)
	var cb strings.Builder
	cb.WriteString(banner)
	fmt.Fprintf(&cb, "#include \"%s.h\"\n\n", m.Name)
	cb.WriteString(buildRuntimeSection(combinedRaw.String(), m.Name, 1, totalSecs))
	cb.WriteByte('\n')

	for i, d := range deps {
		lockDig := ""
		if d.Lock != nil {
			lockDig = d.Lock.LockDigest
		}
		fmt.Fprintf(&cb, "/* === [%d/%d] Verified Dependency: %s (lock=%s) === */\n\n", i+2, totalSecs, d.Name, lockDig)
		cb.WriteString(depCodeBlocks[i])
		cb.WriteString("\n\n")
	}

	sliceCode := strings.TrimSpace(sliceCodeBuf.String())
	if opts.Std == "c99" {
		// The C99 header defines them static inline: no TU may also see an
		// external definition of the same name.
		sliceCode, err = removeInlineDefinitions(sliceCode, own)
		if err != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-INLINE", Err: err}
		}
		sliceCode = strings.TrimSpace(sliceCode)
	}
	fmt.Fprintf(&cb, "/* === [%d/%d] Verified Slice: %s (lock=%s) === */\n\n", totalSecs, totalSecs, m.Name, lf.LockDigest)
	cb.WriteString(sliceCode)
	cb.WriteByte('\n')

	outH := filepath.Join(opts.OutDir, m.Name+".h")
	outC := filepath.Join(opts.OutDir, m.Name+".c")
	if err := os.WriteFile(outH, []byte(hb.String()), 0644); err != nil {
		return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	cText := pruneUnusedStatics(cb.String())
	if opts.Restrict {
		for _, f := range own {
			if len(f.RestrictParams) > 0 {
				return nil, nil, &ExportError{RuleID: "T-EXPORT-INLINE", Err: fmt.Errorf(
					"%s: @tartarus-restrict on @tartarus-inline function %s: its definition goes to the header, which the C++ .hpp includes; drop one marker", f.File, f.Name)}
			}
		}
		var sites []RestrictedParam
		cText, sites, err = applyRestrict(cText)
		if err != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-INLINE", Err: err}
		}
		if _, err := writeRestrictEvidence(opts.OutDir, m.Name, sites); err != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
	}
	if err := os.WriteFile(outC, []byte(cText), 0644); err != nil {
		return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	if err := os.WriteFile(filepath.Join(opts.OutDir, m.Name+".hpp"), []byte(hpp), 0644); err != nil {
		return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	return []string{m.Name + ".h", m.Name + ".c", m.Name + ".hpp"}, []string{m.Name + ".c"}, nil
}

func sanitizeGuardIdent(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "SLICE"
	}
	return b.String()
}

// applyComplianceBanner is a test seam: TestPortableExportUnchanged turns it
// off to prove a portable export is byte-identical with and without it.
var applyComplianceBanner = true

// NonPortableBanner is the C comment that opens every file of a non-portable
// export (CP 3.11); it is empty for a fully portable slice and its deps.
func NonPortableBanner(sliceDir string, m *contract.Manifest, deps []contract.ResolvedDep) string {
	cr := compliance.Compute(sliceDir, m, compliance.Options{})
	files := append([]diag.NonPortableFile(nil), cr.NonPortableFiles...)
	var depTiers []string
	for _, d := range deps {
		dc := compliance.Compute(d.Dir, d.Manifest, compliance.Options{})
		for _, f := range dc.NonPortableFiles {
			f.File = d.Name + "/" + f.File
			files = append(files, f)
		}
		if dc.Loud() {
			depTiers = append(depTiers, fmt.Sprintf("%s (%s)", d.Name, dc.Tier))
		}
	}
	if cr.Portable && len(files) == 0 && len(depTiers) == 0 {
		return "" // fully portable, deps included: the export stays byte-identical
	}
	clean := func(s string) string { return strings.ReplaceAll(s, "*/", "* /") }
	reason := cr.Reason
	if reason == "" {
		reason = "no compliance_reason"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "/* NON-PORTABLE EXPORT: slice %s is compliance tier %s (%s).\n", m.Name, cr.Tier, clean(reason))
	if cr.Claim != "" {
		fmt.Fprintf(&b, " * claim: %s\n", clean(cr.Claim))
	}
	if len(depTiers) > 0 {
		fmt.Fprintf(&b, " * Non-portable dependencies, each in its own tier: %s\n", clean(strings.Join(depTiers, ", ")))
	}
	if len(files) > 0 {
		b.WriteString(" * Non-portable files:\n")
		for _, f := range files {
			fmt.Fprintf(&b, " *   %s (%s)\n", clean(f.File), clean(f.Profile))
		}
	}
	b.WriteString(" * Build it only with a compiler for that tier; it is not portable C89. */\n")
	return b.String()
}

// writeNonPortableBanner prefixes every emitted file with the banner and
// writes a dist README.md carrying it; a portable export is left untouched.
func writeNonPortableBanner(outDir string, files []string, sliceDir string, m *contract.Manifest, deps []contract.ResolvedDep) ([]string, error) {
	banner := NonPortableBanner(sliceDir, m, deps)
	if banner == "" {
		return nil, nil
	}
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		if ext != ".c" && ext != ".h" && ext != ".hpp" && ext != ".s" && ext != ".asm" {
			continue
		}
		p := filepath.Join(outDir, f)
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		// The banner never displaces a line 1 provenance comment
		// (@tartarus-file stamp or @tartarus-export line): it goes right after.
		out := banner + string(b)
		switch ext {
		case ".s":
			if end := strings.Index(string(b), "*/\n"); end >= 0 {
				out = string(b[:end+3]) + banner + string(b[end+3:])
			}
		case ".asm":
			first, rest, _ := strings.Cut(string(b), "\n")
			out = first + "\n" + dosExportBanner(banner) + rest
		default:
			if first, rest, ok := strings.Cut(string(b), "\n"); ok && strings.HasPrefix(first, "/* @tartarus-") {
				out = first + "\n" + banner + rest
			}
		}
		if err := os.WriteFile(p, []byte(out), 0644); err != nil {
			return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
	}
	readme := banner + "\n# " + m.Name + " (non-portable export)\n\nThis export comes from a Tartarus slice of compliance tier " +
		m.EffectiveCompliance() + ". Every file above carries the same banner.\n"
	if err := os.WriteFile(filepath.Join(outDir, "README.md"), []byte(readme), 0644); err != nil {
		return nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	return []string{"README.md"}, nil
}

func exportModular(opts Options, ver string, m *contract.Manifest, lf *contract.Lockfile, deps []contract.ResolvedDep, cxx bool) ([]string, []string, error) {
	var files []string
	var cFiles []string

	writeFile := func(name, content string) error {
		target := filepath.Join(opts.OutDir, name)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		if err := os.WriteFile(target, []byte(content), 0644); err != nil {
			return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		files = append(files, name)
		return nil
	}

	typesH, err := laneTypesHeader(opts.Lane)
	if err != nil {
		return nil, nil, err
	}
	if err := writeFile("tartarus_types.h", typesH); err != nil {
		return nil, nil, err
	}
	// CP 8.13: the OS seam's system-call words (Dir 4.6) for the same lane.
	sysH, err := laneSysHeader(opts.Lane)
	if err != nil {
		return nil, nil, err
	}
	if err := writeFile("tartarus_sys.h", sysH); err != nil {
		return nil, nil, err
	}
	// CP 9.12: lane physical thread stack minimum for thread-pool exports.
	threadH, err := laneThreadHeader(opts.Lane)
	if err != nil {
		return nil, nil, err
	}
	if err := writeFile("tartarus_thread.h", threadH); err != nil {
		return nil, nil, err
	}
	if err := writeFile("tartarus.h", TartarusH); err != nil {
		return nil, nil, err
	}
	if err := writeFile("tartarus_wire.h", TartarusWireH); err != nil {
		return nil, nil, err
	}
	if err := writeFile("tartarus_arch.h", TartarusArchH); err != nil {
		return nil, nil, err
	}
	if err := writeFile("tartarus_cycles.h", TartarusCyclesH); err != nil {
		return nil, nil, err
	}
	if err := cycleRuntimeAssets(writeFile); err != nil {
		return nil, nil, err
	}
	if m.EffectiveCompliance() != contract.CompliancePortable {
		if err := writeFile("tartarus_u64opt.h", TartarusU64OptH); err != nil {
			return nil, nil, err
		}
	}
	rtSrc := TartarusRuntimeCBase + ExportSiteRuntime
	if contract.UsesSync(m, deps) {
		if err := writeFile("tartarus_sync.h", TartarusSyncH); err != nil {
			return nil, nil, err
		}
		// CP 5.12: the export ships the sync backend its lane selects.
		name, body := syncBackendAsset(opts.Lane)
		if err := writeFile(name, body); err != nil {
			return nil, nil, err
		}
		cFiles = append(cFiles, name)
	}
	if err := writeFile("tartarus_rt.c", rtSrc); err != nil {
		return nil, nil, err
	}
	cFiles = append(cFiles, "tartarus_rt.c")

	if m.Name != "t_rtmath" {
		rtMathBody := strings.ReplaceAll(TRtMathC, `#include "t_rtmath.h"`, `#include "tartarus.h"`)
		if err := writeFile("t_rtmath.c", rtMathBody); err != nil {
			return nil, nil, err
		}
		cFiles = append(cFiles, "t_rtmath.c")
	}

	treeSeen := make(map[string]bool)
	copySliceFiles := func(dir string, sm *contract.Manifest) error {
		hdrName := filepath.Base(sm.Header)
		hRaw, err := opts.readSource(dir, sm.Name, sm.Header)
		if err != nil {
			return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		if err := writeFile(hdrName, string(hRaw)); err != nil {
			return err
		}
		for _, sf := range sm.SourcesForLane(opts.Lane) {
			cName := filepath.Base(sf)
			cRaw, err := opts.readSource(dir, sm.Name, sf)
			if err != nil {
				return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
			}
			if err := writeFile(cName, string(cRaw)); err != nil {
				return err
			}
			cFiles = append(cFiles, cName)
		}
		// CP 7.13: the lane's tree sources (arch/ OS-call thunks), from the
		// arch tree built into Tartarus, beside the slice's own files.
		for _, t := range sm.TreeSourcesForLaneFacts(lanes.Facts(opts.Lane)) {
			tName := filepath.Base(t)
			// CP 8.21b: one arch file may serve several slices (the Linux
			// per-CPU file); it is written and compiled once.
			if treeSeen[tName] {
				continue
			}
			treeSeen[tName] = true
			tRaw, err := contract.TreeSourceBytes(t)
			if err != nil {
				return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
			}
			if err := writeFile(tName, string(tRaw)); err != nil {
				return err
			}
			cFiles = append(cFiles, tName)
		}
		return nil
	}

	for _, d := range deps {
		if err := copySliceFiles(d.Dir, d.Manifest); err != nil {
			return nil, nil, err
		}
	}
	if err := copySliceFiles(opts.SliceDir, m); err != nil {
		return nil, nil, err
	}
	// CP 6.11: t_f64_sum lives in its own file, shipped only when the
	// exported code calls it (no floating point in other exports).
	if m.Name != "t_rtmath" {
		callsSum := false
		for _, name := range cFiles {
			raw, err := os.ReadFile(filepath.Join(opts.OutDir, name))
			if err != nil || sumF64Call.Match(raw) {
				callsSum = true
			}
		}
		if callsSum {
			body := strings.ReplaceAll(TRtMathF64C, `#include "t_rtmath.h"`, `#include "tartarus.h"`)
			if err := writeFile("t_rtmath_f64.c", body); err != nil {
				return nil, nil, err
			}
			cFiles = append(cFiles, "t_rtmath_f64.c")
		}
	}
	if !cxx {
		banner := fmt.Sprintf("/* @tartarus-export version=%s slice=%s lock=%s */\n", ver, m.Name, lf.LockDigest)
		raw, err := opts.readSource(opts.SliceDir, m.Name, m.Header)
		if err != nil {
			return nil, nil, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
		}
		guard := parseSliceHeader(blankCode(string(raw))).GuardName
		hpp := CppConsumerHeader(banner, m.Name, filepath.Base(m.Header), guard, []string{"stddef.h", "limits.h"}, "")
		if err := writeFile(m.Name+".hpp", hpp); err != nil {
			return nil, nil, err
		}
	}
	return files, cFiles, nil
}

func findCompiler(candidates ...string) string {
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

// ExportFpContractFlag is the float policy of the export's own consumer build
// (CP 6.10, D10): no fused multiply-add contraction, as on every GCC and Clang
// gate lane, so the exported code's scalar float results match the gates'.
const ExportFpContractFlag = "-ffp-contract=off"

func verifyExportedBuild(outDir, headerFile, hppFile string, cFiles []string, concurrent bool, std, cxxStd string) (string, error) {
	cc := findCompiler("gcc", "clang", "clang-20")
	if cc == "" {
		return "", &ExportError{
			RuleID: "T-EXPORT-NO-COMPILER",
			Err:    fmt.Errorf("no C compiler (gcc/clang) found in PATH to verify exported build"),
		}
	}
	tmpDir, err := os.MkdirTemp("", "tartarus-export-verify-*")
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	defer os.RemoveAll(tmpDir)

	cxx := findCompiler("g++", "clang++", "clang++-20")
	var logBuf bytes.Buffer
	for i, cf := range cFiles {
		obj := filepath.Join(tmpDir, fmt.Sprintf("obj_%d.o", i))
		compiler := cc
		args := []string{"-std=" + std, "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-O2", ExportFpContractFlag, "-I" + outDir}
		if strings.HasSuffix(cf, ".cpp") {
			if cxx == "" {
				return "", &ExportError{RuleID: "T-EXPORT-NO-COMPILER", Err: fmt.Errorf("no C++ compiler (g++/clang++) found in PATH to verify %s", cf)}
			}
			compiler = cxx
			args = []string{cxxStd, "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-O2", ExportFpContractFlag, "-I" + outDir}
		}
		if concurrent {
			args = append(args, "-pthread")
		}
		args = append(args, "-c", filepath.Join(outDir, cf), "-o", obj)
		cmd := exec.Command(compiler, args...)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			return out.String(), &ExportError{
				RuleID: "T-EXPORT-VERIFY",
				Err:    fmt.Errorf("%s standalone compile failed for %s (%v): %s", strings.ToUpper(std), cf, err, strings.TrimSpace(out.String())),
			}
		}
		fmt.Fprintf(&logBuf, "%s OK: %s\n", strings.ToUpper(std), cf)
	}

	if cxx != "" {
		probeHdr, probeStd := hppFile, "-std=c++17"
		if hppFile == "" {
			probeHdr, probeStd = headerFile, cxxStd
		}
		headerFile = probeHdr
		probeCpp := filepath.Join(tmpDir, "probe.cpp")
		_ = os.WriteFile(probeCpp, []byte(fmt.Sprintf("#include %q\nint main(void) { return 0; }\n", probeHdr)), 0644)
		cmd := exec.Command(cxx, probeStd, "-Wall", "-Wextra", "-Werror", "-I"+outDir, "-fsyntax-only", probeCpp)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			return out.String(), &ExportError{
				RuleID: "T-EXPORT-VERIFY",
				Err:    fmt.Errorf("C++17 header check failed for %s (%v): %s", headerFile, err, strings.TrimSpace(out.String())),
			}
		}
		fmt.Fprintf(&logBuf, "C++17 OK: %s\n", headerFile)
	}
	return strings.TrimSpace(logBuf.String()), nil
}

// laneTypesHeader is the generated tartarus_types.h of the export's lane.
func laneTypesHeader(lane string) (string, error) {
	l, _ := lanes.Get(lane)
	text, err := gen.LaneTypesHeader(l)
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-LANE", Err: err}
	}
	return text, nil
}

// laneTypesBody is the guarded body of the lane's tartarus_types.h, for the
// amalgamated header.
func laneTypesBody(lane string) (string, error) {
	l, _ := lanes.Get(lane)
	text, err := gen.LaneTypesBody(l)
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-LANE", Err: err}
	}
	return text, nil
}

// laneSysHeader is the generated tartarus_sys.h of the export's lane (CP 8.13).
func laneSysHeader(lane string) (string, error) {
	l, _ := lanes.Get(lane)
	text, err := gen.LaneSysHeader(l)
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-LANE", Err: err}
	}
	return text, nil
}

// laneSysBody is the guarded body of the lane's tartarus_sys.h, for the
// amalgamated header.
func laneSysBody(lane string) (string, error) {
	l, _ := lanes.Get(lane)
	text, err := gen.LaneSysBody(l)
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-LANE", Err: err}
	}
	return text, nil
}

// laneThreadHeader is the generated tartarus_thread.h of the export's lane (CP 9.12).
func laneThreadHeader(lane string) (string, error) {
	l, _ := lanes.Get(lane)
	text, err := gen.LaneThreadHeader(l)
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-LANE", Err: err}
	}
	return text, nil
}

// laneThreadBody is the guarded body of the lane's tartarus_thread.h, for the
// amalgamated header.
func laneThreadBody(lane string) (string, error) {
	l, _ := lanes.Get(lane)
	text, err := gen.LaneThreadBody(l)
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-LANE", Err: err}
	}
	return text, nil
}

func laneSync(lane string) string {
	l, _ := lanes.Get(lane)
	return l.SyncBackend
}

// syncBackendAsset names and returns the sync backend source the lane selects.
func syncBackendAsset(lane string) (string, string) {
	if laneSync(lane) == lanes.SyncPthreads {
		return "tartarus_sync_pthreads.c", TartarusSyncPthreadsC
	}
	return "tartarus_sync_single.c", TartarusSyncSingleC
}

// laneBuildsOnHost reports whether the host compiler builds the lane's
// types exactly: its generated header is the host lane's.
func laneBuildsOnHost(lane string) bool {
	host, _ := lanes.Get(lanes.HostLane)
	l, _ := lanes.Get(lane)
	a, errA := gen.LaneTypesBody(host)
	b, errB := gen.LaneTypesBody(l)
	return errA == nil && errB == nil && hostNeutralTypes(a, host.Name) == hostNeutralTypes(b, l.Name)
}

// pagingLaneLine is the per-lane paging table index (CP 7.18); it selects a
// row of t_page_lane.c and says nothing about the data model.
var pagingLaneLine = regexp.MustCompile(`(?m)^enum \{ T_PAGING_LANE = [0-9]+ \};$`)

// hostNeutralTypes drops what differs between lanes with the same data model:
// the lane name and the paging table index.
func hostNeutralTypes(body, lane string) string {
	return pagingLaneLine.ReplaceAllString(strings.ReplaceAll(body, "lane "+lane, ""), "")
}
