package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// CP 7.17a: the per-program proof cache. A prover run whose program passed
// is stored once and replayed on an exact key: the raw prover output is
// replayed, so the classification, the site properties, the merge, the
// summaries and the hot-assert records are recomputed from it exactly as on
// a cold run. Failures are never stored. The key is engine-neutral: the
// prover's name and version string are fields, not the key's shape, so a
// later verifier (Zeus) can reuse the layer.
//
// The store lives on the host (the sandbox never gets a writable mount to
// verification evidence, as for the gate cache): the host sends the slice's
// records for the image on the runner's stdin and writes the new records the
// runner returns. It is never under /tmp or the per-verification
// TARTARUS_CACHE_DIR.

const (
	proofSchema = 1
	// proofRecordLimit caps one record; proofLoadBudget caps what one check
	// sends the runner (the runner reads at most 32 MiB of cache input).
	proofRecordLimit = 4 << 20
	proofLoadBudget  = 16 << 20
	proofLoadMax     = 2048
	// ProofStoreMaxAge evicts a record no run has written or read for this
	// long; ProofStoreMaxBytes caps the whole store (oldest first).
	ProofStoreMaxAge   = 14 * 24 * time.Hour
	ProofStoreMaxBytes = int64(2) << 30
)

// ProofRecord is one stored prover run whose program passed.
type ProofRecord struct {
	Schema        int    `json:"schema"`
	Key           string `json:"key"`
	Engine        string `json:"engine"`
	EngineVersion string `json:"engine_version"`
	ImageID       string `json:"image_id"`
	Slice         string `json:"slice"`
	Step          string `json:"step"`
	Stdout        string `json:"stdout"`
	Stderr        string `json:"stderr"`
}

// ProofCacheInput is what the host sends the runner: the image the run is
// pinned to and the stored records of this slice on that image.
type ProofCacheInput struct {
	ImageID string        `json:"image_id"`
	Records []ProofRecord `json:"records"`
}

// VerifyCacheInput is the runner's stdin under cache protocol 2. Protocol 1
// sent the bare invocation map, which the runner still accepts.
type VerifyCacheInput struct {
	Invocations VerifyInvocations `json:"invocations"`
	Proofs      *ProofCacheInput  `json:"proofs,omitempty"`
}

// DecodeVerifyCacheInput reads either protocol's stdin.
//
//tartarus:closure shared
func DecodeVerifyCacheInput(raw []byte) (VerifyCacheInput, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return VerifyCacheInput{}, err
	}
	if _, ok := probe["invocations"]; ok {
		var in VerifyCacheInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return VerifyCacheInput{}, err
		}
		if in.Invocations == nil {
			in.Invocations = VerifyInvocations{}
		}
		return in, nil
	}
	var inv VerifyInvocations
	if err := json.Unmarshal(raw, &inv); err != nil || inv == nil {
		return VerifyCacheInput{}, fmt.Errorf("invalid verify cache input")
	}
	return VerifyCacheInput{Invocations: inv}, nil
}

var proofKeyRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
var proofNameRe = regexp.MustCompile(`^[A-Za-z0-9_.+-]{1,128}$`)

func (r ProofRecord) valid(imageID, slice string) bool {
	return r.Schema == proofSchema && proofKeyRe.MatchString(r.Key) && r.Engine != "" && r.EngineVersion != "" &&
		r.ImageID == imageID && r.Slice == slice && r.Step != ""
}

// ---- runner side ----------------------------------------------------------

// ProofSession holds one runner's proof records: lookups against what the
// host sent and the new passes to return.
type ProofSession struct {
	imageID string
	records map[string]ProofRecord
	mu      sync.Mutex
	stored  []ProofRecord
	hits    []string
}

// NewProofSession returns nil (no proof reuse, every program cold) without
// an image ID.
//
//tartarus:closure shared
func NewProofSession(in *ProofCacheInput) *ProofSession {
	// Only an immutable image ID keys a proof (a tag could name another image).
	if in == nil || !proofKeyRe.MatchString(strings.TrimPrefix(in.ImageID, "sha256:")) {
		return nil
	}
	s := &ProofSession{imageID: in.ImageID, records: map[string]ProofRecord{}}
	for _, r := range in.Records {
		if r.valid(in.ImageID, r.Slice) {
			s.records[r.Key] = r
		}
	}
	return s
}

// Results returns the new records and the keys reused, for the response.
func (s *ProofSession) Results() ([]ProofRecord, []string) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ProofRecord(nil), s.stored...), append([]string(nil), s.hits...)
}

type proofSessionKey struct{}

