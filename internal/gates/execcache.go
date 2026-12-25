package gates

import (
	"bufio"
	"bytes"
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CP 8.21e (Hecatoncheires: Gyges, the memory): execution results keyed by
// what runs. A run gate (the L4 run and sanitizer profiles, the L3 user,
// LEON3 and kernel lanes, L2 DOS) builds a program and executes it; when the
// layer's invocation misses the gate cache (an image rebuild, a gate code
// edit, a source edit), the programs are built again, and a program whose
// bytes, emulator, arguments, environment and deadline equal a stored run
// replays that run's raw output instead of executing. As with the proof
// cache (CP 7.17a), the raw output is replayed and every verdict, trace and
// note is recomputed from it by the current code. Only a run whose gate
// passed is stored; timing and size gates never execute through this path
// (L4-bench, the size probes and the coverage run read the binary or files
// this cache does not capture).
//
// The store is the gate cache's sibling (`<TARTARUS_CACHE_DIR>/exec`), so a
// fresh verification starts cold, as the CP 7.15a fresh-cache rule asks; the
// host sends the slice's records on the runner's stdin and writes back the
// new ones (the sandbox never gets a writable mount to evidence).

const (
	execSchema      = 2 // CP 9.13h: a bare lane's output holds its exit token
	execRecordLimit = 1 << 20
	execLoadBudget  = 12 << 20
	execLoadMax     = 4096
	// ExecStoreMaxAge matches the gate cache's sweep.
	ExecStoreMaxAge = GateCacheMaxAge
)

// ExecRecord is one stored program run whose gate passed.
type ExecRecord struct {
	Schema   int    `json:"schema"`
	Key      string `json:"key"`
	Slice    string `json:"slice"`
	Gate     string `json:"gate"`
	Step     string `json:"step"`
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	// Outputs are the files the run wrote that the gate reads (a serial
	// log), by their index in the spec's outputs list.
	Outputs []string `json:"outputs,omitempty"`
}

func (r ExecRecord) valid(slice string) bool {
	return r.Schema == execSchema && proofKeyRe.MatchString(r.Key) && r.Slice == slice && r.Gate != "" && r.Step != ""
}

// ExecCacheInput is what the host sends: the slice's stored runs.
type ExecCacheInput struct {
	Slice   string       `json:"slice"`
	Records []ExecRecord `json:"records"`
}

// CacheAudit is one reused result the sampled audit ran again (CP 8.21e,
// TARTARUS_CACHE_AUDIT). Kind is "exec", "proof" or "gate".
type CacheAudit struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Gate   string `json:"gate"`
	Match  bool   `json:"match"`
	Detail string `json:"detail,omitempty"`
}

// ---- runner side ----------------------------------------------------------

// ExecSession holds one runner's execution records: lookups against what the
// host sent, runs waiting for their gate's verdict, and the audit sample.
type ExecSession struct {
	slice   string
	records map[string]ExecRecord
	audit   int
	mu      sync.Mutex
	pending map[string][]ExecRecord
	stored  []ExecRecord
	hits    map[string][]string
	runs    map[string]int
	audits  []CacheAudit
}

// NewExecSession returns nil (every program runs) without host input.
//
//tartarus:closure shared
func NewExecSession(in *ExecCacheInput, auditPercent int) *ExecSession {
	if in == nil || in.Slice == "" {
		return nil
	}
	s := &ExecSession{
		slice: in.Slice, records: map[string]ExecRecord{}, audit: clampPercent(auditPercent),
		pending: map[string][]ExecRecord{}, hits: map[string][]string{}, runs: map[string]int{},
	}
	for _, r := range in.Records {
		if r.valid(in.Slice) {
			s.records[r.Key] = r
		}
	}
	return s
}

func clampPercent(p int) int {
	return min(max(p, 0), 100)
}

// auditSample reports whether one reused result is re-run (percent of 100).
func auditSample(percent int) bool {
	return percent >= 100 || percent > 0 && rand.IntN(100) < percent
}

