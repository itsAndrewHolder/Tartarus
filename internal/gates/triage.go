package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const DefaultCScanBin = "/usr/local/bin/tartarus-cscan"

func cscanBinPath() string {
	if v := os.Getenv("TARTARUS_CSCAN_BIN"); v != "" {
		return v
	}
	return DefaultCScanBin
}

// Feature bitmasks matching core/t_cscan/t_cscan.h.
const (
	featLineComment       uint32 = 0x00000001
	featStdintStdbool     uint32 = 0x00000002
	featInlineRestrict    uint32 = 0x00000004
	featStaticAssertKW    uint32 = 0x00000008
	featC11ThreadsAtomics uint32 = 0x00000010
	featDesignatedInit    uint32 = 0x00000020
	featC23KW             uint32 = 0x00000040

	featGNUAttr       uint32 = 0x00000100
	featGNUBuiltin    uint32 = 0x00000200
	featGNUTypeof     uint32 = 0x00000400
	featGNUPragmaOnce uint32 = 0x00000800
	featGNUAsm        uint32 = 0x00001000

	featPOSIXHdr    uint32 = 0x00010000
	featWin32Hdr    uint32 = 0x00020000
	featIconvLocale uint32 = 0x00040000
	featPthreadHdr  uint32 = 0x00080000
	featSignalHdr   uint32 = 0x00100000

	featCppHdr     uint32 = 0x01000000
	featCppKW      uint32 = 0x02000000
	featCppScopeOp uint32 = 0x04000000
)

type cscanRawResult struct {
	Tier            uint32 `json:"tier"`
	TierName        string `json:"tier_name"`
	Triage          string `json:"triage"`
	FeatureFlags    uint32 `json:"feature_flags"`
	LogicalLines    uint32 `json:"logical_lines"`
	CommentLines    uint32 `json:"comment_lines"`
	MaxBraceDepth   uint32 `json:"max_brace_depth"`
	StdC89Includes  uint32 `json:"std_c89_includes"`
	ForeignIncludes uint32 `json:"foreign_includes"`
	HasExternC      bool   `json:"has_extern_c"`
	HasForeignDep   bool   `json:"has_foreign_dep"`
}

// TriageFileEntry reports the classification and C99-C23 rewrite checklist for one source/header file.
// Tier is the scanner's class (0-4), which knows only C; TierName follows the
// proposed route, so a cxx17_strict file says "C++" (CP 9.13d).
type TriageFileEntry struct {
	Path                     string   `json:"path"`
	Tier                     uint32   `json:"tier"`
	TierName                 string   `json:"tier_name"`
	Triage                   string   `json:"triage"`
	Compliance               string   `json:"compliance,omitempty"`
	LogicalLines             uint32   `json:"logical_lines"`
	CommentLines             uint32   `json:"comment_lines"`
	FeatureFlags             uint32   `json:"feature_flags"`
	HasForeignDep            bool     `json:"has_foreign_dep"`
	HasExternC               bool     `json:"has_extern_c"`
	RewriteChecklist         []string `json:"rewrite_checklist,omitempty"`
	SuggestedUnverifiedBound string   `json:"suggested_unverified_boundary,omitempty"`
	MigrationOrder           int      `json:"migration_order"`
}

// TriageSummary counts the files by proposed route. The counts add up to
// TotalFiles.
type TriageSummary struct {
	TotalFiles int `json:"total_files"`
	Tier0Core  int `json:"tier_0_core"`
	Tier1AMod  int `json:"tier_1a_modern_c"`
	Tier1BGNU  int `json:"tier_1b_gnu_ext"`
	Tier1CMix  int `json:"tier_1c_mixed_io"`
	CxxStrict  int `json:"cxx_strict"`
	Tier2Quar  int `json:"tier_2_quarantine"`
}

// add counts one file where its route puts it (CP 9.13d): the scanner's class
// alone called every C++ file quarantine.
func (s *TriageSummary) add(e *TriageFileEntry) {
	s.TotalFiles++
	switch {
	case e.Compliance == contract.ComplianceCxx17Strict:
		s.CxxStrict++
	case e.Triage == "foreign_quarantine":
		s.Tier2Quar++
	case e.Tier == 0:
		s.Tier0Core++
	case e.Tier == 1:
		s.Tier1AMod++
	case e.Tier == 2:
		s.Tier1BGNU++
	case e.Tier == 3:
		s.Tier1CMix++
	default: // a class with no route of its own is never counted as ours
		s.Tier2Quar++
	}
}

