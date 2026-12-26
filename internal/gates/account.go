package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// The account of a gate (CP 9.13h). A gate that passes by the absence of a
// finding also passes when its tool died, read nothing or read another file.
// So a pass has two halves here:
//
//   - the plan names everything the gate has to look at, before its tool
//     starts, from the manifest and the sources and never from a result;
//   - the account holds what the ended tool shows that it looked at.
//
// Only account.conclude says "pass", and only when the two are equal. A wrapper
// of Layer 1 returns a verdict, which has findings and no way to say it; a lane,
// a proof or a comparison returns its parts, which "ran" (CP 9.13i).

// statusRan is how one part of a gate ends well: a program, a lane, a pair. It
// is no result of a gate, and a report that holds it is refused.
const statusRan = "ran"

// accountRule is the finding of a gate that cannot show what it looked at.
const accountRule = diag.AccountRuleID

// gatePlan is what one gate has to look at: slice-relative files, and
// "<kind>:<name>" for anything else.
type gatePlan struct {
	items []string
	// none says why nothing is eligible. A plan without items and without a
	// reason is a fault of the plan, not a pass.
	none string
	// idle: with nothing eligible the gate does not run, and says "skipped".
	idle bool
	// unmet says what the slice has for this gate that it cannot look at: no
	// one wrote the harness, or the assembly for that CPU. It stands at the top
	// of the report (diag.Report.NotRun) and is no failure.
	unmet []string
	// excuse is how the reason starts that a tool may give for not judging the
	// slice, where a ruling allows that. Such a skip stands at the top too.
	excuse string
	// reads are the files of the slice that a compiler may open beside the
	// items; nil when nobody planned them.
	reads []string
}

func idlePlan(reason string) gatePlan { return gatePlan{none: reason, idle: true} }

// openPlan is idlePlan for a slice that does have something for the gate.
func openPlan(reason string) gatePlan {
	return gatePlan{none: reason, idle: true, unmet: []string{reason}}
}

// excused reports a skip that the plan allows its tool.
func (p gatePlan) excused(g diag.GateResult) bool {
	return p.excuse != "" && g.Status == diag.StatusSkipped && strings.HasPrefix(g.Summary, p.excuse)
}

// onlyFails are the gates that a report names only when they failed. A pass of
// one is a new check under an old name.
var onlyFails = map[string]bool{
	"L0-circuit-breaker": true, "L0-contract-lock": true, "L0-deps": true, "L0-lock": true, "L0-manifest": true,
	"L0-ratchet-policy": true, "L0-sandbox": true, "L0-setup": true, "L0-state": true, "L0-version": true, "L4-setup": true,
}

// requireAccounts fails every gate that passed without an account. With plans, those of the gates that belong in this
// report, it also fails one whose result is not the answer to its plan, and one
// that is missing. Before the tier matrix, which turns a failure of an advisory
// gate into a pass of another kind.
func requireAccounts(rep *diag.Report, plans map[string]gatePlan) {
	refuse := func(gate, why string) {
		rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
			Gate: gate, Tool: "tartarus", RuleID: accountRule, Severity: "error", Message: gate + " " + why,
		})
	}
	reported := map[string]bool{}
	for i, g := range rep.Gates {
		reported[g.Name] = true
		plan, planned := plans[g.Name]
		switch {
		case g.Status == diag.StatusFail:
			continue
		case planned && !plan.keptBy(g):
			refuse(g.Name, "says "+strconv.Quote(g.Status)+", which is not the answer to its plan")
		case !planned && g.Status == diag.StatusPass && (g.Account == nil || plans != nil):
			refuse(g.Name, "says that it passed, but not what it looked at")
		case g.Status == statusRan, onlyFails[g.Name] && g.Status == diag.StatusPass:
			refuse(g.Name, "says "+strconv.Quote(g.Status)+", which it cannot")
		default:
			continue
		}
		rep.Gates[i].Status = diag.StatusFail
	}
	for _, gate := range slices.Sorted(maps.Keys(plans)) {
		if !reported[gate] {
			rep.Gates = append(rep.Gates, diag.GateResult{Name: gate, Status: diag.StatusFail, Summary: "did not run"})
			refuse(gate, "has something to look at and did not run")
		}
	}
}

