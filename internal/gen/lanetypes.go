package gen

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// LaneTypesKind is the generator kind behind `tartarus gen lanetypes` (CP 5.12).
const LaneTypesKind = "lanetypes"

// LaneTypesManifest is the repo-level record of every generated lane header,
// committed as include/generated.json.
const LaneTypesManifest = "include/generated.json"

// LaneTypesHostFile is the host lane's copy, the one every build that names no
// lane include directory sees.
const LaneTypesHostFile = "include/tartarus_types.h"

// LaneTypesFile returns the repo-relative path of lane's generated header.
func LaneTypesFile(lane string) string {
	return "include/lanes/" + lane + "/tartarus_types.h"
}

// LaneSysHostFile is the host lane's copy of the system-call word header
// (CP 8.13).
const LaneSysHostFile = "include/tartarus_sys.h"

// LaneSysFile returns the repo-relative path of lane's generated
// tartarus_sys.h (CP 8.13).
func LaneSysFile(lane string) string {
	return "include/lanes/" + lane + "/tartarus_sys.h"
}

// LaneThreadHostFile is the host lane's copy of the lane thread-stack header
// (CP 9.12).
const LaneThreadHostFile = "include/tartarus_thread.h"

// LaneThreadFile returns the repo-relative path of lane's generated
// tartarus_thread.h (CP 9.12).
func LaneThreadFile(lane string) string {
	return "include/lanes/" + lane + "/tartarus_thread.h"
}

// laneIntWidths gives the C89 integer types of each data model (Dir 1.1):
// the 16-bit and 32-bit exact-width types and the width in bytes of long,
// which backs the mutex storage words.
type laneIntWidths struct {
	u16, i16, u32, i32 string
	longBytes          int
}

var dataModelTypes = map[string]laneIntWidths{
	lanes.DataModelI16LP32: {"unsigned short", "signed short", "unsigned long", "signed long", 4},
	lanes.DataModelILP32:   {"unsigned short", "signed short", "unsigned int", "signed int", 4},
	lanes.DataModelLP64:    {"unsigned short", "signed short", "unsigned int", "signed int", 8},
	lanes.DataModelLLP64:   {"unsigned short", "signed short", "unsigned int", "signed int", 4},
}

