package gates

import (
	"context"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// laneTools are the programs that the gates of Layers 0 and 2 to 5 may start.
func laneTools() []string {
	tools := []string{"ar", "nm", "objcopy", "objdump", "gcc", "g++", "clang", "clang++", "clang-20", "clang++-20", "clang-cl-20", "lld-link-20",
		"llvm-cov-20", "llvm-profdata-20", "llvm-objdump-20", "llvm-readobj-20", "llvm-lib-20", "llvm-dwarfdump-20", "musl-gcc", "mcopy", "wlib",
		"x86_64-w64-mingw32-ld", "qemu-sparc32plus", "qemu-sparc64", "sparc64-linux-gnu-gcc", "sparc64-linux-gnu-objdump", "timeout", "cc", "cpio"}
	for _, programs := range partPrograms {
		tools = append(tools, programs...)
	}
	for _, l := range lanes.All() {
		tools = append(tools, l.Toolchain, l.Disassembler)
	}
	slices.Sort(tools)
	return slices.DeleteFunc(slices.Compact(tools), func(s string) bool { return s == "" })
}

// onlyTools makes script(tool) every program that a gate can find, and returns
// a file in which each says that it was started.
func onlyTools(t *testing.T, script func(tool string) string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "started")
	for _, tool := range laneTools() {
		text := "#!/bin/sh\necho " + tool + " >> " + log + "\n" + script(tool) + "\n"
		if err := os.WriteFile(filepath.Join(dir, tool), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("TARTARUS_CORE_BIN", filepath.Join(dir, "tartarus-core"))
	t.Setenv("TARTARUS_CSCAN_BIN", filepath.Join(dir, "tartarus-cscan"))
	t.Setenv("TARTARUS_INCLUDE_DIR", filepath.Join(root, "include"))
	t.Setenv("TARTARUS_ARCH_DIR", filepath.Join(root, "arch"))
	t.Setenv("TARTARUS_KERNEL_DIR", filepath.Join(dir, "no-kernels"))
	return log
}

// compiles is a compiler that makes a program which does nothing and ends with
// 0: what then passes shows no more than the tool behind the compiler.
const compiles = `
prev= out= map= bits=
for a in "$@"; do
	case $prev in -o) out=$a ;; esac
	case $a in /Fo*) out=${a#/Fo} ;; -Wl,-Map,*) map=${a#-Wl,-Map,} ;; -fo=*) out=${a#-fo=} ;; -fe=*) out=${a#-fe=} ;; esac
	prev=$a
done
if [ -n "$out" ]; then printf '#!/bin/sh\nexit 0\n' > "$out"; /bin/chmod 700 "$out"; fi
if [ -n "$map" ]; then : > "$map"; fi
exit 0`

func isCompiler(tool string) bool {
	return strings.Contains(tool, "gcc") || strings.Contains(tool, "g++") || strings.HasPrefix(tool, "clang") && tool != "clang-tidy-20" ||
		slices.Contains([]string{"cc", "wcc", "wcc386", "wpp", "wpp386", "wasm", "wlink", "goto-cc"}, tool)
}

// noAnswer is a tool that gives none.
type noAnswer struct {
	name, script string
	compiler     bool // the compilers work, and no other tool does
}

func (a noAnswer) of(tool string) string {
	if a.compiler && isCompiler(tool) {
		return compiles
	}
	return a.script
}

const rubbish = "echo 'qwz 17 ]] <x'; echo '%% 0x ;; {' >&2; exit 0"

var noAnswers = []noAnswer{
	{"silent", "exit 0", false}, {"killed", "kill -KILL $$", false}, {"rubbish", rubbish, false},
	{"compiler_works_rest_silent", "exit 0", true}, {"compiler_works_rest_killed", "kill -KILL $$", true}, {"compiler_works_rest_rubbish", rubbish, true},
}

// startsNoTool are the gates that read the slice in this process.
var startsNoTool = map[string]bool{"L1-no-suppress": true, asmGate: true, StampJustifiedGate: true, asmCheckGate: true, gnuInventoryGate: true}

// TestLaneToolsMustAnswer (CP 9.13i): no gate of any layer passes when its
// tools exit 0 and print nothing, are killed, or print rubbish; nor when only
// the compiler works and what runs or proves its program does not.
func TestLaneToolsMustAnswer(t *testing.T) {
	// A program that did run and ended with 0 is all that these ask for.
	// Such a program sends no event either, so the comparison is content with it.
	native := map[string]bool{diffGate: true, "L4-gcc-O0": true, "L4-gcc-O2": true, "L4-clang-O0": true, "L4-clang-O2": true, "L4-musl": true,
		"L4-asan-ubsan": true, "L4-msan": true, "L4-tysan": true, "L4-tsan": true}
	for _, answer := range noAnswers {
		for tier, m := range accountTiers() {
			for _, env := range []string{"hosted", "freestanding"} {
				if env == "freestanding" && tier != "portable" {
					continue
				}
				t.Run(answer.name+"/"+tier+"/"+env, func(t *testing.T) {
					m.Env, m.FormalHarnesses = env, []string{"formal_s.c"}
					m.NegativeProbes = []contract.NegativeProbe{{ID: "p", File: "probe_s.c", Gate: "L4-asan-ubsan", ExpectFaultClass: "sanitizer"}}
					dir := accountSlice(t, m)
					for _, name := range []string{"formal_s.c", "probe_s.c"} {
						if err := os.WriteFile(filepath.Join(dir, name), []byte("int main(void)\n{\n    return 0;\n}\n"), 0o600); err != nil {
							t.Fatal(err)
						}
					}
					log := onlyTools(t, answer.of)
					plans := PlansFor(dir, m, false)
					delete(plans, coreLockGate) // the slice is not locked
					rep := RunVerifyInvocationsWith(context.Background(), dir, m, nil, VerifyOptions{adopted: true}).Report
					if rep.Status != diag.StatusFail {
						t.Errorf("the report says %q", rep.Status)
					}
					judged := 0
					for _, gate := range slices.Sorted(maps.Keys(plans)) {
						if plans[gate].idle || startsNoTool[gate] || answer.compiler && native[gate] {
							continue
						}
						judged++
						i := slices.IndexFunc(rep.Gates, func(g diag.GateResult) bool { return g.Name == gate })
						if i >= 0 && rep.Gates[i].Status == diag.StatusSkipped && Classify(gate, m.EffectiveCompliance()).Mode == ModeSkip {
							continue
						}
						if i < 0 || rep.Gates[i].Status != diag.StatusFail {
							t.Errorf("%s does not fail: %+v", gate, rep.Gates[max(i, 0)])
							continue
						}
						if !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.Gate == gate && d.Message != "" }) {
							t.Errorf("%s fails without a finding", gate)
						}
					}
					raw, err := os.ReadFile(log)
					if err != nil || judged < 4 {
						t.Fatalf("%d gates judged; tools started: %v", judged, err)
					}
					started := strings.Fields(string(raw))
					slices.Sort(started)
					t.Logf("%d gates judged, started %v", judged, slices.Compact(started))
				})
			}
		}
	}
}