// RequireAccounts is the last look at a report before it is printed, whatever
// made it: a gate that says "pass" without saying what it looked at fails it.
func RequireAccounts(rep *diag.Report) {
	requireAccounts(rep, nil)
	if rep.Status == diag.StatusPass && slices.ContainsFunc(rep.Gates, func(g diag.GateResult) bool { return g.Status == diag.StatusFail }) {
		rep.Status = diag.StatusFail
	}
}

// accountsHold reports whether stored results are still the answer to today's
// plans.
func accountsHold(gs []diag.GateResult, plans map[string]gatePlan) bool {
	for _, g := range gs {
		if plan, ok := plans[g.Name]; !ok || !plan.keptBy(g) {
			return false
		}
	}
	return true
}

// reportHolds is accountsHold for a whole stored report, which also has to have
// every planned gate. The report was judged after its gates ran, so one that the
// tier matrix leaves out stands there as an idle one.
func reportHolds(gs []diag.GateResult, plans map[string]gatePlan, tier string) bool {
	judged := maps.Clone(plans)
	for gate, plan := range plans {
		i := slices.IndexFunc(gs, func(g diag.GateResult) bool { return g.Name == gate })
		if i < 0 {
			return false
		}
		if !plan.keptBy(gs[i]) && Classify(gate, tier).Mode == ModeSkip {
			judged[gate] = gatePlan{none: plan.none, idle: true}
		}
	}
	return accountsHold(gs, judged)
}

// layer1ToolGates are the gates of the stored half "layer1-tools"; every other
// planned gate is in the half "layer1".
var layer1ToolGates = map[string]bool{"L1-gcc": true, "L1-clang": true, "L1-clang-tidy": true, "L1-cppcheck-misra": true, "L1-c23-forward": true}

// invocationOf is the stored invocation that makes a gate. The inventory of a
// GNU slice and the two gates that are built from the lanes are in none: they
// are made for every report (verify.go).
func invocationOf(gate string) int {
	switch gate {
	case gnuInventoryGate, sizeGate, diffGate:
		return -1
	case coreLockGate:
		return cacheCoreLock
	case execOracleGateName:
		return cacheExecOracle
	case kernelGate:
		return cacheLayer3Kernel
	case sparc64UserGate:
		return cacheLayer3SPARC64
	}
	if layer1ToolGates[gate] {
		return cacheLayer1Tools
	}
	for prefix, i := range map[string]int{"L1-": cacheLayer1, "L2-": cacheLayer2, "L3-": cacheLayer3, "L4-": cacheLayer4, "L5-": cacheLayer5} {
		if strings.HasPrefix(gate, prefix) {
			return i
		}
	}
	return -1
}

// invocationIsWhole reports whether a stored invocation has every gate that
// today's plans expect in it. One that has nothing to look at is not asked for:
// the report adds the idle one of a C++ slice's two 32-bit SPARC gates.
func invocationIsWhole(invocation string, gs []diag.GateResult, plans map[string]gatePlan) bool {
	for gate, plan := range plans {
		if i := invocationOf(gate); i >= 0 && verifyInvocationNames[i] == invocation && !plan.idle &&
			!slices.ContainsFunc(gs, func(g diag.GateResult) bool { return g.Name == gate }) {
			return false
		}
	}
	return true
}

// planOf returns the plan of the items, sorted and each once; none is the
// reason that holds when there are no items.
func planOf(items []string, none string) gatePlan {
	items = slices.Clone(items)
	slices.Sort(items)
	items = slices.Compact(items)
	if len(items) > 0 {
		none = ""
	}
	return gatePlan{items: items, none: none}
}

// record is the plan as a passed gate reports it: the number of its items and
// a digest over their names, so another file with the right count differs.
func (p gatePlan) record() *diag.Account {
	if len(p.items) == 0 {
		return &diag.Account{None: p.none}
	}
	sum := sha256.Sum256([]byte(strings.Join(p.items, "\x00")))
	return &diag.Account{Items: len(p.items), Digest: hex.EncodeToString(sum[:8])}
}