// LaneTypesBody returns the text between the include guard lines of lane's
// tartarus_types.h: plain typedefs chosen from the lane's data model and the
// t_mutex_t of its sync backend. No limits.h probe chooses a type; the
// array-bound checks only re-prove the widths on the lane's own compiler.
func LaneTypesBody(l lanes.Lane) (string, error) {
	w, ok := dataModelTypes[l.DataModel]
	if !ok {
		return "", fmt.Errorf("%w: lane %s has unknown data model %q", ErrUsage, l.Name, l.DataModel)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `
/*
 * Tartarus exact-width C89 types for lane %s (%s, %s-endian).
 * Generated from the lane registry (CP 5.12): the data model picks each
 * typedef, and the sync backend (%s) picks the t_mutex_t layout.
 */

#include <limits.h>

/* Exact 8-bit unsigned and signed integer types. */
typedef unsigned char t_u8;
typedef signed char t_i8;

/* Exact 16-bit unsigned and signed integer types. */
typedef %s t_u16;
typedef %s t_i16;

/* Exact 32-bit unsigned and signed integer types. */
typedef %s t_u32;
typedef %s t_i32;

/* Fixed-point values (CP 6.12): t_q15 is value / 2^15, t_q31 value / 2^31.
 * Their functions are declared in tartarus.h and defined in core/t_fixed. */
typedef t_i16 t_q15;
typedef t_i32 t_q31;

/* Portable C89 boolean type (use T_FALSE and T_TRUE). */
typedef int t_bool;

enum { T_FALSE = 0, T_TRUE = 1 };

/* Compile-time width verification using pure C89 constant array bounds. */
extern int t_sa_char_bit_8[(CHAR_BIT == 8) ? 1 : -1];
extern int t_sa_u8_size_1[(sizeof(t_u8) == 1U) ? 1 : -1];
extern int t_sa_i8_size_1[(sizeof(t_i8) == 1U) ? 1 : -1];
extern int t_sa_u16_size_2[(sizeof(t_u16) == 2U) ? 1 : -1];
extern int t_sa_i16_size_2[(sizeof(t_i16) == 2U) ? 1 : -1];
extern int t_sa_u32_size_4[(sizeof(t_u32) == 4U) ? 1 : -1];
extern int t_sa_i32_size_4[(sizeof(t_i32) == 4U) ? 1 : -1];

/*
 * Byte-string views (CP 7.9, Q30): len bytes starting at ptr, not
 * NUL-terminated and not owned. A view is valid when ptr is not NULL or len
 * is 0. core/t_str reads t_bytes_t; t_bytes_mut_t is the writable form.
 */
typedef struct {
    const t_u8 *ptr;
    t_u32 len;
} t_bytes_t;

typedef struct {
    t_u8 *ptr;
    t_u32 len;
} t_bytes_mut_t;
`, l.Name, l.DataModel, l.Endian, l.SyncBackend, w.u16, w.i16, w.u32, w.i32)

	// CP 8.13 (Dir 4.6): a data model whose long is 64 bits names its native
	// 64-bit unsigned type in its lane header, for t_u64's native backend and
	// Tier 1 code through tartarus_u64opt.h. A portable slice that names it
	// fails to build on every other lane. The host copy (include/) leaves it
	// out: -m32 builds fall back to that copy (LaneTypesHostHeader).
	if w.longBytes == 8 {
		b.WriteString(u64nBlock)
	}

	switch l.SyncBackend {
	case lanes.SyncPthreads:
		if l.MutexSize <= 0 || l.MutexAlign <= 0 {
			return "", fmt.Errorf("%w: lane %s: pthreads backend without a measured mutex size and alignment", ErrUsage, l.Name)
		}
		if l.MutexAlign != w.longBytes || l.MutexSize%w.longBytes != 0 {
			return "", fmt.Errorf("%w: lane %s: pthread_mutex_t (size %d, align %d) cannot be stored in %d-byte long words",
				ErrUsage, l.Name, l.MutexSize, l.MutexAlign, w.longBytes)
		}
		fmt.Fprintf(&b, `
/*
 * Mutex storage with the size (%d) and alignment (%d) of this lane's native
 * pthread_mutex_t. Only the pthreads sync backend views it as that type.
 */
typedef struct {
    unsigned long storage[%d];
} t_mutex_t;
`, l.MutexSize, l.MutexAlign, l.MutexSize/w.longBytes)
	case lanes.SyncSingle:
		b.WriteString(`
/* Single-thread mutex: a checked lock flag (tartarus_sync_single.c). */
typedef struct {
    int initialized;
    int locked;
} t_mutex_t;
`)
	default:
		return "", fmt.Errorf("%w: lane %s has unknown sync backend %q", ErrUsage, l.Name, l.SyncBackend)
	}
	// The pthread adapter passes this field directly to pthread_create.
	// Lanes whose pthread_t is not unsigned long (e.g. musl's opaque pointer)
	// declare ThreadNativeType in the lane registry.
	threadType := l.ThreadNativeType
	if threadType == "" {
		threadType = "unsigned long"
	}
	if strings.HasSuffix(threadType, "*") {
		fmt.Fprintf(&b, "\ntypedef %st_thread_native_t;\n", threadType)
	} else {
		fmt.Fprintf(&b, "\ntypedef %s t_thread_native_t;\n", threadType)
	}
	// Zero is a conservative fallback for an unregistered target.
	id := 0
	for i, name := range lanes.Names() {
		if name == l.Name {
			id = i + 1
		}
	}
	fmt.Fprintf(&b, "\nenum { T_PAGING_LANE = %d };\n", id)
	return b.String(), nil
}

// u64nBlock is the native 64-bit unsigned type of an LP64 lane header.
const u64nBlock = `
/* Native 64-bit unsigned type of this LP64 lane (t_u64 native backend, Tier 1). */
typedef unsigned long t_u64n;

extern int t_sa_u64n_size_8[(sizeof(t_u64n) == 8U) ? 1 : -1];
`

// LaneTypesHostHeader is the host fallback copy include/tartarus_types.h:
// the host lane's header without t_u64n, so builds that fall back to it for
// another data model (-m32 harnesses) stay valid. Lane builds put
// include/lanes/<lane> first and get the lane's own header.
func LaneTypesHostHeader(l lanes.Lane) (string, error) {
	text, err := LaneTypesHeader(l)
	if err != nil {
		return "", err
	}
	return strings.Replace(text, u64nBlock, "", 1), nil
}

