package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"

	"github.com/itsAndrewHolder/Tartarus/internal/sites"
	"github.com/itsAndrewHolder/Tartarus/internal/srcdigest"
)

// gateCacheVersion 3: CP 6.12a, L2-dos runs dos16 then dos32 and returns two traces.
// 4: CP 7.15a, the key gains the host binary, the sandbox size, the L5 jobs,
// the CPU island and the bench CPU, and only allow-listed skips are cached.
// 5: CP 7.19d, the runner leaves the image; the key gains its file digest.
// 6: CP 7.19e, the host binary and runner digests leave the key: each gate
// keys on the digest of its own code closure and the Go toolchain.
// 7: CP 9.13e, a narrowed invocation keys on the image files it can open.
// 8: CP 9.13h, a stored Layer 1 pass holds its account.
// 9: CP 9.13i, so does every other pass.
const gateCacheVersion = 9
const gateCacheEntryLimit = 4 << 20

// CacheInput identifies the effective tools and inputs for a verification run.
// Image is the immutable image ID, which pins the lane tools; Key replaces it by
// the content of the files the gate can open where Files is known (CP 9.13e). The
// code a gate runs is not here: Key adds the gate's own code digest
// (closure_gen.go, CP 7.19e, docs/gate-keys.md §3).
type CacheInput struct {
	Tree, Image, SDK, Compliance, Std, LintDialect string
	GCCDriver, ClangDriver                         string
	Flags                                          []string
	Dependencies                                   map[string]string
	Pedantic                                       bool
	// CP 7.15a: the resources the run had.
	SandboxCPUs   int
	SandboxMemory int64
	L5Jobs        int
	Island        string
	BenchCPU      int
	// CP 7.19g: L5 assert form / measurement overrides, omitted in default runs.
	L5AssertForm  string `json:",omitempty"`
	L5OnlyProgram string `json:",omitempty"`
	L5NoFallback  bool   `json:",omitempty"`
	// Files is the content of the image by part, nil when it is not known.
	Files *ImageFiles `json:"-"`
	// Plans is what each gate has to look at today (CP 9.13h). A stored result
	// whose account differs is not reused; the key needs no part of it.
	Plans map[string]gatePlan `json:"-"`
}

// gateCodeUsable reports whether the compiled gate code table describes the
// code this process runs. Mandatory: without it there is no key, so nothing
// is read or stored. A make build binary (runner pinned) was built with the
// table it holds; one run from the source tree (go run, go test) checks the
// table's source digest against the tree; a release binary outside the
// tree carries the table of the sources it was built from.
var gateCodeUsable = func() error {
	if len(gateCodeDigests) == 0 || gateCodeDigests[runnerCodeRoot] == "" {
		return fmt.Errorf("gate cache: no gate code table (run `make build`)")
	}
	if docker.RunnerPinned() {
		return nil
	}
	root, ok := docker.SourceModuleRoot()
	if !ok {
		return nil
	}
	d, err := srcdigest.Digest(root, closureEmbedPatterns, func(rel string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	})
	if err != nil {
		return fmt.Errorf("gate cache: %w", err)
	}
	if d != closureSourceDigest {
		return fmt.Errorf("gate cache: %s is older than the sources (run `make build`)", srcdigest.GeneratedGo)
	}
	return nil
}

// runnerCodeRoot keys every gate name the registry does not hold (verify,
// verify-fast, verify-only: the whole runner's report).
const runnerCodeRoot = "runner"

// gateCode is the code digest a gate's cache key carries: a registry
// invocation's own closure, else the whole runner's.
func gateCode(gate string) string {
	if d, ok := gateCodeDigests[gate]; ok && gate != runnerCodeRoot {
		return d
	}
	return gateCodeDigests[runnerCodeRoot]
}

