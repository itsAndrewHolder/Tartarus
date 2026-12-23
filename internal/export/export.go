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
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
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
	// Std is the C standard the export is checked in. Empty is the slice's own
	// (contract.StdFlag of its tier, CP 9.13h) and "c89" holds it to C89; both
	// keep prototypes in <slice>.h and definitions in <slice>.c. "c99" is the
	// C99 consumer form: @tartarus-inline functions as static inline
	// definitions in <slice>.h instead (CP 5.11). Every C export also writes
	// <slice>.hpp, the C++ consumer header.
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
	// Check (CP 9.13f) runs the staged check of an export: Layer 1 on every
	// slice it carries, and the slice's tests built from the exported files.
	// Nil leaves the compile check of Verify alone.
	Check         func(dir string, plan exportcheck.Plan) (diag.Report, error)
	assertOverlay opencode.Overlay
	resolved      []contract.ResolvedDep
	banner        string                    // the non-portable banner of every file, or ""
	afterWrite    func(outDir string) error // test seam: edits the export before its check
	inlineC99     bool                      // Std "c99": the C99 consumer form
	pedantic      bool                      // the standard is ISO C, without GNU's additions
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
	// Checked is Layer 1 on every slice in the export and its tests built from
	// the exported files (CP 9.13f). For a lane the host compiler cannot build
	// for, CheckedTests is 0 and CompiledBy, the lane's compiler or that of a
	// lane with the same sizes, read CompiledFiles.
	Checked       bool   `json:"checked"`
	CheckedSlices int    `json:"checked_slices,omitempty"`
	CheckedTests  int    `json:"checked_tests,omitempty"`
	CompiledFiles int    `json:"compiled_files,omitempty"`
	CompiledBy    string `json:"compiled_by,omitempty"`
	// NotChecked says why nothing looked at the exported files (CP 9.13h).
	NotChecked string            `json:"not_checked,omitempty"`
	Findings   []diag.Diagnostic `json:"findings,omitempty"`
	VerifyLog  string            `json:"verify_log,omitempty"`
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
	// 1. Without the stamp, the include guard and the extern "C" wrappers.
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	guardName, _ := includeGuard(raw)
	body := strings.Split(joinedText(raw, true, nil), "\n")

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
			strings.HasPrefix(t, "typedef ") ||
			((strings.HasPrefix(t, "struct ") || strings.HasPrefix(t, "enum ")) && !reReturnsTagged.MatchString(t)) {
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

// reReturnsTagged matches a prototype whose result is a struct or an enum.
var reReturnsTagged = regexp.MustCompile(`^(?:struct|enum)\s+\w+[\s*]+\w+\s*\(`)

// sumF64Call matches a call of t_f64_sum or t_f64_sum_lanes (CP 6.11).
var sumF64Call = regexp.MustCompile(`\bt_f64_sum(_lanes)?\s*\(`)

// Export writes a standalone zero-dependency amalgamated (default) or modular distribution
// of a contract-locked Tartarus slice, and verifies compilation under strict C89 and C++17.
func Export(opts Options) (Result, error) {
	if opts.Version == "" {
		opts.Version = version.Number
	}
	ver := strings.TrimPrefix(opts.Version, "v")
	if opts.Std != "" && opts.Std != "c89" && opts.Std != "c99" {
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
	cxx := contract.IsCxxTier(m.EffectiveCompliance())
	if err := opts.chooseStd(m, cxx); err != nil {
		return Result{}, err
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
	if cxx {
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

	opts.resolved = deps
	own, err := opts.carry(m.Name, opts.SliceDir, m, lf.LockDigest)
	if err != nil {
		return Result{}, err
	}
	carriedDeps := make([]*carriedSlice, 0, len(deps))
	for _, d := range deps {
		lock := ""
		if d.Lock != nil {
			lock = d.Lock.LockDigest
		}
		c, err := opts.carry(d.Name, d.Dir, d.Manifest, lock)
		if err != nil {
			return Result{}, err
		}
		carriedDeps = append(carriedDeps, c)
	}
	if opts.Modular {
		emittedFiles, cFilesToCompile, err = exportModular(opts, ver, own, carriedDeps, cxx)
		headerFile = filepath.Base(m.Header)
	} else {
		emittedFiles, cFilesToCompile, err = exportAmalgamated(opts, ver, own, carriedDeps, inline)
	}
	if err != nil {
		return Result{}, err
	}

	if applyComplianceBanner {
		opts.banner = NonPortableBanner(opts.SliceDir, m, deps)
		extra, berr := writeNonPortableBanner(opts.OutDir, emittedFiles, opts.banner, m)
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

	if !opts.Verify {
		res.NotChecked = "not checked (--no-verify)"
	} else if !laneBuildsOnHost(opts.Lane) {
		// The standalone check compiles with the host's compiler, which cannot
		// build another data model's types or sync backend.
		res.VerifyLog = "skipped: lane " + opts.Lane + " is not built by the host compiler"
	} else {
		hppFile := ""
		if !cxx {
			hppFile = m.Name + ".hpp"
		}
		own := cStandard{opts.Std, opts.pedantic}
		logOut, verr := verifyExportedBuild(opts.OutDir, headerFile, hppFile, standardsOf(cFilesToCompile, own, cxx, carriedDeps),
			contract.UsesSync(m, deps) && laneSync(opts.Lane) == lanes.SyncPthreads, own)
		res.VerifyLog = logOut
		if verr != nil {
			return res, verr
		}
		if _, why, open := strings.Cut(logOut, cxxNotChecked); open {
			res.NotChecked = cxxNotChecked + why
		}
		res.Verified = true
	}

	if opts.Verify && !opts.Modular {
		if err := opts.compareForms(own, carriedDeps); err != nil {
			return res, err
		}
	}
	if opts.Verify && opts.Check != nil {
		if opts.afterWrite != nil {
			if err := opts.afterWrite(opts.OutDir); err != nil {
				return res, &ExportError{RuleID: "T-EXPORT-IO", Err: err}
			}
		}
		if err := opts.runCheck(&res, ver, own, carriedDeps, cFilesToCompile); err != nil {
			return res, err
		}
	}
	if opts.Verify && !res.Verified && !res.Checked {
		res.NotChecked = "not checked (" + strings.TrimPrefix(res.VerifyLog, "skipped: ") + ")"
	}
	res.Status = diag.StatusPass
	return res, nil
}

// runCheck stages the export and hands it to Check (CP 9.13f).
func (opts Options) runCheck(res *Result, ver string, own *carriedSlice, deps []*carriedSlice, cFiles []string) error {
	dir, err := os.MkdirTemp("", "tartarus-export-check-*")
	if err != nil {
		return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	defer os.RemoveAll(dir)
	if err := os.Chmod(dir, 0o755); err != nil { // the sandbox reads it as another user
		return &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	plan, err := opts.stage(dir, ver, own, deps, res.Files, cFiles)
	if err != nil {
		return err
	}
	if len(plan.Units) == 0 && len(plan.Programs) == 0 {
		return nil
	}
	rep, err := opts.Check(dir, plan)
	if err != nil {
		return &ExportError{RuleID: "T-EXPORT-VERIFY", Err: fmt.Errorf("check the exported files: %w", err)}
	}
	if rep.Status != diag.StatusPass {
		res.Findings = rep.Diagnostics
		first := "no finding was reported"
		if len(rep.Diagnostics) > 0 {
			d := rep.Diagnostics[0]
			first = fmt.Sprintf("%s:%d: %s: %s", d.File, d.Line, d.RuleID, d.Message)
		}
		return checkError("the exported files have %d finding(s); the first is %s", len(rep.Diagnostics), first)
	}
	res.Checked, res.CheckedSlices, res.CheckedTests = true, len(plan.Units), len(plan.Programs)
	for _, g := range rep.Gates {
		if g.Name == exportcheck.CompileGate && g.Status == diag.StatusPass {
			res.CompiledFiles, res.CompiledBy = len(plan.Compile.Files), g.Summary
		}
	}
	return nil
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
func writeNonPortableBanner(outDir string, files []string, banner string, m *contract.Manifest) ([]string, error) {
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

// chooseStd settles the standard of the export (CP 9.13h): the one of the
// slice's tier, unless the caller asks for another.
func (opts *Options) chooseStd(m *contract.Manifest, cxx bool) error {
	flag, pedantic := contract.StdFlag(m)
	asked := opts.Std
	opts.Std, opts.pedantic, opts.inlineC99 = strings.TrimPrefix(flag, "-std="), pedantic, asked == "c99"
	switch {
	case cxx && asked == "c99":
		return &ExportError{RuleID: "T-EXPORT-STD", Err: errors.New("--std applies to C slices; a C++ slice exports its own .hpp")}
	case !cxx && asked != "":
		opts.Std, opts.pedantic = asked, true
	case opts.Verify && m.EffectiveCompliance() == contract.ComplianceGNU11Kernel:
		return &ExportError{RuleID: "T-EXPORT-STD", Err: fmt.Errorf("%s is kernel C, which the host's compiler cannot build outside a kernel tree, so the export cannot be checked; with --no-verify its files are written and marked as not checked", m.Name)}
	}
	return nil
}

// compilerFor is the first of the compilers in PATH that knows the standard.
// An older one, such as GCC 13 for C23, cannot judge the export.
func compilerFor(std string, candidates ...string) (string, error) {
	found := false
	for _, c := range candidates {
		p, err := exec.LookPath(c)
		if err != nil {
			continue
		}
		found = true
		lang := "c"
		if strings.Contains(std, "++") {
			lang = "c++"
		}
		if exec.Command(p, "-std="+std, "-x", lang, "-fsyntax-only", os.DevNull).Run() == nil {
			return p, nil
		}
	}
	err := fmt.Errorf("no compiler (%s) found in PATH to verify the exported build", strings.Join(candidates, ", "))
	if found {
		err = fmt.Errorf("no compiler in PATH (%s) knows -std=%s, so the export cannot be checked: install a newer one", strings.Join(candidates, ", "), std)
	}
	return "", &ExportError{RuleID: "T-EXPORT-NO-COMPILER", Err: err}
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

// cStandard is a language standard and whether it is held to the letter.
type cStandard struct {
	std      string
	pedantic bool
}

// exportedFile is a file of the export and the standard it is compiled in.
type exportedFile struct {
	name string
	cStandard
}

// standardsOf gives every exported file its standard: the export's own, but in
// the export of a C++ slice a C file is C, of the tier of the dependency it
// comes from, and the runtime's is C89 (CP 9.13h).
func standardsOf(files []string, own cStandard, cxx bool, deps []*carriedSlice) []exportedFile {
	of := map[string]cStandard{}
	for _, d := range deps {
		flag, pedantic := contract.StdFlag(d.m)
		for _, f := range d.sources {
			of[f.name] = cStandard{strings.TrimPrefix(flag, "-std="), pedantic}
		}
	}
	out := make([]exportedFile, 0, len(files))
	for _, f := range files {
		s := own
		if cxx && filepath.Ext(f) == ".c" {
			var dep bool
			if s, dep = of[f]; !dep {
				s = cStandard{"c89", true}
			}
		}
		out = append(out, exportedFile{f, s})
	}
	return out
}

// verifyExportedBuild compiles the exported files as a user of them would and
// returns what it did. hppFile is the C++ consumer header of a C slice, "" for
// a C++ slice, whose own header is headerFile.
func verifyExportedBuild(outDir, headerFile, hppFile string, files []exportedFile, concurrent bool, own cStandard) (string, error) {
	tmpDir, err := os.MkdirTemp("", "tartarus-export-verify-*")
	if err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	defer os.RemoveAll(tmpDir)

	cxxCompilers := []string{"g++", "clang++", "clang++-20"}
	header, headerStd := hppFile, "c++17"
	if hppFile == "" {
		header, headerStd = headerFile, own.std
	}
	var logBuf bytes.Buffer
	for i, f := range files {
		candidates := []string{"gcc", "clang", "clang-20"}
		if strings.Contains(f.std, "++") {
			candidates = cxxCompilers
		}
		compiler, err := compilerFor(f.std, candidates...)
		if err != nil {
			return "", err
		}
		args := []string{"-std=" + f.std, "-Wall", "-Wextra", "-Werror", "-O2", ExportFpContractFlag, "-I" + outDir}
		if f.pedantic {
			args = append(args, "-pedantic-errors")
		}
		if concurrent {
			args = append(args, "-pthread")
		}
		args = append(args, "-c", filepath.Join(outDir, f.name), "-o", filepath.Join(tmpDir, fmt.Sprintf("obj_%d.o", i)))
		if out, err := exec.Command(compiler, args...).CombinedOutput(); err != nil {
			return string(out), &ExportError{
				RuleID: "T-EXPORT-VERIFY",
				Err:    fmt.Errorf("%s standalone compile failed for %s (%v): %s", strings.ToUpper(f.std), f.name, err, strings.TrimSpace(string(out))),
			}
		}
		fmt.Fprintf(&logBuf, "%s OK: %s\n", strings.ToUpper(f.std), f.name)
	}

	cxx, err := compilerFor(headerStd, cxxCompilers...)
	if err != nil {
		// CP 9.13h: a C export is good without a C++ compiler, but it must not
		// say that its C++ header was compiled.
		fmt.Fprintf(&logBuf, "%s %s: %v\n", cxxNotChecked, header, err)
		return strings.TrimSpace(logBuf.String()), nil
	}
	probeCpp := filepath.Join(tmpDir, "probe.cpp")
	if err := os.WriteFile(probeCpp, []byte(fmt.Sprintf("#include %q\nint main(void) { return 0; }\n", header)), 0o644); err != nil {
		return "", &ExportError{RuleID: "T-EXPORT-IO", Err: err}
	}
	if out, err := exec.Command(cxx, "-std="+headerStd, "-Wall", "-Wextra", "-Werror", "-I"+outDir, "-fsyntax-only", probeCpp).CombinedOutput(); err != nil {
		return string(out), &ExportError{
			RuleID: "T-EXPORT-VERIFY",
			Err:    fmt.Errorf("%s header check failed for %s (%v): %s", strings.ToUpper(headerStd), header, err, strings.TrimSpace(string(out))),
		}
	}
	fmt.Fprintf(&logBuf, "%s OK: %s\n", strings.ToUpper(headerStd), header)
	return strings.TrimSpace(logBuf.String()), nil
}

// cxxNotChecked starts the line of the log about a C++ header nobody compiled.
const cxxNotChecked = "not checked as C++:"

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
