package gates

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

const benchHarnessFile = "tartarus_bench.c"

type BenchResult struct {
	Name          string       `json:"name"`
	Program       string       `json:"program"`
	Median        uint32       `json:"median"`
	P95           uint32       `json:"p95"`
	Bytes         uint32       `json:"bytes"`
	CyclesPerByte float64      `json:"cycles_per_byte"`
	MBPerSecond   float64      `json:"mb_per_second"`
	AABand        *BenchAABand `json:"aa_band,omitempty"`
}

type BenchAABand struct {
	RatioMin float64 `json:"ratio_min"`
	RatioMax float64 `json:"ratio_max"`
	Runs     int     `json:"runs"`
}

type BenchOracleResult struct {
	Mode               string  `json:"mode"`
	CandidateSpreadPct float64 `json:"candidate_spread_percent"`
	OracleSpreadPct    float64 `json:"oracle_spread_percent"`
	CandidateMedian    float64 `json:"candidate_median_mb_per_second"`
	OracleMedian       float64 `json:"oracle_median_mb_per_second"`
	Ratio              float64 `json:"ratio"`
	Minimum            float64 `json:"min_throughput_ratio"`
	Workload           string  `json:"workload"`
}

type BenchReport struct {
	TickSource  string             `json:"tick_source,omitempty"`
	BenchOracle *BenchOracleResult `json:"bench_oracle,omitempty"`
	Status      string             `json:"status"`
	Lane        string             `json:"lane,omitempty"`
	CPU         string             `json:"cpu,omitempty"`
	TickHz      float64            `json:"tick_hz,omitempty"`
	Benches     []BenchResult      `json:"benches,omitempty"`
	Gates       []diag.GateResult  `json:"gates,omitempty"`
	Diagnostics []diag.Diagnostic  `json:"diagnostics,omitempty"`
	Error       string             `json:"error,omitempty"`
}

// benchDriverStd is the standard of Tartarus's own bench driver and probe,
// Tier 0 code whatever tier the measured slice declares.
var benchDriverStd, _ = contract.StdFlag(nil)

func LintBenchHarness(ctx context.Context) BenchReport {
	fail := func(err error) BenchReport {
		return BenchReport{Status: diag.StatusFail, Error: err.Error()}
	}
	dir, err := os.MkdirTemp("", "tartarus-bench-lint-*")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)
	for _, name := range []string{"tartarus_bench.h", benchHarnessFile} {
		raw, err := os.ReadFile(filepath.Join(includeDir(), name))
		if err != nil {
			return fail(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
			return fail(err)
		}
	}
	m := &contract.Manifest{
		SchemaVersion: contract.ManifestSchemaV2,
		Name:          "t_bench", Mode: contract.ModeGreenfield, Triage: "tartarus_core",
		Env: "freestanding", Concurrency: "pure", Memory: "no_alloc",
		Header: "tartarus_bench.h", Sources: []string{benchHarnessFile},
	}
	results, findings := RunLayer1(ctx, dir, m)
	report := BenchReport{Status: diag.StatusPass, Gates: results, Diagnostics: findings}
	for _, gate := range results {
		if gate.Status == diag.StatusFail {
			report.Status = diag.StatusFail
		}
	}
	return report
}

