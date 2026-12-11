package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"

	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// gateCacheVersion 3: CP 6.12a, L2-dos runs dos16 then dos32 and returns two traces.
const gateCacheVersion = 3
const gateCacheEntryLimit = 4 << 20

// CacheInput identifies the effective tools and inputs for a verification run.
// Image is the immutable image ID, which pins both the runner and lane tools.
type CacheInput struct {
	Tree, Image, SDK, Compliance, Std, LintDialect string
	GCCDriver, ClangDriver                         string
	Flags                                          []string
	Dependencies                                   map[string]string
	Pedantic                                       bool
}

func NewCacheInput(dir string, m *contract.Manifest, image string, flags []string, dependencies map[string]string) (CacheInput, error) {
	tree, err := CacheTreeDigest(dir)
	std, pedantic := contract.StdFlag(m)
	tier := m.EffectiveCompliance()
	return CacheInput{
		Tree: tree, Image: image, Compliance: tier, Std: std, LintDialect: cacheLintDialect(m, std),
		GCCDriver: driverForCompliance("gcc", tier), ClangDriver: driverForCompliance("clang", tier),
		Flags: flags, Dependencies: dependencies, Pedantic: pedantic,
	}, err
}

func cacheLintDialect(m *contract.Manifest, std string) string {
	if m.Triage == "foreign_quarantine" {
		return m.EffectiveForeignDialect()
	}
	return std
}

// Key encodes fields unambiguously and keeps filesystem locations and raw
// flag values out of the on-disk cache index.
func Key(slice CacheInput, gate string) string {
	raw, _ := json.Marshal(struct {
		Version int
		Slice   CacheInput
		Gate    string
	}{gateCacheVersion, slice, gate})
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

func cacheableGate(g diag.GateResult) bool {
	return g.Status == diag.StatusPass || g.Status == diag.StatusSkipped && strings.TrimSpace(g.Summary) != ""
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
}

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
}

type VerifyInvocations map[string]VerifyInvocation

const (
	cacheCoreLock = iota
	cacheExecOracle
	cacheLayer1
	cacheLayer2
	cacheLayer3
	cacheLayer3Kernel
	cacheLayer3SPARC64
	cacheLayer4
	cacheLayer5
)

var verifyInvocationNames = [...]string{cacheCoreLock: "core-lock", cacheExecOracle: "exec-oracle", cacheLayer1: "layer1", cacheLayer2: "layer2", cacheLayer3: "layer3", cacheLayer3Kernel: "layer3-kernel", cacheLayer3SPARC64: "layer3-sparc64", cacheLayer4: "layer4", cacheLayer5: "layer5"}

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
}

// RunVerifyCached reuses clean results and checks inputs again before
// publishing, so an edit during a live verification normally prevents reuse.
func RunVerifyCached(ctx context.Context, c GateCache, input func() (CacheInput, error), gate string, run func(VerifyInvocations) (VerifyCacheResponse, error)) (diag.Report, error) {
	before, err := input()
	if err != nil || ctx.Err() != nil {
		response, err := run(nil)
		return response.Report, err
	}
	key := Key(before, gate)
	if report, ok := c.Get(key); ok {
		return report, nil
	}
	inputs := make(VerifyInvocations)
	for _, name := range verifyInvocationNames {
		var invocation VerifyInvocation
		if c.read(Key(before, name), &invocation) && invocation.cacheable() {
			inputs[name] = invocation
		}
	}
	response, err := run(inputs)
	storeReport := !response.Uncacheable && cacheableReport(response.Report)
	if err == nil && ctx.Err() == nil && (storeReport || len(response.Invocations) > 0) {
		if after, inputErr := input(); inputErr == nil && Key(after, gate) == key {
			for _, name := range verifyInvocationNames {
				if invocation, ok := response.Invocations[name]; ok && invocation.cacheable() {
					c.write(Key(before, name), invocation)
				}
			}
			if storeReport {
				c.Put(key, response.Report)
			}
		}
	}
	return response.Report, err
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