func withProofSession(ctx context.Context, s *ProofSession) context.Context {
	if s == nil {
		return ctx
	}
	return context.WithValue(ctx, proofSessionKey{}, s)
}

func proofSessionFrom(ctx context.Context) *ProofSession {
	s, _ := ctx.Value(proofSessionKey{}).(*ProofSession)
	return s
}

type proofScopeKey struct{}

func withProofScope(ctx context.Context, p *proofScope) context.Context {
	if p == nil {
		return ctx
	}
	return context.WithValue(ctx, proofScopeKey{}, p)
}

func proofScopeFrom(ctx context.Context) *proofScope {
	p, _ := ctx.Value(proofScopeKey{}).(*proofScope)
	return p
}

// proofRoot is a directory whose absolute path differs between runs (a temp
// stage, the mounted slice, a dependency): the key and the stored output name
// it by its token, and its content enters the key by digest.
type proofRoot struct{ token, path string }

// proofScope is one L5 gate's view of the session: its roots, the digest of
// their content taken after staging and before any program ran, and the slice.
type proofScope struct {
	s          *ProofSession
	slice      string
	assertForm string
	roots      []proofRoot
	base       string
	sites      string
	// live are the digests of the roots a run does not write to (all but
	// L5's temp dir), read again before a proof is stored.
	live map[string]string
}

// proverVersion runs `<bin> --version` once per binary; "" disables reuse.
var proverVersions sync.Map

func proverVersion(ctx context.Context, bin string) string {
	if v, ok := proverVersions.Load(bin); ok {
		return v.(string)
	}
	vctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(vctx, bin, "--version").Output()
	v := strings.TrimSpace(string(out))
	if err != nil {
		v = "" // remembered: a missing prover is not asked again per program
	}
	proverVersions.Store(bin, v)
	return v
}

// newProofScope digests the roots; any error disables reuse for the gate (a
// cold run), never a verdict.
func newProofScope(ctx context.Context, slice string, roots []proofRoot, sitesTable any) *proofScope {
	s := proofSessionFrom(ctx)
	if s == nil {
		return nil
	}
	clean := make([]proofRoot, 0, len(roots))
	seen := map[string]bool{}
	for _, r := range roots {
		if r.path == "" || seen[r.path] {
			continue
		}
		seen[r.path] = true
		clean = append(clean, proofRoot{r.token, filepath.Clean(r.path)})
	}
	// Longest path first, so a nested root is named by its own token.
	sort.SliceStable(clean, func(i, j int) bool { return len(clean[i].path) > len(clean[j].path) })
	p := &proofScope{s: s, slice: slice, roots: clean}
	h := sha256.New()
	live := map[string]string{}
	for _, r := range clean {
		d, err := p.treeDigest(r.path)
		if err != nil {
			return nil
		}
		fmt.Fprintf(h, "%s=%s\n", r.token, d)
		if r.token != "l5tmp" {
			live[r.token] = d
		}
	}
	// The assertion-site table the output is classified against (derived
	// from the staged sources, keyed anyway).
	rawSites, err := json.Marshal(sitesTable)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(rawSites)
	p.base, p.sites, p.live = hex.EncodeToString(h.Sum(nil)), hex.EncodeToString(sum[:]), live
	return p
}

// treeDigest digests a root's tree like the gate cache (relative paths,
// modes, content; no state or site-table file), but with every root path in
// the content named by its token: staging writes absolute temp paths into
// files (a harness's #line, the cprover include), which differ every run.
func (p *proofScope) treeDigest(root string) (string, error) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == contract.StateFilename || rel == sites.Filename {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if err := enc.Encode([]any{filepath.ToSlash(rel), info.Mode()}); err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return nil
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return enc.Encode(p.normalize(link))
		case !info.Mode().IsRegular():
			return fmt.Errorf("unsupported proof input: %s", rel)
		}
		dg, err := p.fileDigest(path)
		if err != nil {
			return err
		}
		return enc.Encode(dg)
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

// fileDigest is a file's content digest with root paths named by token.
func (p *proofScope) fileDigest(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(p.normalize(string(raw))))
	return hex.EncodeToString(sum[:]), nil
}

// unchanged reads the roots a run does not write to again: an edit to the
// mounted slice or a dependency during the run stores nothing.
func (p *proofScope) unchanged() bool {
	for _, r := range p.roots {
		want, ok := p.live[r.token]
		if !ok {
			continue
		}
		if d, err := p.treeDigest(r.path); err != nil || d != want {
			return false
		}
	}
	return true
}