// RunBench builds each locked benchmark independently. Slice tests and
// regular verification never run these timed programs.
func RunBench(ctx context.Context, slice string, m *contract.Manifest, aa bool) (BenchReport, error) {
	start := time.Now()
	if len(m.Benches) == 0 {
		return BenchReport{}, fmt.Errorf("slice %q declares no benches", m.Name)
	}
	if m.Env == "kernel" || contract.IsCxxTier(m.EffectiveCompliance()) || m.Triage == "foreign_quarantine" {
		return BenchReport{}, fmt.Errorf("bench requires a native C slice")
	}
	gccSelected := len(m.Targets) == 0
	for _, target := range m.Targets {
		if target == lanes.LaneX8664GCC {
			gccSelected = true
		}
	}
	if !gccSelected {
		return BenchReport{}, fmt.Errorf("bench requires the %s target", lanes.LaneX8664GCC)
	}
	if hasAsm(m) && len(laneAsmPaths(slice, m, lanes.LaneX8664GCC)) == 0 {
		return BenchReport{}, fmt.Errorf("bench requires native x86_64 assembly variants")
	}
	if err := contract.VerifyMountedLock(slice, m); err != nil {
		return BenchReport{}, err
	}
	slice, m, cleanup, err := stageAssertions(ctx, slice, m)
	if err != nil {
		return BenchReport{}, err
	}
	defer cleanup()
	cpu, err := benchCPU()
	if err != nil {
		return BenchReport{}, err
	}
	tmp, err := os.MkdirTemp("", "tartarus-bench-*")
	if err != nil {
		return BenchReport{}, err
	}
	defer os.RemoveAll(tmp)
	hz, err := calibrateBenchTicks(ctx, tmp, cpu)
	if err != nil {
		return BenchReport{}, err
	}

	common := append(cStdArgs(m), fpContractOff, "-O2", "-Wall", "-Wextra", "-Werror")
	common = append(common, cIncludeRuntimeArgsForLane(slice, m, lanes.LaneX8664GCC)...)
	common = append(common, depSourcePaths(m, lanes.LaneX8664GCC)...)
	common = append(common, rtMathSourcePath(m)...)
	common = append(common, hostedRuntimeInputs(m, "x86_64")...)
	common = append(common, f64RuntimeFor(sliceSourcePaths(slice, m, lanes.LaneX8664GCC), depSourcePaths(m, lanes.LaneX8664GCC))...)
	common = append(common, filepath.Join(includeDir(), benchHarnessFile))
	candidate := append(slices.Clone(common), sliceSourcePaths(slice, m, lanes.LaneX8664GCC)...)
	candidate = append(candidate, withoutPath(laneAsmPaths(slice, m, lanes.LaneX8664GCC), runtimeAsmPath("linux", "x86_64"))...)
	var samples [2][3]float64
	compared := false
	report := BenchReport{Status: diag.StatusPass, Lane: lanes.LaneX8664GCC, CPU: cpu, TickHz: hz, TickSource: "x86_tsc"}
	for i, file := range m.Benches {
		bin := filepath.Join(tmp, fmt.Sprintf("bench-%d", i))
		adapter := filepath.Join(slice, file)
		if err := compileBench(ctx, slice, bin, candidate, adapter); err != nil {
			return BenchReport{}, err
		}
		results, err := executeBench(ctx, slice, file, hz, cpu, []string{bin})
		if err != nil {
			return BenchReport{}, err
		}
		if aa {
			if err := measureBenchAA(ctx, slice, file, hz, cpu, bin, results); err != nil {
				return BenchReport{}, err
			}
		}
		report.Benches = append(report.Benches, results...)
		if m.BenchOracle == nil {
			continue
		}
		selected, ok := benchWorkload(results, m.BenchOracle.Workload)
		if !ok {
			continue
		}
		if compared {
			return BenchReport{}, fmt.Errorf("bench oracle workload %q appears in multiple benchmarks", selected.Name)
		}
		compared = true
		samples, err = compareBench(ctx, slice, file, tmp, cpu, hz, common, candidate, bin, selected, m.BenchOracle)
		if err != nil {
			return BenchReport{}, err
		}
	}
	if o := m.BenchOracle; o != nil {
		if !compared {
			return BenchReport{}, fmt.Errorf("bench oracle workload %q was not emitted", o.Workload)
		}
		mode := "same_process"
		if len(o.Command) > 0 {
			mode = "separate_processes"
		}
		result := benchRatio(samples, o.Workload, mode, o.Minimum())
		report.BenchOracle = &result
		workload := "workload " + o.Workload + " against its reference"
		var measured []string
		if !slices.ContainsFunc(slices.Concat(samples[0][:], samples[1][:]), func(v float64) bool { return !(v > 0) || math.IsInf(v, 1) }) {
			measured = []string{workload}
		}
		gate := diag.GateResult{Name: "L4-bench", DurationMs: time.Since(start).Milliseconds(),
			Summary: fmt.Sprintf("%s: candidate median %.3f MB/s, oracle median %.3f MB/s, ratio %.4fx (minimum %.4fx)",
				result.Workload, result.CandidateMedian, result.OracleMedian, result.Ratio, result.Minimum)}
		if result.Ratio < result.Minimum {
			gate.Status = diag.StatusFail
			report.Status = diag.StatusFail
			report.Diagnostics = []diag.Diagnostic{{Gate: gate.Name, Tool: "tartarus", RuleID: "T-L4-BENCH-REGRESSION",
				Severity: "error", File: "tartarus.json", Message: gate.Summary}}
			diag.FingerprintAll(report.Diagnostics)
			diag.FillFaultClasses(report.Diagnostics)
		}
		gate, unmeasured := Shown(gate, []string{workload}, measured, "")
		if len(unmeasured) > 0 {
			report.Status = diag.StatusFail
			report.Diagnostics = append(report.Diagnostics, unmeasured...)
		}
		report.Gates = append(report.Gates, gate)
	}
	return report, nil
}

