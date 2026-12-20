package gates

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// ErrCompdbInvalid marks every failure to read, parse or interpret a
// compile_commands.json compilation database.
var ErrCompdbInvalid = errors.New("invalid compile_commands.json")

// CompdbEntry is one record of a Clang-style compilation database.
type CompdbEntry struct {
	Directory string   `json:"directory"`
	File      string   `json:"file"`
	Command   string   `json:"command,omitempty"`
	Arguments []string `json:"arguments,omitempty"`
	Output    string   `json:"output,omitempty"`
}

// ProposedSlice is one tartarus.json slice the compdb triage suggests creating.
type ProposedSlice struct {
	Name           string   `json:"name"`
	Directory      string   `json:"directory"`
	Language       string   `json:"language"`
	Compliance     string   `json:"compliance"`
	Dialect        string   `json:"dialect"`
	Triage         string   `json:"triage"`
	Sources        []string `json:"sources"`
	IncludeDirs    []string `json:"include_dirs,omitempty"`
	Defines        []string `json:"defines,omitempty"`
	Undefines      []string `json:"undefines,omitempty"`
	ForcedIncludes []string `json:"forced_includes,omitempty"`
	Notes          []string `json:"notes,omitempty"`
}

// CompdbOptions drives RunTriageCompdb.
type CompdbOptions struct {
	CompdbPath string
	RootDir    string
	Write      bool
}

// ---------------------------------------------------------------------------
// Parsing
// ---------------------------------------------------------------------------

// ParseCompdb decodes and validates a compile_commands.json payload.
func ParseCompdb(data []byte) ([]CompdbEntry, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, fmt.Errorf("%w: empty file", ErrCompdbInvalid)
	}
	trimmed := strings.TrimSpace(string(data))
	if !strings.HasPrefix(trimmed, "[") {
		return nil, fmt.Errorf("%w: top-level value is not a JSON array", ErrCompdbInvalid)
	}
	var entries []CompdbEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCompdbInvalid, err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: compilation database lists no entries", ErrCompdbInvalid)
	}
	for i, e := range entries {
		if strings.TrimSpace(e.Directory) == "" {
			return nil, fmt.Errorf("%w: entry %d has empty directory", ErrCompdbInvalid, i)
		}
		if strings.TrimSpace(e.File) == "" {
			return nil, fmt.Errorf("%w: entry %d has empty file", ErrCompdbInvalid, i)
		}
		if len(e.Arguments) == 0 && strings.TrimSpace(e.Command) == "" {
			return nil, fmt.Errorf("%w: entry %d has neither arguments nor a command", ErrCompdbInvalid, i)
		}
	}
	return entries, nil
}

// ---------------------------------------------------------------------------
// POSIX shell tokenizer (no execution)
// ---------------------------------------------------------------------------

