package gates

import (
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

	"github.com/itsAndrewHolder/Tartarus/docs"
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
// Only account.settle says "pass", and only when the two are equal. A wrapper
// returns a verdict, which has findings and no way to say it.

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
}

// withoutAccount are the gates that still say "pass" without an account, from
// docs/gates-without-account.json. A gate of the catalogue has a plan or stands
// there (TestEveryGateHasAPlanOrIsListed), and the list can only shrink
// (scripts/strictness-check.sh).
var withoutAccount = sync.OnceValue(func() map[string]bool {
	var doc struct {
		Entries []struct {
			Note string `json:"note"` // the gate, as scripts/check-shrink-only.sh counts it
		} `json:"entries"`
	}
	if err := json.Unmarshal(docs.GatesWithoutAccount, &doc); err != nil {
		panic("docs/gates-without-account.json: " + err.Error())
	}
	set := make(map[string]bool, len(doc.Entries))
	for _, e := range doc.Entries {
		set[e.Note] = true
	}
	return set
})

// onlyFails are the gates that a report names only when they failed. A pass of
// one is a new check under an old name.
var onlyFails = map[string]bool{"L4-setup": true}

// requireAccounts fails every gate that passed without an account although it
// is not on the list. With plans, those of the gates that belong in this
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
		case g.Status == diag.StatusFail || withoutAccount()[g.Name]:
			continue
		case planned && !plan.keptBy(g):
			refuse(g.Name, "says "+strconv.Quote(g.Status)+", which is not the answer to its plan")
		case !planned && g.Status == diag.StatusPass && (g.Account == nil || plans != nil):
			refuse(g.Name, "says that it passed, but not what it looked at")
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

// accountsHold reports whether stored results are still the answer to today's
// plans: a gate that has a plan needs an account that equals it, and any other
// gate has to be on the list.
func accountsHold(gs []diag.GateResult, plans map[string]gatePlan) bool {
	for _, g := range gs {
		if withoutAccount()[g.Name] {
			continue
		}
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

// halfIsWhole reports whether a stored half of Layer 1 has every gate that
// today's plans expect in it. The inventory of a GNU slice is in neither: it is
// made for every report (verify.go). Any other invocation has no plan yet.
func halfIsWhole(invocation string, gs []diag.GateResult, plans map[string]gatePlan) bool {
	if invocation != verifyInvocationNames[cacheLayer1Tools] && invocation != verifyInvocationNames[cacheLayer1] {
		return true
	}
	for gate := range plans {
		if gate != gnuInventoryGate && layer1ToolGates[gate] == (invocation == verifyInvocationNames[cacheLayer1Tools]) &&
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
	return g.Status == diag.StatusPass && g.Account != nil && *g.Account == *p.record()
}

// account collects what the tool of one gate shows that it looked at.
type account struct {
	gate, sliceDir string
	plan           gatePlan

	mu   sync.Mutex
	seen map[string]bool
	// lost says why something was not looked at, for the finding.
	lost []string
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

// missed notes why something could not be looked at.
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

// compiled is the verdict of a compiler's syntax check. Silence and exit 0 are
// its way to say "no error" for every file it was started with; anything it
// prints beside exit 0 is no answer that we know.
func (a *account) compiled(tool, rule, summary string, res cmdResult) verdict {
	v := verdict{summary: summary, ms: res.Duration.Milliseconds()}
	if res.broken() || res.ExitCode != 0 {
		v.failed, v.diags = true, buildDiags(a.gate, tool, rule, res)
		return v
	}
	if said := strings.TrimSpace(res.Stdout + res.Stderr); said != "" {
		a.missed(tool + " ended without an error but said: " + firstLine(said))
		return v
	}
	for _, tu := range res.translationUnits() {
		a.saw(a.file(tu))
	}
	return v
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

// settle turns a wrapper's verdict into the gate's result. It is the only
// place that says "pass" for a gate with a plan.
func (a *account) settle(v verdict) gateOutput {
	out := gateOutput{
		Gate:      diag.GateResult{Name: a.gate, Status: diag.StatusFail, DurationMs: v.ms, Summary: v.summary},
		Diags:     append(v.diags, v.records...),
		LockOrder: v.lockOrder, Stack: v.stack,
	}
	if v.failed || slices.ContainsFunc(v.diags, blocksLayer1) {
		return out
	}
	if why := a.gap(); why != "" {
		out.Diags = append(out.Diags, diag.Diagnostic{
			Gate: a.gate, Tool: "tartarus", RuleID: accountRule, Severity: "error",
			Message: fmt.Sprintf("%s has no finding, but it cannot show that it looked at everything: %s", a.gate, why),
		})
		return out
	}
	out.Gate.Status, out.Gate.Account = diag.StatusPass, a.plan.record()
	return out
}

// result runs the wrapper of the gate, unless its plan leaves it idle, and
// settles what it says.
func (a *account) result(run func(*account) verdict) gateOutput {
	if a.plan.idle {
		return gateOutput{Gate: diag.GateResult{
			Name:    a.gate,
			Status:  diag.StatusSkipped,
			Summary: a.plan.none,
		}}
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
	if len(parts) > 0 {
		parts = append(parts, a.lost...)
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

var sourceExts = []string{".c", ".cc", ".cpp", ".cxx"}

// translationUnits are the source files a tool was started with: the arguments
// before "--" that have the ending of a C or C++ file.
func (r cmdResult) translationUnits() []string {
	var out []string
	for _, arg := range r.argv {
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") && slices.Contains(sourceExts, filepath.Ext(arg)) {
			out = append(out, arg)
		}
	}
	return out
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

// lintJudged are the files that every rule of tartarus-lint judged to the end.
func lintJudged(outDir string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(outDir, "judged.json"))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Judged []string `json:"judged"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("judged.json: %w", err)
	}
	return doc.Judged, nil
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