// LaneTypesHeader returns the whole generated tartarus_types.h for lane.
func LaneTypesHeader(l lanes.Lane) (string, error) {
	body, err := LaneTypesBody(l)
	if err != nil {
		return "", err
	}
	return BannerPrefix + LaneTypesKind + " (lane " + l.Name + "); do not edit. */\n" +
		"#ifndef TARTARUS_TYPES_H\n#define TARTARUS_TYPES_H\n" + body +
		"\n#endif /* TARTARUS_TYPES_H */\n", nil
}

// LaneSysBody returns the text between the include guard lines of lane's
// tartarus_sys.h (CP 8.13, Dir 4.6): the signed and unsigned system-call
// words, the width of a long in the lane's data model (the kernel's result
// register on every Linux CPU). Only the OS seam of core/t_os includes it;
// every other declaration uses the exact-width types of tartarus_types.h.
func LaneSysBody(l lanes.Lane) (string, error) {
	w, ok := dataModelTypes[l.DataModel]
	if !ok {
		return "", fmt.Errorf("%w: lane %s has unknown data model %q", ErrUsage, l.Name, l.DataModel)
	}
	bits := 8 * w.longBytes
	// The C int: 16 bits only in the 16-bit DOS data model.
	intBytes := 4
	if l.DataModel == lanes.DataModelI16LP32 {
		intBytes = 2
	}
	return fmt.Sprintf(`
/*
 * Tartarus boundary words for lane %s (%s), generated from the lane
 * registry (CP 8.13). Each has a fixed width on this lane, checked below,
 * but not the same width on every lane, so only the OS seam (core/t_os) and
 * the lane runtimes include this header; every other declaration uses the
 * exact-width types of tartarus_types.h (Dir 4.6).
 */

/* System-call words (%d bits on this lane, a long in this data model). */
typedef signed long t_isys;
typedef unsigned long t_usys;

/* Runtime ABI words (%d bits on this lane, the C int): the argument type of
 * the assembly runtime entry points (tartarus_rt_asm.h). */
typedef signed int t_irt;
typedef unsigned int t_urt;

/* Compile-time width verification using pure C89 constant array bounds. */
extern int t_sa_isys_size_%d[(sizeof(t_isys) == %dU) ? 1 : -1];
extern int t_sa_usys_size_%d[(sizeof(t_usys) == %dU) ? 1 : -1];
extern int t_sa_irt_size_%d[(sizeof(t_irt) == %dU) ? 1 : -1];
extern int t_sa_urt_size_%d[(sizeof(t_urt) == %dU) ? 1 : -1];
`, l.Name, l.DataModel, bits, 8*intBytes, w.longBytes, w.longBytes, w.longBytes, w.longBytes,
		intBytes, intBytes, intBytes, intBytes), nil
}

// LaneSysHeader returns the whole generated tartarus_sys.h for lane.
func LaneSysHeader(l lanes.Lane) (string, error) {
	body, err := LaneSysBody(l)
	if err != nil {
		return "", err
	}
	return BannerPrefix + LaneTypesKind + " (lane " + l.Name + "); do not edit. */\n" +
		"#ifndef TARTARUS_SYS_H\n#define TARTARUS_SYS_H\n\n#include \"tartarus_types.h\"\n" + body +
		"\n#endif /* TARTARUS_SYS_H */\n", nil
}

// LaneThreadBody returns the text between the include guard lines of lane's
// tartarus_thread.h (CP 9.12): the lane's minimum physical OS thread stack
// reservation (24576 B on SPARC POSIX per glibc PTHREAD_STACK_MIN, 16384 B
// elsewhere). Kept in its own header rather than tartarus_types.h or
// tartarus_sys.h so slices outside core/t_threads never see an extra enum.
func LaneThreadBody(l lanes.Lane) (string, error) {
	minStack := l.ThreadMinStack
	if l.OSBackend == lanes.OSPosix {
		if minStack < 16384 {
			return "", fmt.Errorf("%w: posix lane %s has thread_min_stack %d (< 16384)", ErrUsage, l.Name, minStack)
		}
	} else if minStack <= 0 {
		minStack = 16384
	}
	return fmt.Sprintf(`
/*
 * Thread-pool lane facts for lane %s, generated from the lane registry
 * (CP 9.12). Only thread-pool implementations include this header.
 */

/* Minimum physical OS thread stack reservation in bytes for this lane. */
enum { T_LANE_THREAD_MIN_STACK = %d };
`, l.Name, minStack), nil
}

