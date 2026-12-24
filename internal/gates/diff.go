package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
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
		// CP 9.13i: a match is one only between the traces that it was given.
		return nil, int(parsed.RefEvents) == len(ref.DiffLines) && int(parsed.CandEvents) == len(cand.DiffLines)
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
		Gate:     diffGate,
		Tool:     "tartarus-core",
		RuleID:   "T-L4-DIFF-DIVERGENCE",
		Severity: "error",
		Message:  msg,
		Hint:     hint,
	}, true
}

var emitCallRe = regexp.MustCompile(`\bt_emit_(?:u32|i32|f64_bits)\s*\(`)

// emittingPrograms (CP 9.13h) says, by the program names the traces carry,
// which test programs send events: those whose text, with the files of the slice
// that it includes (CP 9.13i), calls t_emit_*. "" is
// the one program of a slice whose tests are linked together.
func emittingPrograms(sliceDir string, m *contract.Manifest) map[string]bool {
	emits := map[string]bool{}
	for _, test := range m.Tests {
		var texts []string
		for _, file := range withIncluded(sliceDir, m, []string{test}) {
			raw, err := os.ReadFile(filepath.Join(sliceDir, filepath.Clean(file)))
			if err != nil {
				raw = nil // it did not compile either
			}
			texts = append(texts, codeOf(string(raw)))
		}
		if sendsEvents(texts[0], texts[1:]) {
			emits[""], emits[test] = true, true
		}
	}
	return emits
}

// codeOf is C text without its comments and the contents of its strings.
func codeOf(text string) string {
	var out strings.Builder
	inBlock := false
	for _, line := range logicalLines(text) {
		var code string
		code, _, inBlock = splitCLine(line, inBlock)
		out.WriteString(code + "\n")
	}
	return out.String()
}

var (
	wordRe      = regexp.MustCompile(`\w+`)
	defineRe    = regexp.MustCompile(`^\s*(?:#|%:)\s*define\s+(\w+)(.*)`)
	calledRe    = regexp.MustCompile(`(\w+)\s*\(`)
	filledRe    = regexp.MustCompile(`(\w+)\s*(?:\[|=).*=\s*\{$|(\w+)\s*=\s*\{$`)
	blockRe     = regexp.MustCompile(`[^{}]*[{}]|[^{}]+$`)
	attributeRe = regexp.MustCompile(`(?s)\b__attribute(?:__)?\s*\(\(.*?\)\)|\[\[.*?\]\]`)
	scopeRe     = regexp.MustCompile(`\bnamespace\b[^;()]*$|\bextern\b[^;()=]*$`)
)

// sendsEvents reports whether the code of a test calls t_emit_*, itself or
// through a function or macro of the headers that it names. A call whose
// function is not found, such as one in a class, counts for every test.
func sendsEvents(test string, headers []string) bool {
	if emitCallRe.MatchString(test) {
		return true
	}
	bodies := map[string]string{} // of each function and macro of the headers
	for _, header := range headers {
		var code strings.Builder
		for _, line := range strings.Split(header, "\n") {
			if m := defineRe.FindStringSubmatch(line); m != nil {
				bodies[m[1]] += m[2] + "\n"
			} else {
				code.WriteString(line + "\n")
			}
		}
		depth, name, head := 0, "", ""
		for _, part := range blockRe.FindAllString(code.String(), -1) {
			if depth == 0 {
				head = attributeRe.ReplaceAllString(part[strings.LastIndexByte(part, ';')+1:], "")
				part, name = head, ""
				if m := filledRe.FindStringSubmatch(head); m != nil { // a table of functions
					name = m[1] + m[2]
				} else if m := calledRe.FindStringSubmatch(head); m != nil {
					name = m[1]
				}
			}
			bodies[name] += part + "\n"
			switch {
			case strings.HasSuffix(part, "}"):
				depth = max(0, depth-1)
			case strings.HasSuffix(part, "{") && (depth > 0 || !scopeRe.MatchString(strings.TrimSuffix(head, "{"))):
				depth++
			}
		}
	}
	sends := map[string]bool{}
	named := func(code string) bool {
		return slices.ContainsFunc(wordRe.FindAllString(code, -1), func(word string) bool { return sends[word] })
	}
	for more := true; more; {
		more = false
		for name, body := range bodies {
			if !sends[name] && (emitCallRe.MatchString(body) || named(body)) {
				sends[name], more = true, true
			}
		}
	}
	return sends[""] || named(test)
}

// oracleTraceGate and oracleTraceArch name the events of a brownfield slice's
// legacy program, which its lock holds, as a run in the comparison.
const (
	oracleTraceGate = "L0-brownfield-oracle"
	oracleTraceArch = "legacy-oracle"
)