func (p *proofScope) withWork(work string) *proofScope {
	if p == nil {
		return nil
	}
	q := *p
	q.roots = append([]proofRoot{{"work", filepath.Clean(work)}}, p.roots...)
	sort.SliceStable(q.roots, func(i, j int) bool { return len(q.roots[i].path) > len(q.roots[j].path) })
	return &q
}

// withAssertForm returns a copy of p keyed on the selected L5 assert form
// (CP 7.19g, Rev 8.3 Q5), so bare and halting runs never share a proof key.
func (p *proofScope) withAssertForm(form opencode.FormalAssertForm) *proofScope {
	if p == nil {
		return nil
	}
	q := *p
	q.assertForm = string(opencode.NormalizeFormalAssertForm(form))
	return &q
}

func (p *proofScope) normalize(s string) string {
	for _, r := range p.roots {
		s = strings.ReplaceAll(s, r.path, "<<"+r.token+">>")
	}
	return s
}

func (p *proofScope) restore(s string) string {
	for _, r := range p.roots {
		s = strings.ReplaceAll(s, "<<"+r.token+">>", r.path)
	}
	return s
}

func (p *proofScope) underRoot(path string) bool {
	for _, r := range p.roots {
		if path == r.path || strings.HasPrefix(path, r.path+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// outsideDigests memoizes the content digest of directories outside every
// root (the image's include tree): the image ID pins them as well.
var outsideDigests sync.Map

func outsideTreeDigest(dir string) (string, error) {
	if v, ok := outsideDigests.Load(dir); ok {
		return v.(string), nil
	}
	d, err := cacheTreeDigest(dir, true)
	if err != nil {
		return "", err
	}
	outsideDigests.Store(dir, d)
	return d, nil
}

// proofKeyInput is everything that can change a prover run's output. A
// field the run does not use is still keyed (an over-complete key costs a
// miss, never a wrong reuse).
type proofKeyInput struct {
	Schema        int               `json:"schema"`
	Engine        string            `json:"engine"`
	EngineVersion string            `json:"engine_version"`
	ImageID       string            `json:"image_id"`
	FormalTimeout string            `json:"formal_timeout"`
	Step          string            `json:"step"`
	AssertForm    string            `json:"assert_form"`
	Roots         string            `json:"roots"`
	Sites         string            `json:"sites"`
	Work          string            `json:"work"`
	Argv          []string          `json:"argv"`
	Extra         []string          `json:"extra"`
	Files         map[string]string `json:"files"`
}

// key is the run's proof key: the prover and its version, the image, the
// formal timeout, the step, the argv with every root named by token, the
// content of every root (taken before the programs ran), every file the argv
// names (content) and every directory outside the roots it names (content).
func (p *proofScope) key(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string) (string, bool) {
	if p == nil {
		return "", false
	}
	var versions []string
	for _, b := range versionBins {
		v := proverVersion(ctx, b)
		if v == "" {
			return "", false
		}
		versions = append(versions, b+": "+v)
	}
	form := p.assertForm
	if form == "" {
		form = string(opencode.FormalAssertHalting)
	}
	in := proofKeyInput{
		Schema: proofSchema, Engine: engine, EngineVersion: strings.Join(versions, "\n"),
		ImageID: p.s.imageID, FormalTimeout: FormalTimeout.String(), Step: step, AssertForm: form,
		Roots: p.base, Sites: p.sites, Work: p.normalize(work), Extra: extra, Files: map[string]string{},
	}
	for _, a := range argv {
		in.Argv = append(in.Argv, p.normalize(a))
		path := a
		for _, prefix := range []string{"-I", "-include", "--include="} {
			if strings.HasPrefix(path, prefix) && len(path) > len(prefix) {
				path = strings.TrimPrefix(path, prefix)
				break
			}
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(work, path)
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		name := p.normalize(path)
		switch {
		case info.Mode().IsRegular():
			d, err := p.fileDigest(path)
			if err != nil {
				return "", false
			}
			in.Files[name] = d
		case info.IsDir() && !p.underRoot(path):
			d, err := outsideTreeDigest(path)
			if err != nil {
				return "", false
			}
			in.Files[name] = "tree:" + d
		}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), true
}

// proofRun is one cacheable prover run.
type proofRun struct {
	scope   *proofScope
	key     string
	step    string
	engine  string
	version string
	recheck func() (string, bool)
}

// lookupProof returns the replayed result of an exact key, or a pending run
// whose commit stores the result once the caller knows the program passed.
func (p *proofScope) lookup(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string) (cmdResult, bool, *proofRun) {
	key, ok := p.key(ctx, step, engine, versionBins, work, argv, extra)
	if !ok {
		return cmdResult{}, false, nil
	}
	if r, hit := p.s.records[key]; hit && r.Slice == p.slice && r.Step == step && r.Engine == engine {
		p.s.mu.Lock()
		if !slices.Contains(p.s.hits, key) {
			p.s.hits = append(p.s.hits, key)
		}
		p.s.mu.Unlock()
		return cmdResult{ExitCode: 0, Stdout: p.restore(r.Stdout), Stderr: p.restore(r.Stderr)}, true, nil
	}
	var versions []string
	for _, b := range versionBins {
		versions = append(versions, proverVersion(ctx, b))
	}
	return cmdResult{}, false, &proofRun{
		scope: p, key: key, step: step, engine: engine, version: strings.Join(versions, "\n"),
		recheck: func() (string, bool) { return p.key(ctx, step, engine, versionBins, work, argv, extra) },
	}
}

// commit stores a passing run. Inputs read again must give the same key (an
// edit during the run stores nothing); a timeout, a signal or a non-zero
// exit is never stored.
func (r *proofRun) commit(res cmdResult) {
	if r == nil || res.ExitCode != 0 || res.TimedOut || res.Signaled || res.Err != nil {
		return
	}
	if again, ok := r.recheck(); !ok || again != r.key || !r.scope.unchanged() {
		return
	}
	rec := ProofRecord{
		Schema: proofSchema, Key: r.key, Engine: r.engine, EngineVersion: r.version,
		ImageID: r.scope.s.imageID, Slice: r.scope.slice, Step: r.step,
		Stdout: r.scope.normalize(res.Stdout), Stderr: r.scope.normalize(res.Stderr),
	}
	if len(rec.Stdout)+len(rec.Stderr) > proofRecordLimit {
		return
	}
	r.scope.s.mu.Lock()
	r.scope.s.stored = append(r.scope.s.stored, rec)
	r.scope.s.mu.Unlock()
}

// ---- host side ------------------------------------------------------------

// ProofStore is the persistent host store: <dir>/v1/<image>/<slice>/<key>.json.
type ProofStore struct{ Dir string }

// DefaultProofStore is TARTARUS_PROOF_DIR or ~/.cache/tartarus/proofs, never
// derived from TARTARUS_CACHE_DIR. A store under the system temp dir (RAM on
// many hosts) or /dev/shm is refused (no reuse); TARTARUS_PROOF_CACHE=off
// turns reuse off.
func DefaultProofStore() ProofStore {
	if strings.EqualFold(os.Getenv("TARTARUS_PROOF_CACHE"), "off") {
		return ProofStore{}
	}
	dir := os.Getenv("TARTARUS_PROOF_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ProofStore{}
		}
		dir = filepath.Join(home, ".cache", "tartarus", "proofs")
	}
	if !filepath.IsAbs(dir) {
		return ProofStore{}
	}
	abs, err := proofStorePath(dir)
	if err != nil || underVolatile(abs) {
		return ProofStore{}
	}
	if run := os.Getenv("TARTARUS_CACHE_DIR"); run != "" {
		root, err := proofStorePath(run)
		if err != nil || isUnder(root, abs) {
			return ProofStore{}
		}
	}
	return ProofStore{Dir: dir}
}

// Resolve existing parents too: the store may not have been created yet,
// and its parent can be a symlink into a run cache or tmpfs.
func proofStorePath(path string) (string, error) {
	dir, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	suffix := ""
	for {
		real, err := filepath.EvalSymlinks(dir)
		if err == nil {
			return filepath.Join(real, suffix), nil
		}
		if !os.IsNotExist(err) || filepath.Dir(dir) == dir {
			return "", err
		}
		suffix = filepath.Join(filepath.Base(dir), suffix)
		dir = filepath.Dir(dir)
	}
}

func underVolatile(abs string) bool {
	for _, v := range []string{os.TempDir(), "/tmp", "/dev/shm", "/run"} {
		v = filepath.Clean(v)
		if r, err := filepath.EvalSymlinks(v); err == nil {
			v = r
		}
		if abs == v || strings.HasPrefix(abs, v+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

type proofFile struct {
	Version int
	Digest  [32]byte
	Record  json.RawMessage
}

func (s ProofStore) sliceDir(imageID, slice string) (string, bool) {
	img := strings.TrimPrefix(imageID, "sha256:")
	if s.Dir == "" || !proofKeyRe.MatchString(img) || !proofNameRe.MatchString(slice) || slice == "." || slice == ".." {
		return "", false
	}
	return filepath.Join(s.Dir, "v1", img, slice), true
}

// Load returns the slice's records on the image, newest first, within the
// transport budget.
func (s ProofStore) Load(imageID, slice string) *ProofCacheInput {
	dir, ok := s.sliceDir(imageID, slice)
	if !ok {
		return nil
	}
	in := &ProofCacheInput{ImageID: imageID, Records: []ProofRecord{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return in
	}
	type cand struct {
		name string
		mod  time.Time
	}
	var cands []cand
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") || !proofKeyRe.MatchString(strings.TrimSuffix(e.Name(), ".json")) {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && info.Size() <= proofRecordLimit+4096 {
			cands = append(cands, cand{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod.After(cands[j].mod) })
	total := 0
	for _, c := range cands {
		if len(in.Records) >= proofLoadMax {
			break
		}
		raw, err := os.ReadFile(filepath.Join(dir, c.name))
		if err != nil || len(raw) > proofRecordLimit+4096 {
			continue
		}
		var f proofFile
		var rec ProofRecord
		if json.Unmarshal(raw, &f) != nil || f.Version != proofSchema || sha256.Sum256(f.Record) != f.Digest ||
			json.Unmarshal(f.Record, &rec) != nil || !rec.valid(imageID, slice) || rec.Key+".json" != c.name {
			continue
		}
		if total+len(raw) > proofLoadBudget {
			break
		}
		total += len(raw)
		in.Records = append(in.Records, rec)
	}
	return in
}

// Save writes new records (temp file and rename) and refreshes the
// modification time of the records reused, so the age sweep keeps them.
func (s ProofStore) Save(imageID, slice string, records []ProofRecord, hits []string) {
	dir, ok := s.sliceDir(imageID, slice)
	if !ok {
		return
	}
	now := time.Now()
	for _, k := range hits {
		if proofKeyRe.MatchString(k) {
			_ = os.Chtimes(filepath.Join(dir, k+".json"), now, now)
		}
	}
	for _, rec := range records {
		if !rec.valid(imageID, slice) {
			continue
		}
		payload, err := json.Marshal(rec)
		if err != nil || len(payload) > proofRecordLimit+2048 {
			continue
		}
		raw, err := json.Marshal(proofFile{Version: proofSchema, Digest: sha256.Sum256(payload), Record: payload})
		if err != nil || os.MkdirAll(dir, 0o700) != nil {
			continue
		}
		f, err := os.CreateTemp(dir, ".proof-*")
		if err != nil {
			continue
		}
		_, werr := f.Write(raw)
		cerr := f.Close()
		if werr == nil && cerr == nil {
			_ = os.Rename(f.Name(), filepath.Join(dir, rec.Key+".json"))
		}
		_ = os.Remove(f.Name())
	}
}

// Sweep evicts records unread and unwritten for maxAge, then the oldest until
// the store is within maxBytes, and removes leftover partial writes and empty
// directories.
func (s ProofStore) Sweep(maxAge time.Duration, maxBytes int64, now time.Time) TidyResult {
	var res TidyResult
	if s.Dir == "" {
		return res
	}
	root := filepath.Join(s.Dir, "v1")
	type entry struct {
		path string
		mod  time.Time
		size int64
	}
	var live []entry
	var total int64
	cutoff := now.Add(-maxAge)
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if !(strings.HasSuffix(name, ".json") || strings.HasPrefix(name, ".proof-")) {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		if info.ModTime().Before(cutoff) || (strings.HasPrefix(name, ".proof-") && now.Sub(info.ModTime()) > time.Hour) {
			if os.Remove(path) == nil {
				res.Removed++
				res.Bytes += info.Size()
			}
			return nil
		}
		live = append(live, entry{path, info.ModTime(), info.Size()})
		total += info.Size()
		return nil
	})
	if total > maxBytes {
		sort.Slice(live, func(i, j int) bool { return live[i].mod.Before(live[j].mod) })
		for _, e := range live {
			if total <= maxBytes {
				break
			}
			if os.Remove(e.path) == nil {
				res.Removed++
				res.Bytes += e.size
				total -= e.size
			}
		}
	}
	removeEmptyDirs(root)
	return res
}

func removeEmptyDirs(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != root {
			dirs = append(dirs, path)
		}
		return nil
	})
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		_ = os.Remove(d) // only succeeds when empty
	}
}

// proofLogLine is the host's one-line account of the proof cache for a check
// (stderr, TARTARUS_PROOF_LOG=1).
func ProofLogLine(slice string, sent, hits, stored int) string {
	return fmt.Sprintf("proof cache: %s: %d record(s) sent, %d reused, %d stored", slice, sent, hits, stored)
}