// Commit moves the pending runs of every gate that passed into the stored
// set; the runs of a gate that failed are dropped (a failure runs again).
func (s *ExecSession) Commit(passed func(gate string) bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	gates := make([]string, 0, len(s.pending))
	for g := range s.pending {
		gates = append(gates, g)
	}
	sort.Strings(gates)
	for _, g := range gates {
		if passed(g) {
			s.stored = append(s.stored, s.pending[g]...)
		}
	}
	s.pending = map[string][]ExecRecord{}
}

// Results returns the new records, the keys reused and the audits.
func (s *ExecSession) Results() ([]ExecRecord, []string, []CacheAudit) {
	if s == nil {
		return nil, nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var hits []string
	for _, keys := range s.hits {
		hits = append(hits, keys...)
	}
	sort.Strings(hits)
	return append([]ExecRecord(nil), s.stored...), slices.Compact(hits), append([]CacheAudit(nil), s.audits...)
}

// ReuseNote is the note a gate carries when some of its programs replayed a
// stored run ("" when none did).
func (s *ExecSession) ReuseNote(gate string) string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.hits[gate])
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("reused: identical program (%d of %d run(s))", n, s.runs[gate])
}

type execSessionKey struct{}

func withExecSession(ctx context.Context, s *ExecSession) context.Context {
	if s == nil {
		return ctx
	}
	return context.WithValue(ctx, execSessionKey{}, s)
}

func execSessionFrom(ctx context.Context) *ExecSession {
	s, _ := ctx.Value(execSessionKey{}).(*ExecSession)
	return s
}

// execSpec is one program run: what runCmd takes, plus what makes the run
// keyable.
type execSpec struct {
	gate, step string
	timeout    time.Duration
	env        []string
	dir, bin   string
	args       []string
	// roots are directories whose path differs between runs (the gate's
	// temp dir, the staged slice): named by token in the key and the
	// stored output.
	roots []proofRoot
	// words are strings that differ between runs and are not paths (a
	// kernel boot's token): named by token too.
	words []proofRoot
	// exit is the token of a bare lane's exit marker (CP 9.13h): a word of
	// this run, and the program it was put in, which the key always holds.
	exit exitToken
	// derived maps an input file built for this run to the files it is
	// built from: the key takes their identities instead of its bytes (a
	// DOS floppy holds the copy time of the files mcopy put on it).
	derived map[string][]string
	// outputs are files the run writes that the gate reads afterwards.
	outputs []string
	// calls is the file, if any, in which a user-mode emulator lists the
	// program's system calls. Of it the run keeps the line of the program's end.
	calls string
	// pinned gives an input's identity outright (a kernel initramfs: the
	// archive with each program's loaded image in place of its bytes).
	pinned map[string]string
}

func (s execSpec) direct(ctx context.Context) cmdResult {
	res := runCmd(ctx, s.timeout, s.env, s.dir, s.bin, s.args...)
	if s.calls != "" {
		raw, _ := os.ReadFile(s.calls)
		if err := os.WriteFile(s.calls, exitCallRe.Find(raw), 0o600); err != nil {
			res.Err, res.ExitCode = err, -1
		}
	}
	return res
}

// exitCallRe is the system call that ends a program, as qemu's -strace lists it.
var exitCallRe = regexp.MustCompile(`(?m)^\d+ exit_group\((-?\d+)\)$`)

// endedAs reports whether the program itself ended with code, by the list of
// its system calls: an emulator that ran nothing has none (CP 9.13i).
func (s execSpec) endedAs(code int) bool {
	raw, err := os.ReadFile(s.calls)
	m := exitCallRe.FindSubmatch(raw)
	if err != nil || m == nil {
		return false
	}
	said, err := strconv.Atoi(string(m[1]))
	return err == nil && said&0xff == code
}

// threads reports a run under ThreadSanitizer (CP 9.13m). It sees one order of
// the threads, so a pass is one sample: it is neither stored nor reused.
func (s execSpec) threads() bool {
	return slices.ContainsFunc(s.env, func(kv string) bool { return strings.HasPrefix(kv, "TSAN_OPTIONS=") })
}

