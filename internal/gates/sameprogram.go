package gates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/hotproof"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

// One harness is proved with each backend of the sources, and on two of them the
// prover can be shown the same program: what differs is code that the harness never
// reaches (CP 9.14a). Then one proof is enough. l5Reaching finds some of these from the
// text of the sources, and takes any doubt as a difference. Here the prover's own tools
// say what a program is: the C library's models are linked, each call through a pointer
// is written out as the functions that it may reach, and only then the functions that
// nothing calls are dropped. Two programs are the same when the rest is: the functions
// with their checks and places, every object with its first value, every type, and the
// options. Whatever the tools cannot say is a difference, and both are proved.

// programShape is one program in that form.
type programShape struct {
	work, gb string
	checks   []string
	// text is the digest of the functions as the tools print them. It does not hold
	// the types: programs that differ in it differ, others are asked further.
	text string
}

// printedPlace is the number that the tools give each instruction, counted through the
// whole program, at the start of its text.
var (
	printedPlace     = regexp.MustCompile(`(?m)^(\s*// )\d+ `)
	printedPlaceJSON = regexp.MustCompile(`("instruction": "\s*// )\d+ `)
)

// shapeOf builds the program of args and brings it into the form.
func shapeOf(ctx context.Context, sliceDir, work string, args []string, m *contract.Manifest) (shape programShape, err error) {
	defer func() {
		if err != nil {
			_ = os.RemoveAll(shapeDir(work))
		}
	}()
	for _, a := range args {
		if flag, _, _ := strings.Cut(a, "="); slices.Contains(gotoFrontendFlags, flag) {
			return programShape{}, errors.New("an option that goto-cc reads otherwise")
		}
	}
	front, checks, inputs := splitAsmCBMCArgs(args)
	asm := assemblyOf(sliceDir, m)
	if len(asm.syms) == 0 { // the prover reads the C itself
		front = append(front, proverMacros(front)...)
	}
	run := func(tool string, args ...string) (string, error) {
		r := runCmd(ctx, FormalTimeout, nil, work, tool, args...)
		if r.ExitCode != 0 || r.TimedOut || r.Err != nil {
			return "", fmt.Errorf("%s ended with %d", tool, r.ExitCode)
		}
		return r.Stdout, nil
	}
	gb, r := buildGoto(ctx, work, front, inputs, false)
	if r.ExitCode != 0 {
		return programShape{}, fmt.Errorf("goto-cc ended with %d", r.ExitCode)
	}
	if err := os.MkdirAll(shapeDir(work), 0o700); err != nil {
		return programShape{}, err
	}
	full := filepath.Join(shapeDir(work), "asm.gb")
	if len(asm.syms) > 0 {
		_, problem, err := asm.build(ctx, work, gb, full, front, slices.ContainsFunc(inputs, isCppPath))
		if problem != nil || err != nil {
			return programShape{}, errors.New("the assembly has no stand-ins")
		}
		gb = full
	}
	entry := "main"
	if at := slices.Index(checks, "--function"); at >= 0 {
		entry = checks[at+1]
	}
	started, reduced := filepath.Join(shapeDir(work), "started.gb"), filepath.Join(shapeDir(work), "reduced.gb")
	if _, err := run("goto-cc", "--function", entry, gb, "-o", started); err != nil {
		return programShape{}, err
	}
	reduce := []string{"--add-library", "--remove-function-pointers", "--drop-unused-functions", started, reduced}
	for _, flag := range uniqueStrings(slices.Concat(hotproof.PropertyFlags, checks)) { // its checks, where the source switches none off
		if strings.HasSuffix(flag, "-check") && !strings.HasPrefix(flag, "--no-") {
			reduce = append([]string{flag}, reduce...)
		}
	}
	if _, err := run("goto-instrument", reduce...); err != nil {
		return programShape{}, err
	}
	for _, step := range []string{full, started} { // /tmp is small, and all programs wait for their digests
		_ = os.Remove(step)
	}
	text, err := run("goto-instrument", "--show-goto-functions", reduced)
	if err != nil {
		return programShape{}, err
	}
	text = printedPlace.ReplaceAllString(strings.ReplaceAll(text, work, "<<work>>"), "$1")
	return programShape{work: work, gb: reduced, checks: checks, text: digestOf(text)}, nil
}

// shapeDir holds what the comparison makes of a program, until it has a digest.
func shapeDir(work string) string { return filepath.Join(work, "same") }