// keptBy reports whether a stored result is still the answer to this plan.
func (p gatePlan) keptBy(g diag.GateResult) bool {
	if p.idle {
		return g.Status == newAccount(g.Name, "", p).result(nil).Gate.Status
	}
	return p.excused(g) || g.Status == diag.StatusPass && g.Account != nil && *g.Account == *p.record()
}

// account collects what the tool of one gate shows that it looked at.
type account struct {
	gate, sliceDir string
	plan           gatePlan

	mu   sync.Mutex
	seen map[string]bool
	// own are the files of the slice, for ownName.
	ownOnce sync.Once
	own     []ownFile
	// lost says what was not looked at; hints, why that may be.
	lost, hints []string
}

type ownFile struct {
	name string
	info os.FileInfo
}

func newAccount(gate, sliceDir string, plan gatePlan) *account {
	return &account{gate: gate, sliceDir: sliceDir, plan: plan, seen: map[string]bool{}}
}

// saw enters items that were looked at to their end.
func (a *account) saw(items ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, item := range items {
		a.seen[item] = true
	}
}

// missed enters something that could not be looked at, which fails the gate.
func (a *account) missed(why string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if why = strings.TrimSpace(why); why != "" && !slices.Contains(a.lost, why) {
		a.lost = append(a.lost, why)
	}
}

// file is the item of a file of the slice.
func (a *account) file(path string) string { return sliceItem(a.sliceDir, path) }

// sliceItem names path relative to the slice; a file outside it keeps its path.
func sliceItem(sliceDir, path string) string {
	if filepath.IsAbs(path) || strings.HasPrefix(path, filepath.Clean(sliceDir)+string(filepath.Separator)) {
		if rel, err := filepath.Rel(sliceDir, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			path = rel
		}
	}
	return filepath.ToSlash(filepath.Clean(path))
}

// verdict is what a wrapper says about its slice. It cannot say "pass": failed
// is for a tool that ended badly without a finding of its own.
type verdict struct {
	summary   string
	ms        int64
	failed    bool
	diags     []diag.Diagnostic
	records   []diag.Diagnostic // what an inventory lists: no fault
	lockOrder *diag.LockOrderReport
	stack     *diag.StackReport
}

// fault is the verdict of a gate that could not judge the slice.
func (a *account) fault(tool, rule, summary, message string) verdict {
	return verdict{summary: summary, failed: true, diags: []diag.Diagnostic{{
		Gate: a.gate, Tool: tool, RuleID: rule, Severity: "error", Message: message,
		FaultClass: diag.FaultInfrastructure,
	}}}
}

// toolFault is fault for a tool that did not end well.
func (a *account) toolFault(tool, rule string, res cmdResult) verdict {
	msg := tool + " " + res.how()
	if said := strings.TrimSpace(res.Stderr); said != "" {
		msg += ": " + said
	} else if said = strings.TrimSpace(res.Stdout); said != "" {
		msg += ": " + said
	}
	v := a.fault(tool, rule, res.how(), msg)
	v.ms = res.Duration.Milliseconds()
	if res.broken() {
		v.diags[0].FaultClass = res.faultClass()
	}
	return v
}

// because puts the reason before what the tool itself said.
func (v verdict) because(err error) verdict {
	for i := range v.diags {
		v.diags[i].Message = err.Error() + "; " + v.diags[i].Message
	}
	return v
}