func measureBenchAA(ctx context.Context, slice, file string, hz float64, cpu, bin string, results []BenchResult) error {
	const runs = 20
	for i := range results {
		results[i].AABand = &BenchAABand{RatioMin: math.Inf(1), Runs: runs}
	}
	for round := 0; round < runs; round++ {
		first, err := executeBench(ctx, slice, file, hz, cpu, []string{bin})
		if err != nil {
			return err
		}
		second, err := executeBench(ctx, slice, file, hz, cpu, []string{bin})
		if err != nil {
			return err
		}
		for i := range results {
			base, okBase := benchWorkload(first, results[i].Name)
			repeat, okRepeat := benchWorkload(second, results[i].Name)
			if !okBase || !okRepeat || base.Bytes != results[i].Bytes || repeat.Bytes != base.Bytes {
				return fmt.Errorf("benchmark A/A workload %q changed names or byte counts", results[i].Name)
			}
			ratio := float64(base.Median) / float64(repeat.Median)
			band := results[i].AABand
			band.RatioMin = min(band.RatioMin, ratio)
			band.RatioMax = max(band.RatioMax, ratio)
		}
	}
	return nil
}

func compileBench(ctx context.Context, slice, bin string, inputs []string, adapter string) error {
	args := append(slices.Clone(inputs), adapter, "-o", bin)
	build := runCmd(ctx, CompileTimeout, nil, slice, "gcc", args...)
	if build.ExitCode != 0 {
		return fmt.Errorf("compile bench %s: %v: %s", adapter, build.Err, build.Stderr)
	}
	return nil
}

// Before each timed program the bench CPU runs a busy loop in bursts of
// benchWakeSeconds (CP 8.24) until benchWakeSteady bursts in a row end with its
// clock up (CP 8.33a, Andrew 2026-12-19). benchWakeExtra is how many bursts
// beyond the first benchWakeSteady one process may spend waiting: 20 s in all,
// so a CPU that never gets there cannot use up a sandbox's time.
const (
	benchWakeSeconds = "0.5"
	benchWakeSteady  = 2
)

var benchWakeExtra atomic.Int64

func init() { benchWakeExtra.Store(40) }

// cpufreqDir is where Linux reports each CPU's clock.
var cpufreqDir = "/sys/devices/system/cpu"