// splitShellCommand tokenizes a compile command the way a POSIX shell would,
// honouring single quotes, double quotes and backslash escapes. It never
// executes anything.
func splitShellCommand(cmd string) ([]string, error) {
	var (
		args []string
		cur  strings.Builder
		has  bool
		i    int
		n    = len(cmd)
	)
	for i < n {
		c := cmd[i]
		switch c {
		case ' ', '\t', '\n', '\r':
			if has {
				args = append(args, cur.String())
				cur.Reset()
				has = false
			}
			i++
		case '\'':
			has = true
			i++
			closed := false
			for i < n {
				if cmd[i] == '\'' {
					closed = true
					i++
					break
				}
				cur.WriteByte(cmd[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("%w: unclosed single quote in command", ErrCompdbInvalid)
			}
		case '"':
			has = true
			i++
			closed := false
			for i < n {
				ch := cmd[i]
				if ch == '"' {
					closed = true
					i++
					break
				}
				if ch == '\\' && i+1 < n {
					next := cmd[i+1]
					switch next {
					case '"', '\\', '$', '`':
						cur.WriteByte(next)
						i += 2
						continue
					}
				}
				cur.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("%w: unclosed double quote in command", ErrCompdbInvalid)
			}
		case '\\':
			has = true
			if i+1 >= n {
				return nil, fmt.Errorf("%w: trailing backslash in command", ErrCompdbInvalid)
			}
			cur.WriteByte(cmd[i+1])
			i += 2
		default:
			has = true
			cur.WriteByte(c)
			i++
		}
	}
	if has {
		args = append(args, cur.String())
	}
	return args, nil
}

func compdbEntryArgs(e CompdbEntry) ([]string, error) {
	if len(e.Arguments) > 0 {
		return e.Arguments, nil
	}
	return splitShellCommand(e.Command)
}

// ---------------------------------------------------------------------------
// Flag extraction
// ---------------------------------------------------------------------------

var compdbWrapperCommands = map[string]bool{
	"ccache": true, "sccache": true, "distcc": true, "xcrun": true,
	"time": true, "nice": true, "env": true,
}

// wrapperTwoArgFlags are wrapper-specific options that consume one following argument.
var compdbWrapperTwoArg = map[string]map[string]bool{
	"xcrun": {"-sdk": true, "--sdk": true, "-toolchain": true, "--toolchain": true},
	"nice":  {"-n": true, "--adjustment": true},
	"env":   {"-u": true, "--unset": true, "-C": true, "--chdir": true},
	"time":  {"-f": true, "--format": true, "-o": true, "--output": true},
}

var compdbSkipTwoArg = map[string]bool{
	"-o": true, "-MF": true, "-MT": true, "-MQ": true, "-x": true,
	"-isysroot": true, "-arch": true, "-target": true, "--target": true,
	"-B": true, "-idirafter": true, "-iprefix": true, "-iwithprefix": true,
	"-iwithprefixbefore": true, "-imacros": true, "-param": true, "--param": true,
	"-Xclang": true, "-Xlinker": true, "-Xpreprocessor": true, "-Xassembler": true,
	"-u": true, "-e": true, "-T": true, "-z": true, "-rpath": true,
	"-install_name": true, "-framework": true, "-F": true, "-L": true, "-l": true,
	"-wrapper": true, "--sysroot": true, "-specs": true, "-aux-info": true,
	"-dumpbase": true, "-dumpdir": true,
}

// compdbFlags is the raw flag set extracted from one translation unit.
type compdbFlags struct {
	Std            string
	StdFlag        string // exact flag token observed (e.g. "-std=c23", "-ansi")
	ExplicitStd    bool
	IncludeDirs    []string
	Defines        []string
	Undefines      []string
	ForcedIncludes []string
}

func appendUnique(dst []string, seen map[string]bool, v string) []string {
	if seen[v] {
		return dst
	}
	seen[v] = true
	return append(dst, v)
}

func extractCompdbFlags(args []string, lang string) compdbFlags {
	var f compdbFlags
	incSeen := map[string]bool{}
	defSeen := map[string]bool{}
	undefSeen := map[string]bool{}
	incForcedSeen := map[string]bool{}

	i := 0
	// Skip leading wrapper commands (with wrapper options) and env assignments.
	for i < len(args) {
		a := args[i]
		base := filepath.Base(a)
		if compdbWrapperCommands[base] {
			i++
			wFlags := compdbWrapperTwoArg[base]
			for i < len(args) {
				opt := args[i]
				if opt == "--" {
					i++
					break
				}
				if wFlags[opt] {
					if i+1 < len(args) {
						i += 2
					} else {
						i++
					}
					continue
				}
				if strings.HasPrefix(opt, "-") {
					i++
					continue
				}
				if base == "env" {
					if eq := strings.IndexByte(opt, '='); eq > 0 && isShellIdent(opt[:eq]) {
						i++
						continue
					}
				}
				break
			}
			continue
		}
		if eq := strings.IndexByte(a, '='); eq > 0 && !strings.HasPrefix(a, "-") && isShellIdent(a[:eq]) {
			i++
			continue
		}
		break
	}
	// Skip the compiler binary itself.
	if i < len(args) {
		i++
	}

	for i < len(args) {
		a := args[i]

		// -std=<v> / --std=<v>
		if strings.HasPrefix(a, "-std=") || strings.HasPrefix(a, "--std=") {
			v := a[strings.IndexByte(a, '=')+1:]
			f.Std = strings.ToLower(v)
			f.StdFlag = "-std=" + f.Std
			f.ExplicitStd = true
			i++
			continue
		}
		if a == "-std" || a == "--std" {
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				f.Std = strings.ToLower(args[i+1])
				f.StdFlag = "-std=" + f.Std
				f.ExplicitStd = true
				i += 2
				continue
			}
			i++
			continue
		}
		if a == "-ansi" {
			if lang == "c++" {
				f.Std = "c++98"
			} else {
				f.Std = "c89"
			}
			f.StdFlag = "-ansi"
			f.ExplicitStd = true
			i++
			continue
		}

		// -include (attached or next)
		if matched, val, adv := matchPrefixedArg(args, i, "-include"); matched {
			if val != "" {
				f.ForcedIncludes = appendUnique(f.ForcedIncludes, incForcedSeen, val)
			}
			i += adv
			continue
		}

		// -isystem / -iquote / -I (attached or next)
		if matched, val, adv := matchPrefixedArg(args, i, "-isystem"); matched {
			if val != "" {
				f.IncludeDirs = appendUnique(f.IncludeDirs, incSeen, val)
			}
			i += adv
			continue
		}
		if matched, val, adv := matchPrefixedArg(args, i, "-iquote"); matched {
			if val != "" {
				f.IncludeDirs = appendUnique(f.IncludeDirs, incSeen, val)
			}
			i += adv
			continue
		}
		if matched, val, adv := matchPrefixedArg(args, i, "-I"); matched {
			if val != "" {
				f.IncludeDirs = appendUnique(f.IncludeDirs, incSeen, val)
			}
			i += adv
			continue
		}

		// -Xpreprocessor -D... / -U... (preprocessor pass-through flags)
		if a == "-Xpreprocessor" && i+1 < len(args) {
			next := args[i+1]
			if next == "-D" && i+3 < len(args) && args[i+2] == "-Xpreprocessor" && args[i+3] != "" {
				f.Defines = appendUnique(f.Defines, defSeen, args[i+3])
				i += 4
				continue
			}
			if next == "-U" && i+3 < len(args) && args[i+2] == "-Xpreprocessor" && args[i+3] != "" {
				f.Undefines = appendUnique(f.Undefines, undefSeen, args[i+3])
				i += 4
				continue
			}
			if strings.HasPrefix(next, "-D") && len(next) > 2 {
				f.Defines = appendUnique(f.Defines, defSeen, next[2:])
				i += 2
				continue
			}
			if strings.HasPrefix(next, "-U") && len(next) > 2 {
				f.Undefines = appendUnique(f.Undefines, undefSeen, next[2:])
				i += 2
				continue
			}
			i += 2
			continue
		}

		// -Wp,-D... / -Wp,-U... (preprocessor pass-through flags)
		if strings.HasPrefix(a, "-Wp,") {
			parts := strings.Split(a[4:], ",")
			for j := 0; j < len(parts); j++ {
				p := parts[j]
				if p == "-D" && j+1 < len(parts) && parts[j+1] != "" {
					f.Defines = appendUnique(f.Defines, defSeen, parts[j+1])
					j++
					continue
				}
				if p == "-U" && j+1 < len(parts) && parts[j+1] != "" {
					f.Undefines = appendUnique(f.Undefines, undefSeen, parts[j+1])
					j++
					continue
				}
				if strings.HasPrefix(p, "-D") && len(p) > 2 {
					f.Defines = appendUnique(f.Defines, defSeen, p[2:])
				} else if strings.HasPrefix(p, "-U") && len(p) > 2 {
					f.Undefines = appendUnique(f.Undefines, undefSeen, p[2:])
				}
			}
			i++
			continue
		}

		// -D (attached or next)
		if matched, val, adv := matchPrefixedArg(args, i, "-D"); matched {
			if val != "" {
				f.Defines = appendUnique(f.Defines, defSeen, val)
			}
			i += adv
			continue
		}

		// -U (attached or next)
		if matched, val, adv := matchPrefixedArg(args, i, "-U"); matched {
			if val != "" {
				f.Undefines = appendUnique(f.Undefines, undefSeen, val)
			}
			i += adv
			continue
		}

		// Two-arg flags with a separated argument.
		if compdbSkipTwoArg[a] {
			if i+1 < len(args) {
				i += 2
			} else {
				i++
			}
			continue
		}

		// Drop the noise flags and everything else we do not extract.
		i++
	}

	return f
}

// matchPrefixedArg matches a flag that may be attached (-I/path, -DFOO) or
// separated (-I /path, -D FOO). It returns the extracted value and how many
// argv positions were consumed. A separated flag followed by another flag
// starting with '-' is not consumed as a value.
func matchPrefixedArg(args []string, i int, prefix string) (matched bool, val string, adv int) {
	a := args[i]
	if a == prefix {
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			return true, args[i+1], 2
		}
		return true, "", 1
	}
	if strings.HasPrefix(a, prefix) {
		return true, a[len(prefix):], 1
	}
	return false, "", 0
}

func isShellIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (i > 0 && c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

// ---------------------------------------------------------------------------
// Dialect mapping
// ---------------------------------------------------------------------------

var cStdMap = map[string]struct{ Compliance, Dialect string }{
	"c89": {"c89_lp64", "c89"}, "c90": {"c89_lp64", "c89"},
	"iso9899:1990": {"c89_lp64", "c89"}, "iso9899:199409": {"c89_lp64", "c89"},
	"c99": {"c99_strict", "c99"}, "c9x": {"c99_strict", "c99"},
	"iso9899:1999": {"c99_strict", "c99"},
	"c11":          {"c11_strict", "c11"}, "c1x": {"c11_strict", "c11"},
	"iso9899:2011": {"c11_strict", "c11"},
	"c17":          {"c17_strict", "c17"}, "c18": {"c17_strict", "c17"},
	"iso9899:2017": {"c17_strict", "c17"}, "iso9899:2018": {"c17_strict", "c17"},
	"c23": {"c23_strict", "c23"}, "c2x": {"c23_strict", "c23"},
	"iso9899:2024": {"c23_strict", "c23"},
	"gnu89":        {"gnu99_linux", "gnu99"}, "gnu90": {"gnu99_linux", "gnu99"},
	"gnu99": {"gnu99_linux", "gnu99"}, "gnu9x": {"gnu99_linux", "gnu99"},
	"gnu11": {"gnu11_linux", "gnu11"}, "gnu1x": {"gnu11_linux", "gnu11"},
	"gnu17": {"gnu17_linux", "gnu17"}, "gnu18": {"gnu17_linux", "gnu17"},
	"gnu23": {"gnu17_linux", "gnu17"}, "gnu2x": {"gnu17_linux", "gnu17"},
}

var cxxStdMap = map[string]struct{ Compliance, Dialect string }{
	"c++17": {"cxx17_strict", "c++17"}, "c++1z": {"cxx17_strict", "c++17"},
	"c++20": {"cxx20_strict", "c++20"}, "c++2a": {"cxx20_strict", "c++20"},
	"c++23": {"cxx23_strict", "c++23"}, "c++2b": {"cxx23_strict", "c++23"},
	"gnu++17": {"gnu++17_linux", "gnu++17"}, "gnu++1z": {"gnu++17_linux", "gnu++17"},
	"gnu++20": {"gnu++20_linux", "gnu++20"}, "gnu++2a": {"gnu++20_linux", "gnu++20"},
	"gnu++23": {"gnu++23_linux", "gnu++23"}, "gnu++2b": {"gnu++23_linux", "gnu++23"},
}

var compdbStdOrder = []string{
	"c89_lp64", "c99_strict", "c11_strict", "c17_strict", "c23_strict",
	"gnu99_linux", "gnu11_linux", "gnu17_linux",
	"cxx17_strict", "cxx20_strict", "cxx23_strict",
	"gnu++17_linux", "gnu++20_linux", "gnu++23_linux",
}

func compdbStdRank(compliance string) int {
	for i, c := range compdbStdOrder {
		if c == compliance {
			return i
		}
	}
	return len(compdbStdOrder)
}

// mapDialect maps a raw -std value to (compliance, canonical dialect, note).
func mapDialect(std string, lang string, explicit bool) (compliance string, dialect string, note string) {
	if lang == "c++" {
		if explicit {
			if e, ok := cxxStdMap[std]; ok {
				return e.Compliance, e.Dialect, ""
			}
			switch std {
			case "c++26", "c++2c":
				return contract.ComplianceCxx23Strict, "c++23",
					fmt.Sprintf("-std=%s has no strict tier; clamped to c++23 (cxx23_strict)", std)
			case "gnu++26", "gnu++2c":
				return contract.ComplianceGnuxx23Linux, "gnu++23",
					fmt.Sprintf("-std=%s has no ranked tier; clamped to gnu++23 (gnu++23_linux)", std)
			}
			// Older c++98..c++14 / gnu++98..gnu++14 or unknown.
			seen := "-std=" + std
			return contract.ComplianceCxx17Strict, "c++17",
				fmt.Sprintf("%s is below the C++ extraction floor; upgrade flag to c++17 (cxx17_strict)", seen)
		}
		return contract.ComplianceCxx17Strict, "c++17",
			"no -std flag seen; defaulting to c++17 (cxx17_strict)"
	}

	// C
	if explicit {
		if e, ok := cStdMap[std]; ok {
			switch std {
			case "gnu89", "gnu90":
				return e.Compliance, e.Dialect,
					fmt.Sprintf("-std=%s is pre-gnu99; extracted slice targets gnu99 (gnu99_linux)", std)
			case "gnu23", "gnu2x":
				return e.Compliance, e.Dialect,
					fmt.Sprintf("-std=%s is not yet ranked; clamped to gnu17 (gnu17_linux)", std)
			}
			return e.Compliance, e.Dialect, ""
		}
		return contract.ComplianceC89LP64, "c89",
			fmt.Sprintf("unrecognized -std=%s; defaulting to c89 (c89_lp64)", std)
	}
	return contract.ComplianceC89LP64, "c89",
		"no -std flag seen; defaulting to c89 (c89_lp64)"
}

// ---------------------------------------------------------------------------
// Internal TU and grouping structures
// ---------------------------------------------------------------------------

type compdbTU struct {
	AbsDir          string
	AbsFile         string
	RelFile         string
	Language        string
	Flags           compdbFlags
	Compliance      string
	Dialect         string
	ExplicitStd     bool
	SliceCompliance string // filled after reconciliation parent picks group compliance
}

type compdbGroupKey struct {
	RelDir         string
	Language       string
	IncludeDirs    string
	Defines        string
	Undefines      string
	ForcedIncludes string
}

type compdbGroup struct {
	Key compdbGroupKey
	TUs []*compdbTU
	// Representative flags (union intersection is not needed: they are equal).
	IncludeDirs    []string
	Defines        []string
	Undefines      []string
	ForcedIncludes []string
	AbsDir         string
	RelDir         string
	Language       string
}

func canonicalList(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	cp := append([]string(nil), xs...)
	sort.Strings(cp)
	out := make([]string, 0, len(cp))
	var last string
	for _, v := range cp {
		if v == last && len(out) > 0 {
			continue
		}
		out = append(out, v)
		last = v
	}
	return strings.Join(out, "\x00")
}

func detectLanguage(file string) (string, bool) {
	base := filepath.Base(file)
	switch {
	case strings.HasSuffix(base, ".c"):
		return "c", true
	case strings.HasSuffix(base, ".cpp"), strings.HasSuffix(base, ".cc"),
		strings.HasSuffix(base, ".cxx"), strings.HasSuffix(base, ".c++"),
		strings.HasSuffix(base, ".C"):
		return "c++", true
	}
	return "", false
}

func commonDirOf(dirs []string) string {
	if len(dirs) == 0 {
		return ""
	}
	common := dirs[0]
	for _, d := range dirs[1:] {
		common = commonPath(common, d)
	}
	return common
}

func commonPath(a, b string) string {
	sep := string(filepath.Separator)
	as := strings.Split(a, sep)
	bs := strings.Split(b, sep)
	var out []string
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] != bs[i] {
			break
		}
		out = append(out, as[i])
	}
	if len(out) == 0 {
		return sep
	}
	return strings.Join(out, sep)
}