func NewCacheInput(dir string, m *contract.Manifest, image string, flags []string, dependencies map[string]string) (CacheInput, error) {
	tree, err := CacheTreeDigest(dir)
	std, pedantic := contract.StdFlag(m)
	tier := m.EffectiveCompliance()
	in := CacheInput{
		Tree: tree, Image: image, Compliance: tier, Std: std, LintDialect: cacheLintDialect(m, std),
		GCCDriver: driverForCompliance("gcc", tier), ClangDriver: driverForCompliance("clang", tier),
		Flags: flags, Dependencies: dependencies, Pedantic: pedantic,
	}
	if err != nil {
		return in, err
	}
	if err := gateCodeUsable(); err != nil {
		return in, err
	}
	in.setResources(envcfg.SandboxResources(), envcfg.HostBudget())
	in.L5AssertForm = envcfg.L5AssertForm()
	in.L5OnlyProgram = envcfg.L5OnlyProgram()
	in.L5NoFallback = envcfg.L5NoFallback()
	return in, nil
}

// setResources fills the fields the machine and the sandbox size decide.
func (in *CacheInput) setResources(res envcfg.Sandbox, budget envcfg.Budget) {
	in.SandboxCPUs, in.SandboxMemory = res.CPUs, res.MemoryBytes
	in.L5Jobs = envcfg.L5Jobs(1<<20, res)
	in.Island, in.BenchCPU = budget.IslandList(), budget.BenchCPU
}

func cacheLintDialect(m *contract.Manifest, std string) string {
	if m.Triage == "foreign_quarantine" {
		return m.EffectiveForeignDialect()
	}
	return std
}

