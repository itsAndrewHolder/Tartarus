package gates

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/l5timing"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// TestL5Budget (CP 7.19f): every L5 program records its start and end in
// the run's timing file; a program past its budget (a share of the formal
// timeout) gets a report note and the report is still cached; a run cut off
// mid-program names the unfinished harness, its backend and its time from
// that file. The fixture testdata/l5_slow_harness has a fast and a
// deliberately slow harness; a fake cbmc on PATH sleeps on the slow one.
func TestL5Budget(t *testing.T) {
	fixture, err := filepath.Abs(filepath.Join("testdata", "l5_slow_harness"))
	if err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	fake := "#!/bin/sh\n" + proverReaches(true) + `for a; do
  case "$a" in
  *formal_slow.c)
    if [ "$L5_FAKE_HANG" = 1 ]; then exec sleep 60; fi
    sleep "$L5_FAKE_SLOW";;
  esac
done
echo "$a function main"
echo "[main.assertion.1] line 1 x: SUCCESS"
echo "** 0 of 1 failed (1 iterations)"
echo "VERIFICATION SUCCESSFUL"
`
	for name, text := range map[string]string{"cbmc": fake, "goto-cc": "#!/bin/sh\n"} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(envcfg.L5BudgetShareEnv, "")

	m := &contract.Manifest{Name: "t_slow", Sources: []string{"t_slow.c"}, AssertSites: sites.NewTable("t_slow")}
	var programs []l5Program
	for i, h := range []string{"formal_fast.c", "formal_slow.c"} {
		programs = append(programs, l5Program{
			label: h, group: i, harness: h, backend: l5Backend(backendVariant{}),
			args: []string{"--c89", "-I" + fixture, filepath.Join(fixture, "t_slow.c"), filepath.Join(fixture, h)},
		})
	}
	setTimeout := func(t *testing.T, d time.Duration) {
		orig := FormalTimeout
		FormalTimeout = d
		t.Cleanup(func() { FormalTimeout = orig })
	}

	t.Run("warning_not_diagnostic", func(t *testing.T) {
		timing := filepath.Join(t.TempDir(), "out", "l5-timing.jsonl")
		t.Setenv(l5timing.FileEnv, timing)
		t.Setenv("L5_FAKE_HANG", "0")
		t.Setenv("L5_FAKE_SLOW", "1.5")
		setTimeout(t, 2*time.Second) // budget: 50% = 1 s

		v := &CBMCVerifier{}
		out := v.runPrograms(context.Background(), fixture, t.TempDir(), "C89", programs, m, 2)
		if out.Gate.Status != statusRan || len(out.Diags) != 0 {
			t.Fatalf("slow-but-passing harness changed the verdict: status %s, diags %+v", out.Gate.Status, out.Diags)
		}
		if len(out.Gate.Notes) != 1 {
			t.Fatalf("want one note (the slow harness only), got %q", out.Gate.Notes)
		}
		note := out.Gate.Notes[0]
		for _, want := range []string{"L5 harness formal_slow.c", "backend default", "past its budget of 1s (50% of the 2s formal timeout)"} {
			if !strings.Contains(note, want) {
				t.Fatalf("note %q lacks %q", note, want)
			}
		}

		// Not a diagnostic: the gate and the report stay cacheable.
		out.Gate = testPass("L5-cbmc")
		out.Gate.Notes = []string{note}
		rep := diag.Report{Status: diag.StatusPass, Phase: diag.PhaseVerify, Gates: []diag.GateResult{out.Gate}}
		if !cacheableGate(out.Gate) || !cacheableReport(rep) {
			t.Fatal("a report whose only finding is a budget note must still be cached")
		}
		// A replay says the note was measured on the cached run.
		replay := out.Gate
		replay.Notes = slices.Clone(out.Gate.Notes)
		markCached(&replay)
		markCached(&replay)
		if replay.Notes[0] != cachedNotePrefix+note {
			t.Fatalf("replayed note %q, want it marked once as cached", replay.Notes[0])
		}
		// The schema allows the field and check's text output lists it.
		diag.Stamp(&rep)
		raw, err := json.Marshal(rep)
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		schema, err := diag.LoadSchemaFile(filepath.Join("..", "..", "schemas", "report.v2.json"))
		if err != nil {
			t.Fatal(err)
		}
		if errs := diag.ValidateJSON(schema, doc); len(errs) != 0 {
			t.Fatalf("report with notes fails schemas/report.v2.json: %v", errs)
		}
		if text := rep.FormatHuman(); !strings.Contains(text, "note: "+note) {
			t.Fatalf("text output does not list the note:\n%s", text)
		}

		// The timing file has both programs' start and end lines.
		data, err := os.ReadFile(timing)
		if err != nil {
			t.Fatal(err)
		}
		var ends []l5timing.Record
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var r l5timing.Record
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				t.Fatalf("timing line %q: %v", line, err)
			}
			if r.Event == l5timing.EventEnd {
				ends = append(ends, r)
			}
		}
		if len(ends) != 2 || len(l5timing.Unfinished(data)) != 0 {
			t.Fatalf("want 2 finished programs in the timing file, got:\n%s", data)
		}
		for _, r := range ends {
			if r.Slice != "t_slow" || r.Status != diag.StatusPass {
				t.Fatalf("bad end record %+v", r)
			}
			if r.Harness == "formal_slow.c" && r.ElapsedMs < 1500 {
				t.Fatalf("slow harness elapsed %d ms, want >= 1500", r.ElapsedMs)
			}
		}
	})

	// CP 8.28b: the note at the repo's own numbers (210 s and 28%), and a
	// proof that hangs is a failure, not a note.
	t.Run("repo_numbers", func(t *testing.T) {
		notes := l5BudgetNotes(programs, []time.Duration{58 * time.Second, 59 * time.Second}, 210*time.Second, 28)
		if len(notes) != 1 || !strings.Contains(notes[0], "formal_slow.c") || !strings.HasSuffix(notes[0], "past its budget of 58.8s (28% of the 3m30s formal timeout)") {
			t.Fatalf("notes %q", notes)
		}
	})
	t.Run("hung_proof_fails", func(t *testing.T) {
		t.Setenv("L5_FAKE_HANG", "1")
		setTimeout(t, time.Second)
		out := (&CBMCVerifier{}).runPrograms(context.Background(), fixture, t.TempDir(), "C89", programs, m, 2)
		if out.Gate.Status != diag.StatusFail || len(out.Diags) != 1 || out.Diags[0].RuleID != "T-L5-CBMC-TIMEOUT" || out.Diags[0].Severity != "error" {
			t.Fatalf("a hung proof gives status %s and %+v", out.Gate.Status, out.Diags)
		}
	})

	t.Run("timeout_names_harness", func(t *testing.T) {
		timing := filepath.Join(t.TempDir(), "out", "l5-timing.jsonl")
		t.Setenv(l5timing.FileEnv, timing)
		t.Setenv("L5_FAKE_HANG", "1")
		setTimeout(t, 30*time.Second)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan gateOutput, 1)
		go func() {
			v := &CBMCVerifier{}
			done <- v.runPrograms(ctx, fixture, t.TempDir(), "C89", programs, m, 2)
		}()

		// The sandbox's deadline arrives while formal_slow.c runs: read the
		// file then, as the host does before it removes the container.
		var data []byte
		deadline := time.Now().Add(10 * time.Second)
		for {
			data, _ = os.ReadFile(timing)
			open := l5timing.Unfinished(data)
			if len(open) == 1 && open[0].Harness == "formal_slow.c" && strings.Count(string(data), `"event":"end"`) == 1 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("slow harness never showed as running:\n%s", data)
			}
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)
		msg := l5timing.DescribeTimeout(data, time.Now())
		if !strings.HasPrefix(msg, "unfinished L5 harness: formal_slow.c (slice t_slow, backend default) after ") {
			t.Fatalf("timeout message %q does not name the slow harness", msg)
		}
		elapsed, err := time.ParseDuration(strings.TrimPrefix(msg, "unfinished L5 harness: formal_slow.c (slice t_slow, backend default) after "))
		if err != nil || elapsed < 300*time.Millisecond || elapsed > 15*time.Second {
			t.Fatalf("elapsed in %q: %v, %v", msg, elapsed, err)
		}

		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("the cut-off program did not stop")
		}
	})
}
