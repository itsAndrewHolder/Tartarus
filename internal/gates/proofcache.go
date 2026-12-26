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

	"github.com/itsAndrewHolder/Tartarus/internal/confine"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// CP 7.17a: the per-program proof cache. A prover run whose program passed
// is stored once and replayed on an exact key: the raw prover output is
// replayed, so the classification, the site properties, the merge, the
// summaries and the hot-assert records are recomputed from it exactly as on
// a cold run (of a generated program, step "every-input", without the lines of
// the properties that hold: withoutProved). Failures are never stored. The key is engine-neutral: the
// prover's name and version string are fields, not the key's shape, so a
// later verifier (Horkos) can reuse the layer.
//
// The store lives on the host (the sandbox never gets a writable mount to
// verification evidence, as for the gate cache): the host sends the slice's
// records for the image on the runner's stdin and writes each new record when the
// runner has finished it (proofstream.go). It is never under /tmp or the per-verification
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

// ProofRecord is one stored prover run: its program passed, or (LimitMs) the run
// had no answer.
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
	// LimitMs is set for a run that ended without an answer and nowhere else:
	// the limit that it had, and the processor time that it got (CP 9.13m).
	LimitMs     int64 `json:"limit_ms,omitempty"`
	ProcessorMs int64 `json:"processor_ms,omitempty"`
}

// ProofCacheInput is what the host sends the runner: the image the run is
// pinned to and the stored records of this slice (CP 8.21e: of any image;
// the key decides what is reused).
type ProofCacheInput struct {
	ImageID string        `json:"image_id"`
	Records []ProofRecord `json:"records"`
}