// TestContractToolsMustAnswer (CP 9.13i): a contract is neither locked nor
// amended on the word of a compiler that gives none.
func TestContractToolsMustAnswer(t *testing.T) {
	for _, answer := range noAnswers {
		for _, amend := range []bool{false, true} {
			for tier, m := range accountTiers() {
				if tier == "quarantine" || answer.compiler && !amend {
					continue // a program that ends with 0 is no red phase: TestRedPhase
				}
				name := answer.name + "/" + tier + "/new"
				run := RunContract
				if amend {
					name, run = answer.name+"/"+tier+"/amended", RunAmend
				}
				t.Run(name, func(t *testing.T) {
					m.Mode = contract.ModeGreenfield
					dir := accountSlice(t, m)
					onlyTools(t, answer.of)
					rep := run(context.Background(), dir, m)
					if answer.compiler {
						// The three gates believe a working compiler and a program that ran.
						RequireAccounts(&rep)
						for _, g := range rep.Gates {
							if g.Status == diag.StatusPass && g.Account == nil {
								t.Errorf("%s passes without an account", g.Name)
							}
						}
						return
					}
					if rep.Status != diag.StatusFail || len(rep.Diagnostics) == 0 {
						t.Errorf("status %q with %d findings", rep.Status, len(rep.Diagnostics))
					}
					for _, g := range rep.Gates {
						if g.Status == diag.StatusPass {
							t.Errorf("%s passes: %+v", g.Name, g)
						}
					}
				})
			}
		}
	}
}