func digestOf(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d %s\n", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// digest is all of the program that the prover works with.
func (s programShape) digest(ctx context.Context) (string, error) {
	ask := func(what string) ([]byte, error) {
		r := runCmd(ctx, FormalTimeout, nil, s.work, "goto-instrument", what, "--json-ui", s.gb)
		if r.ExitCode != 0 || r.TimedOut || r.Err != nil {
			return nil, fmt.Errorf("goto-instrument %s ended with %d", what, r.ExitCode)
		}
		return []byte(strings.ReplaceAll(r.Stdout, s.work, "<<work>>")), nil
	}
	functions, err := ask("--show-goto-functions")
	if err != nil {
		return "", err
	}
	symbols, err := ask("--show-symbol-table")
	if err != nil {
		return "", err
	}
	program, err := programContent(printedPlaceJSON.ReplaceAll(functions, []byte("$1")), symbols)
	if err != nil {
		return "", err
	}
	return digestOf(append(slices.Clone(s.checks), program...)...), nil
}

// programContent reads the two answers of the tools: every function that has a body,
// and every symbol that one of them names, or that such a symbol names. The prover's
// own symbols, which hold the machine that it works for, are always in it.
func programContent(functions, symbols []byte) ([]string, error) {
	var bodies []struct {
		Functions []struct {
			Name         string            `json:"name"`
			HasBody      bool              `json:"isBodyAvailable"`
			Instructions []json.RawMessage `json:"instructions"`
		} `json:"functions"`
	}
	if err := json.Unmarshal(functions, &bodies); err != nil {
		return nil, err
	}
	var tables []struct {
		Table map[string]json.RawMessage `json:"symbolTable"`
	}
	if err := json.Unmarshal(symbols, &tables); err != nil {
		return nil, err
	}
	table := map[string]json.RawMessage{}
	for _, t := range tables {
		for name, entry := range t.Table {
			table[name] = entry
		}
	}
	var out, open []string
	seen := map[string]bool{}
	name := func(symbol string) {
		if _, ok := table[symbol]; ok && !seen[symbol] {
			seen[symbol] = true
			open = append(open, symbol)
		}
	}
	for _, b := range bodies {
		for _, f := range b.Functions {
			if !f.HasBody {
				continue
			}
			if len(f.Instructions) == 0 {
				return nil, fmt.Errorf("the body of %s is not shown", f.Name)
			}
			out = append(out, "function "+f.Name)
			name(f.Name)
			for _, i := range f.Instructions {
				out = append(out, string(i))
				eachJSONString(i, name)
			}
		}
	}
	if len(out) == 0 || len(table) == 0 {
		return nil, errors.New("the tools show no program")
	}
	for symbol := range table {
		if strings.HasPrefix(symbol, "__CPROVER") {
			name(symbol)
		}
	}
	for len(open) > 0 {
		last := open[len(open)-1]
		open = open[:len(open)-1]
		eachJSONString(table[last], name)
	}
	for symbol := range seen {
		open = append(open, symbol)
	}
	slices.Sort(open)
	for _, symbol := range open {
		out = append(out, "symbol "+symbol, string(table[symbol]))
	}
	return out, nil
}

// eachJSONString gives each string of a JSON text, the names of its members too.
func eachJSONString(raw []byte, each func(string)) {
	for len(raw) > 0 {
		start := bytes.IndexByte(raw, '"')
		if start < 0 {
			return
		}
		end, escaped := start+1, false
		for end < len(raw) && raw[end] != '"' {
			if raw[end] == '\\' {
				escaped = true
				end++
			}
			end++
		}
		if end >= len(raw) {
			return
		}
		text := string(raw[start+1 : end])
		if escaped {
			var plain string
			if json.Unmarshal(raw[start:end+1], &plain) == nil {
				text = plain
			}
		}
		each(text)
		raw = raw[end+1:]
	}
}

// compareJobs is how many programs are compared at once: one on each processor of the
// sandbox. The tools need 30 MB each, not the 2 GB that a proof is given. A number that
// the user asked for (TARTARUS_L5_JOBS) holds here too.
func compareJobs(jobs int) int {
	if os.Getenv(envcfg.L5JobsEnv) != "" {
		return jobs
	}
	return max(jobs, envcfg.SandboxResources().CPUs)
}

// sameDigests gives each of these programs a digest that only equal programs have. ""
// is one whose group has no other with the same functions, or that the tools cannot say
// enough of. Each program takes a place of cpus while the tools work on it.
func sameDigests(ctx context.Context, n int, asked []int, cpus chan struct{}, group func(i int) string, shape func(i int) (programShape, error)) []string {
	onOne := func(do func(i int)) func(i int) {
		return func(i int) {
			cpus <- struct{}{}
			defer func() { <-cpus }()
			do(i)
		}
	}
	shapes := make([]programShape, n)
	each(asked, cap(cpus), onOne(func(i int) { shapes[i], _ = shape(i) }))
	alike := map[[2]string]int{}
	for _, i := range asked {
		alike[[2]string{group(i), shapes[i].text}]++
	}
	digests := make([]string, n)
	each(asked, cap(cpus), onOne(func(i int) {
		if s := shapes[i]; s.text != "" {
			if alike[[2]string{group(i), s.text}] > 1 {
				digests[i], _ = s.digest(ctx)
			}
			_ = os.RemoveAll(shapeDir(s.work))
		}
	}))
	return digests
}

// holds says whether the store has this proof, without counting it as used.
func (p *proofScope) holds(ctx context.Context, step, engine string, versionBins []string, work string, argv, extra []string) bool {
	if p == nil || len(p.s.records) == 0 {
		return false
	}
	key, ok := p.key(ctx, step, engine, versionBins, work, argv, extra)
	r, hit := p.s.records[key]
	return ok && hit && r.Slice == p.slice && r.Step == step && r.Engine == engine && r.LimitMs == 0
}

// sharedProofs says for each program whose proof is its own too: the index of an equal
// program of the same harness, or its own. A program whose proof is stored needs no
// other one, and is the first to stand for the rest. Each backend keeps a program that
// runs, as in skipUnreachedMask: only there the prover lists what the backend's own
// sources assert.
func (v *CBMCVerifier) sharedProofs(ctx context.Context, stages *l5StageCache, programs []l5Program, jobs int) []int {
	from := make([]int, len(programs))
	groups := map[int][]int{}
	for i, p := range programs {
		from[i] = i
		groups[p.group] = append(groups[p.group], i)
	}
	if !envcfg.L5SkipUnreached() {
		return from
	}
	jobs = compareJobs(jobs)
	var asked []int
	for i, p := range programs {
		if len(groups[p.group]) > 1 {
			asked = append(asked, i)
		}
	}
	dirOf := func(st *l5Stage, i int) (string, error) {
		dir := filepath.Join(st.tmpDir, fmt.Sprintf("prog-%d", i)) // that of the proof, which goes on with what is built here
		return dir, os.MkdirAll(dir, 0o700)
	}
	stored := make([]bool, len(programs))
	each(asked, jobs, func(i int) {
		st, err := stages.get(ctx, opencode.FormalAssertForm(programs[i].form))
		if err != nil {
			return
		}
		args, err := st.programArgs(i, programs[i])
		if err != nil {
			return
		}
		if work, err := dirOf(st, i); err == nil {
			stored[i] = v.stored(withProofScope(ctx, st.scope), st.sliceDir, work, args, st.m)
		}
	})
	asked = slices.DeleteFunc(asked, func(i int) bool {
		return !slices.ContainsFunc(groups[programs[i].group], func(j int) bool { return !stored[j] })
	})
	// All programs of a harness are compared in the form of the first. The form says
	// whether a run goes on behind an assertion that fails, so with either one a
	// program fails when any assertion can fail, and only a proof that passed stands
	// for another.
	digests := sameDigests(ctx, len(programs), asked, make(chan struct{}, jobs), func(i int) string { return strconv.Itoa(programs[i].group) }, func(i int) (programShape, error) {
		st, err := stages.get(ctx, opencode.FormalAssertForm(programs[groups[programs[i].group][0]].form))
		if err != nil {
			return programShape{}, err
		}
		args, err := st.programArgs(i, programs[i])
		if err != nil {
			return programShape{}, err
		}
		work, err := dirOf(st, i)
		if err != nil {
			return programShape{}, err
		}
		return shapeOf(ctx, st.sliceDir, work, args, st.m)
	})
	return shareProofs(programs, digests, stored)
}

// shareProofs is sharedProofs for programs whose digests are known; "" is a program
// that nothing is known of.
func shareProofs(programs []l5Program, digests []string, stored []bool) []int {
	from := make([]int, len(programs))
	type class struct {
		group  int
		digest string
	}
	first := map[class]int{}
	for i, p := range programs {
		from[i] = i
		c := class{p.group, digests[i]}
		if at, ok := first[c]; digests[i] != "" && (!ok || stored[i] && !stored[at]) {
			first[c] = i
		}
	}
	runs := map[int]bool{}
	for i, p := range programs {
		if digests[i] != "" && !stored[i] {
			from[i] = first[class{p.group, digests[i]}]
		}
		runs[p.variant] = runs[p.variant] || from[i] == i
	}
	for i, p := range programs {
		if !runs[p.variant] {
			from[i], runs[p.variant] = i, true
		}
	}
	return from
}

// each calls do for every element, at most jobs at once.
func each(of []int, jobs int, do func(int)) {
	if len(of) > 0 {
		runL5Programs(len(of), jobs, func(n int) gateOutput { do(of[n]); return gateOutput{} })
	}
}

// standsFor is the answer of a program that another one's passing proof gives. What the
// prover said of the assertions is counted once, for the program that ran.
func (out gateOutput) standsFor(ran, p l5Program) gateOutput {
	return gateOutput{
		Gate: diag.GateResult{
			Name: out.Gate.Name, Status: out.Gate.Status, Summary: out.Gate.Summary,
			Notes: []string{fmt.Sprintf("%s: the proof with backend %s stands for %s too, where the prover sees the same program", p.harness, ran.backend, p.backend)},
		},
		seen: []string{proofItem(p.harness, p.backend)}, reached: out.reached, asked: out.asked, moreSteps: out.moreSteps,
	}
}