// compiled is the verdict of a compiler's syntax check of files, each in a call
// of its own that also writes which files it read (-MD -MF, CP 9.13i: one call
// for all of them leaves the list of the last). That list is what the account
// takes, so a compiler that says nothing has to show that it read the file. It
// also takes any other file of the slice on a list that nobody planned: a
// header that no gate for text looks at. What a compiler prints beside exit 0
// is no answer that we know. The calls together have the time that the one call
// had: a slice may not take longer because it has more files.
func (a *account) compiled(ctx context.Context, tool, bin, rule, summary string, args, files []string) verdict {
	v := verdict{summary: summary}
	dir, err := os.MkdirTemp("", "tartarus-reads-*")
	if err != nil {
		return a.fault(tool, rule, err.Error(), err.Error())
	}
	defer os.RemoveAll(dir)
	runs := make([]cmdResult, len(files))
	var wg sync.WaitGroup
	for i, f := range files {
		wg.Add(1)
		go func() {
			defer wg.Done()
			own := append(slices.Clone(args), "-MD", "-MF", filepath.Join(dir, strconv.Itoa(i)+".d"), f)
			runs[i] = runCmd(ctx, CompileTimeout, nil, a.sliceDir, bin, own...)
		}()
	}
	wg.Wait()
	for i, res := range runs {
		v.ms += res.Duration.Milliseconds()
		if res.broken() || res.ExitCode != 0 {
			v.failed = true
			v.diags = append(v.diags, buildDiags(a.gate, tool, rule, res)...)
			continue
		}
		if said := strings.TrimSpace(res.Stdout + res.Stderr); said != "" {
			a.missed(tool + " ended without an error but said: " + firstLine(said))
			continue
		}
		a.read(files[i], filepath.Join(dir, strconv.Itoa(i)+".d"))
	}
	if limit := compileLimit; !v.failed && v.ms > limit.Milliseconds() {
		markCacheInterruption(ctx)
		slow := a.fault(tool, rule, "timeout", fmt.Sprintf("%s took %d ms for %d files; all of them together have %s", tool, v.ms, len(files), limit))
		slow.ms = v.ms
		return slow
	}
	return v
}

var compileLimit = CompileTimeout // a test lowers it

// read enters what a compiler's own list says that it read for file.
func (a *account) read(file, list string) {
	names, err := dependencies(list)
	if err != nil {
		a.missed(err.Error())
		return
	}
	if !slices.Contains(names, file) {
		a.missed("the compiler's list of the files that it read has no " + a.file(file))
		return
	}
	a.saw(a.file(file))
	for _, name := range names {
		item := a.file(name)
		if a.plan.reads != nil && (filepath.IsAbs(item) || strings.HasPrefix(item, "../")) {
			item = a.ownName(item)
		}
		if a.plan.reads == nil || filepath.IsAbs(item) || strings.HasPrefix(item, "../") {
			continue
		}
		if _, known := slices.BinarySearch(a.plan.reads, item); !known {
			a.saw(item)
			a.missed("no gate for the text of the slice knows that the compiler reads " + item)
		}
	}
}

// ownName is the slice's own name of a file that was read under another one,
// such as /proc/self/cwd/x.h (CP 9.13i); a file outside the slice keeps its name.
func (a *account) ownName(path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.sliceDir, path)
	}
	read, err := os.Stat(path)
	if err != nil {
		return path
	}
	a.ownOnce.Do(func() {
		_ = filepath.WalkDir(a.sliceDir, func(own string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if info, err := os.Stat(own); err == nil {
					a.own = append(a.own, ownFile{a.file(own), info})
				}
			}
			return nil
		})
	})
	for _, own := range a.own {
		if os.SameFile(read, own.info) {
			return own.name
		}
	}
	return path
}

// dependencies are the files of a rule that a compiler wrote with -MF, as make
// reads them: "\" before a line's end joins lines, before a space or "#" it
// keeps them in the name, and "$$" is one "$".
func dependencies(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	_, list, ok := strings.Cut(strings.ReplaceAll(string(raw), "\\\n", " "), ": ")
	if !ok {
		return nil, fmt.Errorf("%s: no rule of make", filepath.Base(path))
	}
	list, _, _ = strings.Cut(list, "\n") // -MP would add more rules
	var names []string
	var name strings.Builder
	end := func() {
		if name.Len() > 0 {
			names = append(names, name.String())
			name.Reset()
		}
	}
	for i := 0; i < len(list); i++ {
		switch c := list[i]; {
		case c == '\\' && i+1 < len(list) && strings.IndexByte(" #", list[i+1]) >= 0, c == '$' && i+1 < len(list) && list[i+1] == '$':
			i++
			name.WriteByte(list[i])
		case c == ' ' || c == '\t':
			end()
		default:
			name.WriteByte(c)
		}
	}
	end()
	return names, nil
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// readText reads a file of the slice for a scan in this process and enters it
// under item. A file that cannot be read stays out of the account.
func (a *account) readText(item, path string) (string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		a.missed(err.Error())
		return "", false
	}
	a.saw(item)
	return string(raw), true
}

