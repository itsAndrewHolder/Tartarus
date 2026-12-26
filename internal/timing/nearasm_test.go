package timing_test

// CP 8.21f: the near-assembly experiment. Three routines (copy, the bignum
// kernels add8/addmul8, one SHA-256 block compression), four
// implementations each (Tier 0 twin, hand x86 assembly, proto-Ambrosia C89,
// generated C89) plus Andrew's controls (the twins at -O3 and at
// -march=x86-64-v3, the SHA extensions, the wrapping-form carry), two lanes
// (x86_64-gcc, i386-gcc). The sources live in testdata/near-asm and never
// ship; this file holds the generator of the (d) variants and the test
// that builds, diff-executes and times them.
//
// CP 8.21k: every implementation's round runs in a fresh process of its own
// after a warm-up round it discards (run.sh, driver.c), so the A/A spread
// sees the per-process regimes CP 8.21f found (x86_64 generated SHA, 615 or
// 763 cycles by process), and no implementation gains the first-runner edge
// (in a fresh process, the first implementation to run read about 3 cycles
// a call faster for the process's whole life; Andrew, 2026-12-17: one
// implementation per process). Each process's stack offset is recorded
// (stack_offsets, per case and implementation) and each implementation's
// rounds must have run in more than one layout. The data point of
// the century-path review's D3 rides along: addmul8 with its products in
// C99 `unsigned long long` (impl "ll", testdata/near-asm/ll.c).
//
// Plain `go test ./...` runs the generated subtest (the checked-in gen_*.c
// match this generator) and TestNearAsmSavedResults (the saved measurement
// in testdata/near-asm/results is whole and judged as saved). The
// open_coded and lanes subtests, and TestNearAsmSmoke, need the image and
// run only in their own invocation (timing.Selected). The full measurement:
//
//	scripts/run-alone.sh TestNearAsmExperiment -- scripts/host-bounded.sh go test -v ./internal/timing -run '^TestNearAsmExperiment$' -count=1 -timeout 60m
//
// (-timeout 60m is required: the lanes subtest refuses less than
// nearAsmMinTimeout before it measures anything). CP 8.21j: CP 8.21f's
// Verify block checks the saved results and runs the smoke test (a few
// rounds of one case per lane); the full re-measurement is CP 8.21k's
// acceptance test (ledger L-051; moved from CP 8.21g by Andrew's ruling P8,
// 2026-12-17).
//
// NEARASM_REGEN=1 rewrites the gen_*.c files and t_sha256_open.c;
// NEARASM_OUT=<dir> writes the measurements (results.json) and the report
// tables (tables.md) there; a relative dir is taken from the repository
// root, and it must exist before the run starts.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/timing"
)

const nearAsmDir = "testdata/near-asm"

var nearAsmLanes = []string{"x86_64-gcc", "i386-gcc"}

// nearAsmImpls in table order: the twin, its two rebuilt controls, the hand
// assembly, the SHA-extension kernel, proto-Ambrosia, generated, the
// wrapping-form carry, and addmul8 in C99 long long (CP 8.21k). A case runs
// the ones it has (driver.c's tables).
var nearAsmImpls = []string{"twin", "o3", "v3", "asm", "ni", "proto", "gen", "wrap", "ll"}

// nearAsmMinTimeout is the least time the measurement asks of go test's
// deadline. A full run takes about 25 minutes since CP 8.21k (two lanes, 53
// cases each, plus the retries: a process per implementation and round, each
// with a warm-up round and a replay, over at least three sandbox runs per
// case; 11 minutes at CP 8.21f); go test's default -timeout of 10m ends it
// mid-run and throws the measurement away, as CP 8.21f's first card-verify
// found. The documented setting is -timeout 60m; less than this is refused
// up front.
const nearAsmMinTimeout = 40 * time.Minute

// nearAsmRounds is the number of paired rounds per case, each in a process
// of its own after a discarded warm-up round (CP 8.21k; each sample the
// median of 15 batches interleaved with the other implementations';
// driver.c).
const nearAsmRounds = 21

// nearAsmMisaligned are the copy sizes also timed with src at +1 and dst
// at +3 from 64-byte alignment (case copy<n>u).
var nearAsmMisaligned = []int{8, 24, 64, 128, 200, 320, 4096}

// nearAsmCases: copy 0..320 B by 8, then 4 KiB and 1 MiB; the misaligned
// copies; the two bignum kernels; one SHA-256 block.
func nearAsmCases() []string {
	var cs []string
	for n := 0; n <= 320; n += 8 {
		cs = append(cs, fmt.Sprintf("copy%d", n))
	}
	cs = append(cs, "copy4096", "copy1048576")
	for _, n := range nearAsmMisaligned {
		cs = append(cs, fmt.Sprintf("copy%du", n))
	}
	return append(cs, "add8", "addmul8", "sha")
}

// nearAsmImplsFor lists the implementations a case has, in table order.
func nearAsmImplsFor(c string) []string {
	var out []string
	for _, impl := range nearAsmImpls {
		switch {
		case impl == "ni" && c != "sha":
		case impl == "wrap" && c != "add8" && c != "addmul8":
		case impl == "ll" && c != "addmul8":
		default:
			out = append(out, impl)
		}
	}
	return out
}

// nearAsmRoutine names the routine of a case (the symbol stem na_<routine>_).
func nearAsmRoutine(c string) string {
	if strings.HasPrefix(c, "copy") {
		return "copy"
	}
	return c
}

func nearAsmRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repository root not found from %s: %v", root, err)
	}
	return root
}