// benchClockUp says whether a CPU runs at 80% or more of the highest clock its
// power profile allows. A host that does not report its clock counts as up:
// there is nothing to wait for.
func benchClockUp(cpu string) bool {
	var khz [2]int
	for i, name := range []string{"scaling_cur_freq", "scaling_max_freq"} {
		raw, err := os.ReadFile(filepath.Join(cpufreqDir, "cpu"+cpu, "cpufreq", name))
		if err != nil {
			return true
		}
		if khz[i], err = strconv.Atoi(strings.TrimSpace(string(raw))); err != nil || khz[i] <= 0 {
			return true
		}
	}
	return khz[0] >= khz[1]/5*4
}

// wakeBurst keeps the bench CPU busy for benchWakeSeconds and returns whether
// its clock was up at the end, read while the loop still ran: an idle CPU
// reports no current clock. timeout says 124 when the loop ran its full time.
func wakeBurst(ctx context.Context, dir, cpu string) (bool, error) {
	done, last := make(chan struct{}), make(chan bool, 1)
	go func() {
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		up := false
		for {
			select {
			case <-done:
				last <- up
				return
			case <-tick.C:
				up = benchClockUp(cpu)
			}
		}
	}()
	wake := runCmd(ctx, ArchTimeout, nil, dir, "timeout", benchWakeSeconds, "taskset", "-c", cpu, "sh", "-c", "while :; do :; done")
	close(done)
	up := <-last
	if wake.ExitCode != 124 {
		return false, fmt.Errorf("wake bench CPU %s: exit %d, want 124 (busy until timeout ended it): %v: %s", cpu, wake.ExitCode, wake.Err, wake.Stderr)
	}
	return up, nil
}

// runOnBenchCPU runs one timed program on the bench CPU once that CPU's clock
// is up. While a bench compiles, its CPU idles and drops to its lowest clock;
// on a power-saving profile it climbs back slowly, and the counter ticks at a
// fixed rate, so the climb read as slower code (identical ringbuf runs 23%
// apart). On battery the climb took 9 s, the first 6.5 s of it flat at 43%, so
// the clock itself is read instead of a fixed wait or a steady speed. If the
// clock is not up when the extra bursts are spent, the program is timed anyway
// and the A/A ceiling judges the result.
func runOnBenchCPU(ctx context.Context, dir, cpu string, command ...string) (cmdResult, error) {
	for steady, n := 0, 1; steady < benchWakeSteady; n++ {
		if n > benchWakeSteady && benchWakeExtra.Add(-1) < 0 {
			break
		}
		up, err := wakeBurst(ctx, dir, cpu)
		if err != nil {
			return cmdResult{}, err
		}
		if up {
			steady++
		} else {
			steady = 0
		}
	}
	timed := append([]string{"taskset", "-c", cpu}, command...)
	return runCmd(ctx, ArchTimeout, nil, dir, timed[0], timed[1:]...), nil
}

func executeBench(ctx context.Context, slice, program string, hz float64, cpu string, command []string) ([]BenchResult, error) {
	run, err := runOnBenchCPU(ctx, slice, cpu, command...)
	if err != nil {
		return nil, fmt.Errorf("run bench %s: %w", program, err)
	}
	if run.ExitCode != 0 {
		return nil, fmt.Errorf("run bench %s: %v: %s%s", program, run.Err, run.Stderr, run.Stdout)
	}
	return parseBenchOutput(program, run.Stdout, hz)
}

func benchWorkload(results []BenchResult, name string) (BenchResult, bool) {
	for _, result := range results {
		if result.Name == name {
			return result, true
		}
	}
	return BenchResult{}, false
}