// VerifyCacheInput is the runner's stdin under cache protocol 2. Protocol 1
// sent the bare invocation map, which the runner still accepts.
type VerifyCacheInput struct {
	Invocations VerifyInvocations `json:"invocations"`
	Proofs      *ProofCacheInput  `json:"proofs,omitempty"`
	// CP 8.21e: the slice's stored program runs and the audit share.
	Execs *ExecCacheInput `json:"execs,omitempty"`
	Audit int             `json:"audit,omitempty"`
	// CP 9.13e: the content of the image's tartarus-lint (VerifyOptions.LintTool).
	LintTool string `json:"lint_tool,omitempty"`
	// CP 9.14a: the key for the proofs that the runner sends while it works.
	Seal string `json:"seal,omitempty"`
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

// valid checks a record's shape. CP 8.21e: the store is no longer split by
// image ID; ImageID records the image a proof was made on, and a key that
// depends on the image (the fallback key) carries the image ID itself.
func (r ProofRecord) valid(slice string) bool {
	return r.Schema == proofSchema && proofKeyRe.MatchString(r.Key) && r.Engine != "" && r.EngineVersion != "" &&
		r.ImageID != "" && r.Slice == slice && r.Step != "" && r.LimitMs >= 0 && r.ProcessorMs >= 0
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
	// send, if set, gives the host a proof when it ends (StreamTo, CP 9.14a).
	send func(ProofRecord)
	// CP 8.21e: the share of reused proofs run again (TARTARUS_CACHE_AUDIT)
	// and what those runs found.
	audit  int
	audits []CacheAudit
	// hasOpen: a record of a run without an answer is among records.
	hasOpen bool
}

// NewProofSession returns nil (no proof reuse, every program cold) without
// an image ID.
//
//tartarus:closure shared
func NewProofSession(in *ProofCacheInput) *ProofSession {
	return NewProofSessionAudit(in, 0)
}

// NewProofSessionAudit is NewProofSession with the audit share (CP 8.21e).
//
//tartarus:closure shared
func NewProofSessionAudit(in *ProofCacheInput, auditPercent int) *ProofSession {
	// Only an immutable image ID keys a proof (a tag could name another image).
	if in == nil || !proofKeyRe.MatchString(strings.TrimPrefix(in.ImageID, "sha256:")) {
		return nil
	}
	s := &ProofSession{imageID: in.ImageID, records: map[string]ProofRecord{}, audit: clampPercent(auditPercent)}
	for _, r := range in.Records {
		if r.valid(r.Slice) {
			s.records[r.Key] = r
			s.hasOpen = s.hasOpen || r.LimitMs > 0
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

// Audits returns the sampled re-runs of reused proofs (CP 8.21e).
func (s *ProofSession) Audits() []CacheAudit {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]CacheAudit(nil), s.audits...)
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
	// open: the key is that of a run without an answer, which every limit shares.
	open bool
}

// limit is the time limit as a key names it.
func (p *proofScope) limit() string {
	if p.open {
		return "any limit"
	}
	return FormalTimeout.String()
}

// proverVersion runs `<bin> --version` once per binary; "" disables reuse.
var proverVersions sync.Map

func proverVersion(ctx context.Context, bin string) string {
	if v, ok := proverVersions.Load(bin); ok {
		return v.(string)
	}
	vctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := confine.Output(vctx, exec.CommandContext(vctx, bin, "--version"))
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

// gotoKeyInput is the CP 8.21e key: the goto program the prover checks (the
// C front end's output for exactly the sources, headers and defines the run
// reads), the tools by version and content, and every prover option. The
// sources, the include trees and the image ID leave the key: a comment, a
// doc line or an unrelated header edit, or an image rebuild that does not
// change the tools, keeps the proof.
type gotoKeyInput struct {
	Schema        int               `json:"schema"`
	Kind          string            `json:"kind"`
	Engine        string            `json:"engine"`
	EngineVersion string            `json:"engine_version"`
	Tools         []string          `json:"tools"`
	FormalTimeout string            `json:"formal_timeout"`
	Step          string            `json:"step"`
	AssertForm    string            `json:"assert_form"`
	Sites         string            `json:"sites"`
	Goto          string            `json:"goto"`
	Front         []string          `json:"front"`
	Checks        []string          `json:"checks"`
	Extra         []string          `json:"extra"`
	Files         map[string]string `json:"files"`
}

// gotoFrontendFlags are prover options that change how the C is read (data
// model, target, byte order): with one of them the keying goto-cc run would
// not see what the prover sees, so the run takes the fallback key.
var gotoFrontendFlags = []string{
	"--16", "--32", "--64", "--LP64", "--ILP64", "--LLP64", "--ILP32", "--LP32",
	"--arch", "--os", "--little-endian", "--big-endian", "--i386-linux", "--i386-macos",
	"--i386-win32", "--win32", "--winx64", "--ppc-macos", "--include", "--preprocess",
	"--no-library", "--cpp98", "--cpp03",
}

// proverMacros make goto-cc read C with the macros that cbmc reads it with (CP
// 9.13m): cbmc asks gcc for its own dialect, goto-cc for the plain standard.
func proverMacros(front []string) []string {
	macros := []string{"-U__STRICT_ANSI__", "-Dlinux=1", "-Dunix=1"}
	if slices.Contains(front, "-std=c99") {
		macros = append(macros, "-D__STDC_UTF_16__=1", "-D__STDC_UTF_32__=1")
	}
	return macros
}

// buildGoto compiles a run's C with goto-cc. The run that is proved from the result
// takes the file that its key was made from (CP 9.14a), so the key always names the
// program that was proved, and no edit can come between them. again: the prover reads
// the C itself, so its key needs the files as they are now. res is the compiler's
// answer; after a failure each caller compiles again.
func buildGoto(ctx context.Context, work string, front, inputs []string, again bool) (gb string, res cmdResult) {
	gb = filepath.Join(work, "c-"+digestOf(slices.Concat(front, []string{"--"}, inputs)...)[:16]+".gb")
	if !again {
		if _, err := os.Stat(gb); err == nil {
			return gb, cmdResult{}
		}
	}
	res = runCmd(ctx, FormalTimeout, nil, work, "goto-cc", slices.Concat(front, inputs, []string{"-o", gb + ".part"})...)
	if res.ExitCode == 0 {
		_ = os.Rename(gb+".part", gb) // where there is none, the next tool fails
	}
	return gb, res
}

// dropGoto removes the goto programs of a run that has its answer: a slice has over a
// hundred, and the sandbox's /tmp is small.
func dropGoto(work string) {
	for _, dir := range []string{work, filepath.Join(work, "reach")} {
		made, _ := filepath.Glob(filepath.Join(dir, "*.gb"))
		for _, gb := range made {
			_ = os.Remove(gb)
		}
	}
}

// gotoKey compiles the run's C with goto-cc and keys on
// the result, with every root path named by token. Any failure (a front-end
// error, an arch flag, a tool missing) returns false: the caller falls back
// to the input key, never a wrong reuse.
func (p *proofScope) gotoKey(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string) (string, bool) {
	for _, a := range argv {
		flag, _, _ := strings.Cut(a, "=")
		if slices.Contains(gotoFrontendFlags, flag) {
			return "", false
		}
	}
	front, checks, inputs := splitAsmCBMCArgs(argv)
	if len(inputs) == 0 {
		return "", false
	}
	if !slices.Contains(versionBins, "goto-instrument") { // with it goto-cc builds the program itself
		front = append(front, proverMacros(front)...)
	}
	gb, r := buildGoto(ctx, work, front, inputs, !slices.Contains(versionBins, "goto-cc"))
	if r.ExitCode != 0 {
		return "", false
	}
	raw, err := os.ReadFile(gb)
	if err != nil {
		return "", false
	}
	gsum := sha256.Sum256([]byte(p.normalize(string(raw))))
	in := gotoKeyInput{
		Schema: proofSchema, Kind: "goto", Engine: engine, FormalTimeout: p.limit(), Step: step,
		AssertForm: p.form(), Sites: p.sites, Goto: hex.EncodeToString(gsum[:]), Extra: extra, Files: map[string]string{},
	}
	var versions []string
	for _, b := range append(append([]string{}, versionBins...), "goto-cc") {
		v := proverVersion(ctx, b)
		if v == "" {
			return "", false
		}
		versions = append(versions, b+": "+v)
		path, err := exec.LookPath(b)
		if err != nil {
			return "", false
		}
		id, ok := (execSpec{}).identity(ctx, path)
		if !ok {
			return "", false
		}
		in.Tools = append(in.Tools, b+"@"+id)
	}
	in.EngineVersion = strings.Join(versions, "\n")
	for _, a := range front {
		in.Front = append(in.Front, p.normalize(a))
	}
	for _, a := range checks {
		in.Checks = append(in.Checks, p.normalize(a))
		// A check option naming a file (none today) is keyed by content.
		if _, val, ok := strings.Cut(a, "="); ok && filepath.IsAbs(val) {
			if info, err := os.Stat(val); err == nil && info.Mode().IsRegular() {
				d, err := p.fileDigest(val)
				if err != nil {
					return "", false
				}
				in.Files[p.normalize(val)] = d
			}
		}
	}
	rawKey, err := json.Marshal(in)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(rawKey)
	return hex.EncodeToString(sum[:]), true
}

func (p *proofScope) form() string {
	if p.assertForm == "" {
		return string(opencode.FormalAssertHalting)
	}
	return p.assertForm
}

// key is the run's proof key: the goto-program key when the run can be
// compiled for it (CP 8.21e), else the input key below.
func (p *proofScope) key(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string) (string, bool) {
	if p == nil {
		return "", false
	}
	if k, ok := p.gotoKey(ctx, step, engine, versionBins, work, argv, extra); ok {
		return k, true
	}
	return p.inputKey(ctx, step, engine, versionBins, work, argv, extra)
}

// inputKey is the CP 7.17a key: the prover and its version, the image, the
// formal timeout, the step, the argv with every root named by token, the
// content of every root (taken before the programs ran), every file the argv
// names (content) and every directory outside the roots it names (content).
func (p *proofScope) inputKey(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string) (string, bool) {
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
	form := p.form()
	in := proofKeyInput{
		Schema: proofSchema, Engine: engine, EngineVersion: strings.Join(versions, "\n"),
		ImageID: p.s.imageID, FormalTimeout: p.limit(), Step: step, AssertForm: form,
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
	// audited is set when a stored proof of this key was sampled for the
	// audit (CP 8.21e): the program runs again and audit compares.
	audited bool
	// said is the stored output of an audited run, for auditWords.
	said string
}

// lookupProof returns the replayed result of an exact key, or a pending run
// whose commit stores the result once the caller knows the program passed.
func (p *proofScope) lookup(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string) (cmdResult, bool, *proofRun) {
	key, ok := p.key(ctx, step, engine, versionBins, work, argv, extra)
	if !ok {
		return cmdResult{}, false, nil
	}
	r, hit := p.s.records[key]
	hit = hit && r.Slice == p.slice && r.Step == step && r.Engine == engine && r.LimitMs == 0
	audited := hit && auditSample(p.s.audit)
	if hit && !audited {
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
		audited: audited, said: r.Stdout,
	}
}

// audit records the comparison of a sampled re-run with the stored proof
// (which passed: exit 0). Call it with every result of a run lookup
// returned, before any early return; it does nothing for an unsampled run.
func (r *proofRun) audit(res cmdResult) {
	if r == nil || !r.audited {
		return
	}
	match := res.ExitCode == 0 && !res.TimedOut && !res.Signaled && res.Err == nil
	a := CacheAudit{Kind: "proof", Key: r.key, Gate: r.step, Match: match}
	if !match {
		a.Detail = fmt.Sprintf("stored exit 0, now exit %d (timeout %t)", res.ExitCode, res.TimedOut)
	}
	r.scope.s.mu.Lock()
	r.scope.s.audits = append(r.scope.s.audits, a)
	r.scope.s.mu.Unlock()
	r.audited = false
}

// auditWords is audit for a question that ends with 0 whatever its answer is: the
// words have to be the same (CP 9.13m).
func (r *proofRun) auditWords(res cmdResult) {
	if r != nil && r.audited && res.ExitCode == 0 && r.scope.normalize(res.Stdout) != r.said {
		r.scope.s.mu.Lock()
		r.scope.s.audits = append(r.scope.s.audits, CacheAudit{Kind: "proof", Key: r.key, Gate: r.step, Detail: "stored: another answer to the same question"})
		r.scope.s.mu.Unlock()
		r.audited = false
	}
	r.audit(res)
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
	if r.scope.s.send != nil {
		r.scope.s.send(rec)
	}
	r.scope.s.mu.Unlock()
}

// The store also remembers that a program had no answer (CP 9.13m, Andrew
// 2026-12-24), or each check would wait for the whole limit again. Such a record
// has a key of its own, without the limit; it stands for the same program under a
// limit that is not higher, and nothing takes it for a proof.

// openProcessorShare is how much of its limit a run without an answer must have
// had the processor, in percent: one that waited says nothing of the program.
const openProcessorShare = 90

// openRecord finds the record of a program that had no answer. audited: it is to
// run again, and auditOpen compares.
func (p *proofScope) openRecord(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string) (res cmdResult, hit bool, audited *proofRun) {
	if p == nil || !p.s.hasOpen {
		return cmdResult{}, false, nil
	}
	q := *p
	q.open = true
	key, ok := q.key(ctx, step, engine, versionBins, work, argv, extra)
	r, known := p.s.records[key]
	limit := time.Duration(r.LimitMs) * time.Millisecond
	if !ok || !known || r.Slice != p.slice || r.Step != step || r.Engine != engine || limit <= 0 || FormalTimeout > limit {
		return cmdResult{}, false, nil
	}
	if auditSample(p.s.audit) {
		return cmdResult{}, false, &proofRun{scope: &q, key: key, step: step, engine: engine, audited: true}
	}
	p.s.mu.Lock()
	if !slices.Contains(p.s.hits, key) {
		p.s.hits = append(p.s.hits, key)
	}
	p.s.mu.Unlock()
	return cmdResult{ExitCode: -1, TimedOut: true, Duration: limit, Processor: time.Duration(r.ProcessorMs) * time.Millisecond}, true, nil
}

// auditOpen compares a record without an answer with the same run made again. An
// answer that comes now is no contradiction when it is a proof, which the next
// lookup finds first; a failure is one, and the host then drops the record.
func (r *proofRun) auditOpen(failed bool) {
	if r == nil || !r.audited {
		return
	}
	a := CacheAudit{Kind: "proof", Key: r.key, Gate: r.step, Match: !failed}
	if failed {
		a.Detail = "stored: no answer; now the program fails"
	}
	r.scope.s.mu.Lock()
	r.scope.s.audits = append(r.scope.s.audits, a)
	r.scope.s.mu.Unlock()
	r.audited = false
}

// keepOpen stores that the run ended at its limit without an answer. One that the
// check cut short, or that hardly had the processor, is not kept.
func (p *proofScope) keepOpen(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string, res cmdResult) {
	if p == nil || !res.TimedOut || ctx.Err() != nil || res.Duration < FormalTimeout ||
		res.Processor < FormalTimeout*openProcessorShare/100 {
		return
	}
	q := *p
	q.open = true
	key, ok := q.key(ctx, step, engine, versionBins, work, argv, extra)
	if !ok || !p.unchanged() {
		return
	}
	var versions []string
	for _, b := range versionBins {
		versions = append(versions, proverVersion(ctx, b))
	}
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	p.s.stored = append(p.s.stored, ProofRecord{
		Schema: proofSchema, Key: key, Engine: engine, EngineVersion: strings.Join(versions, "\n"),
		ImageID: p.s.imageID, Slice: p.slice, Step: step,
		LimitMs: FormalTimeout.Milliseconds(), ProcessorMs: res.Processor.Milliseconds(),
	})
}

// ---- host side ------------------------------------------------------------

// ProofStore is the persistent host store: <dir>/v2/<slice>/<key>.json (CP
// 8.21e; v1 split the store by image ID, so every image rebuild started
// cold; its leftover records age out through Sweep).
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
	return filepath.Join(s.Dir, "v2", slice), true
}

// Load returns the slice's records, newest first, within the transport
// budget, for a run on the image (the image ID pins the fallback keys).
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
			json.Unmarshal(f.Record, &rec) != nil || !rec.valid(slice) || rec.Key+".json" != c.name {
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
		if !rec.valid(slice) || rec.ImageID != imageID {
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

// Delete removes one record (an audit mismatch, CP 8.21e).
func (s ProofStore) Delete(imageID, slice, key string) {
	if dir, ok := s.sliceDir(imageID, slice); ok && proofKeyRe.MatchString(key) {
		_ = os.Remove(filepath.Join(dir, key+".json"))
	}
}

// Sweep evicts records unread and unwritten for maxAge, then the oldest until
// the store is within maxBytes, and removes leftover partial writes and empty
// directories (v1, the per-image layout before CP 8.21e, and v2).
func (s ProofStore) Sweep(maxAge time.Duration, maxBytes int64, now time.Time) TidyResult {
	if s.Dir == "" {
		return TidyResult{}
	}
	return s.sweepTree(s.Dir, ".proof-", maxAge, maxBytes, now)
}

func (s ProofStore) sweepTree(root, partial string, maxAge time.Duration, maxBytes int64, now time.Time) TidyResult {
	var res TidyResult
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
		if !(strings.HasSuffix(name, ".json") || strings.HasPrefix(name, partial)) {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		if info.ModTime().Before(cutoff) || (strings.HasPrefix(name, partial) && now.Sub(info.ModTime()) > time.Hour) {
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