// Key encodes fields unambiguously and keeps filesystem locations and raw
// flag values out of the on-disk cache index.
// Code is the gate's own code digest and Go the toolchain that built the
// host and the runner (make build builds both with one go).
//
// A narrowed invocation (invocationReads) keys on the files it can open in the
// image; every other name, and every name while the files are not known, keys on
// the image's ID.
//
//tartarus:closure host
func Key(slice CacheInput, gate string) string {
	if files := slice.Files.forGate(gate); files != "" {
		slice.Image = files
	}
	raw, _ := json.Marshal(struct {
		Version int
		Slice   CacheInput
		Gate    string
		Code    string
		Go      string
	}{gateCacheVersion, slice, gate, gateCode(gate), runtime.Version()})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// CacheTreeDigest covers all mounted inputs, including headers or data opened
// indirectly by a compiler or test. State tracks attempts, outside the gates.
func CacheTreeDigest(dir string) (string, error) {
	return cacheTreeDigest(dir, false)
}

// CacheSDKDigest pins the separately mounted SDK lane. xwin installs relative
// aliases for case-insensitive Windows headers. Their targets are covered by
// the same walk, so hash the alias spelling as well as the target contents.
func CacheSDKDigest(dir string) (string, error) {
	return cacheTreeDigest(dir, true)
}

func cacheTreeDigest(dir string, sdk bool) (string, error) {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	buffer := make([]byte, 128<<10)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if !sdk && (rel == contract.StateFilename || rel == sites.Filename) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if err := enc.Encode([]any{filepath.ToSlash(rel), info.Mode()}); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			// Only aliases staying within the mounted tree can reuse a
			// digest. The walk also hashes their target files.
			dest, err := filepath.Rel(root, filepath.Join(filepath.Dir(path), link))
			if err != nil || filepath.IsAbs(link) || strings.Contains(filepath.ToSlash(link), "../") || dest == ".." || strings.HasPrefix(dest, ".."+string(filepath.Separator)) ||
				(!sdk && (dest == contract.StateFilename || dest == sites.Filename)) {
				return fmt.Errorf("unsupported cache alias: %s", rel)
			}
			return enc.Encode(link)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported cache input: %s", rel)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		sum := sha256.New()
		_, err = io.CopyBuffer(sum, struct{ io.Reader }{f}, buffer)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		return enc.Encode(hex.EncodeToString(sum.Sum(nil)))
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

// GateCache stores results at the host sandbox boundary. The runner shares
// traces and size probes across gates, so a full run is replayed as one batch.
type GateCache struct{ Dir string }

func DefaultGateCache() GateCache {
	dir := os.Getenv("TARTARUS_CACHE_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return GateCache{}
		}
		dir = filepath.Join(home, ".cache", "tartarus")
	}
	return GateCache{Dir: filepath.Join(dir, "gates")}
}

type gateCacheRecord struct {
	Version int
	Key     string
	Digest  [32]byte
	Report  json.RawMessage
}

// timingGates are never cached: a timing verdict belongs to the moment it
// was measured (CP 7.15a).
var timingGates = map[string]bool{"L4-bench": true}

func cacheableGate(g diag.GateResult) bool {
	if timingGates[g.Name] {
		return false
	}
	return g.Status == diag.StatusPass || g.Status == diag.StatusSkipped && keyedSkip(g.Summary)
}

// keyedSkipReasons are the skip reasons that follow from keyed inputs alone
// (the manifest, the compliance tier, the image's toolchain and the lane
// selection). A skip whose reason can come from a tool's output, a timeout
// or how a run went (the CBMC front-end skip, "no lane produced a measurable
// artifact", "no Linux reference execution completed") is not here and runs
// again (CP 7.15a).
var keyedSkipReasons = func() map[string]bool {
	set := map[string]bool{
		"skipped (foreign_quarantine thin shell)":                    true,
		"skipped (concurrent hosted slice requires POSIX threads)":   true,
		"skipped (concurrent hosted slice without formal_harnesses)": true,
		"skipped (no test program selected on this lane)":            true,
		"x86_64-w64-mingw32-g++ not installed in image":              true,
		"schema_version 1 slice: no Stamp v2 to justify":             true,
		"no non-portable stamps: nothing to justify":                 true,
		gateNotForSliceReason:                                        true,
		sparc64FreestandingReason:                                    true,
		reasonMuslNoCxxDriver:                                        true,
		kernelNoOSReason:                                             true,
		spillMemorySkipReason(contract.MemoryNoAlloc):                true,
		spillMemorySkipReason(contract.MemoryStatic):                 true,
		spillNoContainerReason:                                       true,
	}
	tierReason := func(reason string) {
		set[reason] = true
		for _, comp := range contract.ComplianceNames {
			set["skipped for "+comp+": "+reason] = true
		}
	}
	tierReason("not applicable to this compliance tier")
	for _, row := range Matrix {
		for _, cell := range row {
			if cell.Mode == ModeSkip && strings.TrimSpace(cell.Reason) != "" {
				tierReason(strings.TrimSpace(cell.Reason))
			}
		}
	}
	return set
}()

// asmVariantSkip is asmSkip's reason: the slice has no variant for an arch.
// CP 9.13b: the hyphen of win-llp64 too; without it Layer 4 of every slice
// with assembly was never stored.
var asmVariantSkip = regexp.MustCompile(`^skipped \(no [a-z0-9_-]+ variant\)$`)

// keyedSkip reports whether every part of a skip summary is an allow-listed
// reason. Merged gates join their programs' or rows' lines ("<name>:
// <reason>") with "; ", so each part may carry one name prefix; a cached
// replay's " (cached)" suffix is ignored.
func keyedSkip(summary string) bool {
	summary = strings.TrimSuffix(strings.TrimSpace(summary), " (cached)")
	if summary == "" {
		return false
	}
	one := func(part string) bool {
		if keyedSkipReasons[part] || asmVariantSkip.MatchString(part) {
			return true
		}
		if _, rest, ok := strings.Cut(part, ": "); ok {
			return keyedSkipReasons[rest] || asmVariantSkip.MatchString(rest)
		}
		return false
	}
	// A reason may itself contain "; " (kernelNoOSReason), so try every
	// split: reach[p] says summary[:p] is "; "-joined keyed parts followed
	// by a separator (reach[0] is the start).
	reach := map[int]bool{0: true}
	for end := 0; end <= len(summary); end++ {
		if end != len(summary) && !strings.HasPrefix(summary[end:], "; ") {
			continue
		}
		for start := range reach {
			if start <= end && one(summary[start:end]) {
				if end == len(summary) {
					return true
				}
				reach[end+2] = true
				break
			}
		}
	}
	return false
}

func cacheableReport(r diag.Report) bool {
	if r.Status != diag.StatusPass || r.Phase != diag.PhaseVerify || len(r.Gates) == 0 || len(r.Diagnostics) != 0 {
		return false
	}
	for _, gate := range r.Gates {
		if !cacheableGate(gate) {
			return false
		}
	}
	return true
}

// HasCleanLayer1 reports whether the cache holds both halves of a clean Layer 1
// for the slice input (CP 8.21d: `tartarus amend` requires it, T-AMEND-L1-FIRST).
func (c GateCache) HasCleanLayer1(slice CacheInput) bool {
	_, _, tools := c.invocation(slice, verifyInvocationNames[cacheLayer1Tools])
	_, _, lint := c.invocation(slice, verifyInvocationNames[cacheLayer1])
	return tools && lint
}

// invocationKey is the key an invocation is stored under. Only a run that was
// confined to the files the narrowed key names may use that key; any other (a
// kernel without Landlock, files not known) is stored under the image's ID.
func invocationKey(in CacheInput, name string, v VerifyInvocation) string {
	if !v.Confined {
		in.Files = nil
	}
	return Key(in, name)
}

// invocation reads a clean stored invocation, under its narrowed key first and
// then under the image's ID, and returns the key it was found under.
func (c GateCache) invocation(in CacheInput, name string) (VerifyInvocation, string, bool) {
	for _, confined := range []bool{true, false} {
		if confined && in.Files.forGate(name) == "" {
			continue
		}
		var v VerifyInvocation
		key := invocationKey(in, name, VerifyInvocation{Confined: confined})
		if !c.read(key, &v) || !v.cacheable() || v.Confined != confined || !accountsHold(v.Gates, in.Plans) || !invocationIsWhole(name, v.Gates, in.Plans) {
			continue
		}
		if confined && lintAnswered[name] && (v.Lint == nil || v.Lint.Tool == "" || len(v.Lint.Answers) == 0) {
			continue // nothing says which answers it was built from
		}
		return v, key, true
	}
	return VerifyInvocation{}, "", false
}

func (c GateCache) read(key string, dest any) bool {
	if c.Dir == "" {
		return false
	}
	path := filepath.Join(c.Dir, key+".json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > gateCacheEntryLimit {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, gateCacheEntryLimit+1))
	var entry gateCacheRecord
	if err != nil || len(raw) > gateCacheEntryLimit || json.Unmarshal(raw, &entry) != nil ||
		entry.Version != gateCacheVersion || entry.Key != key || sha256.Sum256(entry.Report) != entry.Digest ||
		json.Unmarshal(entry.Report, dest) != nil {
		return false
	}
	// A hit refreshes the entry, so the age-based sweep (tidy.go) keeps
	// entries in use and evicts only those no run has read for a while.
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return true
}

func (c GateCache) Get(key string) (diag.Report, bool) {
	var report diag.Report
	if !c.read(key, &report) || !cacheableReport(report) {
		return diag.Report{}, false
	}
	for i := range report.Gates {
		markCached(&report.Gates[i])
	}
	return report, true
}

func markCached(g *diag.GateResult) {
	if g.Summary == "" {
		g.Summary = "cached"
	} else if !strings.HasSuffix(g.Summary, " (cached)") && g.Summary != "cached" {
		g.Summary += " (cached)"
	}
	// CP 7.19f: a note measured on the stored run says so on replay.
	for i, note := range g.Notes {
		if !strings.HasPrefix(note, cachedNotePrefix) {
			g.Notes[i] = cachedNotePrefix + note
		}
	}
}

// cachedNotePrefix marks a replayed note as measured on the cached run.
const cachedNotePrefix = "from the cached run: "

func (c GateCache) write(key string, value any) {
	if c.Dir == "" {
		return
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return
	}
	raw, err := json.Marshal(gateCacheRecord{Version: gateCacheVersion, Key: key, Digest: sha256.Sum256(payload), Report: payload})
	if err != nil || len(raw) > gateCacheEntryLimit || os.MkdirAll(c.Dir, 0o700) != nil {
		return
	}
	f, err := os.CreateTemp(c.Dir, ".gate-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(raw)
	closeErr := f.Close()
	if writeErr == nil && closeErr == nil {
		_ = os.Rename(f.Name(), filepath.Join(c.Dir, key+".json"))
	}
}

func (c GateCache) Put(key string, report diag.Report) {
	if cacheableReport(report) {
		c.write(key, report)
	}
}

// VerifyInvocation carries the outputs produced together by a verify layer.
// Traces and sizes are needed to recompute diff-exec and size-budget verdicts.
type VerifyInvocation struct {
	Interrupted bool
	// Deferred marks L5 under check --no-formal (CP 7.12a): never cached.
	Deferred  bool
	Gates     []diag.GateResult
	Diags     []diag.Diagnostic
	Traces    []TraceResult
	Sizes     []diag.LaneSize
	SizeDiags []diag.Diagnostic
	LockOrder *diag.LockOrderReport `json:"lock_order,omitempty"`
	Stack     *diag.StackReport     `json:"stack,omitempty"`
	// CP 9.13e: the run could open only the image files its narrowed key names.
	Confined bool `json:"confined,omitempty"`
	// Lint is what Layers 2 to 5 took from tartarus-lint, which is not in their
	// narrowed key.
	Lint *LintUse `json:"lint,omitempty"`
}

type VerifyInvocations map[string]VerifyInvocation

const (
	cacheCoreLock = iota
	cacheExecOracle
	cacheLayer1Tools
	cacheLayer1
	cacheLayer2
	cacheLayer3
	cacheLayer3Kernel
	cacheLayer3SPARC64
	cacheLayer4
	cacheLayer5
)

var verifyInvocationNames = [...]string{cacheCoreLock: "core-lock", cacheExecOracle: "exec-oracle", cacheLayer1Tools: "layer1-tools", cacheLayer1: "layer1", cacheLayer2: "layer2", cacheLayer3: "layer3", cacheLayer3Kernel: "layer3-kernel", cacheLayer3SPARC64: "layer3-sparc64", cacheLayer4: "layer4", cacheLayer5: "layer5"}

func (v VerifyInvocation) cacheable() bool {
	if v.Interrupted || v.Deferred || len(v.Diags) != 0 || len(v.SizeDiags) != 0 || len(v.Gates) == 0 {
		return false
	}
	for _, gate := range v.Gates {
		if !cacheableGate(gate) {
			return false
		}
	}
	return true
}

// VerifyCacheResponse is the private host/runner transport. The report
// remains at the top level so older runners can still return their report.
type VerifyCacheResponse struct {
	diag.Report
	Invocations VerifyInvocations `json:"cache_invocations,omitempty"`
	Uncacheable bool              `json:"cache_unusable,omitempty"`
	// CP 7.17a: the L5 proofs this run stored and the keys it reused.
	ProofRecords []ProofRecord `json:"proof_records,omitempty"`
	ProofHits    []string      `json:"proof_hits,omitempty"`
	// CP 8.21e: the program runs this run stored and reused, and the
	// sampled re-runs of reused results (exec and proof).
	ExecRecords []ExecRecord `json:"exec_records,omitempty"`
	ExecHits    []string     `json:"exec_hits,omitempty"`
	Audits      []CacheAudit `json:"cache_audits,omitempty"`
	// CP 9.13e: what each invocation this run did not replay took from
	// tartarus-lint, clean or not (auditGateCache).
	LintUses map[string]LintUse `json:"lint_uses,omitempty"`
}

// RunVerifyCached reuses clean results and checks inputs again before
// publishing, so an edit during a live verification normally prevents reuse.
func RunVerifyCached(ctx context.Context, c GateCache, input func() (CacheInput, error), gate string, run func(VerifyInvocations) (VerifyCacheResponse, error)) (diag.Report, error) {
	return RunVerifyCachedWith(ctx, c, input, gate, run, nil)
}

// RunVerifyCachedWith is RunVerifyCached with commit (CP 7.17a: the proof
// store), called under the same rule as the cache writes: no error, no
// cancellation, and the inputs read again give the same key.
//
//tartarus:closure host
func RunVerifyCachedWith(ctx context.Context, c GateCache, input func() (CacheInput, error), gate string, run func(VerifyInvocations) (VerifyCacheResponse, error), commit func(VerifyCacheResponse)) (diag.Report, error) {
	before, err := input()
	if err != nil || ctx.Err() != nil {
		response, err := run(nil)
		return response.Report, err
	}
	key := Key(before, gate)
	// CP 8.21e: the sampled audit runs a share of reused results again.
	audit := envcfg.CacheAuditPercent()
	var auditedReport *diag.Report
	if report, ok := c.Get(key); ok && reportHolds(report.Gates, before.Plans, before.Compliance) {
		if !auditSample(audit) {
			return report, nil
		}
		auditedReport = &report
	}
	inputs := make(VerifyInvocations)
	audited := map[string]auditedInvocation{}
	for _, name := range verifyInvocationNames {
		if invocation, stored, ok := c.invocation(before, name); ok {
			if auditSample(audit) {
				audited[name] = auditedInvocation{invocation, stored}
				continue
			}
			inputs[name] = invocation
		}
	}
	response, err := run(inputs)
	if err == nil && ctx.Err() == nil {
		response.Audits = append(response.Audits, auditGateCache(key, auditedReport, audited, response)...)
		for _, a := range response.Audits {
			if !a.Match && a.Kind == "gate" {
				_ = os.Remove(filepath.Join(c.Dir, a.Key+".json"))
			}
		}
		failOnAuditMismatch(&response)
		if err := c.recordAudits(response.Report.Slice, response.Audits); err != nil {
			return response.Report, err
		}
	}
	storeReport := !response.Uncacheable && cacheableReport(response.Report)
	proofs := commit != nil && (len(response.ProofRecords) > 0 || len(response.ProofHits) > 0 ||
		len(response.ExecRecords) > 0 || len(response.ExecHits) > 0 || len(response.Audits) > 0)
	if err == nil && ctx.Err() == nil && (storeReport || len(response.Invocations) > 0 || proofs) {
		if after, inputErr := input(); inputErr == nil && Key(after, gate) == key {
			if proofs {
				commit(response)
			}
			for _, name := range verifyInvocationNames {
				if invocation, ok := response.Invocations[name]; ok && invocation.cacheable() {
					c.write(invocationKey(before, name, invocation), invocation)
				}
			}
			if storeReport {
				c.Put(key, response.Report)
			}
		}
	}
	return response.Report, err
}

// auditedInvocation is a stored invocation the audit runs again, and its key.
type auditedInvocation struct {
	VerifyInvocation
	key string
}

// auditGateCache compares the audited gate-cache entries with the fresh run:
// a reused report by its gate statuses, an invocation by the statuses of its
// gates in the fresh run's cacheable invocation (a fresh run that is no
// longer clean is a mismatch). An audited invocation whose layer the fresh
// run did not run at all (no invocation and none of its gates in the report,
// as when check --fast stops after L1) has nothing to compare with: it is
// neither compared nor deleted (CP 8.21h, Andrew 2026-12-16). The same holds for
// one built from other answers of tartarus-lint than the fresh run: it would
// not have been reused (CP 9.13e, stillAnswered).
func auditGateCache(reportKey string, report *diag.Report, audited map[string]auditedInvocation, response VerifyCacheResponse) []CacheAudit {
	statuses := func(gs []diag.GateResult) string {
		var parts []string
		for _, g := range gs {
			parts = append(parts, g.Name+"="+g.Status)
		}
		sort.Strings(parts)
		return strings.Join(parts, " ")
	}
	var out []CacheAudit
	if report != nil {
		was, now := report.Status+": "+statuses(report.Gates), response.Report.Status+": "+statuses(response.Report.Gates)
		was = strings.ReplaceAll(was, " (cached)", "")
		out = append(out, CacheAudit{Kind: "gate", Key: reportKey, Gate: "report", Match: was == now, Detail: auditDetail(was, now)})
	}
	names := make([]string, 0, len(audited))
	for name := range audited {
		names = append(names, name)
	}
	sort.Strings(names)
	reported := map[string]bool{}
	for _, g := range response.Report.Gates {
		reported[g.Name] = true
	}
	for _, name := range names {
		was := statuses(audited[name].Gates) + published(audited[name].VerifyInvocation)
		if used := audited[name].Lint; used != nil {
			if now, ran := response.LintUses[name]; ran && !maps.Equal(used.Answers, now.Answers) {
				if used.Tool == now.Tool {
					// The same program and the same key: reuse asks nothing, so
					// something outside the key changed the answers.
					out = append(out, CacheAudit{Kind: "gate", Key: audited[name].key, Gate: name,
						Detail: "the same tartarus-lint gave other answers"})
				}
				continue
			}
		}
		fresh, ok := response.Invocations[name]
		if !ok && !slices.ContainsFunc(audited[name].Gates, func(g diag.GateResult) bool { return reported[g.Name] }) {
			continue // the fresh run never ran this layer
		}
		now := "(not clean)"
		if ok && fresh.cacheable() {
			now = statuses(fresh.Gates) + published(fresh)
		}
		out = append(out, CacheAudit{Kind: "gate", Key: audited[name].key, Gate: name, Match: was == now, Detail: auditDetail(was, now)})
	}
	return out
}

// published is what the rest of a check takes from a stored invocation besides
// its gates: the traces that the lanes are compared by, the sizes a budget is
// held against, the lock order and the stack use. The audit compares it too
// (CP 9.13e).
func published(v VerifyInvocation) string {
	if v.LockOrder == nil && v.Stack == nil && len(v.Traces) == 0 && len(v.Sizes) == 0 {
		return ""
	}
	raw, err := json.Marshal([]any{v.LockOrder, v.Stack, v.Traces, v.Sizes})
	if err != nil {
		return " reports: " + err.Error()
	}
	sum := sha256.Sum256(raw)
	return " reports=" + hex.EncodeToString(sum[:8])
}

// failOnAuditMismatch fails the report on any audit mismatch, naming the
// key (T-CACHE-AUDIT); such a run is never stored.
func failOnAuditMismatch(response *VerifyCacheResponse) {
	for _, a := range response.Audits {
		if a.Match {
			continue
		}
		response.Report.Status = diag.StatusFail
		response.Uncacheable = true
		response.Report.Diagnostics = append(response.Report.Diagnostics, diag.Diagnostic{
			Gate: a.Gate, Tool: "tartarus", RuleID: "T-CACHE-AUDIT", Severity: "error",
			Message: fmt.Sprintf("cache audit: reused %s result %s (%s) differs from a fresh run: %s; the entry was deleted", a.Kind, a.Key, a.Gate, a.Detail),
		})
	}
}

// auditLogName is the file beside the entries that lists every audited result,
// one JSON line each.
const auditLogName = "audit.jsonl"

// auditLostName says that a line of it could not be written.
const auditLostName = "audit.lost"

// recordAudits appends the audits of one check to the cache's audit log. A
// fixture that must fail is a passing test although its report holds one more
// error, so make verify-run reads this log (scripts/cache-audit-check.sh) and
// not only the reports (CP 9.13e). A line that could not be written leaves
// auditLostName behind, which fails there too; without even that the check
// itself is an error.
func (c GateCache) recordAudits(slice string, audits []CacheAudit) error {
	if c.Dir == "" || len(audits) == 0 {
		return nil
	}
	err := c.appendAudits(slice, audits)
	if err == nil {
		return nil
	}
	if lost := os.WriteFile(filepath.Join(c.Dir, auditLostName), nil, 0o600); lost != nil {
		return fmt.Errorf("cache audit: %w", errors.Join(err, lost))
	}
	return nil
}

func (c GateCache) appendAudits(slice string, audits []CacheAudit) error {
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return err
	}
	var lines []byte
	for _, a := range audits {
		raw, err := json.Marshal(struct {
			Slice string `json:"slice"`
			CacheAudit
		}{slice, a})
		if err != nil {
			return err
		}
		lines = append(append(lines, raw...), '\n')
	}
	f, err := os.OpenFile(filepath.Join(c.Dir, auditLogName), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(lines)
	return errors.Join(err, f.Close())
}

// cacheInterruption records tool deadline/cancellation independently of the
// output parser, which can legitimately turn some tool errors into skips.
type cacheInterruptionKey struct{}

func trackCacheInterruption(ctx context.Context) (context.Context, *atomic.Bool) {
	var interrupted atomic.Bool
	return context.WithValue(ctx, cacheInterruptionKey{}, &interrupted), &interrupted
}

func markCacheInterruption(ctx context.Context) {
	if interrupted, ok := ctx.Value(cacheInterruptionKey{}).(*atomic.Bool); ok {
		interrupted.Store(true)
	}
}