func compareBench(ctx context.Context, slice, file, tmp, cpu string, hz float64, common, candidateInputs []string, candidate string, workload BenchResult, oracle *contract.BenchOracle) ([2][3]float64, error) {
	var samples [2][3]float64
	command := slices.Clone(oracle.Command)
	if len(command) == 0 {
		inputs := slices.Clone(common)
		for _, source := range oracle.Sources {
			inputs = append(inputs, filepath.Join(slice, source))
		}
		return compareBenchSources(ctx, slice, file, tmp, cpu, hz, [2][]string{candidateInputs, inputs}, workload)
	}
	command[0] = filepath.Join(slice, command[0])
	commands := [2][]string{{candidate}, command}
	for round := 0; round < 3; round++ {
		for offset := 0; offset < 2; offset++ {
			side := (round + offset) % 2
			results, err := executeBench(ctx, slice, file, hz, cpu, commands[side])
			if err != nil {
				return samples, err
			}
			result, ok := benchWorkload(results, workload.Name)
			if !ok || result.Bytes != workload.Bytes {
				return samples, fmt.Errorf("bench oracle workload %q must emit matching names and byte counts", workload.Name)
			}
			samples[side][round] = result.MBPerSecond
		}
	}
	return samples, nil
}

// The source form uses the same adapter in two locally scoped shared objects.
// Loading each object per round resets its static data without changing
// CPUs. CP 8.21k (layout spread): each round runs in a process of its own, so
// the three rounds sample three memory layouts and a layout regime that lasts
// a process's whole life cannot decide the ratio; each process first runs a
// warm-up pair (both sides, in the round's order) and discards it.
func compareBenchSources(ctx context.Context, slice, file, tmp, cpu string, hz float64, inputs [2][]string, workload BenchResult) ([2][3]float64, error) {
	var samples [2][3]float64
	var libraries [2]string
	signature := filepath.Join(tmp, "bench-entry.h")
	if err := os.WriteFile(signature, []byte("#ifndef __ASSEMBLER__\nint main(void);\n#endif\n"), 0600); err != nil {
		return samples, err
	}
	for side, args := range inputs {
		libraries[side] = filepath.Join(tmp, fmt.Sprintf("bench-side-%d.so", side))
		args = append(slices.Clone(args), "-shared", "-fPIC", "-Wl,-Bsymbolic,-z,defs", "-include", signature)
		if err := compileBench(ctx, slice, libraries[side], args, filepath.Join(slice, file)); err != nil {
			return samples, err
		}
	}
	const driver = `#include <dlfcn.h>
#include <stdio.h>
#include <string.h>

int main(int argc, char **argv)
{
    int round;
    int pass;
    int offset;
    if (argc != 4 || argv[3][0] < '0' || argv[3][0] > '2' || argv[3][1] != '\0') {
        return 1;
    }
    round = argv[3][0] - '0';
    for (pass = 0; pass < 2; ++pass) {
        for (offset = 0; offset < 2; ++offset) {
            int side = (round + offset) % 2;
            void *handle = dlopen(argv[side + 1], RTLD_NOW | RTLD_LOCAL);
            void *symbol;
            int (*workload)(void);
            if (handle == NULL) {
                fprintf(stderr, "%s\n", dlerror());
                return 1;
            }
            symbol = dlsym(handle, "main");
            if (symbol == NULL || sizeof(workload) != sizeof(symbol)) {
                return 1;
            }
            memcpy(&workload, &symbol, sizeof(workload));
            if (printf("%s:%d\n", pass == 0 ? "T_BENCH_WARMUP" : "T_BENCH_ROUND", side) < 0 || fflush(stdout) != 0) {
                return 1;
            }
            if (workload() != 0 || fflush(stdout) != 0 || dlclose(handle) != 0) {
                return 1;
            }
        }
    }
    return 0;
}
`
	src := filepath.Join(tmp, "bench-driver.c")
	bin := filepath.Join(tmp, "bench-driver")
	if err := os.WriteFile(src, []byte(driver), 0600); err != nil {
		return samples, err
	}
	if err := compileBench(ctx, slice, bin, []string{benchDriverStd, "-O2", "-Wall", "-Wextra", "-Werror"}, src); err != nil {
		return samples, err
	}
	for round := 0; round < 3; round++ {
		run, err := runOnBenchCPU(ctx, slice, cpu, bin, libraries[0], libraries[1], strconv.Itoa(round))
		if err != nil {
			return samples, fmt.Errorf("run benchmark pair %s round %d: %w", file, round, err)
		}
		if run.ExitCode != 0 {
			return samples, fmt.Errorf("run benchmark pair %s round %d: %v: %s", file, round, run.Err, run.Stderr)
		}
		// The warm-up pair's output comes first, in the round's side order,
		// and is discarded whole.
		parts := strings.Split(run.Stdout, "T_BENCH_ROUND:")
		warm := strings.Split(parts[0], "T_BENCH_WARMUP:")
		if len(parts) != 3 || len(warm) != 3 || !strings.HasPrefix(warm[1], fmt.Sprintf("%d\n", round%2)) ||
			!strings.HasPrefix(warm[2], fmt.Sprintf("%d\n", (round+1)%2)) {
			return samples, fmt.Errorf("bench oracle round %d expected a warm-up pair and one paired run, got %d run(s) after %d warm-up(s)",
				round, len(parts)-1, len(warm)-1)
		}
		for offset, part := range parts[1:] {
			side := (round + offset) % 2
			output, ok := strings.CutPrefix(part, fmt.Sprintf("%d\n", side))
			if !ok {
				return samples, fmt.Errorf("unexpected benchmark round order")
			}
			results, err := parseBenchOutput(file, output, hz)
			if err != nil {
				return samples, err
			}
			result, ok := benchWorkload(results, workload.Name)
			if !ok || result.Bytes != workload.Bytes {
				return samples, fmt.Errorf("bench oracle workload %q must emit matching names and byte counts", workload.Name)
			}
			samples[side][round] = result.MBPerSecond
		}
	}
	return samples, nil
}