// TestDoctorToolsMustAnswer (CP 9.13i): the doctor calls no tool healthy that
// says nothing, and says of each what is wrong.
func TestDoctorToolsMustAnswer(t *testing.T) {
	for _, answer := range noAnswers {
		t.Run(answer.name, func(t *testing.T) {
			onlyTools(t, answer.of)
			rep := RunDoctor(context.Background())
			if rep.Status != diag.StatusFail || len(rep.Gates) < 20 {
				t.Errorf("status %q with %d gates", rep.Status, len(rep.Gates))
			}
			for _, g := range rep.Gates {
				if g.Status == diag.StatusPass {
					t.Errorf("%s passes: %+v", g.Name, g)
				}
			}
		})
	}
}

// TestAdoptToolsMustAnswer (CP 9.13i): an adopted project is not green because
// its tools say nothing.
func TestAdoptToolsMustAnswer(t *testing.T) {
	for _, answer := range noAnswers {
		for _, project := range []string{"adopted_kv", "adopted_mixed"} {
			t.Run(answer.name+"/"+project, func(t *testing.T) {
				dir := t.TempDir()
				if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "testdata", project))); err != nil {
					t.Fatal(err)
				}
				log := onlyTools(t, answer.of)
				if err := os.Symlink("/bin/sh", filepath.Join(filepath.Dir(log), "sh")); err != nil { // it runs the project's own test
					t.Fatal(err)
				}
				rep := RunAdopt(context.Background(), dir, AdoptOptions{})
				if rep.Status != diag.StatusFail || len(rep.Diagnostics) == 0 {
					t.Errorf("status %q with %d findings", rep.Status, len(rep.Diagnostics))
				}
				for _, g := range rep.Gates {
					if g.Status == diag.StatusPass && !answer.compiler {
						t.Errorf("%s passes: %+v", g.Name, g)
					}
					if g.Status == diag.StatusPass {
						t.Logf("%s passes: %s", g.Name, g.Summary)
					}
				}
				if g, _ := RunCpp17ConsumerCheck(context.Background(), dir, "core.h"); g.Status != diag.StatusFail {
					t.Errorf("the C++17 consumer: %+v", g)
				}
			})
		}
	}
}

// TestExportToolsMustAnswer (CP 9.13i): an export is not checked by a compiler
// that builds nothing.
func TestExportToolsMustAnswer(t *testing.T) {
	for _, answer := range noAnswers {
		t.Run(answer.name, func(t *testing.T) {
			m := accountTiers()["portable"]
			unit := accountSlice(t, m)
			dir, _ := writeFiles(t, map[string]string{exportcheck.PlanFile: `{"units":[{"name":"s","digest":"d"}],"programs":[{"name":"test_s","args":["s.c"]}],"compile":{"lane":"` + lanes.LaneX8664GCC + `","unit":"s","files":["s.c"]}}`})
			if err := os.CopyFS(filepath.Join(dir, exportcheck.UnitsDir, "s"), os.DirFS(unit)); err != nil {
				t.Fatal(err)
			}
			onlyTools(t, answer.of)
			rep := RunExportCheck(context.Background(), dir, func(string, string, []string) (*contract.Manifest, *diag.Report) { return m, nil })
			if rep.Status != diag.StatusFail {
				t.Errorf("status %q", rep.Status)
			}
			for _, g := range rep.Gates {
				if g.Status == diag.StatusPass && !answer.compiler {
					t.Errorf("%s passes: %+v", g.Name, g)
				}
				if g.Status == diag.StatusPass {
					t.Logf("%s passes: %s", g.Name, g.Summary)
				}
			}
		})
	}
}

