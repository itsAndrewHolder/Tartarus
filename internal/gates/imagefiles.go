package gates

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/confine"
	"github.com/itsAndrewHolder/Tartarus/internal/linttool"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

// CP 9.13e (docs/gate-keys.md §1): what a gate can read in the image. The key
// of a verify invocation holds the content of those files instead of the
// image's ID, so a change to one tool runs only the gates that read it.
//
// The list is kept the other way round. imageParts names the few tools that
// only some gates use; every other file of the image, known or not, is in the
// part "base", which every gate reads. A file nobody thought of is therefore in
// every key. What an invocation leaves out it also cannot open: its tools run
// in a domain that denies those parts (internal/confine). Names, modes and
// owners of all files, left-out ones included, are in every key too.

// imagePart is a tool only some gates use: files, or whole directories.
type imagePart struct {
	name  string
	paths []string
}

const (
	partBase    = "base"
	partLint    = "lint"
	partCore    = "core"
	partStyle   = "style"
	partWatcom  = "watcom"
	partDOS     = "dos"
	partQemu386 = "qemu-i386"
	partLeon    = "leon"
	partKernels = "kernels"
	partWindows = "windows"
	partProver  = "prover"
)

var imageParts = []imagePart{
	{partLint, []string{"/usr/local/bin/tartarus-lint"}},
	{partCore, []string{"/usr/local/bin/tartarus-core", "/usr/local/bin/tartarus-cscan"}},
	{partStyle, []string{"/usr/bin/cppcheck", "/usr/lib/x86_64-linux-gnu/cppcheck", "/usr/lib/llvm-20/bin/clang-tidy", "/opt/tartarus/clang-tidy.yaml"}},
	{partWatcom, []string{"/opt/watcom"}},
	{partDOS, []string{"/opt/tartarus/dos"}},
	{partQemu386, []string{"/usr/bin/qemu-system-i386"}},
	{partLeon, []string{"/usr/bin/qemu-system-sparc"}},
	{partKernels, []string{"/opt/tartarus/kernels", "/usr/bin/qemu-system-sparc64"}},
	{partWindows, []string{"/usr/x86_64-w64-mingw32", "/usr/share/mingw-w64", "/usr/lib/gcc/x86_64-w64-mingw32"}},
	{partProver, []string{"/usr/bin/cbmc", "/usr/bin/goto-cc", "/usr/bin/goto-instrument", "/usr/bin/goto-analyzer"}},
}

// invocationReads gives, for each narrowed invocation, the parts it reads
// besides base. An invocation that is not here keeps the whole image in its
// key: exec-oracle runs the slice's own shell commands, and the whole reports
// (verify, verify-fast, verify-only) are built from everything.
//
// partLint is listed only where the gate is tartarus-lint's own verdict. Layers
// 2 to 5 build from its answers, which a stored result records (LintUse).
var invocationReads = map[string][]string{
	"core-lock":      {partCore},
	"layer1-tools":   {partStyle},
	"layer1":         {partLint, partCore, partWatcom, partWindows},
	"layer2":         {partWatcom, partDOS, partQemu386},
	"layer3":         {partLeon},
	"layer3-kernel":  {partKernels, partQemu386},
	"layer3-sparc64": {},
	"layer4":         {partWatcom, partWindows},
	"layer5":         {partProver},
}

// lintAnswered are the narrowed invocations that use tartarus-lint's answers.
var lintAnswered = map[string]bool{
	"layer2": true, "layer3": true, "layer3-kernel": true, "layer3-sparc64": true, "layer4": true, "layer5": true,
}

// deniedPaths are the files an invocation's tools must not open, nil when it is
// not narrowed.
func deniedPaths(invocation string) []string {
	reads, ok := invocationReads[invocation]
	if !ok {
		return nil
	}
	var out []string
	for _, p := range imageParts {
		if !slices.Contains(reads, p.name) {
			out = append(out, p.paths...)
		}
	}
	return out
}