func toSlash(p string) string {
	return filepath.ToSlash(p)
}

func isUnder(root, p string) bool {
	root = filepath.Clean(root)
	p = filepath.Clean(p)
	if p == root {
		return true
	}
	return strings.HasPrefix(p, root+string(filepath.Separator))
}

// sanitizeSliceName lowercases and reduces a directory to [a-z0-9_-].
func sanitizeSliceName(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	prevUnderscore := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteByte(c)
			prevUnderscore = false
		case c == '_' || c == '-':
			if !prevUnderscore {
				b.WriteByte(c)
				prevUnderscore = c == '_'
			}
		default:
			if !prevUnderscore {
				b.WriteByte('_')
				prevUnderscore = true
			}
		}
	}
	out := strings.Trim(b.String(), "_-")
	if out == "" {
		out = "slice"
	}
	return out
}

// ---------------------------------------------------------------------------
// Reconciliation
// ---------------------------------------------------------------------------

func reconcileGroupCompliance(sliceAbsDir, sliceName, lang string, tus []*compdbTU) string {
	// Existing tartarus.json (or per-slice tartarus.<name>.json) wins when its
	// compliance is valid for this language.
	candidates := []string{contract.ManifestFilename}
	if sliceName != "" {
		candidates = append(candidates, fmt.Sprintf("tartarus.%s.json", sliceName))
	}
	for _, fn := range candidates {
		raw, err := os.ReadFile(filepath.Join(sliceAbsDir, fn))
		if err != nil {
			continue
		}
		var m contract.Manifest
		if json.Unmarshal(raw, &m) == nil && m.Triage != "foreign_quarantine" {
			eff := m.EffectiveCompliance()
			if eff != "" && contract.ValidCompliance(eff) {
				if (lang == "c++") == contract.IsCxxTier(eff) {
					return eff
				}
			}
		}
	}

	counts := map[string]int{}
	for _, tu := range tus {
		counts[tu.Compliance]++
	}
	type cand struct {
		compliance string
		count      int
		rank       int
		order      int
	}
	cands := make([]cand, 0, len(counts))
	for c, n := range counts {
		r, ok := contract.TierRank(c)
		if !ok {
			r = 99
		}
		cands = append(cands, cand{compliance: c, count: n, rank: r, order: compdbStdRank(c)})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].count != cands[j].count {
			return cands[i].count > cands[j].count
		}
		if cands[i].rank != cands[j].rank {
			return cands[i].rank < cands[j].rank
		}
		return cands[i].order < cands[j].order
	})
	return cands[0].compliance
}

// ---------------------------------------------------------------------------
// Compdb → slices
// ---------------------------------------------------------------------------

