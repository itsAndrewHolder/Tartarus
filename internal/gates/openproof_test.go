package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// openProver stands in for the prover: each run leaves a mark and then does what
// the file "does" beside the mark says.
func openProver(t *testing.T) (does func(string), runs func() int) {
	t.Helper()
	if _, err := exec.LookPath("sed"); err != nil {
		t.Skip("no sed")
	}
	fakeProver(t)
	dir := t.TempDir()
	marker, what := filepath.Join(dir, "marker"), filepath.Join(dir, "does")
	body := `#!/bin/sh
case "$1" in --version) echo "cbmc 6.6.0 (fake)"; exit 0;; esac
echo ran >> ` + marker + `
case "$(cat ` + what + `)" in
  spin) while :; do :; done;;
  sleep) exec sleep 60;;
  holds) printf '** 0 of 3 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n'; exit 0;;
  fails) printf 's.c function f\n[f.assertion.1] line 9 it is so: FAILURE\n\n** 1 of 3 failed (1 iterations)\nVERIFICATION FAILED\n'; exit 10;;
esac
`
	path, err := exec.LookPath("cbmc")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return func(s string) {
			if err := os.WriteFile(what, []byte(s), 0o600); err != nil {
				t.Fatal(err)
			}
		}, func() int {
			return execRuns(t, marker)
		}
}

// wholeShare lets every program have had the processor for the whole limit, on a
// loaded computer too.
func wholeShare(t *testing.T) {
	t.Helper()
	before := processorTime
	processorTime = func(*os.ProcessState) time.Duration { return FormalTimeout }
	t.Cleanup(func() { processorTime = before })
}

// TestProcessorTimeIsMeasured: the measure that decides whether a run without an
// answer is remembered counts work, not waiting.
func TestProcessorTimeIsMeasured(t *testing.T) {
	works := runCmd(context.Background(), time.Minute, nil, t.TempDir(), "sh", "-c", "i=0; while [ $i -lt 100000 ]; do i=$((i+1)); done")
	waits := runCmd(context.Background(), time.Minute, nil, t.TempDir(), "sleep", "0.3")
	if works.ExitCode != 0 || works.Processor <= 0 {
		t.Errorf("a program that works: %+v", works)
	}
	if waits.ExitCode != 0 || waits.Processor >= waits.Duration/2 {
		t.Errorf("a program that waits %v had %v", waits.Duration, waits.Processor)
	}
}