// partOf is the part an image path belongs to.
func partOf(path string) string {
	for _, p := range imageParts {
		for _, root := range p.paths {
			if path == root || strings.HasPrefix(path, root+"/") {
				return p.name
			}
		}
	}
	return partBase
}

// ImageFiles is the content of an image by part.
type ImageFiles struct {
	// Names covers every path with its type, mode, owner and link target.
	Names string `json:"names"`
	// Parts covers the content of each part's files.
	Parts map[string]string `json:"parts"`
	// Config is the image's configuration as a container sees it (docker).
	Config string `json:"config"`
	Files  int    `json:"files"`
}

// isSHA256 reports whether s is a sha256 in lowercase hex.
func isSHA256(s string) bool {
	return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == ""
}

// Valid reports whether every part has a digest.
func (f *ImageFiles) Valid() bool {
	if f == nil || !isSHA256(f.Names) || !isSHA256(f.Config) || !isSHA256(f.Parts[partBase]) || len(f.Parts) != len(imageParts)+1 {
		return false
	}
	for _, p := range imageParts {
		if !isSHA256(f.Parts[p.name]) {
			return false
		}
	}
	return true
}

// LintTool is the content of tartarus-lint.
func (f *ImageFiles) LintTool() string {
	if f == nil {
		return ""
	}
	return f.Parts[partLint]
}

// forGate is what the key of a narrowed invocation holds in place of the image
// ID; "" when the invocation is not narrowed.
func (f *ImageFiles) forGate(invocation string) string {
	reads, ok := invocationReads[invocation]
	if !ok || !f.Valid() {
		return ""
	}
	parts := append([]string{partBase}, reads...)
	slices.Sort(parts)
	h := sha256.New()
	fmt.Fprintf(h, "names %s\nconfig %s\n", f.Names, f.Config)
	for _, p := range parts {
		fmt.Fprintf(h, "%s %s\n", p, f.Parts[p])
	}
	return "files:" + hex.EncodeToString(h.Sum(nil))
}

// ImageFileEntry is one file as WalkImage saw it (runner image-files --list).
type ImageFileEntry struct {
	Path string `json:"path"`
	Part string `json:"part"`
	Sum  string `json:"sum"`
}

// WalkImage digests every file below root, as the user the gates run as. Mount
// points are not the image's (the slice, /proc, the runner) and are left out
// whole; they are keyed on their own. A file this user can neither read nor run
// is closed to every gate: its mode, owner and size count. One that can be run
// but not read, or a directory that can be searched but not listed, is an
// error, so no gate is narrowed. list, when not nil, gets every file.
func WalkImage(ctx context.Context, root string, mounts []string, list func(ImageFileEntry)) (*ImageFiles, error) {
	type file struct {
		path, rel, sum string
	}
	var files []*file
	names := sha256.New()
	enc := json.NewEncoder(names)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		rel := "/" + strings.TrimPrefix(strings.TrimPrefix(path, root), "/")
		if err != nil {
			if d != nil && d.IsDir() && errors.Is(err, fs.ErrPermission) {
				if canExecute(path) {
					return fmt.Errorf("%s can be searched but not listed: its files cannot be known", rel)
				}
				return enc.Encode([]any{rel, "closed directory"})
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path != root && slices.Contains(mounts, path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		uid, gid, rdev, ok := fileOwner(info)
		if !ok {
			return fmt.Errorf("%s: no owner", path)
		}
		line := []any{rel, info.Mode(), uid, gid}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			line = append(line, link)
		case info.Mode()&os.ModeDevice != 0:
			line = append(line, rdev)
		case info.Mode().IsRegular():
			files = append(files, &file{path: path, rel: rel})
		}
		return enc.Encode(line)
	})
	if err != nil {
		return nil, fmt.Errorf("image files: %w", err)
	}

	next := make(chan *file)
	errs := make(chan error, 1)
	var wg sync.WaitGroup
	for range max(runtime.GOMAXPROCS(0), 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 256<<10)
			for f := range next {
				sum, err := fileSum(f.path, buf)
				if err != nil {
					select {
					case errs <- err:
					default:
					}
				}
				f.sum = sum
			}
		}()
	}
	for _, f := range files {
		next <- f
	}
	close(next)
	wg.Wait()
	select {
	case err := <-errs:
		return nil, fmt.Errorf("image files: %w", err)
	default:
	}

	sums := map[string]io.Writer{}
	digest := map[string]func() string{}
	for _, name := range partNames() {
		h := sha256.New()
		sums[name] = h
		digest[name] = func() string { return hex.EncodeToString(h.Sum(nil)) }
	}
	for _, f := range files {
		part := partOf(f.rel)
		if err := json.NewEncoder(sums[part]).Encode([]string{f.rel, f.sum}); err != nil {
			return nil, err
		}
		if list != nil {
			list(ImageFileEntry{f.rel, part, f.sum})
		}
	}
	out := &ImageFiles{Names: hex.EncodeToString(names.Sum(nil)), Parts: map[string]string{}, Files: len(files)}
	for name, d := range digest {
		out.Parts[name] = d()
	}
	return out, nil
}