// TriageReport is the structured brownfield triage plan emitted by `tartarus triage`.
type TriageReport struct {
	ReportSchema   int               `json:"report_schema"`
	Status         string            `json:"status"`
	Phase          string            `json:"phase"`
	Root           string            `json:"root"`
	Summary        TriageSummary     `json:"summary"`
	Files          []TriageFileEntry `json:"files"`
	ProposedSlices []ProposedSlice   `json:"proposed_slices,omitempty"`
	WrittenDrafts  []string          `json:"written_drafts,omitempty"`
	Diagnostics    []diag.Diagnostic `json:"diagnostics,omitempty"`
	Error          string            `json:"error,omitempty"`
}

// FormatHuman renders a concise migration table and C99-C23 rewrite checklist.
func (r *TriageReport) FormatHuman() string {
	var b strings.Builder
	cxx := ""
	if r.Summary.CxxStrict > 0 {
		cxx = fmt.Sprintf(" C++=%d", r.Summary.CxxStrict)
	}
	fmt.Fprintf(&b, "Tartarus [triage] status=%s files=%d (Tier0=%d Tier1A=%d Tier1B=%d Tier1C=%d Tier2=%d%s)\n",
		strings.ToUpper(r.Status), r.Summary.TotalFiles,
		r.Summary.Tier0Core, r.Summary.Tier1AMod, r.Summary.Tier1BGNU, r.Summary.Tier1CMix, r.Summary.Tier2Quar, cxx)
	if r.Error != "" {
		fmt.Fprintf(&b, "  error: %s\n", r.Error)
		for _, d := range r.Diagnostics {
			loc := d.File
			if loc == "" {
				loc = r.Root
			}
			fmt.Fprintf(&b, "  [%s] %s: %s\n", d.RuleID, loc, d.Message)
		}
		return b.String()
	}
	for _, f := range r.Files {
		route := f.Triage
		if f.Compliance != "" {
			route = f.Compliance
		}
		fmt.Fprintf(&b, "  #%02d [%-7s -> %-18s] (%3d LOC) %s\n",
			f.MigrationOrder, f.TierName, route, f.LogicalLines, f.Path)
		if f.SuggestedUnverifiedBound != "" {
			fmt.Fprintf(&b, "       boundary: %s\n", f.SuggestedUnverifiedBound)
		}
		for _, item := range f.RewriteChecklist {
			fmt.Fprintf(&b, "       - %s\n", item)
		}
	}
	if len(r.ProposedSlices) > 0 {
		fmt.Fprintf(&b, "Proposed slices (%d):\n", len(r.ProposedSlices))
		for _, ps := range r.ProposedSlices {
			fmt.Fprintf(&b, "  [%s] dir=%s lang=%s compliance=%s dialect=%s triage=%s sources=%d\n",
				ps.Name, ps.Directory, ps.Language, ps.Compliance, ps.Dialect, ps.Triage, len(ps.Sources))
			if len(ps.IncludeDirs) > 0 {
				fmt.Fprintf(&b, "    include_dirs: %s\n", strings.Join(ps.IncludeDirs, ", "))
			}
			if len(ps.Defines) > 0 {
				fmt.Fprintf(&b, "    defines: %s\n", strings.Join(ps.Defines, ", "))
			}
			if len(ps.Undefines) > 0 {
				fmt.Fprintf(&b, "    undefines: %s\n", strings.Join(ps.Undefines, ", "))
			}
			if len(ps.ForcedIncludes) > 0 {
				fmt.Fprintf(&b, "    forced_includes: %s\n", strings.Join(ps.ForcedIncludes, ", "))
			}
			for _, note := range ps.Notes {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if len(r.WrittenDrafts) > 0 {
		fmt.Fprintf(&b, "Written drafts (%d):\n", len(r.WrittenDrafts))
		for _, p := range r.WrittenDrafts {
			fmt.Fprintf(&b, "  - %s\n", p)
		}
	}
	if len(r.Diagnostics) > 0 {
		fmt.Fprintf(&b, "Findings (%d):\n", len(r.Diagnostics))
		for _, d := range r.Diagnostics {
			loc := d.File
			if loc == "" {
				loc = r.Root
			}
			fmt.Fprintf(&b, "  [%s] (%s) %s: %s\n", d.RuleID, d.Severity, loc, d.Message)
		}
	}
	b.WriteString("Note: C++ slices get full Tartarus QC (cxx17_strict, cxx20_strict, cxx23_strict). Tier 0 portable C89 is the gold path offered, never forced; moving C++ behind extern \"C\" is a recommendation for mixed projects, not a requirement.\n")
	b.WriteString("Collapse the pieces, not the codebase: keep your C++ where it is; move hot or critical kernels into Tier 0 C89 slices, which link into every C++ standard from C++98 to C++26 through the generated .hpp (measured 2026-12-05) — see tartarus migrate --extract.\n")
	return b.String()
}

func isScannableCFile(name string) bool {
	lower := strings.ToLower(name)
	for _, ext := range []string{".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func shouldSkipTriageDir(name string) bool {
	if name == "." {
		return false
	}
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, ".tartarus") {
		return true
	}
	switch name {
	case "bin", "build", "node_modules", "vendor", "out", "dist":
		return true
	default:
		return false
	}
}

// BuildRewriteChecklist translates t_cscan feature bitmasks into concrete C99-C23/GNU actions.
func BuildRewriteChecklist(flags uint32, tier uint32) ([]string, string) {
	var items []string
	if flags&featLineComment != 0 {
		items = append(items, "Convert // line comments to strict C89 /* ... */ comments.")
	}
	if flags&featStdintStdbool != 0 {
		items = append(items, "Replace <stdint.h>/<stdbool.h>/_Bool with pure-<limits.h> t_u8..t_i32 and t_bool from tartarus.h.")
	}
	if flags&featInlineRestrict != 0 {
		items = append(items, "Remove C99 inline/restrict/complex keywords; split into clean static C89 helpers.")
	}
	if flags&featStaticAssertKW != 0 {
		items = append(items, "Move compile-time assertions to manifest static_checks.")
	}
	if flags&featC11ThreadsAtomics != 0 {
		items = append(items, "Migrate C11 <threads.h>/<stdatomic.h>/thread_local to tartarus_sync.h t_mutex_t with JPL Rules 6-9.")
	}
	if flags&featDesignatedInit != 0 {
		items = append(items, "Replace C99 designated initializers (.field = v) with {0} + explicit ordered initialization.")
	}
	if flags&featC23KW != 0 {
		items = append(items, "Rewrite C11/C23 keywords (constexpr/nullptr/_Alignas/_Generic) to strict C89 equivalents.")
	}
	if flags&featGNUAttr != 0 {
		items = append(items, "Remove GNU __attribute__/__extension__ annotations.")
	}
	if flags&featGNUBuiltin != 0 {
		items = append(items, "Replace GNU __builtin_* intrinsics with portable C89 helpers.")
	}
	if flags&featGNUTypeof != 0 {
		items = append(items, "Replace GNU typeof/__typeof__ with explicit typedefs.")
	}
	if flags&featGNUPragmaOnce != 0 {
		items = append(items, "Replace #pragma once with standard #ifndef / #define / #endif polyglot include guards.")
	}
	if flags&featGNUAsm != 0 {
		items = append(items, "Quarantine inline assembly (__asm__) inside a thin architecture shell.")
	}
	if flags&featPOSIXHdr != 0 {
		items = append(items, "Extract pure computation out of POSIX syscall wrappers; quarantine OS I/O.")
	}
	if flags&featWin32Hdr != 0 {
		items = append(items, "Isolate Win32 API calls inside a thin foreign_quarantine shell.")
	}
	if flags&featIconvLocale != 0 {
		items = append(items, "Quarantine <iconv.h>/<locale.h> transcoding or locale hooks behind explicit C89 boundary.")
	}
	if flags&featPthreadHdr != 0 {
		items = append(items, "Route locking through tartarus_sync.h or quarantine OS thread creation.")
	}
	if flags&featSignalHdr != 0 {
		items = append(items, "Remove <signal.h> or isolate OS signal setup in foreign_quarantine.")
	}
	if flags&(featCppHdr|featCppKW|featCppScopeOp) != 0 {
		items = append(items, "Propose cxx17_strict slice: C++ slices get full Tartarus QC; C++20/C++23 are available as cxx20_strict/cxx23_strict (foreign_quarantine stays available as a deliberate, named exception, not the default).")
	}

	var boundary string
	switch {
	case flags&featIconvLocale != 0:
		boundary = "OS locale/iconv tables and host charset conversion outside verified C89 core"
	case flags&featPOSIXHdr != 0 || flags&featWin32Hdr != 0 || flags&featSignalHdr != 0 || flags&featPthreadHdr != 0:
		boundary = "Host OS system calls, handles, and errno translations at process boundary"
	case flags&(featCppHdr|featCppKW|featCppScopeOp) != 0:
		boundary = "C++ slice verified as cxx17_strict (moving C++ behind extern \"C\" is a recommendation for mixed projects, not a requirement; foreign_quarantine is opt-in)"
	case tier == 4:
		boundary = "Foreign runtime objects across extern \"C\" thin-shell adapter"
	case tier == 0:
		boundary = "Caller-supplied validated input buffers"
	default:
		boundary = "Legacy dialect assumptions audited via L0 characterization oracle before C89 migration"
	}
	return items, boundary
}

// featCpp is every sign of C++ the scanner reports.
const featCpp = featCppHdr | featCppKW | featCppScopeOp

// triageFlags adds to the scanner's flags what the name of a file says: a .cpp
// file is C++ even when it uses only what C has too, and a .c file with a "::"
// is C, because a C++ tier takes no .c source.
func triageFlags(path string, flags uint32) uint32 {
	switch lower := strings.ToLower(path); {
	case isCppPath(lower) || strings.HasSuffix(lower, ".hpp") || strings.HasSuffix(lower, ".hh") || strings.HasSuffix(lower, ".hxx"):
		return flags | featCppKW
	case isCSource(path):
		return flags &^ featCpp
	}
	return flags
}

// triageRoute turns the scanner's label into the manifest fields triage
// proposes, and the scanner's tier name into the one of that route. The scanner
// knows only C, so it calls a file with C++ syntax foreign_quarantine and one
// without it whatever its C is; C++ gets a cxx17_strict slice of its own (CP
// 4.6d, U3) unless it needs an operating system's headers, which quarantines it.
func triageRoute(flags uint32, label, tierName string) (triage, compliance, name string) {
	const osHeaders = featPOSIXHdr | featWin32Hdr | featIconvLocale | featPthreadHdr | featSignalHdr
	switch {
	case flags&featCpp == 0:
		return label, "", tierName
	case flags&osHeaders != 0:
		return "foreign_quarantine", "", "Tier 2"
	default:
		return "tartarus_core", contract.ComplianceCxx17Strict, "C++"
	}
}

// RunTriage walks rootDir and classifies every C/C++/header file using /usr/local/bin/tartarus-cscan.
func RunTriage(ctx context.Context, rootDir string) TriageReport {
	rep := TriageReport{
		ReportSchema: diag.ReportSchemaVersion,
		Status:       diag.StatusPass,
		Phase:        diag.PhaseTriage,
		Root:         rootDir,
		Files:        make([]TriageFileEntry, 0),
	}

	var paths []string
	walkErr := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if shouldSkipTriageDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".tartarus") {
			return nil
		}
		if isScannableCFile(name) {
			rel, rerr := filepath.Rel(rootDir, path)
			if rerr != nil {
				return rerr
			}
			paths = append(paths, rel)
		}
		return nil
	})
	if walkErr != nil {
		rep.Status = diag.StatusFail
		rep.Error = walkErr.Error()
		return rep
	}
	sort.Strings(paths)

	useCore := os.Getenv("TARTARUS_CSCAN_BIN") == "" && hasCoreBin()
	cscan := cscanBinPath()
	coreBin := coreBinPath()
	entries := make([]TriageFileEntry, len(paths))
	errs := make([]string, len(paths))

	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, rel := range paths {
		wg.Add(1)
		go func(idx int, relPath string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			fullPath := filepath.Join(rootDir, relPath)
			var res cmdResult
			if useCore {
				res = runCmd(ctx, 10*time.Second, nil, rootDir, coreBin, "cscan", fullPath)
			} else {
				res = runCmd(ctx, 10*time.Second, nil, rootDir, cscan, fullPath)
			}
			if res.ExitCode != 0 {
				errs[idx] = fmt.Sprintf("%s: cscan failed (%s)", relPath, strings.TrimSpace(res.Stderr))
				return
			}
			var raw cscanRawResult
			if uerr := json.Unmarshal([]byte(strings.TrimSpace(res.Stdout)), &raw); uerr != nil {
				errs[idx] = fmt.Sprintf("%s: parse cscan json: %v", relPath, uerr)
				return
			}
			flags := triageFlags(relPath, raw.FeatureFlags)
			checklist, boundary := BuildRewriteChecklist(flags, raw.Tier)
			route, compliance, tierName := triageRoute(flags, raw.Triage, raw.TierName)
			entries[idx] = TriageFileEntry{
				Path:                     filepath.ToSlash(relPath),
				Tier:                     raw.Tier,
				TierName:                 tierName,
				Triage:                   route,
				Compliance:               compliance,
				LogicalLines:             raw.LogicalLines,
				CommentLines:             raw.CommentLines,
				FeatureFlags:             raw.FeatureFlags,
				HasForeignDep:            raw.HasForeignDep,
				HasExternC:               raw.HasExternC,
				RewriteChecklist:         checklist,
				SuggestedUnverifiedBound: boundary,
			}
		}(i, rel)
	}
	wg.Wait()

	for _, e := range errs {
		if e != "" {
			rep.Status = diag.StatusFail
			rep.Error = e
			return rep
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Tier != entries[j].Tier {
			return entries[i].Tier < entries[j].Tier
		}
		if entries[i].LogicalLines != entries[j].LogicalLines {
			return entries[i].LogicalLines < entries[j].LogicalLines
		}
		return entries[i].Path < entries[j].Path
	})

	for i := range entries {
		entries[i].MigrationOrder = i + 1
		rep.Summary.add(&entries[i])
	}
	rep.Files = entries
	return rep
}
