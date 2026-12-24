package gates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/closure"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

// testImageFiles is a complete record; edit changes one of its digests.
func testImageFiles(edit func(*ImageFiles)) *ImageFiles {
	f := &ImageFiles{Names: strings.Repeat("a", 64), Config: strings.Repeat("c", 64), Parts: map[string]string{}, Files: 1}
	for i, p := range partNames() {
		f.Parts[p] = strings.Repeat(strconv.FormatInt(int64(i), 16), 64)
	}
	if edit != nil {
		edit(f)
	}
	return f
}

// TestNarrowedKey (CP 9.13e): the key of a narrowed invocation changes with
// each file it can read and with no other, and every other name keeps the
// image's ID.
func TestNarrowedKey(t *testing.T) {
	other := strings.Repeat("f", 64)
	key := func(gate, image string, f *ImageFiles) string {
		return Key(CacheInput{Tree: "t", Image: image, Files: f}, gate)
	}
	names := append(slices.Clone(verifyInvocationNames[:]), "verify", "verify-fast", "verify-only", "L1-gcc")
	for _, gate := range names {
		reads, narrowed := invocationReads[gate]
		base := key(gate, "sha256:one", testImageFiles(nil))
		if same := base == key(gate, "sha256:two", testImageFiles(nil)); same != narrowed {
			t.Errorf("%s: another image with the same files keeps the key: %v, want %v", gate, same, narrowed)
		}
		for _, part := range partNames() {
			now := key(gate, "sha256:one", testImageFiles(func(f *ImageFiles) { f.Parts[part] = other }))
			want := narrowed && (part == partBase || slices.Contains(reads, part))
			if (now != base) != want {
				t.Errorf("%s: a change in part %s changes the key: %v, want %v", gate, part, now != base, want)
			}
		}
		for what, edit := range map[string]func(*ImageFiles){
			"names":  func(f *ImageFiles) { f.Names = other },
			"config": func(f *ImageFiles) { f.Config = other },
		} {
			if (key(gate, "sha256:one", testImageFiles(edit)) != base) != narrowed {
				t.Errorf("%s: %s: wrong key", gate, what)
			}
		}
		// A record that is not complete narrows nothing.
		wide := key(gate, "sha256:one", nil)
		for _, part := range partNames() {
			if key(gate, "sha256:one", testImageFiles(func(f *ImageFiles) { delete(f.Parts, part) })) != wide {
				t.Errorf("%s: a record without part %s still narrows the key", gate, part)
			}
		}
		if narrowed == (wide == base) {
			t.Errorf("%s: narrowed %v, but its key with files equals the one without: %v", gate, narrowed, wide == base)
		}
	}
	for gate := range invocationReads {
		if !slices.Contains(verifyInvocationNames[:], gate) {
			t.Errorf("invocationReads names %q, which is no invocation", gate)
		}
		for _, part := range invocationReads[gate] {
			if !slices.Contains(partNames(), part) {
				t.Errorf("%s reads the unknown part %q", gate, part)
			}
		}
	}
	for gate := range lintAnswered {
		if _, ok := invocationReads[gate]; !ok || slices.Contains(invocationReads[gate], partLint) {
			t.Errorf("%s: only a narrowed invocation without %s in its key records answers", gate, partLint)
		}
	}
}