// buildSlices parses the compdb at opts and returns slices plus diagnostics.
func buildSlices(opts CompdbOptions) ([]ProposedSlice, []diag.Diagnostic, string, error) {
	data, err := os.ReadFile(opts.CompdbPath)
	if err != nil {
		return nil, nil, "", fmt.Errorf("%w: read %s: %v", ErrCompdbInvalid, opts.CompdbPath, err)
	}
	entries, err := ParseCompdb(data)
	if err != nil {
		return nil, nil, "", err
	}

	absCompdb, err := filepath.Abs(opts.CompdbPath)
	if err != nil {
		return nil, nil, "", fmt.Errorf("%w: %v", ErrCompdbInvalid, err)
	}
	compdbDir := filepath.Dir(absCompdb)

	var tus []*compdbTU
	for _, e := range entries {
		lang, ok := detectLanguage(e.File)
		if !ok {
			continue
		}
		absDir := e.Directory
		if !filepath.IsAbs(absDir) {
			absDir = filepath.Join(compdbDir, absDir)
		}
		absDir = filepath.Clean(absDir)
		absFile := e.File
		if !filepath.IsAbs(absFile) {
			absFile = filepath.Join(absDir, absFile)
		}
		absFile = filepath.Clean(absFile)

		args, err := compdbEntryArgs(e)
		if err != nil {
			return nil, nil, "", err
		}
		flags := extractCompdbFlags(args, lang)
		compliance, dialect, _ := mapDialect(flags.Std, lang, flags.ExplicitStd)
		tus = append(tus, &compdbTU{
			AbsDir:      absDir,
			AbsFile:     absFile,
			Language:    lang,
			Flags:       flags,
			Compliance:  compliance,
			Dialect:     dialect,
			ExplicitStd: flags.ExplicitStd,
		})
	}
	if len(tus) == 0 {
		return nil, nil, "", fmt.Errorf("%w: no C/C++ translation units found", ErrCompdbInvalid)
	}

	// Common dir across TU file dirs.
	fileDirs := make([]string, 0, len(tus))
	for _, tu := range tus {
		fileDirs = append(fileDirs, filepath.Dir(tu.AbsFile))
	}
	commonDir := commonDirOf(fileDirs)

	// Root selection.
	rootDir := ""
	if strings.TrimSpace(opts.RootDir) != "" {
		if abs, err := filepath.Abs(opts.RootDir); err == nil {
			allUnder := true
			for _, fd := range fileDirs {
				if !isUnder(abs, fd) {
					allUnder = false
					break
				}
			}
			if allUnder {
				rootDir = abs
			}
		}
	}
	if rootDir == "" {
		rootDir = commonDir
	}

	// Populate RelFile and resolve include dirs relative to each TU's abs dir,
	// relativizing against rootDir when inside it.
	for _, tu := range tus {
		if rel, err := filepath.Rel(rootDir, tu.AbsFile); err == nil {
			tu.RelFile = toSlash(rel)
		} else {
			tu.RelFile = toSlash(tu.AbsFile)
		}
		resolved := make([]string, 0, len(tu.Flags.IncludeDirs))
		seenInc := map[string]bool{}
		for _, inc := range tu.Flags.IncludeDirs {
			abs := inc
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(tu.AbsDir, inc)
			}
			abs = filepath.Clean(abs)
			out := toSlash(abs)
			if isUnder(rootDir, abs) {
				if rel, err := filepath.Rel(rootDir, abs); err == nil {
					out = toSlash(rel)
				}
			}
			resolved = appendUnique(resolved, seenInc, out)
		}
		tu.Flags.IncludeDirs = resolved
	}

	// Group.
	groups := map[compdbGroupKey]*compdbGroup{}
	var order []compdbGroupKey
	for _, tu := range tus {
		relDir := "."
		if fd := filepath.Dir(tu.AbsFile); fd != rootDir {
			if rel, err := filepath.Rel(rootDir, fd); err == nil {
				relDir = toSlash(rel)
			}
		}
		key := compdbGroupKey{
			RelDir:         relDir,
			Language:       tu.Language,
			IncludeDirs:    canonicalList(tu.Flags.IncludeDirs),
			Defines:        canonicalList(tu.Flags.Defines),
			Undefines:      canonicalList(tu.Flags.Undefines),
			ForcedIncludes: canonicalList(tu.Flags.ForcedIncludes),
		}
		g, ok := groups[key]
		if !ok {
			absDir := rootDir
			if relDir != "." {
				absDir = filepath.Join(rootDir, filepath.FromSlash(relDir))
			}
			g = &compdbGroup{
				Key:            key,
				AbsDir:         absDir,
				RelDir:         relDir,
				Language:       tu.Language,
				IncludeDirs:    append([]string(nil), tu.Flags.IncludeDirs...),
				Defines:        append([]string(nil), tu.Flags.Defines...),
				Undefines:      append([]string(nil), tu.Flags.Undefines...),
				ForcedIncludes: append([]string(nil), tu.Flags.ForcedIncludes...),
			}
			groups[key] = g
			order = append(order, key)
		}
		g.TUs = append(g.TUs, tu)
	}

	// Deterministic ordering.
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.RelDir != b.RelDir {
			return a.RelDir < b.RelDir
		}
		if a.Language != b.Language {
			return a.Language < b.Language
		}
		return groupFlagKey(a) < groupFlagKey(b)
	})

	// Name assignment: count RelDir and (RelDir, Language) collisions and ensure
	// globally unique slice names across the report.
	relDirCount := map[string]int{}
	relDirLangTotal := map[string]int{}
	for _, k := range order {
		relDirCount[k.RelDir]++
		relDirLangTotal[k.RelDir+"\x00"+k.Language]++
	}
	relDirLangSeen := map[string]int{}
	usedNames := map[string]bool{}

	var slices []ProposedSlice
	var diags []diag.Diagnostic

	for _, key := range order {
		g := groups[key]
		sort.Slice(g.TUs, func(i, j int) bool {
			return g.TUs[i].RelFile < g.TUs[j].RelFile
		})
		base := sanitizeSliceName(relDirFromName(key.RelDir, rootDir))
		dlKey := key.RelDir + "\x00" + key.Language
		relDirLangSeen[dlKey]++

		name := base
		if relDirCount[key.RelDir] > 1 {
			if relDirCount[key.RelDir] > relDirLangTotal[dlKey] {
				// Multiple languages in the same directory: split with _c / _cxx.
				if key.Language == "c" {
					name = base + "_c"
				} else {
					name = base + "_cxx"
				}
			}
			if relDirLangTotal[dlKey] > 1 && relDirLangSeen[dlKey] > 1 {
				name = fmt.Sprintf("%s_%d", name, relDirLangSeen[dlKey])
			}
		}
		if usedNames[name] {
			cand := name
			for n := 2; usedNames[cand]; n++ {
				cand = fmt.Sprintf("%s_%d", name, n)
			}
			name = cand
		}
		usedNames[name] = true

		// Slice compliance.
		sliceCompliance := reconcileGroupCompliance(g.AbsDir, name, g.Language, g.TUs)
		sliceStd, _ := contract.StdFlagForCompliance(sliceCompliance)
		sliceDialect := strings.TrimPrefix(sliceStd, "-std=")

		// Reconcile each TU.
		for _, tu := range g.TUs {
			tu.SliceCompliance = sliceCompliance
			if tu.ExplicitStd && tu.Dialect != sliceDialect {
				doc, _ := diag.LookupRule("T-L0-COMPDB-DIALECT")
				fc := doc.FaultClass
				if fc == "" {
					fc = diag.FaultContract
				}
				relFile := tu.RelFile
				if relFile == "" {
					relFile = toSlash(tu.AbsFile)
				}
				rawFlag := tu.Flags.StdFlag
				if rawFlag == "" {
					rawFlag = "-std=" + tu.Flags.Std
				}
				diags = append(diags, diag.Diagnostic{
					Gate:     "triage-compdb",
					Tool:     "tartarus-triage",
					RuleID:   "T-L0-COMPDB-DIALECT",
					Severity: "error",
					File:     relFile,
					Message: fmt.Sprintf("translation unit %s compiles with %s (%s) but slice %q targets %s (%s)",
						relFile, rawFlag, tu.Compliance, name, sliceCompliance, sliceStd),
					Hint:       doc.Hint,
					FaultClass: fc,
				})
			}
		}

		// CP 8.44 (Q39b): Tier 0 compile_commands.json imports reject feature-test
		// macros with T-L0-FEATURE-MACRO; Tiers 1-3 keep their flags.
		if isPortable(sliceCompliance) {
			doc, _ := diag.LookupRule(contract.FeatureMacroRuleID)
			fc := doc.FaultClass
			if fc == "" {
				fc = diag.FaultContract
			}
			relFile := opts.CompdbPath
			if len(g.TUs) > 0 {
				if g.TUs[0].RelFile != "" {
					relFile = g.TUs[0].RelFile
				} else if g.TUs[0].AbsFile != "" {
					relFile = toSlash(g.TUs[0].AbsFile)
				}
			}
			seenMacro := map[string]bool{}
			reportFeatureMacro := func(macro string) {
				if seenMacro[macro] {
					return
				}
				seenMacro[macro] = true
				diags = append(diags, diag.Diagnostic{
					Gate:     "triage-compdb",
					Tool:     "tartarus-triage",
					RuleID:   contract.FeatureMacroRuleID,
					Severity: "error",
					File:     relFile,
					Message: fmt.Sprintf("feature-test macro '%s' is forbidden in Tier 0 compile_commands.json import for slice %q: capabilities must come from the lane qualification probe (arch/<lane>/os_decls.json) and core/t_os",
						macro, name),
					Hint:       doc.Hint,
					FaultClass: fc,
				})
			}
			for _, d := range g.Defines {
				if macro, ok := contract.FeatureTestMacroFromDefine(d); ok {
					reportFeatureMacro(macro)
				}
			}
			for _, u := range g.Undefines {
				if contract.IsFeatureTestMacro(u) {
					reportFeatureMacro(u)
				}
			}
		}

		// Sources relative to slice dir, slash-normalized, sorted and deduped.
		srcSet := map[string]bool{}
		for _, tu := range g.TUs {
			rel, err := filepath.Rel(g.AbsDir, tu.AbsFile)
			if err != nil {
				rel = tu.AbsFile
			}
			srcSet[toSlash(rel)] = true
		}
		sources := make([]string, 0, len(srcSet))
		for s := range srcSet {
			sources = append(sources, s)
		}
		sort.Strings(sources)

		var notes []string
		noteSeen := map[string]bool{}
		if len(g.Undefines) > 0 {
			notes = appendUnique(notes, noteSeen, fmt.Sprintf("%d -U undefine(s) cannot be encoded in tartarus.json v2; pass them in the build harness", len(g.Undefines)))
		}
		if len(g.ForcedIncludes) > 0 {
			notes = appendUnique(notes, noteSeen, fmt.Sprintf("%d -include forced include(s) cannot be encoded in tartarus.json v2; wire them into the slice header", len(g.ForcedIncludes)))
		}
		for _, tu := range g.TUs {
			if _, _, n := mapDialect(tu.Flags.Std, g.Language, tu.ExplicitStd); n != "" {
				notes = appendUnique(notes, noteSeen, fmt.Sprintf("%s: %s", tu.RelFile, n))
			}
		}

		triage := "extract_core"

		slices = append(slices, ProposedSlice{
			Name:           name,
			Directory:      key.RelDir,
			Language:       key.Language,
			Compliance:     sliceCompliance,
			Dialect:        sliceDialect,
			Triage:         triage,
			Sources:        sources,
			IncludeDirs:    append([]string(nil), g.IncludeDirs...),
			Defines:        append([]string(nil), g.Defines...),
			Undefines:      append([]string(nil), g.Undefines...),
			ForcedIncludes: append([]string(nil), g.ForcedIncludes...),
			Notes:          notes,
		})
	}

	return slices, diags, rootDir, nil
}