func benchRatio(samples [2][3]float64, workload, mode string, minimum float64) BenchOracleResult {
	slices.Sort(samples[0][:])
	slices.Sort(samples[1][:])
	candidate, oracle := samples[0][1], samples[1][1]
	spread := func(s [3]float64) float64 { return 100 * (s[2] - s[0]) / s[0] }
	return BenchOracleResult{
		CandidateMedian: candidate, OracleMedian: oracle, Ratio: candidate / oracle,
		Minimum: minimum, Workload: workload, Mode: mode,
		CandidateSpreadPct: spread(samples[0]), OracleSpreadPct: spread(samples[1]),
	}
}

// benchCPU is the CPU every timed run is pinned to. CP 7.15a: the host names
// it ($TARTARUS_BENCH_CPU, default the last CPU of its island, so never one
// the desktop keeps) and passes it into the sandbox; it must be one this
// process may run on. Without it, the highest allowed CPU (not the boot CPU).
func benchCPU() (string, error) {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if list, ok := strings.CutPrefix(line, "Cpus_allowed_list:"); ok {
			allowed, ok := envcfg.ParseCPUList(list)
			if !ok || len(allowed) == 0 {
				break
			}
			// A container whose --cpuset-cpus was not honoured (a VM's
			// daemon) times on its own last CPU, as before; the bench
			// report records the CPU really used.
			if want, err := strconv.Atoi(strings.TrimSpace(os.Getenv(envcfg.BenchCPUEnv))); err == nil && slices.Contains(allowed, want) {
				return strconv.Itoa(want), nil
			}
			return strconv.Itoa(allowed[len(allowed)-1]), nil
		}
	}
	return "", fmt.Errorf("cannot determine an allowed benchmark CPU")
}

var benchLine = regexp.MustCompile(`^T_BENCH:([A-Za-z0-9._-]{1,48}) median=([0-9]+) p95=([0-9]+) cpb=([0-9]+\.[0-9]{6}) bytes=([0-9]+)$`)