func TestNearAsmExperiment(t *testing.T) {
	root := nearAsmRoot(t)
	regen := os.Getenv("NEARASM_REGEN") == "1"

	t.Run("generated", func(t *testing.T) {
		for rel, want := range nearAsmGenerated() {
			path := filepath.Join(root, nearAsmDir, rel)
			if regen {
				if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%s: %v (NEARASM_REGEN=1 writes it)", rel, err)
			}
			if string(got) != want {
				t.Errorf("%s is stale: rerun with NEARASM_REGEN=1", rel)
			}
		}
	})

	// The SHA twin compiles t_sha256.c in its production form: the runner's
	// assertion open-coding (CP 5.7) of the slice, checked in so the build
	// needs no runner, and compared with the runner's output here.
	t.Run("open_coded", func(t *testing.T) {
		if !timing.Selected("TestNearAsmExperiment") {
			t.Skip("needs the image: runs with the timing experiment (-run 'TestNearAsmExperiment')")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		raw, err := docker.RunInSandboxRaw(ctx, nearAsmImage(), filepath.Join(root, "core", "t_sha256"), "opencode")
		if err != nil {
			t.Fatal(err)
		}
		var overlay opencode.Overlay
		if err := json.Unmarshal(raw, &overlay); err != nil {
			t.Fatal(err)
		}
		want := overlay.Sources["t_sha256/t_sha256.c"]
		if n := strings.Count(string(want), "t_assert_fail(0x"); n != 13 {
			t.Fatalf("open-coded t_sha256.c has %d t_assert_fail sites, want 13", n)
		}
		path := filepath.Join(root, nearAsmDir, "t_sha256_open.c")
		if regen {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (NEARASM_REGEN=1 writes it)", err)
		}
		if string(got) != string(want) {
			t.Fatalf("t_sha256_open.c is not the runner's open-coding of core/t_sha256/t_sha256.c: rerun with NEARASM_REGEN=1")
		}
	})

	t.Run("lanes", func(t *testing.T) {
		// CP 7.15a: a timed test runs only in its own invocation.
		if !timing.Selected("TestNearAsmExperiment") {
			t.Skip("timing experiment: runs alone (-run 'TestNearAsmExperiment')")
		}
		if dl, ok := t.Deadline(); ok && time.Until(dl) < nearAsmMinTimeout {
			t.Fatalf("the measurement takes about 25 minutes: run with -timeout 60m (go test's deadline leaves %s, the experiment needs at least %s)",
				time.Until(dl).Round(time.Second), nearAsmMinTimeout)
		}
		// Checked before the run: a missing directory once cost a whole
		// measurement's saved numbers (go test runs in the package dir).
		outDir := os.Getenv("NEARASM_OUT")
		if outDir != "" {
			if !filepath.IsAbs(outDir) {
				outDir = filepath.Join(root, outDir)
			}
			if fi, err := os.Stat(outDir); err != nil || !fi.IsDir() {
				t.Fatalf("NEARASM_OUT %s is not a directory", outDir)
			}
		}
		ctx := context.Background()
		image := nearAsmImage()
		res := nearAsmResults{Rounds: nearAsmRounds, Date: time.Now().UTC().Format("2006-01-02"), Lanes: map[string]*nearAsmLane{}}
		for _, lane := range nearAsmLanes {
			l := &nearAsmLane{
				Units: map[string]string{}, AperfSpin: map[string]float64{}, Redone: map[string]int{}, Samples: map[string]map[string][]float64{},
				Replayed: map[string]map[string]int64{}, Insns: map[string]map[string]float64{}, Layouts: map[string]map[string][]int{},
			}
			res.Lanes[lane] = l
			nearAsmTimeAll(ctx, t, image, root, lane, nearAsmCases(), l)
			// The one retry the paired rule allows, for the cases whose
			// A/A spread was above the ceiling.
			if again := l.noisy(); len(again) > 0 {
				t.Logf("%s: measuring %d case(s) once more: %v", lane, len(again), again)
				nearAsmTimeAll(ctx, t, image, root, lane, again, l)
				l.Retried = again
			}
			for _, chunk := range nearAsmCountChunks() {
				nearAsmCount(ctx, t, image, root, lane, chunk, l)
			}
		}
		tables := res.judge(t)
		t.Log("\n" + tables)
		if dir := outDir; dir != "" {
			raw, err := json.MarshalIndent(res, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "results.json"), append(raw, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "tables.md"), []byte(tables), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// nearAsmResultsDir holds the saved measurement CP 8.21f closed on.
const nearAsmResultsDir = nearAsmDir + "/results"

// nearAsmHeldLine starts judge's paragraph of held cells; results saved
// before held_after_retry existed have tables without it.
const nearAsmHeldLine = "\nInconclusive after the retry"

// TestNearAsmSavedResults (CP 8.21j, ledger L-051) checks the saved
// measurement without the image: results.json parses with no unknown field;
// both lanes recorded a passing diff-exec ("CHECK ok", the case count);
// every case has its unit and, for every implementation, nearAsmRounds
// positive samples and (beside the twin) a replay of its timed input
// stream; the paired rule applied to the saved samples gives exactly the
// saved verdicts; tables.md is the judge's rendering of results.json; and
// the held cells (A/A spread above the ceiling after the retry) are listed,
// matching held_after_retry where the file records it.
func TestNearAsmSavedResults(t *testing.T) {
	root := nearAsmRoot(t)
	res := loadNearAsmResults(t, root)
	if res.Rounds != nearAsmRounds || res.Date == "" {
		t.Fatalf("results.json: rounds %d (want %d), date %q", res.Rounds, nearAsmRounds, res.Date)
	}
	if got := slices.Sorted(maps.Keys(res.Lanes)); !slices.Equal(got, slices.Sorted(slices.Values(nearAsmLanes))) {
		t.Fatalf("results.json lanes %v, want %v", got, nearAsmLanes)
	}
	recorded := map[string][]string{}
	saved := map[string]map[string]map[string]nearAsmComparison{}
	for _, lane := range nearAsmLanes {
		l := res.Lanes[lane]
		if l.CheckCases <= 0 {
			t.Errorf("%s: no passing diff-exec recorded (diff_exec_cases %d)", lane, l.CheckCases)
		}
		if len(l.CodeBytes) == 0 || len(l.Mnemonics) == 0 || len(l.Insns) == 0 {
			t.Errorf("%s: code map or instruction counts missing", lane)
		}
		for _, c := range nearAsmCases() {
			if u := l.Units[c]; u != "cycles" && u != "ticks" {
				t.Errorf("%s %s: unit %q", lane, c, u)
			}
			if got, want := slices.Sorted(maps.Keys(l.Samples[c])), slices.Sorted(slices.Values(nearAsmImplsFor(c))); !slices.Equal(got, want) {
				t.Errorf("%s %s: implementations %v, want %v", lane, c, got, want)
			}
			for _, impl := range nearAsmImplsFor(c) {
				if err := nearAsmLayoutSpread(l.Layouts[c][impl], nearAsmRounds); err != nil {
					t.Errorf("%s %s %s: %v", lane, c, impl, err)
				}
				s := l.Samples[c][impl]
				if len(s) != nearAsmRounds || slices.Min(append([]float64{1}, s...)) <= 0 {
					t.Errorf("%s %s %s: %d samples (want %d, all positive)", lane, c, impl, len(s), nearAsmRounds)
				}
				if impl != "twin" && l.Replayed[c][impl] <= 0 {
					t.Errorf("%s %s %s: timed input stream not replayed beside the twin", lane, c, impl)
				}
			}
		}
		if len(l.Judged) != len(nearAsmCases()) {
			t.Errorf("%s: %d judged cases, want %d", lane, len(l.Judged), len(nearAsmCases()))
		}
		recorded[lane] = l.Held
		saved[lane] = l.Judged
	}
	if t.Failed() {
		return
	}
	tables := res.judge(t)
	for _, lane := range nearAsmLanes {
		l := res.Lanes[lane]
		if !reflect.DeepEqual(l.Judged, saved[lane]) {
			t.Errorf("%s: the paired rule on the saved samples does not give the saved verdicts", lane)
		}
		if recorded[lane] != nil && !slices.Equal(recorded[lane], l.Held) {
			t.Errorf("%s: held_after_retry %v, but the samples hold %v", lane, recorded[lane], l.Held)
		}
		t.Logf("%s: diff-exec %d cases; %d case(s) measured twice; held after the retry (reported, no verdict): %v", lane, l.CheckCases, len(l.Retried), l.Held)
	}
	want, err := os.ReadFile(filepath.Join(root, nearAsmResultsDir, "tables.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := tables
	if recorded[nearAsmLanes[0]] == nil && !strings.Contains(string(want), nearAsmHeldLine) {
		// Saved before held_after_retry: drop the paragraph judge adds.
		var kept []string
		for _, para := range strings.SplitAfter(got, "\n") {
			if !strings.HasPrefix(para, nearAsmHeldLine[1:]) {
				kept = append(kept, para)
			}
		}
		got = strings.Join(kept, "")
		got = strings.ReplaceAll(got, "\n\n\n", "\n\n")
	}
	if strings.TrimSpace(got) != strings.TrimSpace(string(want)) {
		t.Errorf("tables.md is not the judge's rendering of results.json")
	}
}

// loadNearAsmResults decodes testdata/near-asm/results/results.json
// strictly (an unknown field is an error).
func loadNearAsmResults(t *testing.T, root string) nearAsmResults {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, nearAsmResultsDir, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var res nearAsmResults
	if err := dec.Decode(&res); err != nil {
		t.Fatalf("results.json: %v", err)
	}
	return res
}

// TestNearAsmSmoke (CP 8.21j, ledger L-051) is the smoke run that stands in
// CP 8.21f's Verify block for the full measurement: per lane it builds,
// passes the driver check (diff-exec of every implementation against its
// twin), and times a few rounds of one case with its replay. The driver
// check's case count must equal the saved results' count for the lane: the
// saved measurement is of the code as it is today. It needs the image and
// runs alone (timing.Selected), like every timed test.
// nearAsmImage is the image the near-assembly tests use: TARTARUS_IMAGE, else
// the local tartarus:dev (CP 8.21l: the pinned published image can predate
// the runner's tools until the release re-pins it, as make's targets assume).
func nearAsmImage() string {
	if image := os.Getenv("TARTARUS_IMAGE"); image != "" {
		return image
	}
	return docker.LocalDevImage
}

func TestNearAsmSmoke(t *testing.T) {
	if !timing.Selected("TestNearAsmSmoke") {
		t.Skip("timed smoke run: runs alone (-run 'TestNearAsmSmoke')")
	}
	root := nearAsmRoot(t)
	image := nearAsmImage()
	const rounds = 3
	saved := loadNearAsmResults(t, root)
	for _, lane := range nearAsmLanes {
		l := &nearAsmLane{
			Units: map[string]string{}, AperfSpin: map[string]float64{}, Redone: map[string]int{}, Samples: map[string]map[string][]float64{},
			Replayed: map[string]map[string]int64{}, Insns: map[string]map[string]float64{}, Layouts: map[string]map[string][]int{},
		}
		nearAsmReset(l, []string{"add8"})
		nearAsmTime(context.Background(), t, image, root, lane, []string{"add8"}, l, 0, rounds)
		nearAsmCheckTimed(t, lane, []string{"add8"}, l, rounds)
		if want := saved.Lanes[lane].CheckCases; l.CheckCases <= 0 || l.CheckCases != want {
			t.Errorf("%s: the driver check ran %d diff-exec cases; the saved results record %d", lane, l.CheckCases, want)
		}
		t.Logf("%s: driver check ok (%d diff-exec cases); add8 timed %d rounds per implementation, replayed beside the twin", lane, l.CheckCases, rounds)
	}
}

// nearAsmSlowCases are the cases whose 21 rounds did not fit in one sandbox
// run (180 s then, 300 s since CP 9.14a), with the rounds each run takes. Every
// process of the 1 MiB copy replays its whole input stream, warm-up round
// and redone rounds included, beside the twin's byte loop: 12-28 s a round,
// measured in the image (CP 8.21k).
var nearAsmSlowCases = map[string]int{"copy1048576": 2}

// nearAsmRunRounds is the most rounds of a case one sandbox run takes (CP
// 8.21k): every case's rounds are spread over at least three sandbox runs,
// each a fresh container and build. A regime that held one implementation
// slow for a whole run (i386 SHA-extension 192.5 cycles in every process of
// one run, 147 in every other run) then shows as A/A spread instead of
// deciding a verdict.
const nearAsmRunRounds = 7

// nearAsmTimeAll times the cases a dozen per sandbox run (each run builds,
// diff-executes and maps the code again), nearAsmRunRounds rounds a run (a
// slow case alone, fewer), with each case's batch sizes calibrated by its
// first run and passed to the rest, so the case keeps one calibration. Then
// it checks every case whole.
func nearAsmTimeAll(ctx context.Context, t *testing.T, image, root, lane string, cases []string, l *nearAsmLane) {
	t.Helper()
	nearAsmReset(l, cases)
	var fast []string
	for _, c := range cases {
		if per, slow := nearAsmSlowCases[c]; slow {
			nearAsmTimeSpread(ctx, t, image, root, lane, []string{c}, l, per)
		} else {
			fast = append(fast, c)
		}
	}
	for len(fast) > 0 {
		n := min(len(fast), 12)
		nearAsmTimeSpread(ctx, t, image, root, lane, fast[:n], l, nearAsmRunRounds)
		fast = fast[n:]
	}
	nearAsmCheckTimed(t, lane, cases, l, nearAsmRounds)
}

// nearAsmTimeSpread times all nearAsmRounds rounds of the given cases, per
// rounds a sandbox run.
func nearAsmTimeSpread(ctx context.Context, t *testing.T, image, root, lane string, cases []string, l *nearAsmLane, per int) {
	t.Helper()
	calls := map[string]string{}
	for first := 0; first < nearAsmRounds; first += per {
		args := make([]string, len(cases))
		for i, c := range cases {
			args[i] = c
			if calls[c] != "" {
				args[i] = c + "=" + calls[c]
			}
		}
		got := nearAsmTime(ctx, t, image, root, lane, args, l, first, min(per, nearAsmRounds-first))
		for _, c := range cases {
			if calls[c] != "" && got[c] != calls[c] {
				t.Fatalf("%s %s: rounds from %d ran with batch sizes %q, not the case's %q", lane, c, first, got[c], calls[c])
			}
			calls[c] = got[c]
		}
	}
}

// nearAsmCountChunks: the 1 MiB copy, whose traces run to millions of
// lines, alone; the other cases eight at a time.
func nearAsmCountChunks() [][]string {
	var small, out [][]string
	var cur []string
	for _, c := range nearAsmCases() {
		if c == "copy1048576" {
			out = append(out, []string{c})
			continue
		}
		cur = append(cur, c)
		if len(cur) == 8 {
			small = append(small, cur)
			cur = nil
		}
	}
	if len(cur) > 0 {
		small = append(small, cur)
	}
	return append(out, small...)
}

// nearAsmReset clears the given cases' measurements: a case measured again
// (the retry) replaces its earlier data. Its samples, redone rounds, replays
// and layouts are then added up over the processes of this measurement (one
// per round, in one sandbox run or a slow case's several), never over the
// first attempt's.
func nearAsmReset(l *nearAsmLane, cases []string) {
	for _, c := range cases {
		delete(l.Samples, c)
		delete(l.Replayed, c)
		delete(l.Redone, c)
		delete(l.Layouts, c)
	}
}

// nearAsmTime builds the lane, diff-executes every implementation against
// its twin (run.sh fails unless "driver check" passes), records the code
// map, and adds rounds first to first+count-1 of the given cases (a case,
// or case=<batch sizes> to reuse a calibration) to their paired samples.
// It returns each case's batch sizes as run.sh's CALLS line gave them.
func nearAsmTime(ctx context.Context, t *testing.T, image, root, lane string, args []string, l *nearAsmLane, first, count int) map[string]string {
	t.Helper()
	argv := append([]string{"sh", nearAsmDir + "/run.sh", lane, "time", strconv.Itoa(first), strconv.Itoa(count)}, args...)
	batch := map[string]string{}
	out, errOut, err := docker.RunToolInSandbox(ctx, image, root, argv...)
	if err != nil {
		t.Fatalf("%s time: %v\n%s\n%s", lane, err, errOut, out)
	}
	checked := false
	fns := map[string]nearAsmFn{}
	mns := map[string]map[string]int{}
	var calls [][2]string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "CHECK" && f[1] == "ok":
			checked = true
			l.CheckCases, _ = strconv.Atoi(f[2])
		case len(f) == 4 && f[0] == "FN":
			size, err := strconv.ParseUint(f[2], 16, 64)
			if err != nil {
				t.Fatalf("%s: bad line %q", lane, line)
			}
			fns[strings.TrimLeft(f[1], "0")] = nearAsmFn{Name: f[3], Size: int(size)}
		case len(f) == 3 && f[0] == "CALL":
			calls = append(calls, [2]string{strings.TrimLeft(f[1], "0"), strings.TrimLeft(f[2], "0")})
		case len(f) == 4 && f[0] == "MN":
			n, err := strconv.Atoi(f[3])
			if err != nil {
				t.Fatalf("%s: bad line %q", lane, line)
			}
			a := strings.TrimLeft(f[1], "0")
			if mns[a] == nil {
				mns[a] = map[string]int{}
			}
			mns[a][f[2]] += n
		case len(f) >= 3 && f[0] == "CALLS":
			batch[f[1]] = strings.Join(f[2:], ",")
		case len(f) == 3 && f[0] == "U":
			l.Units[f[1]] = f[2]
		case len(f) == 3 && f[0] == "Q":
			n, err := strconv.Atoi(f[2])
			if err != nil {
				t.Fatalf("%s: bad line %q", lane, line)
			}
			l.Redone[f[1]] += n
		case len(f) == 5 && f[0] == "P":
			off, err := strconv.Atoi(f[4])
			if err != nil || off < 0 || off > 4095 {
				t.Fatalf("%s: bad layout line %q", lane, line)
			}
			if l.Layouts[f[1]] == nil {
				l.Layouts[f[1]] = map[string][]int{}
			}
			l.Layouts[f[1]][f[2]] = append(l.Layouts[f[1]][f[2]], off)
		case len(f) == 3 && f[0] == "A":
			v, err := strconv.ParseFloat(f[2], 64)
			if err != nil {
				t.Fatalf("%s: bad line %q", lane, line)
			}
			l.AperfSpin[f[1]] = v
		case len(f) == 5 && f[0] == "S":
			v, err := strconv.ParseFloat(f[4], 64)
			if err != nil || v <= 0 {
				t.Fatalf("%s: bad sample %q", lane, line)
			}
			if l.Samples[f[1]] == nil {
				l.Samples[f[1]] = map[string][]float64{}
			}
			l.Samples[f[1]][f[2]] = append(l.Samples[f[1]][f[2]], v)
		case len(f) == 4 && f[0] == "R":
			n, err := strconv.ParseInt(f[3], 10, 64)
			if err != nil || n <= 0 {
				t.Fatalf("%s: bad replay line %q", lane, line)
			}
			if l.Replayed[f[1]] == nil {
				l.Replayed[f[1]] = map[string]int64{}
			}
			l.Replayed[f[1]][f[2]] += n
		}
	}
	if !checked {
		t.Fatalf("%s: no \"CHECK ok\" line (diff-exec against the twins did not pass)\n%s\n%s", lane, out, errOut)
	}
	if l.CodeBytes == nil {
		l.CodeBytes, l.Mnemonics = nearAsmCodeMap(t, lane, fns, mns, calls)
	}
	for _, a := range args {
		if c, _, _ := strings.Cut(a, "="); batch[c] == "" {
			t.Fatalf("%s %s: no CALLS line (batch sizes)", lane, c)
		}
	}
	return batch
}

// nearAsmCheckTimed requires every given case whole: its unit, APERF check
// and rounds-redone line, one process layout per round with the layouts
// spread, rounds samples per implementation, and a replay of every timed
// input stream beside the twin.
func nearAsmCheckTimed(t *testing.T, lane string, cases []string, l *nearAsmLane, rounds int) {
	t.Helper()
	for _, c := range cases {
		if l.Units[c] != "cycles" && l.Units[c] != "ticks" {
			t.Fatalf("%s %s: unit %q", lane, c, l.Units[c])
		}
		if _, ok := l.AperfSpin[c]; !ok {
			t.Fatalf("%s %s: no APERF check line", lane, c)
		}
		if _, ok := l.Redone[c]; !ok {
			t.Fatalf("%s %s: no rounds-redone line", lane, c)
		}
		for _, impl := range nearAsmImplsFor(c) {
			if err := nearAsmLayoutSpread(l.Layouts[c][impl], rounds); err != nil {
				t.Fatalf("%s %s %s: %v", lane, c, impl, err)
			}
			if got := len(l.Samples[c][impl]); got != rounds {
				t.Fatalf("%s %s %s: %d samples, want %d", lane, c, impl, got, rounds)
			}
			if impl != "twin" && l.Replayed[c][impl] == 0 {
				t.Fatalf("%s %s %s: timed input stream not replayed beside the twin", lane, c, impl)
			}
		}
	}
}

// nearAsmLayoutSpread checks one implementation's layouts in a case: one per
// round (a process per round, CP 8.21k), and distinct stack offsets among
// them: at least 4
// when there are 8 rounds or more, else 2. It proves the layout changes
// between processes (address randomization on: Linux moves the stack by a
// random multiple of 16 bytes within 8 KiB, so 21 rounds see about 20
// offsets), not how well the rounds cover the layouts.
func nearAsmLayoutSpread(offs []int, rounds int) error {
	if len(offs) != rounds {
		return fmt.Errorf("%d process layouts, want one per round (%d)", len(offs), rounds)
	}
	want := 2
	if rounds >= 8 {
		want = 4
	}
	if n := len(slices.Compact(slices.Sorted(slices.Values(offs)))); rounds > 1 && n < want {
		return fmt.Errorf("%d processes ran at only %d stack offset(s) %v: the rounds did not spread across layouts (is address randomization off?)", rounds, n, offs)
	}
	return nil
}

type nearAsmFn struct {
	Name string
	Size int
}

// nearAsmCodeMap sums, for every routine's entry point na_<routine>_<impl>,
// the bytes and the instruction mnemonics of the functions it reaches by
// direct calls among the routines' own objects (calls into the C library or
// the runtime are not counted).
func nearAsmCodeMap(t *testing.T, lane string, fns map[string]nearAsmFn, mns map[string]map[string]int, calls [][2]string) (map[string]map[string]int, map[string]map[string]map[string]int) {
	t.Helper()
	edges := map[string][]string{}
	for _, c := range calls {
		edges[c[0]] = append(edges[c[0]], c[1])
	}
	out := map[string]map[string]int{}
	mnOut := map[string]map[string]map[string]int{}
	for addr, fn := range fns {
		rest, ok := strings.CutPrefix(fn.Name, "na_")
		if !ok {
			continue
		}
		routine, impl, ok := strings.Cut(rest, "_")
		if !ok || !slices.Contains(nearAsmImpls, impl) {
			continue
		}
		seen := map[string]bool{addr: true}
		work := []string{addr}
		total := 0
		hist := map[string]int{}
		for len(work) > 0 {
			a := work[len(work)-1]
			work = work[:len(work)-1]
			total += fns[a].Size
			for m, n := range mns[a] {
				hist[m] += n
			}
			for _, b := range edges[a] {
				if _, ours := fns[b]; ours && !seen[b] {
					seen[b] = true
					work = append(work, b)
				}
			}
		}
		if out[routine] == nil {
			out[routine] = map[string]int{}
			mnOut[routine] = map[string]map[string]int{}
		}
		out[routine][impl] = total
		mnOut[routine][impl] = hist
	}
	for _, c := range nearAsmCases() {
		for _, impl := range nearAsmImplsFor(c) {
			if out[nearAsmRoutine(c)][impl] == 0 {
				t.Fatalf("%s: no code size for na_%s_%s (no FN line: a .size directive missing?)", lane, nearAsmRoutine(c), impl)
			}
		}
	}
	return out, mnOut
}

// nearAsmClasses group mnemonics into the gap causes the report names. A
// mnemonic counts in the first class whose prefix it has (AT&T size
// suffixes included: adcl, mulq).
var nearAsmClasses = []struct{ Name, Prefixes string }{
	{"adc/sbb", "adc sbb"},
	{"setc", "setb setc setae setnb setnc"},
	{"mul", "mul imul"},
	{"vector", "movdq movup movap vmov vpsh vpal vpxor pxor pshuf palign paddd psrl psll por pand"},
	{"sha-ni", "sha256"},
	{"rotate", "ror rol"},
	{"rep movs", "rep_movs"},
	{"branch", "ja jb jc je jg jl jn jo jp js jz"},
}

// nearAsmClassCounts counts a histogram's instructions by class, and in all.
func nearAsmClassCounts(h map[string]int) (map[string]int, int) {
	out := map[string]int{}
	total := 0
	for m, n := range h {
		total += n
		for _, c := range nearAsmClasses {
			if slices.ContainsFunc(strings.Fields(c.Prefixes), func(p string) bool { return strings.HasPrefix(m, p) }) {
				out[c.Name] += n
				break
			}
		}
	}
	return out, total
}

// nearAsmCount records the dynamic instructions per call under QEMU.
func nearAsmCount(ctx context.Context, t *testing.T, image, root, lane string, cases []string, l *nearAsmLane) {
	t.Helper()
	argv := append([]string{"sh", nearAsmDir + "/run.sh", lane, "count"}, cases...)
	out, errOut, err := docker.RunToolInSandbox(ctx, image, root, argv...)
	if err != nil {
		t.Fatalf("%s count: %v\n%s\n%s", lane, err, errOut, out)
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 6 || f[0] != "COUNT" {
			continue
		}
		var k, base, n float64
		for i, p := range []*float64{&k, &base, &n} {
			v, err := strconv.ParseFloat(f[3+i], 64)
			if err != nil {
				t.Fatalf("%s: bad line %q", lane, line)
			}
			*p = v
		}
		if l.Insns[f[1]] == nil {
			l.Insns[f[1]] = map[string]float64{}
		}
		l.Insns[f[1]][f[2]] = (n - base) / k
	}
	for _, c := range cases {
		if len(l.Insns[c]) != len(nearAsmImplsFor(c)) {
			t.Fatalf("%s %s: instruction counts for %d implementations, want %d\n%s", lane, c, len(l.Insns[c]), len(nearAsmImplsFor(c)), errOut)
		}
	}
}

type nearAsmResults struct {
	Date   string                  `json:"date"`
	Rounds int                     `json:"rounds"`
	Lanes  map[string]*nearAsmLane `json:"lanes"`
}

type nearAsmLane struct {
	CheckCases int                                     `json:"diff_exec_cases"`
	Retried    []string                                `json:"retried,omitempty"`
	Held       []string                                `json:"held_after_retry,omitempty"`
	CodeBytes  map[string]map[string]int               `json:"code_bytes_reachable"`
	Mnemonics  map[string]map[string]map[string]int    `json:"mnemonics_reachable"`
	Units      map[string]string                       `json:"unit"`
	AperfSpin  map[string]float64                      `json:"aperf_cycles_per_1e6_spin"`
	Redone     map[string]int                          `json:"rounds_redone_sibling_busy"`
	Samples    map[string]map[string][]float64         `json:"per_call"`
	Replayed   map[string]map[string]int64             `json:"replayed_calls"`
	Layouts    map[string]map[string][]int             `json:"stack_offsets"`
	Insns      map[string]map[string]float64           `json:"insns_per_call"`
	Judged     map[string]map[string]nearAsmComparison `json:"judged,omitempty"`
}

// nearAsmComparison: VsTwin = twin/impl (above 1: faster than the twin);
// VsAsm = asm/impl (1 means as fast as the hand assembly; below 1 is the
// remaining gap). Each carries the paired rule's verdict and A/A spread.
type nearAsmComparison struct {
	Median      float64 `json:"median"`
	Spread      float64 `json:"aa_spread"`
	VsTwin      float64 `json:"vs_twin"`
	TwinNoise   float64 `json:"aa_spread_vs_twin"`
	TwinVerdict string  `json:"verdict_vs_twin"`
	VsAsm       float64 `json:"vs_asm"`
	AsmNoise    float64 `json:"aa_spread_vs_asm"`
	AsmVerdict  string  `json:"verdict_vs_asm"`
}

// noisy lists the cases whose A/A spread is above the ceiling on any side.
func (l *nearAsmLane) noisy() []string {
	var out []string
	for c, by := range l.Samples {
		for _, s := range by {
			if timing.Spread(s) > timing.AASpreadCeiling {
				out = append(out, c)
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

// nearAsmMark is the paired rule's verdict as one table character:
// "" pass, "*" fail (slower beyond the noise), "?" inconclusive.
func nearAsmMark(v string) string {
	switch v {
	case timing.Pass.String():
		return ""
	case timing.Fail.String():
		return "*"
	default:
		return "?"
	}
}

// judge applies the paired rule to every implementation against the twin
// and against the hand assembly, and returns the report tables. A spread
// still above the ceiling after the retry makes the cell held: listed as
// held, never a result (its ratio keeps the paired rule's mark, a fail when
// the gap is wider than even that noise). It is reported, not failed (Andrew's
// ruling 2026-12-16, CP 8.21f, ledger L-050: the card closes with its held
// cells reported; the timing-harness layout fix that CP 8.21g placed in CP 8.21k
// re-measures this experiment as its acceptance test). The ceiling and the
// paired rule are unchanged.
func (r *nearAsmResults) judge(t *testing.T) string {
	var b strings.Builder
	for _, lane := range nearAsmLanes {
		l := r.Lanes[lane]
		l.Judged = map[string]map[string]nearAsmComparison{}
		l.Held = nil
		for _, c := range nearAsmCases() {
			s := l.Samples[c]
			l.Judged[c] = map[string]nearAsmComparison{}
			for _, impl := range nearAsmImplsFor(c) {
				vt := timing.Judge(s["twin"], s[impl])
				va := timing.Judge(s["asm"], s[impl])
				l.Judged[c][impl] = nearAsmComparison{
					Median: timing.Median(s[impl]), Spread: timing.Spread(s[impl]),
					VsTwin: vt.Ratio, TwinNoise: vt.Noise, TwinVerdict: vt.Verdict.String(),
					VsAsm: va.Ratio, AsmNoise: va.Noise, AsmVerdict: va.Verdict.String(),
				}
				if sp := timing.Spread(s[impl]); sp > timing.AASpreadCeiling {
					l.Held = append(l.Held, fmt.Sprintf("%s %s %.2f%%", c, impl, 100*sp))
					t.Logf("%s %s %s: inconclusive, A/A spread %.2f%% above the %.0f%% ceiling after the retry (reported, no verdict)", lane, c, impl, 100*sp, 100*timing.AASpreadCeiling)
				}
			}
		}
		fmt.Fprintf(&b, "\n### %s (diff-exec cases: %d; every timed input stream replayed beside the twin)\n\n", lane, l.CheckCases)
		b.WriteString("Per call: core cycles, or TSC ticks where the unit says so (working set above the 1 MiB L2). " +
			"Ratios: twin/impl, above 1 faster than the twin; `*` slower than the twin beyond the A/A noise " +
			"(the paired rule's fail), `?` inconclusive.\n\n")
		b.WriteString("| Case | unit | " + strings.Join(nearAsmImpls, " | ") + " | max A/A |\n")
		b.WriteString("| :- | :- |" + strings.Repeat(" -: |", len(nearAsmImpls)+1) + "\n")
		for _, c := range nearAsmCases() {
			j := l.Judged[c]
			worst := 0.0
			cells := make([]string, 0, len(nearAsmImpls))
			for _, impl := range nearAsmImpls {
				v, ok := j[impl]
				if !ok {
					cells = append(cells, "")
					continue
				}
				worst = max(worst, v.Spread)
				cells = append(cells, fmt.Sprintf("%.1f", v.Median))
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %.1f%% |\n", c, l.Units[c], strings.Join(cells, " | "), 100*worst)
		}
		b.WriteString("\n| Case | " + strings.Join(nearAsmImpls[1:], " vs twin | ") + " vs twin | proto vs asm | gen vs asm |\n")
		b.WriteString("| :- |" + strings.Repeat(" -: |", len(nearAsmImpls)+1) + "\n")
		for _, c := range nearAsmCases() {
			j := l.Judged[c]
			cells := make([]string, 0, len(nearAsmImpls)+1)
			for _, impl := range nearAsmImpls[1:] {
				v, ok := j[impl]
				if !ok {
					cells = append(cells, "")
					continue
				}
				cells = append(cells, fmt.Sprintf("%.2f%s", v.VsTwin, nearAsmMark(v.TwinVerdict)))
			}
			cells = append(cells, fmt.Sprintf("%.2f", j["proto"].VsAsm), fmt.Sprintf("%.2f", j["gen"].VsAsm))
			fmt.Fprintf(&b, "| %s | %s |\n", c, strings.Join(cells, " | "))
		}
		b.WriteString("\nInstructions per call (QEMU, " + lane + "):\n\n")
		b.WriteString("| Case | " + strings.Join(nearAsmImpls, " | ") + " |\n")
		b.WriteString("| :- |" + strings.Repeat(" -: |", len(nearAsmImpls)) + "\n")
		for _, c := range nearAsmCases() {
			cells := make([]string, 0, len(nearAsmImpls))
			for _, impl := range nearAsmImpls {
				if v, ok := l.Insns[c][impl]; ok {
					cells = append(cells, fmt.Sprintf("%.0f", v))
				} else {
					cells = append(cells, "")
				}
			}
			fmt.Fprintf(&b, "| %s | %s |\n", c, strings.Join(cells, " | "))
		}
		b.WriteString("\nCode bytes (entry plus every helper it reaches):\n\n")
		b.WriteString("| Routine | " + strings.Join(nearAsmImpls, " | ") + " |\n")
		b.WriteString("| :- |" + strings.Repeat(" -: |", len(nearAsmImpls)) + "\n")
		for _, routine := range slices.Sorted(maps.Keys(l.CodeBytes)) {
			cells := make([]string, 0, len(nearAsmImpls))
			for _, impl := range nearAsmImpls {
				if v, ok := l.CodeBytes[routine][impl]; ok {
					cells = append(cells, strconv.Itoa(v))
				} else {
					cells = append(cells, "")
				}
			}
			fmt.Fprintf(&b, "| %s | %s |\n", routine, strings.Join(cells, " | "))
		}
		b.WriteString("\nStatic instructions by class (entry plus every helper it reaches; " +
			"setc counts setb/setc/setae, branch the conditional jumps):\n\n")
		names := make([]string, 0, len(nearAsmClasses))
		for _, c := range nearAsmClasses {
			names = append(names, c.Name)
		}
		b.WriteString("| Routine | impl | insns | " + strings.Join(names, " | ") + " |\n")
		b.WriteString("| :- | :- |" + strings.Repeat(" -: |", len(names)+1) + "\n")
		for _, routine := range slices.Sorted(maps.Keys(l.Mnemonics)) {
			for _, impl := range nearAsmImpls {
				h, ok := l.Mnemonics[routine][impl]
				if !ok {
					continue
				}
				by, total := nearAsmClassCounts(h)
				cells := make([]string, 0, len(names))
				for _, n := range names {
					cells = append(cells, strconv.Itoa(by[n]))
				}
				fmt.Fprintf(&b, "| %s | %s | %d | %s |\n", routine, impl, total, strings.Join(cells, " | "))
			}
		}
		if len(l.Retried) > 0 {
			fmt.Fprintf(&b, "\nMeasured twice (A/A spread above %.0f%% the first time): %s\n", 100*timing.AASpreadCeiling, strings.Join(l.Retried, ", "))
		}
		if len(l.Held) > 0 {
			fmt.Fprintf(&b, "\nInconclusive after the retry (A/A spread above %.0f%%; no verdict): %s\n", 100*timing.AASpreadCeiling, strings.Join(l.Held, ", "))
		}
	}
	return b.String()
}

// ---- the (d) generator ----

const nearAsmGenHeader = "/* Generated by internal/timing/nearasm_test.go (CP 8.21f); do not edit.\n" +
	" * NEARASM_REGEN=1 go test ./internal/timing -run 'TestNearAsmExperiment/generated' rewrites it. */\n"

// nearAsmGenerated returns every generated file by its path under
// testdata/near-asm.
func nearAsmGenerated() map[string]string {
	return map[string]string{
		"gen_copy.c":                   genNearAsmCopy(),
		"gen_sha.c":                    genNearAsmSHA(),
		"lane/x86_64-gcc/gen_bignum.c": genNearAsmBignumLP64(),
		"lane/i386-gcc/gen_bignum.c":   genNearAsmBignumILP32(),
	}
}

// genNearAsmCopy emits the size-table copy: one straight-line routine per
// size 0..64 made of whole groups of 16, 8, 4 or 2 bytes (each group loaded
// before it is stored, the last one overlapping when the size is not a
// multiple of the group), and a dispatch that runs 64-byte blocks before the
// table. Groups are 16 bytes wherever they fit: with 8-byte groups GCC 14
// left every byte move unmerged (CP 8.21f, first run).
func genNearAsmCopy() string {
	var b strings.Builder
	b.WriteString(nearAsmGenHeader)
	b.WriteString(`/* (d) Size-table copy (CP 8.21f): the generator knows every size, so each
 * routine is straight-line code of whole groups loaded before they are
 * stored; the copy contract (dst and src never overlap) makes a group that
 * overlaps the previous one rewrite the same bytes. */
#include "na.h"

`)
	for _, w := range []int{16, 8, 4, 2} {
		fmt.Fprintf(&b, "static void gen_g%d(t_u8 *d, const t_u8 *s)\n{\n", w)
		for i := 0; i < w; i++ {
			fmt.Fprintf(&b, "    t_u8 b%d = s[%d];\n", i, i)
		}
		b.WriteString("\n")
		for i := 0; i < w; i++ {
			fmt.Fprintf(&b, "    d[%d] = b%d;\n", i, i)
		}
		b.WriteString("}\n\n")
	}
	group := func(at, w int) string {
		if at == 0 {
			return fmt.Sprintf("    gen_g%d(d, s);\n", w)
		}
		return fmt.Sprintf("    gen_g%d(&d[%d], &s[%d]);\n", w, at, at)
	}
	for n := 0; n <= 64; n++ {
		fmt.Fprintf(&b, "static void gen_copy_%d(t_u8 *d, const t_u8 *s)\n{\n", n)
		switch {
		case n == 0:
			b.WriteString("    (void)d;\n    (void)s;\n")
		case n == 1:
			b.WriteString("    d[0] = s[0];\n")
		default:
			w := 16
			for w > n {
				w /= 2
			}
			for off := 0; off+w <= n; off += w {
				b.WriteString(group(off, w))
			}
			if n%w != 0 {
				b.WriteString(group(n-w, w))
			}
		}
		b.WriteString("}\n\n")
	}
	b.WriteString(`void na_copy_gen(t_u8 *dst, const t_u8 *src, t_u32 n)
{
    t_u32 blocks = (n > 64U) ? ((n - 1U) / 64U) : 0U;
    t_u32 off = 0U;
    t_u32 i;

    for (i = 0U; i < blocks; ++i) {
        gen_copy_64(&dst[off], &src[off]);
        off += 64U;
    }
    switch (n - off) {
`)
	for n := 0; n <= 64; n++ {
		fmt.Fprintf(&b, "    case %dU:\n        gen_copy_%d(&dst[off], &src[off]);\n        break;\n", n, n)
	}
	b.WriteString("    default:\n        break;\n    }\n}\n")
	return b.String()
}

var nearAsmK = [64]uint32{
	0x428A2F98, 0x71374491, 0xB5C0FBCF, 0xE9B5DBA5, 0x3956C25B, 0x59F111F1, 0x923F82A4, 0xAB1C5ED5,
	0xD807AA98, 0x12835B01, 0x243185BE, 0x550C7DC3, 0x72BE5D74, 0x80DEB1FE, 0x9BDC06A7, 0xC19BF174,
	0xE49B69C1, 0xEFBE4786, 0x0FC19DC6, 0x240CA1CC, 0x2DE92C6F, 0x4A7484AA, 0x5CB0A9DC, 0x76F988DA,
	0x983E5152, 0xA831C66D, 0xB00327C8, 0xBF597FC7, 0xC6E00BF3, 0xD5A79147, 0x06CA6351, 0x14292967,
	0x27B70A85, 0x2E1B2138, 0x4D2C6DFC, 0x53380D13, 0x650A7354, 0x766A0ABB, 0x81C2C92E, 0x92722C85,
	0xA2BFE8A1, 0xA81A664B, 0xC24B8B70, 0xC76C51A3, 0xD192E819, 0xD6990624, 0xF40E3585, 0x106AA070,
	0x19A4C116, 0x1E376C08, 0x2748774C, 0x34B0BCB5, 0x391C0CB3, 0x4ED8AA4A, 0x5B9CCA4F, 0x682E6FF3,
	0x748F82EE, 0x78A5636F, 0x84C87814, 0x8CC70208, 0x90BEFFFA, 0xA4506CEB, 0xBEF9A3F7, 0xC67178F2,
}

// genNearAsmSHA emits one fully unrolled compression: 64 rounds with the
// working variables renamed per round (no moves between roles), the
// schedule computed in a 16-word window of named variables, each round
// constant a literal.
func genNearAsmSHA() string {
	var b strings.Builder
	b.WriteString(nearAsmGenHeader)
	b.WriteString(`/* (d) Fully unrolled SHA-256 compression (CP 8.21f): 64 rounds with the
 * working variables renamed per round, the schedule in 16 named words.
 * Every modular add is the wrap-free Tier 0 form. */
#include "na.h"

static const t_u32 gen_max = 0xFFFFFFFFU;

static t_u32 gen_add(t_u32 a, t_u32 b)
{
    t_u32 sum = a;

    if (b > (gen_max - a)) {
        sum -= (gen_max - b) + 1U;
    } else {
        sum += b;
    }
    return sum;
}

static t_u32 gen_rotr(t_u32 x, t_u32 n)
{
    t_u32 low = x & ((1U << n) - 1U);

    return (low << (32U - n)) | (x >> n);
}

static t_u32 gen_load(const t_u8 *p)
{
    return ((t_u32)p[0] << 24) | ((t_u32)p[1] << 16) | ((t_u32)p[2] << 8) | (t_u32)p[3];
}

void na_sha_gen(t_u32 *state, const t_u8 *block)
{
`)
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, "    t_u32 w%d = gen_load(&block[%d]);\n", i, 4*i)
	}
	vars := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	for i, v := range vars {
		fmt.Fprintf(&b, "    t_u32 %s = state[%d];\n", v, i)
	}
	b.WriteString("    t_u32 t1;\n")
	for t := 0; t < 64; t++ {
		role := func(i int) string { return vars[((i-t)%8+8)%8] }
		a, bb, c, d, e, f, g, h := role(0), role(1), role(2), role(3), role(4), role(5), role(6), role(7)
		fmt.Fprintf(&b, "\n    /* round %d */\n", t)
		w := fmt.Sprintf("w%d", t%16)
		if t >= 16 {
			w2, w7, w15 := fmt.Sprintf("w%d", (t-2)%16), fmt.Sprintf("w%d", (t-7)%16), fmt.Sprintf("w%d", (t-15)%16)
			fmt.Fprintf(&b, "    %s = gen_add(gen_add(%s, gen_rotr(%s, 7U) ^ gen_rotr(%s, 18U) ^ (%s >> 3)),\n", w, w, w15, w15, w15)
			fmt.Fprintf(&b, "        gen_add(%s, gen_rotr(%s, 17U) ^ gen_rotr(%s, 19U) ^ (%s >> 10)));\n", w7, w2, w2, w2)
		}
		fmt.Fprintf(&b, "    t1 = gen_add(gen_add(%s, gen_rotr(%s, 6U) ^ gen_rotr(%s, 11U) ^ gen_rotr(%s, 25U)),\n", h, e, e, e)
		fmt.Fprintf(&b, "        gen_add(%s ^ (%s & (%s ^ %s)), gen_add(0x%08XU, %s)));\n", g, e, f, g, nearAsmK[t], w)
		fmt.Fprintf(&b, "    %s = gen_add(%s, t1);\n", d, d)
		fmt.Fprintf(&b, "    %s = gen_add(t1, gen_add(gen_rotr(%s, 2U) ^ gen_rotr(%s, 13U) ^ gen_rotr(%s, 22U),\n", h, a, a, a)
		fmt.Fprintf(&b, "        (%s & %s) | (%s & (%s | %s))));\n", a, bb, c, a, bb)
	}
	b.WriteString("\n")
	for i, v := range vars {
		fmt.Fprintf(&b, "    state[%d] = gen_add(state[%d], %s);\n", i, i, v)
	}
	b.WriteString("}\n")
	return b.String()
}

// genNearAsmBignumLP64 emits the carry chain for LP64 lanes: add8 over the
// limbs paired into four 64-bit words with the wrap-free compare carry,
// addmul8 as eight straight-line 32x32->64 steps in a 64-bit accumulator.
func genNearAsmBignumLP64() string {
	var b strings.Builder
	b.WriteString(nearAsmGenHeader)
	b.WriteString(`/* (d) Carry-chain bignum kernels for LP64 lanes (CP 8.21f): straight-line,
 * add8 on the limbs paired into 64-bit words with the compare carry,
 * addmul8 in a 64-bit accumulator. No operation wraps. */
#include "na.h"

static const t_u64n gen_max = 0xFFFFFFFFFFFFFFFFUL;

static t_u64n gen_pair(const t_u32 *p)
{
    return (t_u64n)p[0] | ((t_u64n)p[1] << 32);
}

static t_u64n gen_add64(t_u64n a, t_u64n b)
{
    t_u64n sum = a;

    if (b > (gen_max - a)) {
        sum -= (gen_max - b) + 1UL;
    } else {
        sum += b;
    }
    return sum;
}

t_u32 na_add8_gen(t_u32 *r, const t_u32 *a, const t_u32 *b)
{
`)
	for i := 0; i < 4; i++ {
		fmt.Fprintf(&b, "    t_u64n x%d = gen_pair(&a[%d]);\n    t_u64n y%d = gen_pair(&b[%d]);\n", i, 2*i, i, 2*i)
	}
	b.WriteString("    t_u64n s0 = gen_add64(x0, y0);\n    t_u64n c0 = (y0 > (gen_max - x0)) ? 1UL : 0UL;\n")
	for i := 1; i < 4; i++ {
		fmt.Fprintf(&b, "    t_u64n p%d = gen_add64(x%d, y%d);\n", i, i, i)
		fmt.Fprintf(&b, "    t_u64n s%d = gen_add64(p%d, c%d);\n", i, i, i-1)
		fmt.Fprintf(&b, "    t_u64n c%d = ((y%d > (gen_max - x%d)) || (c%d > (gen_max - p%d))) ? 1UL : 0UL;\n", i, i, i, i-1, i)
	}
	b.WriteString("\n")
	for i := 0; i < 4; i++ {
		fmt.Fprintf(&b, "    r[%d] = (t_u32)(s%d & 0xFFFFFFFFUL);\n    r[%d] = (t_u32)(s%d >> 32);\n", 2*i, i, 2*i+1, i)
	}
	b.WriteString("    return (t_u32)c3;\n}\n\nt_u32 na_addmul8_gen(t_u32 *r, const t_u32 *a, t_u32 m)\n{\n    t_u64n acc = 0UL;\n\n")
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "    acc += ((t_u64n)a[%d] * (t_u64n)m) + (t_u64n)r[%d];\n    r[%d] = (t_u32)(acc & 0xFFFFFFFFUL);\n    acc >>= 32;\n", i, i, i)
	}
	b.WriteString("    return (t_u32)acc;\n}\n")
	return b.String()
}

// genNearAsmBignumILP32 emits the carry chain for ILP32 lanes, where no C89
// type is wider than a limb: straight-line compare carries for add8, and
// 16-bit partial products for addmul8.
func genNearAsmBignumILP32() string {
	var b strings.Builder
	b.WriteString(nearAsmGenHeader)
	b.WriteString(`/* (d) Carry-chain bignum kernels for ILP32 lanes (CP 8.21f): straight-line,
 * each carry the wrap-free compare, each 32x32 product from 16-bit halves.
 * No operation wraps. */
#include "na.h"

static const t_u32 gen_max = 0xFFFFFFFFU;

static t_u32 gen_add(t_u32 a, t_u32 b)
{
    t_u32 sum = a;

    if (b > (gen_max - a)) {
        sum -= (gen_max - b) + 1U;
    } else {
        sum += b;
    }
    return sum;
}

t_u32 na_add8_gen(t_u32 *r, const t_u32 *a, const t_u32 *b)
{
    t_u32 p;
    t_u32 c = 0U;
    t_u32 n;

`)
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "    p = gen_add(a[%d], b[%d]);\n", i, i)
		fmt.Fprintf(&b, "    n = ((b[%d] > (gen_max - a[%d])) || (c > (gen_max - p))) ? 1U : 0U;\n", i, i)
		fmt.Fprintf(&b, "    r[%d] = gen_add(p, c);\n    c = n;\n", i)
	}
	b.WriteString(`    return c;
}

t_u32 na_addmul8_gen(t_u32 *r, const t_u32 *a, t_u32 m)
{
    t_u32 ml = m & 0xFFFFU;
    t_u32 mh = m >> 16;
    t_u32 carry = 0U;
    t_u32 xl;
    t_u32 xh;
    t_u32 ll;
    t_u32 lh;
    t_u32 hl;
    t_u32 mid;
    t_u32 lo;
    t_u32 hi;
    t_u32 s;
    t_u32 c;

`)
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "    xl = a[%d] & 0xFFFFU;\n    xh = a[%d] >> 16;\n", i, i)
		b.WriteString("    ll = xl * ml;\n    lh = xl * mh;\n    hl = xh * ml;\n")
		b.WriteString("    mid = (ll >> 16) + (lh & 0xFFFFU) + (hl & 0xFFFFU);\n")
		b.WriteString("    lo = (ll & 0xFFFFU) | ((mid & 0xFFFFU) << 16);\n")
		b.WriteString("    hi = (xh * mh) + (lh >> 16) + (hl >> 16) + (mid >> 16);\n")
		fmt.Fprintf(&b, "    s = gen_add(lo, r[%d]);\n", i)
		fmt.Fprintf(&b, "    c = (r[%d] > (gen_max - lo)) ? 1U : 0U;\n", i)
		fmt.Fprintf(&b, "    r[%d] = gen_add(s, carry);\n", i)
		b.WriteString("    carry = hi + c + ((carry > (gen_max - s)) ? 1U : 0U);\n")
	}
	b.WriteString("    return carry;\n}\n")
	return b.String()
}