// settle turns the verdict of a Layer 1 wrapper into the gate's result.
func (a *account) settle(v verdict) gateOutput {
	out := gateOutput{
		Gate:      diag.GateResult{Name: a.gate, Status: statusRan, DurationMs: v.ms, Summary: v.summary},
		Diags:     append(v.diags, v.records...),
		LockOrder: v.lockOrder, Stack: v.stack,
	}
	if v.failed || slices.ContainsFunc(v.diags, blocksLayer1) {
		out.Gate.Status = diag.StatusFail
	}
	out = a.conclude(out)
	if len(v.diags) == 0 && out.Gate.Status == diag.StatusFail {
		out.Gate.Account = nil // the tool ended badly and gave no finding that says how
	}
	return out
}

// conclude gives the parts of a gate its result. It is the only place that says
// "pass" for a gate: when every part ran and together they are the plan.
func (a *account) conclude(out gateOutput) gateOutput {
	a.saw(out.seen...)
	for _, why := range out.lost {
		a.missed(why)
	}
	a.hints = out.hints
	out.seen, out.lost, out.hints = nil, nil, nil
	why := a.gap()
	if out.Gate.Status == diag.StatusFail || a.plan.excused(out.Gate) {
		if why == "" && out.Gate.Status == diag.StatusFail {
			// It looked at everything: only then can its findings be old ones
			// that a baseline holds (Baselined).
			out.Gate.Account = a.plan.record()
		}
		return out
	}
	if why == "" && out.Gate.Status == statusRan {
		out.Gate.Status, out.Gate.Account = diag.StatusPass, a.plan.record()
		return out
	}
	if out.Gate.Status != statusRan {
		why = strings.Trim("it says "+strconv.Quote(out.Gate.Status)+" ("+out.Gate.Summary+"); "+why, "; ")
	}
	out.Gate.Status = diag.StatusFail
	out.Diags = append(out.Diags, diag.Diagnostic{
		Gate: a.gate, Tool: "tartarus", RuleID: accountRule, Severity: "error",
		Message: fmt.Sprintf("%s has no finding, but it cannot show that it looked at everything: %s", a.gate, why),
	})
	return out
}

// concluded runs a gate that is made of parts against its plan; an idle one
// does not run.
func (p gatePlan) concluded(gate string, run func() gateOutput) gateOutput {
	a := newAccount(gate, "", p)
	if p.idle {
		return a.idle()
	}
	return a.conclude(run())
}

// idle is the result of a gate that has nothing to look at.
func (a *account) idle() gateOutput {
	return gateOutput{Gate: diag.GateResult{Name: a.gate, Status: diag.StatusSkipped, Summary: a.plan.none}}
}

// Shown is the result of a check that Tartarus makes in this process: want is
// what it has to look at, seen what it did, and none why want may be empty. The
// status of g is empty, or already a failure (CP 9.13i).
func Shown(g diag.GateResult, want, seen []string, none string) (diag.GateResult, []diag.Diagnostic) {
	if g.Status == "" {
		g.Status = statusRan
	}
	out := planOf(want, none).concluded(g.Name, func() gateOutput { return gateOutput{Gate: g, seen: seen} })
	return out.Gate, out.Diags
}

// Baselined turns a failed gate into a pass when all its findings are known
// debt of a baseline that only shrinks. A gate that failed before it had looked
// at everything has no account and stays as it is.
func Baselined(g *diag.GateResult, summary string) bool {
	if g.Status != diag.StatusFail || g.Account == nil {
		return false
	}
	g.Status, g.Summary = diag.StatusPass, summary
	return true
}

// ran enters what a part looked at, if it ended well and has nothing lost.
func (o gateOutput) ran(items ...string) gateOutput {
	if o.Gate.Status == statusRan && len(o.lost) == 0 {
		o.seen = append(o.seen, items...)
	}
	return o
}

// result runs the wrapper of the gate, unless its plan leaves it idle, and
// settles what it says.
func (a *account) result(run func(*account) verdict) gateOutput {
	if a.plan.idle {
		return a.idle()
	}
	return a.settle(run(a))
}