// LaneThreadHeader returns the whole generated tartarus_thread.h for lane.
func LaneThreadHeader(l lanes.Lane) (string, error) {
	body, err := LaneThreadBody(l)
	if err != nil {
		return "", err
	}
	return BannerPrefix + LaneTypesKind + " (lane " + l.Name + "); do not edit. */\n" +
		"#ifndef TARTARUS_THREAD_H\n#define TARTARUS_THREAD_H\n" + body +
		"\n#endif /* TARTARUS_THREAD_H */\n", nil
}

// LaneTypesOutput is one generated file recorded in include/generated.json.
type LaneTypesOutput struct {
	Lane        string `json:"lane"`
	File        string `json:"file"`
	SyncBackend string `json:"sync_backend"`
	SHA256      string `json:"sha256"`
}

// LaneTypesRecord is the schema of include/generated.json.
type LaneTypesRecord struct {
	SchemaVersion int               `json:"schema_version"`
	Tool          string            `json:"tool"`
	Command       string            `json:"command"`
	HostLane      string            `json:"host_lane"`
	Outputs       []LaneTypesOutput `json:"outputs"`
}

// renderLaneTypes returns every generated file (repo-relative path -> bytes),
// include/generated.json included, in a stable order.
func renderLaneTypes() ([]RenderedFile, error) {
	var files []RenderedFile
	rec := LaneTypesRecord{
		SchemaVersion: 1,
		Tool:          ToolName,
		Command:       "tartarus gen " + LaneTypesKind,
		HostLane:      lanes.HostLane,
	}
	add := func(l lanes.Lane, rel string, render func(lanes.Lane) (string, error)) error {
		text, err := render(l)
		if err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(text))
		files = append(files, RenderedFile{RelPath: rel, Content: text})
		rec.Outputs = append(rec.Outputs, LaneTypesOutput{
			Lane: l.Name, File: rel, SyncBackend: l.SyncBackend, SHA256: hex.EncodeToString(sum[:]),
		})
		return nil
	}
	for _, l := range lanes.All() {
		if err := add(l, LaneTypesFile(l.Name), LaneTypesHeader); err != nil {
			return nil, err
		}
		if err := add(l, LaneSysFile(l.Name), LaneSysHeader); err != nil {
			return nil, err
		}
		if err := add(l, LaneThreadFile(l.Name), LaneThreadHeader); err != nil {
			return nil, err
		}
	}
	// CP 8.21: the kernel ABI header of every kernel lane, and the analysis
	// lane's copy that scripts/lint-runtimes.sh parses the init with.
	for _, l := range KernelABILanes() {
		name := l.Name
		if err := add(l, KernelABIFile(name), func(lanes.Lane) (string, error) { return KernelABIHeader(name, name) }); err != nil {
			return nil, err
		}
	}
	if al, ok := lanes.Get(lanes.LaneAnalysis); ok {
		if err := add(al, KernelABIFile(al.Name), func(lanes.Lane) (string, error) {
			return KernelABIHeader(al.Name, KernelABIAnalysisLane)
		}); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("analysis lane %s missing from the registry", lanes.LaneAnalysis)
	}
	host, ok := lanes.Get(lanes.HostLane)
	if !ok {
		return nil, fmt.Errorf("host lane %s missing from the registry", lanes.HostLane)
	}
	if err := add(host, LaneTypesHostFile, LaneTypesHostHeader); err != nil {
		return nil, err
	}
	if err := add(host, LaneSysHostFile, LaneSysHeader); err != nil {
		return nil, err
	}
	if err := add(host, LaneThreadHostFile, LaneThreadHeader); err != nil {
		return nil, err
	}
	js, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, err
	}
	files = append(files, RenderedFile{RelPath: "core/t_page/t_page_lane.c", Content: PagingTable()})
	files = append(files, RenderedFile{RelPath: LaneTypesManifest, Content: string(js) + "\n"})
	return files, nil
}

// LaneTypesResult reports what `tartarus gen lanetypes` wrote.
type LaneTypesResult struct {
	Status string   `json:"status"`
	Files  []string `json:"files"`
}