// TestOnlyTheAccountSaysPass (CP 9.13i): no code gives a gate the status "pass"
// but conclude and Baselined; a literal may, with its account beside it.
func TestOnlyTheAccountSaysPass(t *testing.T) {
	isPass := func(e ast.Expr) bool {
		if lit, ok := e.(*ast.BasicLit); ok {
			return lit.Value == `"pass"`
		}
		if sel, ok := e.(*ast.SelectorExpr); ok {
			return sel.Sel.Name == "StatusPass"
		}
		id, ok := e.(*ast.Ident)
		return ok && id.Name == "StatusPass"
	}
	var files []string
	for _, pattern := range []string{"internal/*/*.go", "cmd/*/*.go"} {
		found, err := filepath.Glob(filepath.Join("..", "..", pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	given := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, _ := decl.(*ast.FuncDecl)
			ast.Inspect(decl, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					name, _ := n.Type.(*ast.Ident)
					if sel, ok := n.Type.(*ast.SelectorExpr); ok {
						name = sel.Sel
					}
					passes, account := false, false
					for _, e := range n.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							key, _ := kv.Key.(*ast.Ident)
							passes = passes || key != nil && key.Name == "Status" && isPass(kv.Value)
							account = account || key != nil && key.Name == "Account"
						}
					}
					if name != nil && name.Name == "GateResult" && passes && !account {
						t.Errorf("%s gives a gate the status pass without an account", fset.Position(n.Pos()))
					}
				case *ast.AssignStmt:
					for i, lhs := range n.Lhs {
						sel, ok := lhs.(*ast.SelectorExpr)
						if !ok || sel.Sel.Name != "Status" || len(n.Rhs) != len(n.Lhs) || !isPass(n.Rhs[i]) {
							continue
						}
						// A gate is out.Gate, rep.Gates[i] or a variable g or gate.
						var base strings.Builder
						if err := printer.Fprint(&base, fset, sel.X); err != nil {
							t.Fatal(err)
						}
						if !regexp.MustCompile(`(?i)(^|\.)(g|gate)$|gates\[`).MatchString(base.String()) {
							continue
						}
						if fn != nil && filepath.Base(path) == "account.go" && (fn.Name.Name == "conclude" || fn.Name.Name == "Baselined") {
							given++
							continue
						}
						t.Errorf("%s gives %s the status pass", fset.Position(n.Pos()), base.String())
					}
				}
				return true
			})
		}
	}
	if given != 2 {
		t.Errorf("%d places in account.go give it, want 2: the search finds too little", given)
	}
}

// TestIdleReasonsAreKeyed (CP 9.13i): the reason of a gate that has nothing to
// look at follows from the slice, so its result can be stored; one that is not
// in the list of such reasons would run again on every check.
func TestIdleReasonsAreKeyed(t *testing.T) {
	var manifests []string
	for _, dir := range []string{"core", "examples", "testdata", "testdata/negative"} {
		found, err := filepath.Glob(filepath.Join("..", "..", dir, "*", "tartarus.json"))
		if err != nil {
			t.Fatal(err)
		}
		manifests = append(manifests, found...)
	}
	reasons := map[string]bool{}
	for _, path := range manifests {
		dir := filepath.Dir(path)
		m, err := contract.LoadManifest(dir)
		if err != nil || m.IsAdopted() {
			continue
		}
		if m.ResolvedDeps, err = contract.ResolveDeps(dir, m); err != nil {
			continue
		}
		for gate, plan := range PlansFor(dir, m, true) {
			if !plan.idle || invocationOf(gate) < 0 || reasons[plan.none] {
				continue
			}
			reasons[plan.none] = true
			if !keyedSkip(plan.none) {
				t.Errorf("%s of %s is idle for a reason that is not keyed: %q", gate, m.Name, plan.none)
			}
		}
	}
	if len(reasons) < 10 {
		t.Errorf("only %d reasons were judged", len(reasons))
	}
}