// TestRunsWithoutAnAnswer (CP 9.13m, Andrew 2026-12-24): the store remembers that
// a program had no answer. It is used again only for the same program and a limit
// that is not higher, and it is never a proof.
func TestRunsWithoutAnAnswer(t *testing.T) {
	const program = "/* doc */ int f(void) { return 1; }\n"
	limit := func(t *testing.T, d time.Duration) {
		before := FormalTimeout
		FormalTimeout = d
		t.Cleanup(func() { FormalTimeout = before })
	}
	ask := func(t *testing.T, ctx context.Context, records []ProofRecord, audit int, src string) (proverAnswer, *ProofSession) {
		t.Helper()
		work := t.TempDir()
		file := filepath.Join(work, "f.c")
		if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		s := NewProofSessionAudit(&ProofCacheInput{ImageID: testImageA, Records: records}, audit)
		scope := newProofScope(withProofSession(ctx, s), "t_demo", []proofRoot{{"l5tmp", work}}, map[string]string{})
		e := &everyInput{gate: proofGate, stage: &l5Stage{}}
		return e.run(withProofScope(ctx, scope), work, []string{"--c89", "--unwind", "4", file}), s
	}
	const short = time.Second
	remembered := func(t *testing.T, does func(string)) []ProofRecord {
		t.Helper()
		limit(t, short)
		wholeShare(t)
		does("spin")
		a, s := ask(t, context.Background(), nil, 0, program)
		records, _ := s.Results()
		if a.holds || !strings.HasPrefix(a.why, "no answer within") || len(records) != 1 {
			t.Fatalf("the first run: %+v, %d records", a, len(records))
		}
		r := records[0]
		if !r.valid("t_demo") || r.LimitMs != short.Milliseconds() || r.ProcessorMs != short.Milliseconds() {
			t.Fatalf("the record is %+v", r)
		}
		return records
	}

	t.Run("the_same_program", func(t *testing.T) {
		does, runs := openProver(t)
		records := remembered(t, does)
		does("holds")
		a, s := ask(t, context.Background(), records, 0, "/* other doc */ int f(void) { return 1; }\n")
		stored, hits := s.Results()
		if a.holds || a.cut || !strings.HasPrefix(a.why, "no answer within") || runs() != 1 {
			t.Errorf("%+v after %d runs, want no answer after one", a, runs())
		}
		if len(stored) != 0 || len(hits) != 1 || hits[0] != records[0].Key {
			t.Errorf("stored %d, reused %v", len(stored), hits)
		}
	})
	t.Run("a_lower_limit", func(t *testing.T) {
		does, runs := openProver(t)
		records := remembered(t, does)
		limit(t, short/2)
		if a, _ := ask(t, context.Background(), records, 0, program); a.holds || a.cut || a.why == "" || runs() != 1 {
			t.Errorf("%+v after %d runs", a, runs())
		}
	})
	t.Run("a_higher_limit_runs_again", func(t *testing.T) {
		does, runs := openProver(t)
		records := remembered(t, does)
		limit(t, short+time.Millisecond)
		does("holds")
		if a, _ := ask(t, context.Background(), records, 0, program); !a.holds || runs() != 2 {
			t.Errorf("%+v after %d runs", a, runs())
		}
	})
	t.Run("a_changed_program_runs_again", func(t *testing.T) {
		does, runs := openProver(t)
		records := remembered(t, does)
		does("fails")
		if a, _ := ask(t, context.Background(), records, 0, "/* doc */ int f(void) { return 2; }\n"); len(a.failed) != 1 || runs() != 2 {
			t.Errorf("%+v after %d runs", a, runs())
		}
	})
	t.Run("a_proof_comes_first", func(t *testing.T) {
		does, runs := openProver(t)
		records := remembered(t, does)
		does("holds")
		_, s := ask(t, context.Background(), nil, 0, program)
		proved, _ := s.Results()
		if a, _ := ask(t, context.Background(), append(records, proved...), 0, program); !a.holds || runs() != 2 {
			t.Errorf("%+v after %d runs", a, runs())
		}
	})
	t.Run("not_kept", func(t *testing.T) {
		does, _ := openProver(t)
		limit(t, short)
		does("sleep") // the computer gave it no processor time
		if _, s := ask(t, context.Background(), nil, 0, program); len(s.stored) != 0 {
			t.Errorf("a run that hardly ran is kept: %+v", s.stored)
		}
		does("spin")
		ctx, cancel := context.WithTimeout(context.Background(), short/2) // the check's own end
		defer cancel()
		if a, s := ask(t, ctx, nil, 0, program); !a.cut || len(s.stored) != 0 {
			t.Errorf("a run that the check cut short: %+v, kept %+v", a, s.stored)
		}
		does("fails")
		if _, s := ask(t, context.Background(), nil, 0, program); len(s.stored) != 0 {
			t.Errorf("a failure is kept: %+v", s.stored)
		}
	})
	t.Run("audit", func(t *testing.T) {
		for what, match := range map[string]bool{"spin": true, "holds": true, "fails": false} {
			does, runs := openProver(t)
			records := remembered(t, does)
			does(what)
			a, s := ask(t, context.Background(), records, 100, program)
			audits := s.Audits()
			if runs() != 2 || len(audits) != 1 || audits[0].Match != match || audits[0].Key != records[0].Key {
				t.Errorf("%s: %d runs, %+v", what, runs(), audits)
			}
			if a.holds != (what == "holds") || (len(a.failed) == 1) != (what == "fails") {
				t.Errorf("%s: the new run's answer is lost: %+v", what, a)
			}
		}
	})
	t.Run("a_damaged_record", func(t *testing.T) {
		does, runs := openProver(t)
		records := remembered(t, does)
		records[0].LimitMs = 0
		does("holds")
		if a, _ := ask(t, context.Background(), records, 0, program); !a.holds || runs() != 2 {
			t.Errorf("%+v after %d runs", a, runs())
		}
	})
}