// runExec runs one program through the session: an exact key replays the
// stored run (and, sampled, runs it again to compare the verdict), a miss
// runs it and keeps the result pending until its gate passes.
func runExec(ctx context.Context, s execSpec) cmdResult {
	sess := execSessionFrom(ctx)
	if sess == nil || s.threads() {
		return s.direct(ctx)
	}
	sess.mu.Lock()
	sess.runs[s.gate]++
	sess.mu.Unlock()
	key, ok := s.key(ctx)
	if !ok {
		return s.direct(ctx)
	}
	sess.mu.Lock()
	rec, hit := sess.records[key]
	hit = hit && rec.Step == s.step && rec.Gate == s.gate
	sess.mu.Unlock()
	if hit {
		replayed, err := s.replay(rec)
		if err == nil {
			if !auditSample(sess.audit) {
				sess.mu.Lock()
				if !slices.Contains(sess.hits[s.gate], key) {
					sess.hits[s.gate] = append(sess.hits[s.gate], key)
				}
				sess.mu.Unlock()
				return replayed
			}
			// The audit: run again and compare the verdict; the fresh run
			// is what the gate sees.
			stored := s.verdict(replayed)
			fresh := s.direct(ctx)
			now := s.verdict(fresh)
			sess.mu.Lock()
			sess.audits = append(sess.audits, CacheAudit{Kind: "exec", Key: key, Gate: s.gate, Match: stored == now, Detail: auditDetail(stored, now)})
			if stored == now && !slices.Contains(sess.hits[s.gate], key) {
				sess.hits[s.gate] = append(sess.hits[s.gate], key) // a confirmed record stays fresh
			}
			sess.mu.Unlock()
			return fresh
		}
	}
	res := s.direct(ctx)
	if res.TimedOut || res.Signaled || (res.Err != nil && res.ExitCode == -1) || ctx.Err() != nil {
		return res
	}
	if again, ok := s.key(ctx); !ok || again != key {
		return res
	}
	rec = ExecRecord{
		Schema: execSchema, Key: key, Slice: sess.slice, Gate: s.gate, Step: s.step,
		ExitCode: res.ExitCode, Stdout: s.normalize(res.Stdout), Stderr: s.normalize(res.Stderr),
	}
	size := len(rec.Stdout) + len(rec.Stderr)
	for _, out := range s.outputs {
		raw, err := os.ReadFile(out)
		if err != nil && !os.IsNotExist(err) {
			return res
		}
		rec.Outputs = append(rec.Outputs, s.normalize(string(raw)))
		size += len(raw)
	}
	if size > execRecordLimit {
		return res
	}
	sess.mu.Lock()
	sess.pending[s.gate] = append(sess.pending[s.gate], rec)
	sess.mu.Unlock()
	return res
}

// replay writes the stored outputs back and returns the stored result.
func (s execSpec) replay(rec ExecRecord) (cmdResult, error) {
	if len(rec.Outputs) != len(s.outputs) {
		return cmdResult{}, fmt.Errorf("exec record %s: %d outputs, want %d", rec.Key, len(rec.Outputs), len(s.outputs))
	}
	for i, out := range s.outputs {
		if err := os.WriteFile(out, []byte(s.restore(rec.Outputs[i])), 0o600); err != nil {
			return cmdResult{}, err
		}
	}
	return cmdResult{ExitCode: rec.ExitCode, Stdout: s.restore(rec.Stdout), Stderr: s.restore(rec.Stderr)}, nil
}

// verdict is what the audit compares: how the run ended and every trace
// line it printed (stdout and the output files), the facts the gates judge.
// execVerdictMarkers are the sanitizer reports a gate reads from a run's
// output (layer4.go): part of the audit's verdict, wherever they appear.
var execVerdictMarkers = []string{
	"ERROR: AddressSanitizer", "ERROR: LeakSanitizer", "runtime error:",
	"WARNING: MemorySanitizer", "WARNING: ThreadSanitizer", "TypeSanitizer:",
}

func (s execSpec) verdict(res cmdResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "exit=%d timeout=%t signal=%s\n", res.ExitCode, res.TimedOut, res.SignalName)
	for _, m := range execVerdictMarkers {
		if strings.Contains(res.Stdout, m) || strings.Contains(res.Stderr, m) {
			fmt.Fprintf(&b, "report %q\n", m)
		}
	}
	for _, l := range ExtractDiffLines(res.Stdout) {
		b.WriteString(s.normalize(l) + "\n")
	}
	for i, out := range s.outputs {
		raw, _ := os.ReadFile(out)
		fmt.Fprintf(&b, "output %d:\n", i)
		for _, l := range ExtractDiffLines(strings.ReplaceAll(string(raw), "\r\n", "\n")) {
			b.WriteString(s.normalize(l) + "\n")
		}
	}
	return b.String()
}