// TestWalkImage: every file, link, mode and owner is in the record, each file's
// content in its part, and what is mounted is not.
func TestWalkImage(t *testing.T) {
	if fileOwnerUnknown(t) {
		t.Skip("files have no owner on this system; the image's do")
	}
	root := t.TempDir()
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("usr/bin/gcc", "gcc")
	write("usr/local/bin/tartarus-lint", "lint")
	write("opt/watcom/binl64/wcc", "wcc")
	write("opt/watcom-notes", "a neighbour, not the part")
	write("workspace/src/unit.c", "mounted")
	if err := os.Symlink("gcc", filepath.Join(root, "usr/bin/cc")); err != nil {
		t.Fatal(err)
	}
	mounts := []string{filepath.Join(root, "workspace/src")}
	walk := func() *ImageFiles {
		t.Helper()
		f, err := WalkImage(context.Background(), root, mounts, nil)
		if err != nil {
			t.Fatal(err)
		}
		f.Config = strings.Repeat("c", 64)
		if !f.Valid() {
			t.Fatalf("incomplete record: %+v", f)
		}
		return f
	}
	// changed lists what differs from the last walk: parts and "names".
	last := walk()
	changed := func() []string {
		now := walk()
		var out []string
		for _, p := range partNames() {
			if now.Parts[p] != last.Parts[p] {
				out = append(out, p)
			}
		}
		if now.Names != last.Names {
			out = append(out, "names")
		}
		last = now
		return out
	}
	want := func(what string, parts ...string) {
		t.Helper()
		if got := changed(); !slices.Equal(got, parts) {
			t.Errorf("%s changes %v, want %v", what, got, parts)
		}
	}
	want("nothing")
	write("usr/bin/gcc", "gcc 2")
	want("a compiler", partBase)
	write("usr/local/bin/tartarus-lint", "lint 2")
	want("tartarus-lint", partLint)
	write("opt/watcom/binl64/wcc", "wcc 2")
	want("a Watcom program", partWatcom)
	write("opt/watcom-notes", "x")
	want("a file beside a part", partBase)
	write("workspace/src/unit.c", "mounted 2")
	want("a mounted file")
	write("opt/watcom/new.h", "x")
	want("a new file in a part", partWatcom, "names")
	if err := os.Chmod(filepath.Join(root, "opt/watcom/new.h"), 0o600); err != nil {
		t.Fatal(err)
	}
	want("a mode", "names")
	if err := os.Remove(filepath.Join(root, "usr/bin/cc")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("clang", filepath.Join(root, "usr/bin/cc")); err != nil {
		t.Fatal(err)
	}
	want("a link's target", "names")
	if os.Getuid() != 0 {
		if err := os.Chmod(filepath.Join(root, "opt/watcom/new.h"), 0); err != nil {
			t.Fatal(err)
		}
		want("a file nobody here can read", partWatcom, "names")
		// What can be used without being read cannot be keyed: no list at all.
		for path, mode := range map[string]os.FileMode{"opt/watcom/new.h": 0o100, "opt/watcom": 0o300} {
			full := filepath.Join(root, path)
			was, err := os.Stat(full)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(full, mode); err != nil {
				t.Fatal(err)
			}
			if _, err := WalkImage(context.Background(), root, mounts, nil); err == nil {
				t.Errorf("%s with mode %o: a list was made", path, mode)
			}
			if err := os.Chmod(full, was.Mode().Perm()); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func fileOwnerUnknown(t *testing.T) bool {
	info, err := os.Stat(".")
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, ok := fileOwner(info)
	return !ok
}

// TestImageFilesStore: one walk per image, and a record that is damaged, of
// another image or of another part table is not used.
func TestImageFilesStore(t *testing.T) {
	ctx := context.Background()
	store := ImageFilesStore{Dir: filepath.Join(t.TempDir(), "images")}
	id := "sha256:" + strings.Repeat("1", 64)
	walks := 0
	raw, _ := json.Marshal(testImageFiles(func(f *ImageFiles) { f.Config = "" }))
	load := func(id string, out []byte, err error) (*ImageFiles, error) {
		return store.Load(ctx, id, func(context.Context) ([]byte, error) { walks++; return out, err },
			func(context.Context) ([]byte, error) { return []byte(`{"Env":["PATH=/usr/bin"]}`), nil })
	}
	first, err := load(id, raw, nil)
	if err != nil || walks != 1 || !first.Valid() {
		t.Fatalf("first load: %+v, %v, %d walks", first, err, walks)
	}
	again, err := load(id, nil, errors.New("must not run"))
	if err != nil || walks != 1 || !reflect.DeepEqual(first, again) {
		t.Fatalf("second load: %+v, %v, %d walks", again, err, walks)
	}
	path := filepath.Join(store.Dir, strings.Repeat("1", 64)+".json")
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for what, bad := range map[string]string{
		"damaged":          string(good[:len(good)/2]),
		"another image":    strings.Replace(string(good), id, "sha256:"+strings.Repeat("2", 64), 1),
		"another table":    strings.Replace(string(good), imagePartsDigest(), strings.Repeat("0", 64), 1),
		"a part is gone":   strings.Replace(string(good), `"`+partLint+`":`, `"other":`, 1),
		"an older version": strings.Replace(string(good), fmt.Sprintf(`"schema":%d`, imageFilesSchema), fmt.Sprintf(`"schema":%d`, imageFilesSchema-1), 1),
	} {
		if bad == string(good) {
			t.Fatalf("%s: the edit changed nothing", what)
		}
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		before := walks
		if _, err := load(id, raw, nil); err != nil || walks != before+1 {
			t.Errorf("%s: the record is used (%v, %d walks)", what, err, walks-before)
		}
	}
	for what, out := range map[string]string{"an old runner": "unknown subcommand", "an incomplete list": `{"names":"x"}`} {
		if f, err := load("sha256:"+strings.Repeat("3", 64), []byte(out), nil); err == nil {
			t.Errorf("%s: %+v", what, f)
		}
	}
	if f, err := load("sha256:"+strings.Repeat("3", 64), nil, errors.New("no container")); err == nil {
		t.Errorf("a failed walk: %+v", f)
	}
	if f, err := load("tartarus:dev", raw, nil); err == nil {
		t.Errorf("a tag is no image ID: %+v", f)
	}
}

// TestNarrowedCache: a result is stored under its narrowed key only when the
// run was confined, a stored result of Layers 2 to 5 carries the answers it
// was built from, and the audit compares only results built from the same ones.
func TestNarrowedCache(t *testing.T) {
	t.Setenv(envcfg.CacheAuditEnv, "0")
	pass := []diag.GateResult{testPass("L2-dos")}
	lint := func(answer string) *LintUse {
		return &LintUse{Tool: strings.Repeat("7", 64), Answers: map[string]string{nativeTopic: answer}}
	}
	files := testImageFiles(nil)
	otherLint := testImageFiles(func(f *ImageFiles) { f.Parts[partLint] = strings.Repeat("e", 64) })
	otherBase := testImageFiles(func(f *ImageFiles) { f.Parts[partBase] = strings.Repeat("e", 64) })
	in := func(image string, f *ImageFiles) CacheInput {
		return CacheInput{Tree: "t", Image: image, Files: f, Plans: testPlans("L2-dos")}
	}
	// run does one check and returns what it could replay and the audits.
	run := func(cache GateCache, input CacheInput, resp VerifyCacheResponse) (VerifyInvocations, diag.Report) {
		t.Helper()
		var got VerifyInvocations
		resp.Report = diag.Report{Phase: diag.PhaseVerify, Status: diag.StatusFail, Gates: pass}
		rep, err := RunVerifyCached(context.Background(), cache, func() (CacheInput, error) { return input, nil }, "verify",
			func(inputs VerifyInvocations) (VerifyCacheResponse, error) { got = inputs; return resp, nil })
		if err != nil {
			t.Fatal(err)
		}
		return got, rep
	}
	stored := func(v VerifyInvocation) VerifyCacheResponse {
		return VerifyCacheResponse{Invocations: VerifyInvocations{"layer2": v}}
	}
	for _, tc := range []struct {
		name                  string
		v                     VerifyInvocation
		same, lint, base, own bool
	}{
		{"confined", VerifyInvocation{Gates: pass, Confined: true, Lint: lint("a")}, true, true, false, true},
		{"not confined", VerifyInvocation{Gates: pass}, true, false, false, false},
		{"confined, answers unknown", VerifyInvocation{Gates: pass, Confined: true}, false, false, false, false},
		{"confined, no topic", VerifyInvocation{Gates: pass, Confined: true, Lint: &LintUse{Tool: "x"}}, false, false, false, false},
	} {
		cache := GateCache{Dir: t.TempDir()}
		run(cache, in("sha256:one", files), stored(tc.v))
		for what, c := range map[string]struct {
			in   CacheInput
			want bool
		}{
			"the same image":                   {in("sha256:one", files), tc.same},
			"another tartarus-lint":            {in("sha256:two", otherLint), tc.lint},
			"another compiler":                 {in("sha256:two", otherBase), tc.base},
			"another ID, the same files":       {in("sha256:two", files), tc.own},
			"the same ID, files not known now": {in("sha256:one", nil), tc.name == "not confined"},
		} {
			got, _ := run(cache, c.in, VerifyCacheResponse{})
			if _, ok := got["layer2"]; ok != c.want {
				t.Errorf("%s: %s: replayable %v, want %v", tc.name, what, ok, c.want)
			}
		}
	}

	// The audit runs the gate again. Other answers from another tartarus-lint
	// mean that the stored result would not have been reused; other answers from
	// the same one, or the same answers and another verdict, mean that a key is
	// wrong.
	for _, tc := range []struct {
		name, tool, answer string
		kept               bool
	}{
		{"other answers of another tartarus-lint", "two", "b", true},
		{"other answers of the same tartarus-lint", "", "b", false},
		{"the same answers", "two", "a", false},
	} {
		cache := GateCache{Dir: t.TempDir()}
		run(cache, in("sha256:one", files), stored(VerifyInvocation{Gates: pass, Confined: true, Lint: lint("a")}))
		t.Setenv(envcfg.CacheAuditEnv, "100")
		failed := diag.GateResult{Name: "L2-dos", Status: diag.StatusFail}
		now := *lint(tc.answer)
		if tc.tool != "" {
			now.Tool = tc.tool
		}
		_, rep := run(cache, in("sha256:two", otherLint), VerifyCacheResponse{
			Report:   diag.Report{Gates: []diag.GateResult{failed}},
			LintUses: map[string]LintUse{"layer2": now},
		})
		if got := slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.RuleID == "T-CACHE-AUDIT" }); got == tc.kept {
			t.Errorf("audit, %s: T-CACHE-AUDIT %v, want %v", tc.name, got, !tc.kept)
		}
		t.Setenv(envcfg.CacheAuditEnv, "0")
		_, _, ok := cache.invocation(in("sha256:one", files), "layer2")
		if ok != tc.kept {
			t.Errorf("audit, %s: entry kept %v, want %v (%+v)", tc.name, ok, tc.kept, rep.Diagnostics)
		}
	}
}

// TestStoredSizesHaveOneOrder: the lanes of Layer 4 end in any order, and the
// audit compares what is stored.
func TestStoredSizesHaveOneOrder(t *testing.T) {
	run := func(lanes ...string) string {
		call := func(_ context.Context, _ invocationArgs, sizes *sizeRun) VerifyInvocation {
			for _, lane := range lanes {
				sizes.record(lane, diag.LaneSize{Text: uint64(len(lane))}, nil)
			}
			return VerifyInvocation{Gates: []diag.GateResult{{Name: "L4-musl", Status: diag.StatusPass}}}
		}
		v, _, _ := runInvocation(context.Background(), "layer4", call, invocationArgs{m: &contract.Manifest{Compliance: contract.ComplianceC89LP64}}, VerifyInvocation{}, false, false)
		return published(v)
	}
	if a, b := run("musl", "gcc-x64"), run("gcc-x64", "musl"); a != b {
		t.Errorf("the same sizes in another order: %s, %s", a, b)
	}
	if a, b := run("musl"), run("musl2"); a == b {
		t.Error("other sizes are not seen")
	}
}

// TestStillAnswered: a result built under another tartarus-lint is reused only
// when every topic it records gives the same answers now.
func TestStillAnswered(t *testing.T) {
	a := invocationArgs{nativeLint: "a", opts: VerifyOptions{LintTool: "new"}}
	for _, tc := range []struct {
		name    string
		tool    string
		answers map[string]string
		want    bool
	}{
		{"same", "new", map[string]string{nativeTopic: "a"}, true},
		{"other answer", "new", map[string]string{nativeTopic: "b"}, false},
		{"unknown topic", "new", map[string]string{nativeTopic: "a", "later": "x"}, false},
		{"no topic", "new", map[string]string{nativeTopic: "a", "": "x"}, false},
		{"nothing recorded", "new", nil, false},
		{"tool not known", "", map[string]string{nativeTopic: "a"}, false},
	} {
		a.opts.LintTool = tc.tool
		if got := stillAnswered(context.Background(), "layer2", a, LintUse{Tool: "old", Answers: tc.answers}); got != tc.want {
			t.Errorf("%s: reused %v, want %v", tc.name, got, tc.want)
		}
	}
	// The replay keeps the result and says that its record changed.
	call := func(context.Context, invocationArgs, *sizeRun) VerifyInvocation {
		return VerifyInvocation{Gates: []diag.GateResult{{Name: "L2-dos", Status: diag.StatusPass, Summary: "ran"}}}
	}
	args := invocationArgs{nativeLint: "a", opts: VerifyOptions{LintTool: "new"}, m: &contract.Manifest{Compliance: contract.ComplianceC89LP64}}
	was := VerifyInvocation{Confined: true, Gates: []diag.GateResult{{Name: "L2-dos", Status: diag.StatusPass}},
		Lint: &LintUse{Tool: "old", Answers: map[string]string{nativeTopic: "a"}}}
	v, hit, renewed := runInvocation(context.Background(), "layer2", call, args, was, true, false)
	if !hit || !renewed || v.Lint.Tool != "new" || was.Lint.Tool != "old" {
		t.Errorf("same answers: hit %v, renewed %v, %+v (stored %+v)", hit, renewed, v.Lint, was.Lint)
	}
	was.Lint.Tool = "new"
	if _, hit, renewed = runInvocation(context.Background(), "layer2", call, args, was, true, false); !hit || renewed {
		t.Errorf("the same tool: hit %v, renewed %v", hit, renewed)
	}
	args.nativeLint = "b"
	if v, hit, _ = runInvocation(context.Background(), "layer2", call, args, was, true, false); hit {
		t.Errorf("the same tool with another answer: hit, %+v", v)
	}
	was.Lint.Tool = "old"
	if v, hit, _ = runInvocation(context.Background(), "layer2", call, args, was, true, false); hit || v.Gates[0].Summary != "ran" {
		t.Errorf("other answers: hit %v, %+v", hit, v)
	}
}

// TestMaskAnswer: the name of a temporary directory is no part of an answer;
// everything else is.
func TestMaskAnswer(t *testing.T) {
	answer := `[{"file":"%s/cbmc-runtime/tartarus_runtime.c","begin":475}]`
	mask := func(dir string) string { return string(maskAnswer([]byte(strings.Replace(answer, "%s", dir, 1)))) }
	one := mask("/tmp/tartarus-l5-3239152778")
	if one != mask("/tmp/tartarus-l5-17") || one != mask("/tmp/tartarus-l5-3419711715") {
		t.Errorf("two temporary directories give two answers: %s", one)
	}
	for _, other := range []string{"/tmp/tartarus-l4-3239152778", "/opt/tartarus/include", "/workspace/src"} {
		if mask(other) == one {
			t.Errorf("%s gives the same answer", other)
		}
	}
	if a, b := maskAnswer([]byte(`{"begin":475}`)), maskAnswer([]byte(`{"begin":476}`)); string(a) == string(b) {
		t.Error("another offset gives the same answer")
	}
}

// partPrograms are the programs of each part as the runner's code names them.
var partPrograms = map[string][]string{
	partLint:    {"tartarus-lint"},
	partCore:    {"tartarus-core", "tartarus-cscan"},
	partStyle:   {"cppcheck", "clang-tidy", "clang-tidy-20"},
	partWatcom:  {"wcc", "wcc386", "wdis", "wlink", "wasm", "wpp", "wpp386"},
	partDOS:     {},
	partQemu386: {"qemu-system-i386"},
	partLeon:    {"qemu-system-sparc"},
	partKernels: {"qemu-system-sparc64"},
	partWindows: {"x86_64-w64-mingw32-gcc", "x86_64-w64-mingw32-g++", "x86_64-w64-mingw32-objdump"},
	partProver:  {"cbmc", "goto-cc", "goto-instrument", "goto-analyzer"},
}

// TestInvocationPrograms: a gate that can start a program of a part has that
// part in its list. The trace (TestImageTrace) shows it for the slices it runs;
// this shows it for the code. Without it, a tool a rare slice needs would be
// denied and its gate would fail.
func TestInvocationPrograms(t *testing.T) {
	tab := baseClosure(t)
	reach := gateUnits(tab)
	funcs := unitFuncs(t, tab)
	starts := map[string]bool{}
	for _, gate := range verifyInvocationNames {
		reads, narrowed := invocationReads[gate]
		for id := range reach[gate] {
			fn := funcs[id]
			if fn == nil {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if e, ok := n.(ast.Expr); ok && narrowed && isExecCommand(e) {
					starts[id] = true
				}
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING || !narrowed {
					return true
				}
				text, _ := strconv.Unquote(lit.Value)
				for part, programs := range partPrograms {
					if !slices.Contains(programs, filepath.Base(text)) || slices.Contains(reads, part) || part == partLint && lintAnswered[gate] {
						continue
					}
					everywhere := true
					for _, other := range verifyInvocationNames {
						everywhere = everywhere && reach[other][id]
					}
					if !everywhere { // shared code names tools without running them
						t.Errorf("%s reaches %s, which names %q, but its list has no %s", gate, id, text, part)
					}
				}
				return true
			})
		}
	}
	// Every process start a narrowed gate reaches goes through internal/confine, so
	// that a tool outside the list cannot answer unnoticed.
	want := []string{"internal/gates.proverVersion", "internal/gates.runCmd", "internal/gates.syntaxWarnings", "internal/linttool.Output"}
	var got []string
	for id := range starts {
		// The host's side of a check is in every closure too. It starts the
		// docker client and the go command, neither of which is in the image.
		if !strings.HasPrefix(id, "internal/docker.") {
			got = append(got, id)
			continue
		}
		ast.Inspect(funcs[id], func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && isExecCommand(call.Fun) {
				program := call.Args[0]
				if call.Fun.(*ast.SelectorExpr).Sel.Name == "CommandContext" {
					program = call.Args[1]
				}
				name, isName := program.(*ast.Ident)
				text, isText := program.(*ast.BasicLit)
				if !(isName && name.Name == "dockerBin" || isText && text.Value == `"go"`) {
					t.Errorf("%s starts a program other than docker and go", id)
				}
			}
			return true
		})
	}
	// A variable that holds exec.Command would hide a start from the walk above.
	for file := range unitFiles(tab, reach) {
		if strings.HasPrefix(file, "internal/docker/") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(closureRepo, filepath.FromSlash(file)), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		called := map[ast.Expr]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				called[call.Fun] = true
			}
			if e, ok := n.(ast.Expr); ok && isExecCommand(e) && !called[e] {
				t.Errorf("%s uses exec.Command as a value", file)
			}
			return true
		})
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the narrowed gates start processes in %v, want %v: start it through internal/confine (runCmd does)", got, want)
	}
	for _, id := range want {
		confined := false
		ast.Inspect(funcs[id], func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "confine" {
					confined = true
				} else if ok && x.Name == "cmd" && slices.Contains([]string{"Run", "Start", "Output", "CombinedOutput"}, sel.Sel.Name) {
					t.Errorf("%s calls cmd.%s itself, not through internal/confine", id, sel.Sel.Name)
				}
			}
			return true
		})
		if !confined {
			t.Errorf("%s does not use internal/confine", id)
		}
	}
}