func partNames() []string {
	names := []string{partBase}
	for _, p := range imageParts {
		names = append(names, p.name)
	}
	return names
}

func fileSum(path string, buf []byte) (string, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrPermission) {
		if canExecute(path) {
			return "", fmt.Errorf("%s can be run but not read: its content cannot be known", path)
		}
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("closed file of %d bytes", info.Size()), nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, struct{ io.Reader }{f}, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// MountPoints reads the mount points of /proc/self/mountinfo, the root left out.
func MountPoints() ([]string, error) {
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 5 {
			return nil, fmt.Errorf("malformed mountinfo line %q", sc.Text())
		}
		// The kernel writes a space, tab, newline and backslash in octal.
		p := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(f[4])
		if p != "/" {
			out = append(out, p)
		}
	}
	return out, sc.Err()
}

// domains are the confinement domains of one runner process: one per set of
// denied paths, made on first use and kept to the end of the process.
type domains struct {
	mu   sync.Mutex
	made map[string]*confine.Domain
	err  error
}

var processDomains domains

func (d *domains) get(denied []string) (*confine.Domain, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err != nil {
		return nil, d.err
	}
	key := strings.Join(denied, "\n")
	if dom, ok := d.made[key]; ok {
		return dom, nil
	}
	dom, err := confine.New(denied)
	if err != nil {
		d.err = err
		return nil, err
	}
	if d.made == nil {
		d.made = map[string]*confine.Domain{}
	}
	d.made[key] = dom
	return dom, nil
}

// nativeTopic names the answers the native assertion staging was built from.
const nativeTopic = "native"

// formalTopic names those of Layer 5's staging in one assertion form.
func formalTopic(form opencode.FormalAssertForm) string { return "formal:" + string(form) }

// mkdirTempRand is the random end of an os.MkdirTemp name of ours in a path.
var mkdirTempRand = regexp.MustCompile(`(/tartarus-[a-z0-9-]*-)[0-9]+/`)

// maskAnswer removes the random parts of our temporary directories' names from
// an answer: the same question about the same files is asked in a new
// directory each time.
func maskAnswer(raw []byte) []byte {
	return mkdirTempRand.ReplaceAll(maskTempDirs(raw), []byte("${1}x/"))
}

// lintDomain is the domain tartarus-lint runs in for an invocation that only
// uses its answers: the invocation's, with the tool itself allowed.
func lintDomain(denied []string) (*confine.Domain, error) {
	return processDomains.get(slices.DeleteFunc(slices.Clone(denied), func(p string) bool { return partOf(p) == partLint }))
}