func auditDetail(stored, now string) string {
	if stored == now {
		return ""
	}
	first := func(s string) string {
		line, _, _ := strings.Cut(s, "\n")
		return line
	}
	return fmt.Sprintf("stored %q, now %q", first(stored), first(now))
}

func (s execSpec) tokens() []proofRoot {
	all := append(append([]proofRoot(nil), s.roots...), s.words...)
	if s.exit.text != "" {
		all = append(all, proofRoot{"exit-token", s.exit.text})
	}
	sort.SliceStable(all, func(i, j int) bool { return len(all[i].path) > len(all[j].path) })
	return all
}

func (s execSpec) normalize(text string) string {
	for _, r := range s.tokens() {
		if r.path != "" {
			text = strings.ReplaceAll(text, r.path, "<<"+r.token+">>")
		}
	}
	return text
}

func (s execSpec) restore(text string) string {
	for _, r := range s.tokens() {
		if r.path != "" {
			text = strings.ReplaceAll(text, "<<"+r.token+">>", r.path)
		}
	}
	return text
}

func (s execSpec) underRoot(path string) bool {
	for _, r := range s.roots {
		if r.path != "" && (path == r.path || strings.HasPrefix(path, r.path+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

// execKeyInput is everything that can change a program run's output. A field
// the run does not use is still keyed (an over-complete key costs a miss,
// never a wrong reuse).
type execKeyInput struct {
	Schema  int               `json:"schema"`
	Step    string            `json:"step"`
	Timeout string            `json:"timeout"`
	Dir     string            `json:"dir"`
	Bin     string            `json:"bin"`
	Args    []string          `json:"args"`
	Env     []string          `json:"env"`
	Inputs  map[string]string `json:"inputs"`
	Outputs []string          `json:"outputs"`
	Host    string            `json:"host"`
}

// execEnvSkip are environment variables that differ between containers of
// the same configuration and no program reads (docker sets HOSTNAME to the
// container ID).
var execEnvSkip = map[string]bool{"HOSTNAME": true}

// key is the run's key: the program, emulator and every file the argv or
// the environment names, by content and (for a dynamic ELF) the libraries
// its loader maps; the argv, environment, directory and deadline.
func (s execSpec) key(ctx context.Context) (string, bool) {
	in := execKeyInput{
		Schema: execSchema, Step: s.step, Timeout: s.timeout.String(), Dir: s.normalize(s.dir),
		Inputs: map[string]string{}, Host: runtime.GOARCH,
	}
	if s.exit.text != "" {
		if s.exit.program == "" {
			return "", false
		}
		in.Inputs["<<exit-program>>"] = s.exit.program
	}
	bin := s.bin
	if !filepath.IsAbs(bin) {
		p, err := exec.LookPath(bin)
		if err != nil {
			return "", false
		}
		bin = p
	}
	id, ok := s.identity(ctx, bin)
	if !ok {
		return "", false
	}
	in.Bin = s.normalize(bin) + "@" + id
	for _, a := range s.args {
		in.Args = append(in.Args, s.normalize(a))
		for _, path := range argPaths(a) {
			if !s.addInput(ctx, in.Inputs, path) {
				return "", false
			}
		}
	}
	// The whole environment the program sees is keyed by value (in the
	// sandbox it is set by the image and the docker arguments); a path the
	// gate passes itself (a sanitizer's symbolizer) is keyed by content too.
	seen := map[string]string{}
	for _, kv := range append(os.Environ(), s.env...) {
		k, v, _ := strings.Cut(kv, "=")
		if !execEnvSkip[k] {
			seen[k] = v // later entries win, as exec does
		}
	}
	for k, v := range seen {
		in.Env = append(in.Env, k+"="+s.normalize(v))
	}
	sort.Strings(in.Env)
	for _, kv := range s.env {
		if _, v, _ := strings.Cut(kv, "="); filepath.IsAbs(v) && !s.addInput(ctx, in.Inputs, v) {
			return "", false
		}
	}
	for _, out := range s.outputs {
		in.Outputs = append(in.Outputs, s.normalize(out))
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), true
}

// argPaths are the paths an argument may name: itself, a "file:" operand
// (a QEMU serial port) and the "file=" field of a comma list (a QEMU drive).
func argPaths(a string) []string {
	out := []string{a}
	if rest, ok := strings.CutPrefix(a, "file:"); ok {
		out = append(out, rest)
	}
	// "file=<path>" fields and any "<opt>=<absolute path>" operand
	// ("--kernel=/x", "if=/y,file=/z").
	for _, part := range strings.Split(a, ",") {
		if _, rest, ok := strings.Cut(part, "="); ok && (strings.HasPrefix(part, "file=") || filepath.IsAbs(rest)) {
			out = append(out, rest)
		}
	}
	return out
}

// addInput keys one named path: absent paths (an output not written yet, a
// flag) add nothing; a derived file adds its sources; a file its identity;
// a directory its tree.
func (s execSpec) addInput(ctx context.Context, inputs map[string]string, path string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.dir, path)
	}
	path = filepath.Clean(path)
	name := s.normalize(path)
	if _, done := inputs[name]; done {
		return true
	}
	if srcs, ok := s.derived[path]; ok {
		var parts []string
		for _, src := range srcs {
			if !filepath.IsAbs(src) {
				p, err := exec.LookPath(src)
				if err != nil {
					return false
				}
				src = p
			}
			id, ok := s.identity(ctx, src)
			if !ok {
				return false
			}
			parts = append(parts, s.normalize(src)+"@"+id)
		}
		inputs[name] = "derived:" + strings.Join(parts, ";")
		return true
	}
	if slices.Contains(s.outputs, path) {
		return true
	}
	if id, ok := s.pinned[path]; ok {
		inputs[name] = "pinned:" + id
		return true
	}
	info, err := os.Stat(path)
	if err != nil {
		return true
	}
	switch {
	case info.Mode().IsRegular():
		id, ok := s.identity(ctx, path)
		if !ok {
			return false
		}
		inputs[name] = id
	case info.IsDir():
		d, err := execTree(path, !s.underRoot(path))
		if err != nil {
			return false
		}
		inputs[name] = "tree:" + d
	}
	return true
}

// identity is a file's content digest, plus, for a dynamic ELF of the host's
// machine, every library its loader maps (ldd), plus, for a QEMU binary, its
// firmware and data directory.
func (s execSpec) identity(ctx context.Context, path string) (string, bool) {
	if !s.underRoot(path) {
		if v, ok := execIdentities.Load(path); ok {
			return v.(string), v.(string) != ""
		}
	}
	id, ok := fileIdentity(ctx, path)
	if !s.underRoot(path) {
		if !ok {
			id = ""
		}
		execIdentities.Store(path, id)
	}
	return id, ok
}

// execIdentities memoizes the identity of files outside every root (the
// image's tools: they cannot change during one runner process).
var execIdentities sync.Map

func fileIdentity(ctx context.Context, path string) (string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	d := ImageDigest(maskTempDirs(raw))
	parts := []string{d}
	if libs, ok := elfLibraries(ctx, path); !ok {
		return "", false
	} else {
		for _, lib := range libs {
			ld, err := fileSHA256(lib)
			if err != nil {
				return "", false
			}
			parts = append(parts, lib+"="+ld)
		}
	}
	if strings.HasPrefix(filepath.Base(path), "qemu-") {
		data := filepath.Join(filepath.Dir(filepath.Dir(path)), "share", "qemu")
		if info, err := os.Stat(data); err == nil && info.IsDir() {
			t, err := execTree(data, true)
			if err != nil {
				return "", false
			}
			parts = append(parts, "qemu-data="+t)
		}
	}
	return strings.Join(parts, ","), true
}

// ImageDigest is the SHA-256 of what a loader maps from an ELF file (CP
// 8.21e): the ELF header's identity fields, every program header (all but
// its file offset) and the file bytes of every segment, with the GNU
// build-id note zeroed. Sections no loader maps (symbols, debug info, the
// file names a temp build path leaves in them) and the build-id, which the
// linker computes over the whole file, are not part of it, so a rebuild in
// another temp directory gives the same digest; any instruction or data
// change does not. A file that is not an ELF, or one that does not parse,
// is digested whole ("raw:" prefix, so the two kinds never collide).
func ImageDigest(raw []byte) string {
	if d, ok := elfImageDigest(raw); ok {
		return "elf:" + d
	}
	sum := sha256.Sum256(raw)
	return "raw:" + hex.EncodeToString(sum[:])
}

func elfImageDigest(raw []byte) (string, bool) {
	f, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return "", false
	}
	defer f.Close()
	// Zero every build-id descriptor that a note segment holds.
	img := append([]byte(nil), raw...)
	for _, p := range f.Progs {
		if p.Type != elf.PT_NOTE || p.Off+p.Filesz > uint64(len(img)) {
			continue
		}
		zeroBuildID(img[p.Off:p.Off+p.Filesz], f.ByteOrder, p.Align)
	}
	h := sha256.New()
	// e_flags (the ARM float ABI, the MIPS ISA level) is not in
	// elf.FileHeader: read it from the header bytes.
	flagsOff := 0x24
	if f.Class == elf.ELFCLASS64 {
		flagsOff = 0x30
	}
	var eflags []byte
	if len(raw) >= flagsOff+4 {
		eflags = raw[flagsOff : flagsOff+4]
	}
	fmt.Fprintf(h, "class=%v data=%v osabi=%v abiversion=%d machine=%v type=%v entry=%#x flags=%x\n",
		f.Class, f.Data, f.OSABI, f.ABIVersion, f.Machine, f.Type, f.Entry, eflags)
	for _, p := range f.Progs {
		fmt.Fprintf(h, "ph type=%v flags=%v vaddr=%#x paddr=%#x filesz=%#x memsz=%#x align=%#x\n",
			p.Type, p.Flags, p.Vaddr, p.Paddr, p.Filesz, p.Memsz, p.Align)
		if p.Filesz == 0 {
			continue
		}
		if p.Off+p.Filesz > uint64(len(img)) || p.Off+p.Filesz < p.Off {
			return "", false
		}
		h.Write(img[p.Off : p.Off+p.Filesz])
	}
	return hex.EncodeToString(h.Sum(nil)), true
}

// zeroBuildID zeroes the descriptor of each NT_GNU_BUILD_ID note in a note
// segment's bytes.
func zeroBuildID(seg []byte, order interface{ Uint32([]byte) uint32 }, align uint64) {
	pad := uint64(4)
	if align == 8 {
		pad = 8
	}
	round := func(n uint64) uint64 { return (n + pad - 1) &^ (pad - 1) }
	for off := uint64(0); off+12 <= uint64(len(seg)); {
		namesz := uint64(order.Uint32(seg[off:]))
		descsz := uint64(order.Uint32(seg[off+4:]))
		typ := order.Uint32(seg[off+8:])
		name := off + 12
		desc := name + round(namesz)
		end := desc + round(descsz)
		if namesz > uint64(len(seg)) || descsz > uint64(len(seg)) || desc+descsz > uint64(len(seg)) {
			return
		}
		if typ == 3 && namesz == 4 && string(seg[name:name+3]) == "GNU" {
			clear(seg[desc : desc+descsz])
		}
		if end <= off {
			return
		}
		off = end
	}
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// elfLibraries returns the libraries the loader maps for a dynamic ELF of
// the host's machine (the loader's --list paths, loader included). A non-ELF
// file, a static ELF or another machine's ELF (run by a user-mode emulator
// whose -L tree the argv names) has none. A dynamic native ELF whose
// libraries cannot be listed is not keyable.
func elfLibraries(ctx context.Context, path string) ([]string, bool) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, true
	}
	interp := ""
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			raw, err := io.ReadAll(p.Open())
			if err != nil {
				f.Close()
				return nil, false
			}
			interp = strings.TrimRight(string(raw), "\x00")
		}
	}
	native := f.Machine == hostMachine()
	f.Close()
	if interp == "" || !native {
		return nil, true
	}
	// The program's own loader lists what it maps (glibc's and musl's
	// loaders both take --list; glibc's ldd cannot read a musl program).
	res := runCmd(ctx, 20*time.Second, nil, "", interp, "--list", path)
	if res.ExitCode != 0 {
		return nil, false
	}
	interpReal, err := filepath.EvalSymlinks(interp)
	if err != nil {
		return nil, false
	}
	var libs []string
	sc := bufio.NewScanner(bytes.NewBufferString(res.Stdout))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.Contains(line, "not found") {
			return nil, false
		}
		if _, after, ok := strings.Cut(line, "=> "); ok {
			line = after
		}
		lib, _, _ := strings.Cut(line, " ")
		if filepath.IsAbs(lib) {
			libs = append(libs, lib)
		}
	}
	libs = append(libs, interp, interpReal)
	sort.Strings(libs)
	return slices.Compact(libs), true
}