// isExecCommand reports whether e names exec.Command or exec.CommandContext.
func isExecCommand(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == "exec" && strings.HasPrefix(sel.Sel.Name, "Command")
}

// unitFiles returns the Go files that hold a unit some narrowed gate reaches.
func unitFiles(tab *closure.Table, reach map[string]map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, u := range tab.Units {
		for gate := range invocationReads {
			if reach[gate][u.ID] && strings.HasSuffix(u.File, ".go") {
				out[u.File] = true
			}
		}
	}
	return out
}

// unitFuncs parses the functions among the table's units.
func unitFuncs(t *testing.T, tab *closure.Table) map[string]*ast.FuncDecl {
	t.Helper()
	out := map[string]*ast.FuncDecl{}
	files := map[string]bool{}
	fset := token.NewFileSet()
	for _, u := range tab.Units {
		if files[u.File] || !strings.HasSuffix(u.File, ".go") {
			continue
		}
		files[u.File] = true
		f, err := parser.ParseFile(fset, filepath.Join(closureRepo, filepath.FromSlash(u.File)), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		pkg := filepath.ToSlash(filepath.Dir(u.File))
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			if fd.Recv != nil {
				name = strings.Fields(recvIdents(fd))[len(strings.Fields(recvIdents(fd)))-1] + "." + name
			}
			out[pkg+"."+name] = fd
		}
	}
	return out
}