func relDirFromName(relDir, rootDir string) string {
	if relDir == "." || relDir == "" {
		if rootDir != "" {
			b := filepath.Base(filepath.Clean(rootDir))
			if b != "" && b != "." && b != string(filepath.Separator) {
				return b
			}
		}
		return "slice"
	}
	return relDir
}

func groupFlagKey(k compdbGroupKey) string {
	return k.IncludeDirs + "|" + k.Defines + "|" + k.Undefines + "|" + k.ForcedIncludes
}

// ---------------------------------------------------------------------------
// Manifest writing
// ---------------------------------------------------------------------------

func isPortable(compliance string) bool {
	return compliance == contract.CompliancePortable || compliance == ""
}

func isValidDefine(def string) bool {
	name := def
	if eq := strings.IndexByte(def, '='); eq >= 0 {
		name = def[:eq]
		val := def[eq+1:]
		if strings.ContainsAny(val, " \t\r\n") {
			return false
		}
	}
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (i > 0 && c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	switch name[0] {
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return false
	}
	return true
}

func filterIncludeDirs(rootDir, sliceDir string, incs []string) (kept []string, dropped []string) {
	seen := map[string]bool{}
	for _, inc := range incs {
		raw := filepath.FromSlash(inc)
		abs := raw
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(rootDir, raw)
		}
		abs = filepath.Clean(abs)
		rel, err := filepath.Rel(sliceDir, abs)
		if err != nil {
			dropped = append(dropped, inc)
			continue
		}
		clean := filepath.Clean(rel)
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			dropped = append(dropped, inc)
			continue
		}
		info, err := os.Stat(filepath.Join(sliceDir, clean))
		if err != nil || !info.IsDir() {
			dropped = append(dropped, inc)
			continue
		}
		kept = appendUnique(kept, seen, toSlash(clean))
	}
	return kept, dropped
}

