package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// diffTraceHint (CP 8.32) also names evaluation order: gcc and clang run the
// arguments of a call in opposite orders.
const diffTraceHint = "Eliminate host-endian, word-size, alignment, or evaluation-order dependence (two calls in one expression that share state)."

// TraceResult holds deterministic Differential Execution output for one architecture gate.
type TraceResult struct {
	PagingState string `json:",omitempty"`
	Gate        string
	Arch        string
	// Program (CP 7.13b) names the test program the trace comes from: the
	// test path when the slice has more than one, "" otherwise.
	Program   string `json:",omitempty"`
	Skipped   bool
	Ran       bool
	ExitCode  int
	DiffLines []string
}

type coreDiffReport struct {
	Match         bool   `json:"match"`
	Status        int    `json:"status"`
	Kind          string `json:"kind"`
	RefExit       int    `json:"ref_exit"`
	CandExit      int    `json:"cand_exit"`
	RefEvents     uint32 `json:"ref_events"`
	CandEvents    uint32 `json:"cand_events"`
	MismatchIndex uint32 `json:"mismatch_index"`
	RefEvent      string `json:"ref_event"`
	CandEvent     string `json:"cand_event"`
}

// ExtractDiffLines returns normalized T_DIFF:<tag>=<val> lines from stdout/serial output.
func ExtractDiffLines(output string) []string {
	norm := strings.ReplaceAll(output, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	lines := strings.Split(norm, "\n")
	out := make([]string, 0)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "T_DIFF:") {
			out = append(out, line)
		}
	}
	return out
}

func compareTracesWithCore(ref, cand TraceResult) (*diag.Diagnostic, bool) {
	tmpDir, err := os.MkdirTemp("", "tartarus-diff-*")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(tmpDir)

	refPath := filepath.Join(tmpDir, "ref.txt")
	candPath := filepath.Join(tmpDir, "cand.txt")
	if err := os.WriteFile(refPath, []byte(strings.Join(ref.DiffLines, "\n")), 0644); err != nil {
		return nil, false
	}
	if err := os.WriteFile(candPath, []byte(strings.Join(cand.DiffLines, "\n")), 0644); err != nil {
		return nil, false
	}

	res := runCmd(context.Background(), 10*time.Second, nil, tmpDir, coreBinPath(),
		"diff", fmt.Sprintf("%d", ref.ExitCode), refPath, fmt.Sprintf("%d", cand.ExitCode), candPath)
	raw := strings.TrimSpace(res.Stdout)
	if raw == "" {
		return nil, false
	}
	var parsed coreDiffReport
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, false
	}
	if parsed.Match && res.ExitCode == 0 {
		return nil, true
	}

	var msg, hint string
	switch parsed.Kind {
	case "exit_code":
		msg = fmt.Sprintf("Cross-architecture exit code divergence between %s (%d) and %s (%d).",
			ref.Arch, ref.ExitCode, cand.Arch, cand.ExitCode)
		hint = "Inspect integer width, signedness, overflow, or endianness assumptions."
	case "count":
		msg = fmt.Sprintf("Cross-architecture T_DIFF event count divergence between %s (%d) and %s (%d).",
			ref.Arch, parsed.RefEvents, cand.Arch, parsed.CandEvents)
		hint = "Ensure deterministic control flow emits identical T_DIFF events on every architecture."
	default:
		msg = fmt.Sprintf("Cross-architecture T_DIFF trace divergence at event #%d between %s (%q) and %s (%q).",
			parsed.MismatchIndex, ref.Arch, parsed.RefEvent, cand.Arch, parsed.CandEvent)
		hint = diffTraceHint
	}
	return &diag.Diagnostic{
		Gate:     "L4-diff-exec",
		Tool:     "tartarus-core",
		RuleID:   "T-L4-DIFF-DIVERGENCE",
		Severity: "error",
		Message:  msg,
		Hint:     hint,
	}, true
}

var emitCallRe = regexp.MustCompile(`\bt_emit_(?:u32|i32|f64_bits)\s*\(`)

// emittingPrograms (CP 9.13h) says, by the program names the traces carry,
// which test programs send events: those whose own text calls t_emit_*. "" is
// the one program of a slice whose tests are linked together.
func emittingPrograms(sliceDir string, m *contract.Manifest) map[string]bool {
	emits := map[string]bool{}
	for _, test := range m.Tests {
		raw, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(test)))
		if err != nil {
			continue // it did not compile either
		}
		inBlock := false
		for _, line := range strings.Split(string(raw), "\n") {
			var code string
			code, _, inBlock = splitCLine(line, inBlock)
			if emitCallRe.MatchString(code) {
				emits[""], emits[test] = true, true
				break
			}
		}
	}
	return emits
}