// nativeLintLog is the log of the native staging, which Layers 2 to 4 share: its
// tool can open what each of them can.
func nativeLintLog() (*linttool.Log, error) {
	var denied []string
	for _, p := range imageParts {
		denied = append(denied, p.paths...)
	}
	dom, err := lintDomain(denied)
	if err != nil {
		return nil, err
	}
	return linttool.NewLog(dom, maskAnswer), nil
}

// confineInvocation puts an invocation's tools into the domain its narrowed key
// assumes and starts the record of tartarus-lint's answers (nil when the
// invocation uses none). confined is false for an invocation that is not
// narrowed and on a kernel without Landlock; its result is stored under the
// image's ID.
func confineInvocation(ctx context.Context, name string, a invocationArgs) (_ context.Context, lint *linttool.Log, confined bool) {
	if _, narrowed := invocationReads[name]; !narrowed || a.opts.LintTool == "" {
		return ctx, nil, false
	}
	denied := deniedPaths(name)
	dom, err := processDomains.get(denied)
	if err != nil {
		return ctx, nil, false
	}
	if !lintAnswered[name] {
		return confine.With(ctx, dom), nil, true
	}
	lintDom, err := lintDomain(denied)
	if err != nil {
		return ctx, nil, false
	}
	lint = linttool.NewLog(lintDom, maskAnswer)
	return linttool.With(confine.With(ctx, dom), lint, ""), lint, true
}

// LintUse is what a stored result of Layers 2 to 5 took from tartarus-lint: the
// tool that answered and a digest of its answers per topic.
type LintUse struct {
	Tool    string            `json:"tool"`
	Answers map[string]string `json:"answers"`
}

// usesNativeStaging says which invocations build from the staged tree
// prepareVerify made (Layer 5 stages its own).
func usesNativeStaging(name string) bool { return lintAnswered[name] && name != "layer5" }

// lintUse is the record of an invocation that just ran.
func lintUse(name string, a invocationArgs, log *linttool.Log) *LintUse {
	if log == nil {
		return nil
	}
	answers := log.Answers()
	if usesNativeStaging(name) {
		answers[nativeTopic] = a.nativeLint
	}
	return &LintUse{Tool: a.opts.LintTool, Answers: answers}
}

// stillAnswered asks the present tartarus-lint every question a stored result
// was built from and reports whether it gives the same answers. The result is
// then the one a fresh run would give: the rest of its key is equal.
func stillAnswered(ctx context.Context, name string, a invocationArgs, was LintUse) bool {
	if a.opts.LintTool == "" || len(was.Answers) == 0 {
		return false
	}
	topics := make([]string, 0, len(was.Answers))
	for topic := range was.Answers {
		topics = append(topics, topic)
	}
	slices.Sort(topics)
	for _, topic := range topics {
		var now string
		if topic == nativeTopic {
			now = a.nativeLint
		} else {
			askCtx, log, ok := confineInvocation(ctx, name, a)
			if !ok || log == nil || !askTopic(linttool.Topic(askCtx, topic), topic, a) {
				return false
			}
			now = log.Answers()[topic]
		}
		if now == "" || now != was.Answers[topic] {
			return false
		}
	}
	return true
}

// askTopic asks one topic's questions as the layer itself does. A topic it does
// not know is never answered.
func askTopic(ctx context.Context, topic string, a invocationArgs) bool {
	if topic == hotSymbolsTopic {
		for _, src := range asmCheckInputs(a.sliceDir, a.m) {
			if data, err := os.ReadFile(src); err == nil && bytes.Contains(data, hotMarker) {
				askHotSymbols(ctx, a.sliceDir, src, a.m)
			}
		}
		return true
	}
	if topic == exportsTopic {
		_, err := askExports(ctx, a.lockedDir, a.original)
		return err == nil
	}
	for _, form := range []opencode.FormalAssertForm{opencode.FormalAssertBare, opencode.FormalAssertHalting} {
		if topic == formalTopic(form) {
			stages := newL5StageCache(a.lockedDir, a.original)
			defer stages.cleanup()
			_, err := stages.get(ctx, form)
			return err == nil
		}
	}
	return false
}