func filterDefines(defs []string, compliance string) (kept []string) {
	for _, d := range defs {
		name := d
		if eq := strings.IndexByte(d, '='); eq >= 0 {
			name = d[:eq]
		}
		if !isValidDefine(d) {
			continue
		}
		if isPortable(compliance) && contract.IsFeatureTestMacro(name) {
			continue
		}
		kept = append(kept, d)
	}
	return kept
}

func pickHeader(sliceDir, name, lang string) string {
	exts := []string{".h"}
	if lang == "c++" {
		exts = []string{".hpp", ".hh", ".h"}
	}
	entries, err := os.ReadDir(sliceDir)
	if err == nil {
		for _, want := range exts {
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				if strings.HasSuffix(e.Name(), want) {
					return toSlash(e.Name())
				}
			}
		}
	}
	if lang == "c++" {
		return name + ".hpp"
	}
	return name + ".h"
}

func pickTest(sliceDir, name, lang string) string {
	exts := []string{".c"}
	if lang == "c++" {
		exts = []string{".cpp", ".cc", ".cxx"}
	}
	entries, err := os.ReadDir(sliceDir)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasPrefix(e.Name(), "test_") {
				continue
			}
			for _, want := range exts {
				if strings.HasSuffix(e.Name(), want) {
					return toSlash(e.Name())
				}
			}
		}
	}
	if lang == "c++" {
		return "test_" + name + ".cpp"
	}
	return "test_" + name + ".c"
}

func buildManifest(s *ProposedSlice, rootDir, sliceDir, name string) contract.Manifest {
	lang := s.Language
	compliance := s.Compliance
	reason := ""
	if !isPortable(compliance) {
		reason = fmt.Sprintf("extracted from compile_commands.json dialect %s", s.Dialect)
	}

	incKept, incDropped := filterIncludeDirs(rootDir, sliceDir, s.IncludeDirs)
	if len(incDropped) > 0 {
		s.Notes = append(s.Notes, fmt.Sprintf("omitted out-of-slice include_dirs from draft manifest: %s", strings.Join(incDropped, ", ")))
	}
	defsKept := filterDefines(s.Defines, compliance)

	hdr := pickHeader(sliceDir, name, lang)
	if _, err := os.Stat(filepath.Join(sliceDir, filepath.FromSlash(hdr))); err != nil {
		s.Notes = append(s.Notes, fmt.Sprintf("draft manifest uses placeholder header %q (not yet present on disk)", hdr))
	}
	tst := pickTest(sliceDir, name, lang)
	if _, err := os.Stat(filepath.Join(sliceDir, filepath.FromSlash(tst))); err != nil {
		s.Notes = append(s.Notes, fmt.Sprintf("draft manifest uses placeholder test %q (not yet present on disk)", tst))
	}

	return contract.Manifest{
		SchemaVersion:      contract.ManifestSchemaV2,
		TartarusVersion:    version.Number,
		Name:               name,
		Mode:               "brownfield",
		Triage:             "extract_core",
		Purpose:            fmt.Sprintf("Draft slice extracted from compile_commands.json (%s)", s.Dialect),
		Env:                "hosted",
		Concurrency:        "pure",
		Memory:             contract.MemoryStatic,
		Compliance:         compliance,
		ComplianceReason:   reason,
		Kind:               "library",
		IncludeDirs:        incKept,
		Defines:            defsKept,
		Header:             hdr,
		Sources:            s.Sources,
		Tests:              []string{tst},
		UnverifiedBoundary: "Draft imported from compile_commands.json; document external dependencies and OS calls.",
		MaxRetries:         contract.DefaultMaxRetries,
		MaxAmendments:      contract.DefaultMaxAmendments,
	}
}