func hostMachine() elf.Machine {
	switch runtime.GOARCH {
	case "amd64":
		return elf.EM_X86_64
	case "arm64":
		return elf.EM_AARCH64
	case "386":
		return elf.EM_386
	}
	return elf.EM_NONE
}

// execTrees memoizes trees outside every root.
var execTrees sync.Map

// execTree digests a directory: relative path, mode and content of each
// entry, following symbolic links (QEMU's data directory links firmware
// from other packages), so the content read is the content keyed.
func execTree(dir string, memo bool) (string, error) {
	if memo {
		if v, ok := execTrees.Load(dir); ok {
			return v.(string), nil
		}
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	var walk func(real, rel string, depth int) error
	walk = func(real, rel string, depth int) error {
		if depth > 32 {
			return fmt.Errorf("exec tree %s: too deep", dir)
		}
		entries, err := os.ReadDir(real)
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := filepath.Join(real, e.Name())
			r := filepath.ToSlash(filepath.Join(rel, e.Name()))
			info, err := os.Stat(p)
			if err != nil {
				// A dangling link names nothing the run can read.
				if err := enc.Encode([]any{r, "dangling"}); err != nil {
					return err
				}
				continue
			}
			if err := enc.Encode([]any{r, info.Mode() & (fs.ModeDir | fs.ModePerm)}); err != nil {
				return err
			}
			switch {
			case info.IsDir():
				if err := walk(p, r, depth+1); err != nil {
					return err
				}
			case info.Mode().IsRegular():
				d, err := fileSHA256(p)
				if err != nil {
					return err
				}
				if err := enc.Encode(d); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(dir, ".", 0); err != nil {
		return "", err
	}
	d := hex.EncodeToString(h.Sum(nil))
	if memo {
		execTrees.Store(dir, d)
	}
	return d, nil
}

// ---- host side ------------------------------------------------------------

// ExecStore is the host's store of execution records: <dir>/v1/<slice>/<key>.json.
type ExecStore struct{ Dir string }

// DefaultExecStore sits beside the gate cache (TARTARUS_CACHE_DIR or
// ~/.cache/tartarus): a fresh verification's cache dir starts it empty.
// TARTARUS_EXEC_CACHE=off turns it off.
func DefaultExecStore() ExecStore {
	if strings.EqualFold(os.Getenv("TARTARUS_EXEC_CACHE"), "off") {
		return ExecStore{}
	}
	g := DefaultGateCache()
	if g.Dir == "" {
		return ExecStore{}
	}
	return ExecStore{Dir: filepath.Join(filepath.Dir(g.Dir), "exec")}
}

func (s ExecStore) sliceDir(slice string) (string, bool) {
	if s.Dir == "" || !proofNameRe.MatchString(slice) || slice == "." || slice == ".." {
		return "", false
	}
	return filepath.Join(s.Dir, "v1", slice), true
}

type execFile struct {
	Version int
	Digest  [32]byte
	Record  json.RawMessage
}

// Load returns the slice's records, newest first, within the transport budget.
func (s ExecStore) Load(slice string) *ExecCacheInput {
	dir, ok := s.sliceDir(slice)
	if !ok {
		return nil
	}
	in := &ExecCacheInput{Slice: slice, Records: []ExecRecord{}}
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
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && info.Size() <= execRecordLimit+4096 {
			cands = append(cands, cand{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod.After(cands[j].mod) })
	total := 0
	for _, c := range cands {
		if len(in.Records) >= execLoadMax {
			break
		}
		raw, err := os.ReadFile(filepath.Join(dir, c.name))
		if err != nil || len(raw) > execRecordLimit+4096 {
			continue
		}
		var f execFile
		var rec ExecRecord
		if json.Unmarshal(raw, &f) != nil || f.Version != execSchema || sha256.Sum256(f.Record) != f.Digest ||
			json.Unmarshal(f.Record, &rec) != nil || !rec.valid(slice) || rec.Key+".json" != c.name {
			continue
		}
		if total+len(raw) > execLoadBudget {
			break
		}
		total += len(raw)
		in.Records = append(in.Records, rec)
	}
	return in
}

// Save writes new records and refreshes the ones reused.
func (s ExecStore) Save(slice string, records []ExecRecord, hits []string) {
	dir, ok := s.sliceDir(slice)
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
		if !rec.valid(slice) {
			continue
		}
		payload, err := json.Marshal(rec)
		if err != nil || len(payload) > execRecordLimit+2048 {
			continue
		}
		raw, err := json.Marshal(execFile{Version: execSchema, Digest: sha256.Sum256(payload), Record: payload})
		if err != nil || os.MkdirAll(dir, 0o700) != nil {
			continue
		}
		f, err := os.CreateTemp(dir, ".exec-*")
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

// Delete removes one record (an audit mismatch).
func (s ExecStore) Delete(slice, key string) {
	if dir, ok := s.sliceDir(slice); ok && proofKeyRe.MatchString(key) {
		_ = os.Remove(filepath.Join(dir, key+".json"))
	}
}

// Sweep evicts records unread and unwritten for maxAge.
func (s ExecStore) Sweep(maxAge time.Duration, now time.Time) TidyResult {
	if s.Dir == "" {
		return TidyResult{}
	}
	return ProofStore{Dir: s.Dir}.sweepTree(filepath.Join(s.Dir, "v1"), ".exec-", maxAge, 1<<62, now)
}

// ExecLogLine is the host's one-line account of the exec cache and the audit
// for a check (stderr, with TARTARUS_CACHE_LOG or TARTARUS_PROOF_LOG=1).
func ExecLogLine(slice string, sent *ExecCacheInput, r VerifyCacheResponse) string {
	n := 0
	if sent != nil {
		n = len(sent.Records)
	}
	if n == 0 && len(r.ExecRecords) == 0 && len(r.Audits) == 0 {
		return ""
	}
	mismatches := 0
	for _, a := range r.Audits {
		if !a.Match {
			mismatches++
		}
	}
	return fmt.Sprintf("exec cache: %s: %d record(s) sent, %d reused, %d stored; cache audit: %d re-run, %d mismatch(es)",
		slice, n, len(r.ExecHits), len(r.ExecRecords), len(r.Audits), mismatches)
}

// tempDirRand is the random part of a fixed-length temp directory name
// (CP 8.21e): "x" and 16 lowercase hex digits after the prefix.
var tempDirRand = regexp.MustCompile(`tartarus-[a-z0-9-]*-x[0-9a-f]{16}`)

// mkdirTempFixed is os.MkdirTemp(os.TempDir(), prefix+"-x<16 hex>") with a
// random part of fixed length. A build in such a directory can leave its
// path in the program (a sanitizer's source-location strings), so a rebuild
// in another one keeps the same layout; maskTempDirs then makes the two
// programs' bytes equal for keying.
func mkdirTempFixed(prefix string) (string, error) {
	for range 100 {
		var b [8]byte
		if _, err := crand.Read(b[:]); err != nil {
			return "", err
		}
		dir := filepath.Join(os.TempDir(), prefix+"-x"+hex.EncodeToString(b[:]))
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("mkdirTempFixed %s: no free name", prefix)
}

// maskTempDirs replaces the random part of every fixed-length temp
// directory name in raw with x's (same length, so nothing moves).
func maskTempDirs(raw []byte) []byte {
	return tempDirRand.ReplaceAllFunc(raw, func(m []byte) []byte {
		out := append([]byte(nil), m...)
		for i := len(out) - 16; i < len(out); i++ {
			out[i] = 'x'
		}
		return out
	})
}