func parseBenchOutput(program, output string, hz float64) ([]BenchResult, error) {
	var out []BenchResult
	names := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if !strings.HasPrefix(line, "T_BENCH:") {
			continue
		}
		match := benchLine.FindStringSubmatch(line)
		if match == nil {
			return nil, fmt.Errorf("bench %s emitted a malformed T_BENCH line: %q", program, line)
		}
		name := match[1]
		median, medErr := strconv.ParseUint(match[2], 10, 32)
		p95, p95Err := strconv.ParseUint(match[3], 10, 32)
		bytes, bytesErr := strconv.ParseUint(match[5], 10, 32)
		if medErr != nil || p95Err != nil || bytesErr != nil || median == 0 || p95 < median || bytes == 0 || names[name] {
			return nil, fmt.Errorf("bench %s emitted invalid or duplicate result %q", program, name)
		}
		names[name] = true
		cpb := float64(median) / float64(bytes)
		emitted, err := strconv.ParseFloat(match[4], 64)
		if err != nil || math.Abs(emitted-cpb) > 1.01e-6 {
			return nil, fmt.Errorf("bench %s result %q has cpb inconsistent with ticks and bytes", program, name)
		}
		out = append(out, BenchResult{
			Name: name, Program: program, Median: uint32(median), P95: uint32(p95), Bytes: uint32(bytes),
			CyclesPerByte: cpb, MBPerSecond: hz / cpb / 1e6,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("bench %s emitted no T_BENCH results", program)
	}
	return out, nil
}

// Calibration relates the assembly counter to Go's monotonic elapsed time
// outside the benchmark. TSC ticks track a reference clock, and the common
// calibration factor cancels out of the candidate/oracle ratio.
func calibrateBenchTicks(ctx context.Context, tmp, cpu string) (float64, error) {
	src := filepath.Join(tmp, "calibrate.c")
	bin := filepath.Join(tmp, "calibrate")
	const probe = `#include <stdio.h>
#include "tartarus_cycles.h"
int main(void)
{
    while (getchar() != EOF) {
        if (printf("%lu\n", (unsigned long)t_cycles_lo()) < 0 || fflush(stdout) != 0) {
            return 1;
        }
    }
    return 0;
}
`
	if err := os.WriteFile(src, []byte(probe), 0600); err != nil {
		return 0, err
	}
	buildArgs := append(append([]string{benchDriverStd, "-O2", "-I" + includeDir(), src}, cycleSourcePaths(lanes.LaneX8664GCC)...), "-o", bin)
	build := runCmd(ctx, CompileTimeout, nil, tmp, "gcc", buildArgs...)
	if build.ExitCode != 0 {
		return 0, fmt.Errorf("compile TSC calibration: %v: %s", build.Err, build.Stderr)
	}
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, "taskset", "-c", cpu, bin)
	input, err := cmd.StdinPipe()
	if err != nil {
		return 0, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	defer func() {
		_ = input.Close()
		_ = cmd.Wait()
	}()
	data := bufio.NewReader(output)
	sample := func() (uint32, time.Time, error) {
		before := time.Now()
		if _, err := input.Write([]byte{'x'}); err != nil {
			return 0, time.Time{}, err
		}
		var ticks uint32
		if _, err := fmt.Fscanln(data, &ticks); err != nil {
			return 0, time.Time{}, err
		}
		return ticks, before.Add(time.Since(before) / 2), nil
	}
	if _, _, err := sample(); err != nil {
		return 0, fmt.Errorf("start TSC calibration: %w", err)
	}
	first, start, err := sample()
	if err != nil {
		return 0, fmt.Errorf("sample TSC calibration: %w", err)
	}
	time.Sleep(100 * time.Millisecond)
	last, finish, err := sample()
	if err != nil {
		return 0, fmt.Errorf("sample TSC calibration: %w", err)
	}
	delta := last - first
	elapsed := finish.Sub(start)
	if delta == 0 || elapsed <= 0 || elapsed > 500*time.Millisecond {
		return 0, fmt.Errorf("unusable TSC calibration interval: %d ticks in %s", delta, elapsed)
	}
	return float64(delta) / elapsed.Seconds(), nil
}