// GenerateLaneTypes writes every lane's tartarus_types.h, the host copy and
// include/generated.json under repoRoot. A file that exists without the
// generator banner is a hand-written file: it is replaced only with force.
func GenerateLaneTypes(repoRoot string, force bool) (*LaneTypesResult, error) {
	files, err := renderLaneTypes()
	if err != nil {
		return nil, err
	}
	res := &LaneTypesResult{Status: "pass"}
	for _, f := range files {
		abs := filepath.Join(repoRoot, filepath.FromSlash(f.RelPath))
		if old, rerr := os.ReadFile(abs); rerr == nil && !force && string(old) != f.Content &&
			strings.HasSuffix(f.RelPath, ".h") && !bytes.HasPrefix(old, []byte(BannerPrefix)) {
			return nil, fmt.Errorf("%w: %s (rerun with --force to replace it)", ErrHandEdited, f.RelPath)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, err
		}
		if err := writeFileAtomic(abs, []byte(f.Content), 0o644); err != nil {
			return nil, err
		}
		res.Files = append(res.Files, f.RelPath)
	}
	return res, nil
}

// CheckLaneTypes regenerates every lane header and include/generated.json in
// memory and byte-diffs them against the committed files under repoRoot.
func CheckLaneTypes(repoRoot string) (*CheckResult, error) {
	files, err := renderLaneTypes()
	if err != nil {
		return nil, err
	}
	res := &CheckResult{Status: "pass", Slice: LaneTypesManifest, CheckedEntries: 1}
	for _, f := range files {
		res.CheckedFiles++
		committed, rerr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(f.RelPath)))
		if rerr != nil {
			res.Diffs = append(res.Diffs, FileDiff{File: f.RelPath, Reason: "missing"})
			continue
		}
		if string(committed) != f.Content {
			line, c, r := firstDiffLine(committed, []byte(f.Content))
			res.Diffs = append(res.Diffs, FileDiff{File: f.RelPath, Line: line, Reason: "differs", Committed: c, Regenerated: r})
		}
	}
	// A lane directory the registry no longer has is stale output.
	entries, _ := os.ReadDir(filepath.Join(repoRoot, "include", "lanes"))
	for _, e := range entries {
		if _, ok := lanes.Get(e.Name()); !ok {
			res.Diffs = append(res.Diffs, FileDiff{File: "include/lanes/" + e.Name(), Reason: "stale lane directory"})
		}
	}
	if len(res.Diffs) > 0 {
		res.Status = "fail"
	}
	return res, nil
}

// FindRepoRoot walks up from dir to the Tartarus checkout: the first directory
// that holds both go.mod and include/tartarus.h.
func FindRepoRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if fileExists(filepath.Join(abs, "go.mod")) && fileExists(filepath.Join(abs, "include", "tartarus.h")) {
			return abs, nil
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", fmt.Errorf("%w: no Tartarus checkout (go.mod + include/tartarus.h) above %s", ErrUsage, dir)
		}
		abs = parent
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// AllCheckResult is `tartarus gen check --all`: the repo-level lane headers
// plus every Tartarus-owned slice manifest.
type AllCheckResult struct {
	Status string         `json:"status"`
	Checks []*CheckResult `json:"checks"`
	Errors []string       `json:"errors,omitempty"`
}

// CheckAll runs CheckLaneTypes and CheckSlice on every tartarus.json under
// core/ and examples/ of the checkout at repoRoot.
func CheckAll(reg *Registry, repoRoot string) (*AllCheckResult, error) {
	out := &AllCheckResult{Status: "pass"}
	lt, err := CheckLaneTypes(repoRoot)
	if err != nil {
		return nil, err
	}
	out.Checks = append(out.Checks, lt)
	for _, root := range []string{"core", "examples"} {
		var dirs []string
		werr := filepath.WalkDir(filepath.Join(repoRoot, root), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && d.Name() == "tartarus.json" {
				dirs = append(dirs, filepath.Dir(p))
			}
			return nil
		})
		if werr != nil {
			return nil, werr
		}
		for _, dir := range dirs {
			res, cerr := CheckSlice(reg, dir)
			if cerr != nil {
				rel, _ := filepath.Rel(repoRoot, dir)
				out.Errors = append(out.Errors, rel+": "+cerr.Error())
				continue
			}
			out.Checks = append(out.Checks, res)
		}
	}
	for _, c := range out.Checks {
		if !c.Pass() {
			out.Status = "fail"
		}
	}
	if len(out.Errors) > 0 {
		out.Status = "fail"
	}
	return out, nil
}