// TestDiffExecNeedsEveryRun (CP 9.13i): of two test programs one ran on one
// lane only. Until then the comparison passed with the runs that it had.
func TestDiffExecNeedsEveryRun(t *testing.T) {
	m := &contract.Manifest{SchemaVersion: 2, Mode: contract.ModeGreenfield, Compliance: contract.ComplianceC99Strict, Triage: "tartarus_core", Env: "hosted"}
	dir := accountSlice(t, m)
	m.Tests = []string{"test_s.c", "test_two.c"}
	m.TestExit = map[string]int{"test_two.c": 3}
	if err := os.WriteFile(filepath.Join(dir, "test_two.c"), []byte("int main(void)\n{\n    return 0;\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan := diffPlan(dir, m)
	var traces []TraceResult
	for _, p := range layer4ProfilesFor(m) {
		if p.RecordTrace {
			for _, program := range testPrograms(dir, m, lanes.LaneX8664GCC) {
				traces = append(traces, TraceResult{Program: program.label, Gate: p.Gate, Arch: p.Arch, Ran: true, ExitCode: program.exit})
			}
		}
	}
	judge := func(traces []TraceResult) gateOutput {
		return plan.concluded(diffGate, func() gateOutput { return RunDiffExec(traces, nil) })
	}
	if out := judge(traces); out.Gate.Status != diag.StatusPass || len(traces) < 6 {
		t.Fatalf("%d runs, all there: %+v", len(traces), out)
	}
	for i := range traces {
		if out := judge(slices.Delete(slices.Clone(traces), i, i+1)); out.Gate.Status != diag.StatusFail ||
			!slices.ContainsFunc(out.Diags, func(d diag.Diagnostic) bool { return strings.Contains(d.Message, traces[i].Gate) }) {
			t.Errorf("without the run of %s on %s: %+v", traces[i].Program, traces[i].Gate, out)
		}
	}
	lone := slices.DeleteFunc(slices.Clone(traces), func(tr TraceResult) bool {
		return tr.Program == traces[1].Program && tr.Gate != traces[0].Gate
	})
	if out := judge(lone); out.Gate.Status != diag.StatusFail {
		t.Errorf("one program ran on one lane only: %+v", out)
	}
}

// TestSilentLockFailsWithoutALane (CP 9.13i): a brownfield lock that holds no
// event of the legacy program fails, also where no lane records a run.
func TestSilentLockFailsWithoutALane(t *testing.T) {
	m := &contract.Manifest{SchemaVersion: 2, Mode: contract.ModeBrownfield, Compliance: contract.CompliancePortable, Triage: "tartarus_core", Env: "hosted"}
	dir := accountSlice(t, m)
	m.Sources = append(m.Sources, "s.aarch64.S") // for no CPU of a lane that records
	m.SourceWhen = map[string]map[string]string{"s.aarch64.S": {"asm_arch": "aarch64"}}
	for _, tc := range []struct {
		events []string
		want   string
	}{{nil, diag.StatusFail}, {[]string{"T_DIFF u32 a 1"}, diag.StatusSkipped}} {
		if err := contract.WriteLock(dir, &contract.Lockfile{OracleDiffLines: tc.events}); err != nil {
			t.Fatal(err)
		}
		out := diffPlan(dir, m).concluded(diffGate, func() gateOutput { return compareRuns(dir, m, nil, nil) })
		if out.Gate.Status != tc.want {
			t.Errorf("%d events: %s, want %s: %+v", len(tc.events), out.Gate.Status, tc.want, out)
		}
	}
}

// TestSizeNeedsEveryLane (CP 9.13i): a lane that did not build has no size, and
// the gate says which one.
func TestSizeNeedsEveryLane(t *testing.T) {
	m := accountTiers()["portable"]
	dir := accountSlice(t, m)
	plan := PlansFor(dir, m, true)[sizeGate]
	var all []diag.LaneSize
	for _, lane := range SizeLanes(dir, m, true) {
		all = append(all, diag.LaneSize{Lane: lane, Text: 1})
	}
	if out := (&sizeRun{sizes: slices.Clone(all)}).result(plan, nil); out.Gate.Status != diag.StatusPass || len(all) < 7 {
		t.Fatalf("%d lanes, all built: %+v", len(all), out)
	}
	for i, lane := range all {
		out := (&sizeRun{sizes: slices.Delete(slices.Clone(all), i, i+1)}).result(plan, []string{"why it did not build"})
		if out.Gate.Status != diag.StatusFail || len(out.Diags) != 1 || !strings.Contains(out.Diags[0].Message, strings.TrimPrefix(sizeItem(lane.Lane), "size on ")) ||
			!strings.Contains(out.Diags[0].Message, "why it did not build") {
			t.Errorf("without %s: %+v", lane.Lane, out)
		}
	}
}

// TestImageHasNoWindowsCxx (CP 9.13i): the plan of a C++ slice says that the
// image has no C++ compiler for Windows. When it gets one, this fails: then
// windowsPlan gives those slices their files.
func TestImageHasNoWindowsCxx(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docker", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(raw); !strings.Contains(text, "gcc-mingw-w64") || strings.Contains(text, "g++-mingw-w64") {
		t.Error("docker/Dockerfile installs a C++ compiler for Windows, or no compiler for it at all")
	}
}

// TestNotRunNamesWhatTheSliceHas (CP 9.13i): a lane for whose CPU the slice has
// no assembly, and a concurrent hosted slice without a harness, stand at the
// top of the report; a gate that is not for the slice does not. Neither fails.
func TestNotRunNamesWhatTheSliceHas(t *testing.T) {
	m := accountTiers()["portable"]
	dir := accountSlice(t, m)
	if err := os.WriteFile(filepath.Join(dir, "s.x86_64.S"), []byte(".text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.Sources = append(m.Sources, "s.x86_64.S")
	m.SourceWhen = map[string]map[string]string{"s.x86_64.S": {"asm_arch": "x86_64"}}
	plans := PlansFor(dir, m, false)
	var gs []diag.GateResult
	for _, gate := range slices.Sorted(maps.Keys(plans)) {
		if plans[gate].idle {
			gs = append(gs, newAccount(gate, dir, plans[gate]).idle().Gate)
		} else {
			gs = append(gs, diag.GateResult{Name: gate, Status: diag.StatusPass, Account: plans[gate].record()})
		}
	}
	rep := diag.Report{Status: diag.StatusPass, Gates: gs}
	judge(&rep, contract.CompliancePortable, plans)
	var named []string
	for _, n := range rep.NotRun {
		named = append(named, n.Gate)
		if n.Reason == "" {
			t.Errorf("%s has no reason", n.Gate)
		}
	}
	slices.Sort(named)
	if want := []string{dosGate, "L3-sparc-user", sparc64UserGate, proofGate}; !slices.Equal(slices.Compact(named), want) {
		t.Errorf("not run: %+v, want %v", rep.NotRun, want)
	}
	if rep.Status != diag.StatusPass {
		t.Errorf("the report fails: %+v", rep.Diagnostics)
	}
}