// openScope is a scope for one small program, and its command line.
func openScope(t *testing.T, records []ProofRecord) (p *proofScope, work string, argv []string) {
	t.Helper()
	work = t.TempDir()
	file := filepath.Join(work, "f.c")
	if err := os.WriteFile(file, []byte("int f(void) { return 1; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewProofSessionAudit(&ProofCacheInput{ImageID: testImageA, Records: records}, 0)
	return newProofScope(withProofSession(context.Background(), s), "t_demo", []proofRoot{{"l5tmp", work}}, map[string]string{}), work, []string{"--c89", file}
}

// TestWhatCountsAsNoAnswer gives keepOpen each kind of end by hand.
func TestWhatCountsAsNoAnswer(t *testing.T) {
	if _, err := exec.LookPath("sed"); err != nil {
		t.Skip("no sed")
	}
	fakeProver(t)
	for name, c := range map[string]struct {
		edit func(*cmdResult)
		kept bool
	}{
		"the whole limit":             {func(*cmdResult) {}, true},
		"longer than the limit":       {func(r *cmdResult) { r.Duration += time.Second }, true},
		"nine tenths of a processor":  {func(r *cmdResult) { r.Processor = FormalTimeout * 90 / 100 }, true},
		"a little less than that":     {func(r *cmdResult) { r.Processor = FormalTimeout*90/100 - time.Millisecond }, false},
		"no processor time":           {func(r *cmdResult) { r.Processor = 0 }, false},
		"the check ended it":          {func(r *cmdResult) { r.Duration = FormalTimeout - time.Millisecond }, false},
		"its share of the memory":     {func(r *cmdResult) { r.TimedOut, r.ExitCode, r.Stderr = false, 6, "Out of memory" }, false},
		"the kernel killed it":        {func(r *cmdResult) { r.TimedOut, r.Signaled, r.Signal = false, true, 9 }, false},
		"a proof":                     {func(r *cmdResult) { r.TimedOut, r.ExitCode = false, 0 }, false},
		"a failure":                   {func(r *cmdResult) { r.TimedOut, r.ExitCode = false, 10 }, false},
		"a crash":                     {func(r *cmdResult) { r.TimedOut, r.ExitCode = false, 134 }, false},
		"the program cannot be built": {func(r *cmdResult) { r.TimedOut, r.ExitCode = false, 1 }, false},
	} {
		p, work, argv := openScope(t, nil)
		res := cmdResult{ExitCode: -1, TimedOut: true, Duration: FormalTimeout, Processor: FormalTimeout}
		c.edit(&res)
		p.keepOpen(context.Background(), "every-input", "cbmc", []string{"cbmc"}, work, argv, nil, res)
		if stored, _ := p.s.Results(); (len(stored) == 1) != c.kept {
			t.Errorf("%s: %d records, kept %v", name, len(stored), c.kept)
		}
	}
	// The check is over, although the run had its whole limit.
	p, work, argv := openScope(t, nil)
	over, cancel := context.WithCancel(context.Background())
	cancel()
	p.keepOpen(over, "every-input", "cbmc", []string{"cbmc"}, work, argv, nil, cmdResult{TimedOut: true, Duration: FormalTimeout, Processor: FormalTimeout})
	if stored, _ := p.s.Results(); len(stored) != 0 {
		t.Errorf("kept after the end of the check: %+v", stored)
	}
}

// TestWhichOpenRecordFits: another record is no record, and no lookup of a proof
// ever finds one without an answer.
func TestWhichOpenRecordFits(t *testing.T) {
	if _, err := exec.LookPath("sed"); err != nil {
		t.Skip("no sed")
	}
	fakeProver(t)
	p, work, argv := openScope(t, nil)
	p.keepOpen(context.Background(), "every-input", "cbmc", []string{"cbmc"}, work, argv, nil, cmdResult{TimedOut: true, Duration: FormalTimeout, Processor: FormalTimeout})
	stored, _ := p.s.Results()
	if len(stored) != 1 {
		t.Fatalf("%d records", len(stored))
	}
	ms := FormalTimeout.Milliseconds()
	for name, c := range map[string]struct {
		edit func(*ProofRecord)
		hit  bool
	}{
		"itself":                   {func(*ProofRecord) {}, true},
		"it had a higher limit":    {func(r *ProofRecord) { r.LimitMs = ms + 1 }, true},
		"it had a lower limit":     {func(r *ProofRecord) { r.LimitMs = ms - 1 }, false},
		"no limit":                 {func(r *ProofRecord) { r.LimitMs = 0 }, false},
		"a limit below 0":          {func(r *ProofRecord) { r.LimitMs = -1 }, false},
		"a processor time below 0": {func(r *ProofRecord) { r.ProcessorMs = -1 }, false},
		"another slice":            {func(r *ProofRecord) { r.Slice = "t_other" }, false},
		"another step":             {func(r *ProofRecord) { r.Step = "prove" }, false},
		"another engine":           {func(r *ProofRecord) { r.Engine = "other" }, false},
		"another schema":           {func(r *ProofRecord) { r.Schema-- }, false},
		"another key":              {func(r *ProofRecord) { r.Key = strings.Repeat("0", len(r.Key)) }, false},
		"it says it was proved":    {func(r *ProofRecord) { r.Stdout = "** 0 of 3 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n" }, true},
	} {
		rec := stored[0]
		c.edit(&rec)
		q, work, argv := openScope(t, []ProofRecord{rec})
		res, hit, _ := q.openRecord(context.Background(), "every-input", "cbmc", []string{"cbmc"}, work, argv, nil)
		if hit != c.hit || hit && (!res.TimedOut || res.ExitCode == 0 || readAnswer(res).holds || readAnswer(res).cut) {
			t.Errorf("%s: hit %v, %+v", name, hit, res)
		}
		// Not under the steps of the written proofs, and not under its own.
		for _, step := range []string{"every-input", "prove", "asm-prove", "api-boundary", "api-cover", reachStep} {
			if res, hit, _ := q.lookup(context.Background(), step, "cbmc", []string{"cbmc"}, work, argv, nil); hit {
				t.Errorf("%s: a lookup of %s takes it for a proof: %+v", name, step, res)
			}
		}
	}
	// A proof under whose key somebody wrote a limit is neither.
	_, _, pending := p.lookup(context.Background(), "every-input", "cbmc", []string{"cbmc"}, work, argv, nil)
	pending.commit(cmdResult{Stdout: "** 0 of 3 failed (1 iterations)\nVERIFICATION SUCCESSFUL\n"})
	if stored, _ = p.s.Results(); len(stored) != 2 {
		t.Fatalf("the proof is not stored: %+v", stored)
	}
	proof := stored[1]
	proof.LimitMs = ms
	q, work2, argv2 := openScope(t, []ProofRecord{proof})
	if _, hit, _ := q.lookup(context.Background(), "every-input", "cbmc", []string{"cbmc"}, work2, argv2, nil); hit {
		t.Error("a record with a limit is used as a proof")
	}
}

// TestOpenRecordsOnTheHost: the store on the disk keeps the two numbers, takes an
// older record for what it was, and refuses a changed one.
func TestOpenRecordsOnTheHost(t *testing.T) {
	store := ProofStore{Dir: t.TempDir()}
	key := func(c string) string { return strings.Repeat(c, 64) }
	open := ProofRecord{Schema: proofSchema, Key: key("a"), Engine: "cbmc", EngineVersion: "6.6.0", ImageID: testImageA, Slice: "t_demo", Step: "every-input", LimitMs: 210000, ProcessorMs: 209000}
	proof := open
	proof.Key, proof.LimitMs, proof.ProcessorMs, proof.Stdout = key("b"), 0, 0, "VERIFICATION SUCCESSFUL\n"
	below := open
	below.Key, below.LimitMs = key("c"), -5
	store.Save(testImageA, "t_demo", []ProofRecord{open, proof, below}, nil)
	in := store.Load(testImageA, "t_demo")
	if len(in.Records) != 2 || !slices.Contains(in.Records, open) || !slices.Contains(in.Records, proof) {
		t.Fatalf("loaded %+v", in.Records)
	}
	// A record of CP 9.13l has neither number and stays a proof.
	raw, err := json.Marshal(proof)
	if err != nil || strings.Contains(string(raw), "limit_ms") || strings.Contains(string(raw), "processor_ms") {
		t.Errorf("a proof is written in another way than before: %s (%v)", raw, err)
	}
	// One digit of the limit changed by hand: the digest no longer fits.
	path := filepath.Join(store.Dir, "v2", "t_demo", open.Key+".json")
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(file), "210000", "910000", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if in := store.Load(testImageA, "t_demo"); len(in.Records) != 1 || in.Records[0].Key != proof.Key {
		t.Errorf("a changed record is loaded: %+v", in.Records)
	}
}

// TestNoAnswerInTheReport asks the whole gate twice: the second report says the
// same of the function, without a second run; a higher limit runs it.
func TestNoAnswerInTheReport(t *testing.T) {
	if _, err := exec.LookPath("sed"); err != nil {
		t.Skip("no sed")
	}
	before := FormalTimeout
	t.Cleanup(func() { FormalTimeout = before })
	wholeShare(t)
	dir, m := everyInputSlice(t)
	fakeProver(t) // its goto-cc makes the keys
	marker := filepath.Join(t.TempDir(), "marker")
	const duty = "case \"$last\" in *.duties.c) echo '[main.assertion.1] line 9 the duties allow an input: FAILURE'; exit 10;; esac\n"
	// The key holds the prover itself, so one program does both: slow while the file is there.
	slow := filepath.Join(t.TempDir(), "slow")
	if err := os.WriteFile(slow, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	everyInputTools(t, "cat <<'J'\n"+fmt.Sprintf(everyInputFacts, dir)+"\nJ",
		"case \"$*\" in *--version*) echo 'cbmc 6.6.0 (fake)'; exit 0;; esac\n"+duty+proverReaches(true, "s_read", "s_text")+
			`case "$*" in *s_one.every_input.c*) echo ran >> `+marker+"; while [ -e "+slow+" ]; do :; done;; esac\n"+proverHolds)
	if path, err := exec.LookPath("goto-cc"); err != nil || os.Remove(path) != nil { // ours stands in front of fakeProver's
		t.Fatal("no goto-cc to take away")
	}
	proverVersions.Clear()
	check := func(records []ProofRecord) (gap diag.FunctionGap, every int, stored []ProofRecord) {
		s := NewProofSessionAudit(&ProofCacheInput{ImageID: testImageA, Records: records}, 0)
		out := (&CBMCVerifier{}).Verify(withProofSession(context.Background(), s), dir, m)
		if out.Gate.Functions == nil {
			t.Fatalf("no numbers: %+v", out)
		}
		if i := slices.IndexFunc(out.Gate.Functions.Gaps, func(g diag.FunctionGap) bool { return g.Function == "s_one" }); i >= 0 {
			gap = out.Gate.Functions.Gaps[i]
		}
		stored, _ = s.Results()
		return gap, out.Gate.Functions.EveryInput, stored
	}
	FormalTimeout = 2 * time.Second
	first, every, stored := check(nil)
	if first.Proved != diag.ProvedNothing || !strings.Contains(first.Why, "no answer within") {
		t.Fatalf("the first report: %+v", first)
	}
	if !slices.ContainsFunc(stored, func(r ProofRecord) bool { return r.LimitMs == 2000 }) {
		t.Fatalf("the run without an answer is not remembered: %+v", stored)
	}
	runs := execRuns(t, marker)
	if err := os.Remove(slow); err != nil { // it would hold now
		t.Fatal(err)
	}
	if second, n, _ := check(stored); second != first || n != every || execRuns(t, marker) != runs {
		t.Errorf("the second report: %+v, %d for every input, %d runs; want %+v, %d, %d", second, n, execRuns(t, marker), first, every, runs)
	}
	FormalTimeout += time.Second
	if third, n, _ := check(stored); third.Proved != "" || n != every+1 || execRuns(t, marker) == runs {
		t.Errorf("under a higher limit: %+v, %d for every input", third, n)
	}
}