// gap says how the account differs from the plan; "" when it does not.
func (a *account) gap() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.plan.items) == 0 && a.plan.none == "" {
		return "its plan names nothing and gives no reason"
	}
	var missing, extra []string
	for _, item := range a.plan.items {
		if !a.seen[item] {
			missing = append(missing, item)
		}
	}
	for item := range a.seen {
		if _, planned := slices.BinarySearch(a.plan.items, item); !planned {
			extra = append(extra, item)
		}
	}
	slices.Sort(extra)
	var parts []string
	if len(missing) > 0 {
		parts = append(parts, fmt.Sprintf("%d of %d not looked at (%s)", len(missing), len(a.plan.items), someOf(missing)))
	}
	if len(extra) > 0 {
		parts = append(parts, "looked at instead, without being planned: "+someOf(extra))
	}
	// A miss is a gap also when every planned item was seen.
	if parts = append(parts, a.lost...); len(parts) > 0 {
		parts = append(parts, a.hints...)
	}
	return strings.Join(parts, "; ")
}

func someOf(items []string) string {
	const most = 8
	if len(items) > most {
		return fmt.Sprintf("%s and %d more", strings.Join(items[:most], ", "), len(items)-most)
	}
	return strings.Join(items, ", ")
}

// blocksLayer1 reports whether a finding of a Layer 1 gate fails it.
func blocksLayer1(d diag.Diagnostic) bool {
	return d.Severity != "note" && !isNonBlockingThreadInfo(d)
}

// how says how a process ended, for a message.
func (r cmdResult) how() string {
	switch {
	case r.notStarted:
		return fmt.Sprintf("could not be started (%v)", r.Err)
	case r.TimedOut:
		return "timed out"
	case r.Signaled:
		return "was killed by a signal (" + r.SignalName + ")"
	}
	return fmt.Sprintf("ended with exit code %d", r.ExitCode)
}

// words is what a tool that failed said, for a finding, which is never empty.
func (r cmdResult) words(said string) string {
	if said = strings.TrimSpace(said); said == "" {
		return "it " + r.how() + " and said nothing"
	}
	return said
}

// tidyProfiled are the files clang-tidy ran its checks on: it stores one
// profile for each, with the time every check took.
func tidyProfiled(dir string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var files []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var doc struct {
			File    string                     `json:"file"`
			Profile map[string]json.RawMessage `json:"profile"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		if doc.File != "" && len(doc.Profile) > 0 {
			files = append(files, doc.File)
		}
	}
	return files, nil
}

// cppcheckAnalyzed are the files that cppcheck and its MISRA addon finished:
// the build directory lists the files, and the addon leaves its summary of
// each beside them, empty when the addon died.
func cppcheckAnalyzed(buildDir string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(buildDir, "files.txt"))
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		part := strings.SplitN(line, ":", 3) // <entry>:<configuration>:<file>
		if len(part) != 3 || filepath.Base(part[0]) != part[0] {
			return nil, fmt.Errorf("files.txt: unexpected line %q", line)
		}
		if info, err := os.Stat(filepath.Join(buildDir, part[0]+".ctu-info")); err == nil && info.Size() > 0 {
			files = append(files, part[2])
		}
	}
	return files, nil
}

// lintRecord is judged.json: the files that every rule of tartarus-lint judged to
// the end, and those that it searched for hidden characters (CP 9.15).
type lintRecord struct {
	Judged   []string `json:"judged"`
	Searched []string `json:"searched"`
}

// hiddenItem is the entry of a file that has been searched for hidden characters.
const hiddenItem = "hidden characters:"

// lintLooked enters what tartarus-lint wrote about its own run.
func (a *account) lintLooked(outDir string) {
	raw, err := os.ReadFile(filepath.Join(outDir, "judged.json"))
	if err != nil {
		a.missed(err.Error())
		return
	}
	var rec lintRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		a.missed("judged.json: " + err.Error())
		return
	}
	a.looked(rec.Judged, nil)
	for _, f := range rec.Searched {
		a.saw(hiddenItem + a.file(f))
	}
}

// looked enters the files a tool's own record names; a record that cannot be
// read enters none.
func (a *account) looked(files []string, err error) {
	if err != nil {
		a.missed(err.Error())
		return
	}
	for _, f := range files {
		a.saw(a.file(f))
	}
}