// ---------------------------------------------------------------------------
// Entry point
// ---------------------------------------------------------------------------

// RunTriageCompdb turns a compile_commands.json database into a triage report
// of proposed Tartarus slices, optionally writing tartarus.json drafts.
// Exit codes: 0 clean, 1 dialect mismatch or draft write findings, 2 unreadable/malformed.
func RunTriageCompdb(opts CompdbOptions) (TriageReport, int) {
	report := TriageReport{
		ReportSchema: diag.ReportSchemaVersion,
		Status:       diag.StatusFail,
		Phase:        diag.PhaseTriage,
		Files:        []TriageFileEntry{},
	}

	slices, diags, rootDir, err := buildSlices(opts)
	if err != nil {
		doc, _ := diag.LookupRule("T-L0-COMPDB")
		fc := doc.FaultClass
		if fc == "" {
			fc = diag.FaultContract
		}
		report.Root = opts.CompdbPath
		report.Status = diag.StatusFail
		report.Error = err.Error()
		report.Diagnostics = []diag.Diagnostic{{
			Gate:       "triage-compdb",
			Tool:       "tartarus-triage",
			RuleID:     "T-L0-COMPDB",
			Severity:   "error",
			File:       opts.CompdbPath,
			Message:    err.Error(),
			Hint:       doc.Hint,
			FaultClass: fc,
		}}
		diag.FingerprintAll(report.Diagnostics)
		return report, 2
	}

	report.Root = rootDir
	report.ProposedSlices = slices

	// Optionally write drafts.
	if opts.Write {
		written, writeDiags := writeSliceDrafts(slices, rootDir, opts)
		report.WrittenDrafts = written
		diags = append(diags, writeDiags...)
	}

	// Stamp diagnostics.
	diag.FingerprintAll(diags)
	report.Diagnostics = diags

	if len(diags) > 0 {
		report.Status = diag.StatusFail
		return report, 1
	}
	report.Status = diag.StatusPass
	return report, 0
}

func writeSliceDrafts(slices []ProposedSlice, rootDir string, opts CompdbOptions) ([]string, []diag.Diagnostic) {
	var written []string
	var diags []diag.Diagnostic

	doc, _ := diag.LookupRule("T-L0-COMPDB")
	fc := doc.FaultClass
	if fc == "" {
		fc = diag.FaultContract
	}
	addWriteErr := func(file, msg string) {
		diags = append(diags, diag.Diagnostic{
			Gate:       "triage-compdb",
			Tool:       "tartarus-triage",
			RuleID:     "T-L0-COMPDB",
			Severity:   "error",
			File:       file,
			Message:    msg,
			Hint:       doc.Hint,
			FaultClass: fc,
		})
	}

	// Count slices per directory.
	perDir := map[string]int{}
	for _, s := range slices {
		perDir[s.Directory]++
	}

	writeRoot := rootDir
	if opts.RootDir != "" {
		abs, err := filepath.Abs(opts.RootDir)
		if err != nil {
			addWriteErr(opts.RootDir, fmt.Sprintf("invalid root dir %s: %v", opts.RootDir, err))
			return nil, diags
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			addWriteErr(opts.RootDir, fmt.Sprintf("root dir %s is not an existing directory", opts.RootDir))
			return nil, diags
		}
		writeRoot = abs
	} else if info, err := os.Stat(writeRoot); err != nil || !info.IsDir() {
		addWriteErr(writeRoot, fmt.Sprintf("cannot write drafts: derived root %s does not exist on disk", toSlash(writeRoot)))
		return nil, diags
	}

	for i := range slices {
		s := &slices[i]
		sliceDir := writeRoot
		if s.Directory != "" && s.Directory != "." {
			sliceDir = filepath.Join(writeRoot, filepath.FromSlash(s.Directory))
		}
		sliceDir = filepath.Clean(sliceDir)
		if !isUnder(writeRoot, sliceDir) {
			msg := fmt.Sprintf("refused to write draft for slice %q: target directory %s escapes root %s", s.Name, toSlash(sliceDir), toSlash(writeRoot))
			s.Notes = append(s.Notes, msg)
			addWriteErr(s.Directory, msg)
			continue
		}
		if info, err := os.Stat(sliceDir); err != nil || !info.IsDir() {
			msg := fmt.Sprintf("skipped writing draft for slice %q: directory %s does not exist", s.Name, toSlash(sliceDir))
			s.Notes = append(s.Notes, msg)
			addWriteErr(s.Directory, msg)
			continue
		}

		filename := contract.ManifestFilename
		if perDir[s.Directory] > 1 {
			filename = fmt.Sprintf("tartarus.%s.json", s.Name)
		}
		target := filepath.Join(sliceDir, filename)
		if _, err := os.Stat(target); err == nil {
			s.Notes = append(s.Notes, fmt.Sprintf("skipped writing %s: file already exists", toSlash(target)))
			continue
		}

		m := buildManifest(s, writeRoot, sliceDir, s.Name)
		data, err := json.MarshalIndent(&m, "", "  ")
		if err != nil {
			msg := fmt.Sprintf("failed to encode draft %s: %v", toSlash(target), err)
			s.Notes = append(s.Notes, msg)
			addWriteErr(toSlash(target), msg)
			continue
		}
		data = append(data, '\n')
		if err := os.WriteFile(target, data, 0o644); err != nil {
			msg := fmt.Sprintf("failed to write %s: %v", toSlash(target), err)
			s.Notes = append(s.Notes, msg)
			addWriteErr(toSlash(target), msg)
			continue
		}
		written = append(written, toSlash(target))
	}

	sort.Strings(written)
	return written, diags
}