// RunDiffExec compares deterministic outputs and exit codes across DOS,
// SPARC, and Linux. CP 7.13b: traces are compared per test program, each
// program only with its own runs on the other lanes; a slice with one
// program gets exactly the pre-7.13b result.
//
// emits names the programs whose source sends events (emittingPrograms): when
// no lane saw one, the lanes agree about nothing (CP 9.13h). What was compared
// goes into the account, so a run that is missing fails the gate (CP 9.13i).
func RunDiffExec(traces []TraceResult, emits map[string]bool) gateOutput {
	var order []string
	groups := map[string][]TraceResult{}
	for _, tr := range traces {
		if !tr.Ran {
			continue
		}
		if _, ok := groups[tr.Program]; !ok {
			order = append(order, tr.Program)
		}
		groups[tr.Program] = append(groups[tr.Program], tr)
	}
	if len(order) == 0 {
		return gateOutput{Gate: diag.GateResult{Name: diffGate, Status: statusRan, Summary: "no run to compare"}}
	}
	if len(order) == 1 {
		return diffExecProgram(groups[order[0]], emits[order[0]])
	}
	merged := gateOutput{Gate: diag.GateResult{Name: diffGate, Status: statusRan}}
	var failed, rest []string
	for _, name := range order {
		o := diffExecProgram(groups[name], emits[name])
		label := name
		if label == "" {
			label = "(unlabelled)"
		}
		merged.seen = append(merged.seen, o.seen...)
		merged.lost = append(merged.lost, o.lost...)
		for _, d := range o.Diags {
			d.Message = "[" + label + "] " + d.Message
			merged.Diags = append(merged.Diags, d)
		}
		line := label + ": " + o.Gate.Summary
		if o.Gate.Status == diag.StatusFail {
			failed = append(failed, line)
		} else {
			rest = append(rest, line)
		}
	}
	merged.Gate.Summary = fmt.Sprintf("%d test programs: %s", len(order), strings.Join(rest, "; "))
	if len(failed) > 0 {
		merged.Gate.Status = diag.StatusFail
		merged.Gate.Summary = strings.Join(append(failed, rest...), "; ")
	}
	return merged
}

// diffReference picks the run that the others are held against: the L4-gcc-O2
// run, else any L4 run, else the first run on any lane, so that a program no
// Linux lane selects is still compared across the lanes that ran it.
func diffReference(traces []TraceResult) int {
	for _, prefix := range []string{"L4-gcc-O2", "L4-"} {
		if i := slices.IndexFunc(traces, func(tr TraceResult) bool { return strings.HasPrefix(tr.Gate, prefix) }); i >= 0 {
			return i
		}
	}
	return 0
}

// diffExecProgram compares the runs of one test program.
func diffExecProgram(traces []TraceResult, emits bool) gateOutput {
	at := diffReference(traces)
	ref := traces[at]
	if len(traces) == 1 {
		return gateOutput{Gate: diag.GateResult{Name: diffGate, Status: statusRan, Summary: fmt.Sprintf("ran on %s only, compared with nothing", ref.Arch)}}
	}

	useCore := hasCoreBin()
	var diags []diag.Diagnostic
	// arches names every compared run, reference first (CP 6.5: the summary
	// shows which lanes, and so which t_u64 backends, agreed).
	arches := []string{ref.Arch + " (reference)"}
	seen := []string{diffRun(ref.Program, ref.Gate, ref.Arch)}
	bits16, bits32 := false, false
	for i, tr := range traces {
		bits16, bits32 = bits16 || tr.Arch == lanes.LaneDOS16, bits32 || tr.Arch == lanes.LaneDOS32
		if i == at { // CP 9.13i: by the run, since a gate may have several
			continue
		}
		arches = append(arches, tr.Arch)
		seen = append(seen, diffRun(tr.Program, tr.Gate, tr.Arch))
		if useCore {
			if d, ok := compareTracesWithCore(ref, tr); ok {
				if d != nil {
					diags = append(diags, *d)
				}
				continue
			}
		}
		if tr.ExitCode != ref.ExitCode {
			diags = append(diags, diag.Diagnostic{
				Gate:     diffGate,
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
				Gate:     diffGate,
				Tool:     "tartarus-diff",
				RuleID:   "T-L4-DIFF-DIVERGENCE",
				Severity: "error",
				Message: fmt.Sprintf("Cross-architecture T_DIFF trace divergence between %s %v and %s %v.",
					ref.Arch, ref.DiffLines, tr.Arch, tr.DiffLines),
				Hint: diffTraceHint,
			})
		}
	}
	if bits32 && !bits16 { // see diffRun
		seen = append(seen, diffRun(ref.Program, dosGate, lanes.LaneDOS16))
	}

	if len(diags) > 0 {
		return gateOutput{
			Gate: diag.GateResult{
				Name:    diffGate,
				Status:  diag.StatusFail,
				Summary: fmt.Sprintf("%d divergence(s) across %d arch(es)", len(diags), len(traces)),
			},
			Diags: diags,
		}
	}
	if len(ref.DiffLines) == 0 && emits {
		return gateOutput{
			Gate: diag.GateResult{Name: diffGate, Status: diag.StatusFail, Summary: "the test sends events, but no lane printed one"},
			Diags: []diag.Diagnostic{{
				Gate: diffGate, Tool: "tartarus-diff", RuleID: accountRule, Severity: "error",
				Message: fmt.Sprintf("The test program calls t_emit_*, but none of the %d runs printed an event, so only their exit codes were compared.", len(traces)),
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
			Name:    diffGate,
			Status:  statusRan,
			Summary: fmt.Sprintf("matched across %d arch targets (%s): %s", len(traces), events, strings.Join(arches, ", ")),
		},
		seen: seen,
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