// RunDiffExec compares deterministic outputs and exit codes across DOS,
// SPARC, and Linux. CP 7.13b: traces are compared per test program, each
// program only with its own runs on the other lanes; a slice with one
// program gets exactly the pre-7.13b result.
//
// emits names the programs whose source sends events (emittingPrograms): when
// no lane saw one, the lanes agree about nothing (CP 9.13h).
func RunDiffExec(traces []TraceResult, emits map[string]bool) gateOutput {
	var order []string
	groups := map[string][]TraceResult{}
	for _, tr := range traces {
		// A gate-level skip has no program of its own.
		if tr.Skipped {
			continue
		}
		if _, ok := groups[tr.Program]; !ok {
			order = append(order, tr.Program)
		}
		groups[tr.Program] = append(groups[tr.Program], tr)
	}
	if len(order) == 0 {
		return diffExecProgram(nil, false, false)
	}
	if len(order) == 1 {
		return diffExecProgram(groups[order[0]], order[0] != "", emits[order[0]])
	}
	merged := gateOutput{Gate: diag.GateResult{Name: "L4-diff-exec"}}
	var failed, rest []string
	passed := 0
	for _, name := range order {
		o := diffExecProgram(groups[name], true, emits[name])
		label := name
		if label == "" {
			label = "(unlabelled)"
		}
		for _, d := range o.Diags {
			d.Message = "[" + label + "] " + d.Message
			merged.Diags = append(merged.Diags, d)
		}
		line := label + ": " + o.Gate.Summary
		switch o.Gate.Status {
		case diag.StatusFail:
			failed = append(failed, line)
		case diag.StatusPass:
			passed++
			rest = append(rest, line)
		default:
			rest = append(rest, line)
		}
	}
	switch {
	case len(failed) > 0:
		merged.Gate.Status = diag.StatusFail
		merged.Gate.Summary = strings.Join(append(failed, rest...), "; ")
	case passed == 0:
		merged.Gate.Status = diag.StatusSkipped
		merged.Gate.Summary = strings.Join(rest, "; ")
	default:
		merged.Gate.Status = diag.StatusPass
		merged.Gate.Summary = fmt.Sprintf("%d test programs: %s", len(order), strings.Join(rest, "; "))
	}
	return merged
}

// diffExecProgram compares one test program's traces. The reference is the
// L4-gcc-O2 run, else any L4 run; anyRef (a slice with several programs)
// also accepts the first run on any lane, so a program no Linux lane selects
// is still compared across the lanes that ran it.
func diffExecProgram(traces []TraceResult, anyRef, emits bool) gateOutput {
	nothing := func(why string) gateOutput {
		return gateOutput{Gate: diag.GateResult{
			Name:    "L4-diff-exec",
			Status:  diag.StatusSkipped,
			Summary: why,
		}}
	}
	var ref *TraceResult
	for i := range traces {
		if traces[i].Ran && traces[i].Gate == "L4-gcc-O2" {
			ref = &traces[i]
			break
		}
	}
	if ref == nil {
		for i := range traces {
			if traces[i].Ran && strings.HasPrefix(traces[i].Gate, "L4-") {
				ref = &traces[i]
				break
			}
		}
	}
	if ref == nil && anyRef {
		for i := range traces {
			if traces[i].Ran {
				ref = &traces[i]
				break
			}
		}
	}
	if ref == nil {
		return nothing("skipped (no Linux reference execution completed)")
	}

	useCore := hasCoreBin()
	var diags []diag.Diagnostic
	compared := 0
	// arches names every compared run, reference first (CP 6.5: the summary
	// shows which lanes, and so which t_u64 backends, agreed).
	arches := []string{ref.Arch + " (reference)"}
	for _, tr := range traces {
		if !tr.Ran || tr.Gate == ref.Gate {
			continue
		}
		compared++
		arches = append(arches, tr.Arch)
		if useCore {
			if d, ok := compareTracesWithCore(*ref, tr); ok {
				if d != nil {
					diags = append(diags, *d)
				}
				continue
			}
		}
		if tr.ExitCode != ref.ExitCode {
			diags = append(diags, diag.Diagnostic{
				Gate:     "L4-diff-exec",
				Tool:     "tartarus-diff",
				RuleID:   "T-L4-DIFF-DIVERGENCE",
				Severity: "error",
				Message: fmt.Sprintf("Cross-architecture exit code divergence between %s (%d) and %s (%d).",
					ref.Arch, ref.ExitCode, tr.Arch, tr.ExitCode),
				Hint: "Inspect integer width, signedness, overflow, or endianness assumptions.",
			})
			continue
		}
		if !equalStringSlices(ref.DiffLines, tr.DiffLines) {
			diags = append(diags, diag.Diagnostic{
				Gate:     "L4-diff-exec",
				Tool:     "tartarus-diff",
				RuleID:   "T-L4-DIFF-DIVERGENCE",
				Severity: "error",
				Message: fmt.Sprintf("Cross-architecture T_DIFF trace divergence between %s %v and %s %v.",
					ref.Arch, ref.DiffLines, tr.Arch, tr.DiffLines),
				Hint: diffTraceHint,
			})
		}
	}

	if len(diags) > 0 {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    "L4-diff-exec",
				Status:  diag.StatusFail,
				Summary: fmt.Sprintf("%d divergence(s) across %d arch(es)", len(diags), compared+1),
			},
			Diags: diags,
		}
	}
	if compared == 0 {
		return nothing(fmt.Sprintf("skipped (ran on %s only, compared with nothing)", ref.Arch))
	}
	if len(ref.DiffLines) == 0 && emits {
		return gateOutput{
			Gate: diag.GateResult{Name: "L4-diff-exec", Status: diag.StatusFail, Summary: "the test sends events, but no lane printed one"},
			Diags: []diag.Diagnostic{{
				Gate: "L4-diff-exec", Tool: "tartarus-diff", RuleID: accountRule, Severity: "error",
				Message: fmt.Sprintf("The test program calls t_emit_*, but none of the %d runs printed an event, so only their exit codes were compared.", compared+1),
				Hint:    "Reach a t_emit_* call on every run, or remove the calls that no run reaches.",
			}},
		}
	}
	events := fmt.Sprintf("%d diff events", len(ref.DiffLines))
	if len(ref.DiffLines) == 0 {
		events += ", exit codes only"
	}
	return gateOutput{
		Gate: diag.GateResult{
			Name:    "L4-diff-exec",
			Status:  diag.StatusPass,
			Summary: fmt.Sprintf("matched across %d arch targets (%s): %s", compared+1, events, strings.Join(arches, ", ")),
		},
	}
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
