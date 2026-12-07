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
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

const benchHarnessFile = "tartarus_bench.c"

type BenchResult struct {
	Name          string  `json:"name"`
	Program       string  `json:"program"`
	Median        uint32  `json:"median"`
	P95           uint32  `json:"p95"`
	Bytes         uint32  `json:"bytes"`
	CyclesPerByte float64 `json:"cycles_per_byte"`
	MBPerSecond   float64 `json:"mb_per_second"`
}

type BenchReport struct {
	Status      string            `json:"status"`
	Lane        string            `json:"lane,omitempty"`
	CPU         string            `json:"cpu,omitempty"`
	TickHz      float64           `json:"tick_hz,omitempty"`
	Benches     []BenchResult     `json:"benches,omitempty"`
	Gates       []diag.GateResult `json:"gates,omitempty"`
	Diagnostics []diag.Diagnostic `json:"diagnostics,omitempty"`
	Error       string            `json:"error,omitempty"`
}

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
func RunBench(ctx context.Context, slice string, m *contract.Manifest) (BenchReport, error) {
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
	if hasAsm(m) && len(sliceAsmPaths(slice, m, "x86_64")) == 0 {
		return BenchReport{}, fmt.Errorf("bench requires native x86_64 assembly variants")
	}
	if err := contract.VerifyLock(slice, m); err != nil {
		return BenchReport{}, err
	}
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

	common := append(cStdArgs(m), "-O2", "-Wall", "-Wextra", "-Werror")
	common = append(common, cIncludeRuntimeArgsForLane(slice, m, lanes.LaneX8664GCC)...)
	common = append(common, sliceSourcePaths(slice, m)...)
	common = append(common, depSourcePaths(m)...)
	common = append(common, sliceAsmPaths(slice, m, "x86_64")...)
	common = append(common, rtMathSourcePath(m)...)
	common = append(common, hostedRuntimeInputs("x86_64")...)
	common = append(common, filepath.Join(includeDir(), benchHarnessFile))

	report := BenchReport{Status: diag.StatusPass, Lane: lanes.LaneX8664GCC, CPU: cpu, TickHz: hz}
	for i, file := range m.Benches {
		bin := filepath.Join(tmp, fmt.Sprintf("bench-%d", i))
		args := append(append([]string{}, common...), filepath.Join(slice, file), "-o", bin)
		build := runCmd(ctx, CompileTimeout, nil, slice, "gcc", args...)
		if build.ExitCode != 0 {
			return BenchReport{}, fmt.Errorf("compile bench %s: %v: %s", file, build.Err, build.Stderr)
		}
		run := runCmd(ctx, ArchTimeout, nil, slice, "taskset", "-c", cpu, bin)
		if run.ExitCode != 0 {
			return BenchReport{}, fmt.Errorf("run bench %s: %v: %s%s", file, run.Err, run.Stderr, run.Stdout)
		}
		results, err := parseBenchOutput(file, run.Stdout, hz)
		if err != nil {
			return BenchReport{}, err
		}
		report.Benches = append(report.Benches, results...)
	}
	return report, nil
}

// Use the highest allowed CPU to avoid choosing the boot CPU when possible.
// Docker's CPU quota bounds utilization without pinning a process.
func benchCPU() (string, error) {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if list, ok := strings.CutPrefix(line, "Cpus_allowed_list:"); ok {
			cpu := strings.FieldsFunc(strings.TrimSpace(list), func(c rune) bool { return c == ',' || c == '-' })
			if len(cpu) > 0 {
				last := cpu[len(cpu)-1]
				if _, err := strconv.ParseUint(last, 10, 31); err == nil {
					return last, nil
				}
			}
			break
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
// outside the benchmark. The C workload uses only counter ticks for timing.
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
	build := runCmd(ctx, CompileTimeout, nil, tmp, "gcc", "-std=c89", "-O2", "-I"+includeDir(),
		src, cycleSourcePath(lanes.LaneX8664GCC), "-o", bin)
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
