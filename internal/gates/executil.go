package gates

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

const (
	DefaultIncludeDir     = "/opt/tartarus/include"
	DefaultArchDir        = "/opt/tartarus/arch"
	DefaultTidyConfig     = "/opt/tartarus/clang-tidy.yaml"
	DefaultDOSImage       = "/opt/tartarus/dos/freedos-boot.img"
	DefaultSPARC32Sysroot = "/opt/tartarus/sparc32-sysroot"
	DefaultMSVCSDKDir     = "/opt/tartarus/msvc-sdk"
	DefaultCoreBin        = "/usr/local/bin/tartarus-core"
	CompileTimeout        = 30 * time.Second
	TestRunTimeout        = 10 * time.Second
	ArchTimeout           = 15 * time.Second
	// FormalTimeout lives in a var below: it honours TARTARUS_FORMAL_TIMEOUT.
)

// FormalTimeout bounds one CBMC run (30s, raised by TARTARUS_FORMAL_TIMEOUT).
var FormalTimeout = envcfg.FormalTimeout()

type cmdResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
	TimedOut bool
	Err      error
	Duration time.Duration
	// CP 3.6 (D18): a process killed by a signal keeps ExitCode -1 (Go's
	// convention); Signaled, Signal and SignalName carry the decoded signal.
	Signaled   bool
	Signal     int
	SignalName string
}

func includeDir() string {
	if v := os.Getenv("TARTARUS_INCLUDE_DIR"); v != "" {
		return v
	}
	return DefaultIncludeDir
}

func archDir() string {
	if v := os.Getenv("TARTARUS_ARCH_DIR"); v != "" {
		return v
	}
	return DefaultArchDir
}

func msvcSDKDir() string {
	if v := os.Getenv("TARTARUS_MSVC_SDK_DIR"); v != "" {
		return v
	}
	return DefaultMSVCSDKDir
}

func tidyConfigPath() string {
	if v := os.Getenv("TARTARUS_TIDY_CONFIG"); v != "" {
		return v
	}
	return DefaultTidyConfig
}

func coreBinPath() string {
	if v := os.Getenv("TARTARUS_CORE_BIN"); v != "" {
		return v
	}
	return DefaultCoreBin
}

func hasCoreBin() bool {
	info, err := os.Stat(coreBinPath())
	return err == nil && !info.IsDir()
}

func runCmd(ctx context.Context, timeout time.Duration, env []string, dir, bin string, args ...string) cmdResult {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	cmd := exec.CommandContext(cctx, bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	err := cmd.Run()
	res := cmdResult{
		Stdout:   outBuf.String(),
		Stderr:   errBuf.String(),
		Duration: time.Since(start),
		Err:      err,
	}
	if errors.Is(cctx.Err(), context.DeadlineExceeded) {
		res.TimedOut = true
		res.ExitCode = -1
		return res
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.ExitCode = ee.ExitCode()
			// A run cancelled from outside is killed by exec.CommandContext;
			// that SIGKILL is not the program's own fault, so it is not decoded.
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() && cctx.Err() == nil {
				res.Signaled = true
				res.Signal = int(ws.Signal())
				res.SignalName = ws.Signal().String()
			}
		} else {
			res.ExitCode = -1
		}
	}
	return res
}

func clangResourceDir(ctx context.Context) string {
	res := runCmd(ctx, 5*time.Second, nil, "", "clang-20", "-print-resource-dir")
	if res.ExitCode == 0 {
		return strings.TrimSpace(res.Stdout)
	}
	return ""
}

func depIncludeArgs(m *contract.Manifest) []string {
	if m == nil || len(m.ResolvedDeps) == 0 {
		return nil
	}
	args := make([]string, 0, len(m.ResolvedDeps))
	for _, d := range m.ResolvedDeps {
		args = append(args, "-I"+d.Dir)
	}
	return args
}

func depSourcePaths(m *contract.Manifest) []string {
	if m == nil || len(m.ResolvedDeps) == 0 {
		return nil
	}
	var out []string
	for _, d := range m.ResolvedDeps {
		if d.Manifest == nil {
			continue
		}
		for _, s := range d.Manifest.Sources {
			if contract.IsAsmSource(s) {
				continue // assembled per lane by sliceAsmPaths (CP 3.4)
			}
			out = append(out, filepath.Join(d.Dir, filepath.Clean(s)))
		}
	}
	return out
}

func rtMathSourcePath(m *contract.Manifest) []string {
	if m != nil && m.Name == "t_rtmath" {
		return nil
	}
	p := filepath.Join(includeDir(), "t_rtmath.c")
	if _, err := os.Stat(p); err == nil {
		return []string{p}
	}
	return nil
}

func cIncludeRuntimeArgs(sliceDir string, m *contract.Manifest) []string {
	args := []string{
		"-I" + includeDir(),
		"-I" + sliceDir,
	}
	args = append(args, depIncludeArgs(m)...)
	if m.Concurrency == "concurrent" && m.Env == "hosted" {
		args = append(args, "-DTARTARUS_SYNC_PTHREADS", "-D_POSIX_C_SOURCE=200112L", "-pthread")
	}
	return args
}

// cIncludeRuntimeArgsForLane returns cIncludeRuntimeArgs plus the LP64-only
// tartarus_u64opt.h include directory when both the lane and slice tier permit it.
func cIncludeRuntimeArgsForLane(sliceDir string, m *contract.Manifest, lane string) []string {
	args := cIncludeRuntimeArgs(sliceDir, m)
	args = append(args, u64OptIncludeArgs(lane, m.EffectiveCompliance())...)
	return args
}

// cStdArgs returns the compiler -std=... flag (plus -pedantic-errors when the
// tier requires strict ISO conformance) from contract.StdFlag.
// For C99+ dialects, also passes -DTARTARUS_NO_INLINE_RTMATH so t_rtmath.h's
// C99 static-inline definitions do not collide with t_rtmath.c (until CP 5.11).
func cStdArgs(m *contract.Manifest) []string {
	flag, pedantic := contract.StdFlag(m)
	args := []string{flag}
	if pedantic {
		args = append(args, "-pedantic-errors")
	}
	if flag != "-std=c89" {
		args = append(args, "-DTARTARUS_NO_INLINE_RTMATH")
	}
	return args
}

// stdFlagLabel returns the short "std=<dialect>" label for gate summaries.
func stdFlagLabel(m *contract.Manifest) string {
	flag, _ := contract.StdFlag(m)
	return strings.TrimPrefix(flag, "-")
}

// cppcheckStdFlag maps the slice's compliance standard to Cppcheck's --std= flag.
func cppcheckStdFlag(m *contract.Manifest) string {
	flag, _ := contract.StdFlag(m)
	switch flag {
	case "-std=c99", "-std=gnu99":
		return "--std=c99"
	case "-std=c11", "-std=gnu11":
		return "--std=c11"
	case "-std=c17", "-std=gnu17":
		return "--std=c17"
	case "-std=c23":
		return "--std=c23"
	default:
		return "--std=c89"
	}
}

// cbmcStdArgs maps the slice's compliance standard to CBMC language flags.
func cbmcStdArgs(m *contract.Manifest) []string {
	flag, _ := contract.StdFlag(m)
	switch flag {
	case "-std=c99":
		return []string{"--c99", "-DTARTARUS_NO_INLINE_RTMATH"}
	case "-std=c11", "-std=c17":
		return []string{"--c11", "-DTARTARUS_NO_INLINE_RTMATH"}
	case "-std=c23":
		return []string{"--c23", "-DTARTARUS_NO_INLINE_RTMATH"}
	case "-std=gnu99":
		return []string{"--gcc", "--c99", "-DTARTARUS_NO_INLINE_RTMATH"}
	case "-std=gnu11", "-std=gnu17":
		return []string{"--gcc", "--c11", "-DTARTARUS_NO_INLINE_RTMATH"}
	default:
		return []string{"--c89"}
	}
}

// clangClStdArgs maps the slice's compliance standard to clang-cl /std: flags.
// MSVC/clang-cl has no /std:c99 or /std:c23 switch today; C99 maps to /std:c11
// and C23 maps to /std:c17 (CP 4.4 handles C23-specific MSVC behaviour).
func clangClStdArgs(m *contract.Manifest) []string {
	flag, _ := contract.StdFlag(m)
	switch flag {
	case "-std=c99", "-std=gnu99", "-std=c11", "-std=gnu11":
		return []string{"/std:c11"}
	case "-std=c17", "-std=gnu17":
		return []string{"/std:c17"}
	case "-std=c23":
		return []string{"/clang:-std=c23"}
	default:
		return nil
	}
}

// sliceSourcePaths returns the slice's C (or quarantined C++) sources only.
// Isolated assembly (CP 3.4) never reaches the C-only gates; the build gates
// add it per lane through sliceAsmPaths.
func sliceSourcePaths(sliceDir string, m *contract.Manifest) []string {
	out := make([]string, 0, len(m.Sources))
	for _, s := range m.Sources {
		if contract.IsAsmSource(s) {
			continue
		}
		out = append(out, filepath.Join(sliceDir, filepath.Clean(s)))
	}
	return out
}

// sliceAsmPaths returns the assembly sources for one arch ("x86_64", "sparc",
// or "dos" for .asm) from the slice and its resolved dependencies.
func sliceAsmPaths(sliceDir string, m *contract.Manifest, arch string) []string {
	var out []string
	for _, s := range m.Sources {
		if contract.IsAsmSource(s) && contract.AsmArch(s) == arch {
			out = append(out, filepath.Join(sliceDir, filepath.Clean(s)))
		}
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest == nil {
			continue
		}
		for _, s := range d.Manifest.Sources {
			if contract.IsAsmSource(s) && contract.AsmArch(s) == arch {
				out = append(out, filepath.Join(d.Dir, filepath.Clean(s)))
			}
		}
	}
	return out
}

// hasAsm reports whether the slice or a dependency carries any assembly.
func hasAsm(m *contract.Manifest) bool {
	if m.HasAsmSources() {
		return true
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil && d.Manifest.HasAsmSources() {
			return true
		}
	}
	return false
}

func sliceTestPaths(sliceDir string, m *contract.Manifest) []string {
	out := make([]string, 0, len(m.Tests))
	for _, t := range m.Tests {
		out = append(out, filepath.Join(sliceDir, filepath.Clean(t)))
	}
	return out
}

func runtimeSourcePath() string {
	return filepath.Join(includeDir(), "tartarus_runtime.c")
}

// runtimeAssertSourcePath is the guest assert printer every runtime shares
// (CP 3.5, Q39).
func runtimeAssertSourcePath() string {
	return filepath.Join(includeDir(), "tartarus_rt_assert.c")
}

// runtimeAsmPath is a lane's isolated runtime assembly (CP 3.5): t_rt_write
// and t_rt_trap. lane is "linux", "leon3" or "dos"; arch names the `.S`
// variant ("x86_64", "sparc") and is ignored for the DOS `.asm`.
func runtimeAsmPath(lane, arch string) string {
	if lane == "dos" {
		return filepath.Join(archDir(), "dos", "t_rt_asm.asm")
	}
	return filepath.Join(archDir(), lane, "t_rt_asm."+arch+".S")
}

// hostedRuntimeInputs are the hosted runtime's sources for one Linux arch:
// they replace runtimeSourcePath() in every build that links and runs a
// binary (CP 3.5). CBMC keeps runtimeSourcePath() alone.
func hostedRuntimeInputs(arch string) []string {
	return []string{runtimeSourcePath(), runtimeAssertSourcePath(), runtimeAsmPath("linux", arch)}
}

func isCppPath(p string) bool {
	return strings.HasSuffix(p, ".cpp") || strings.HasSuffix(p, ".cc") || strings.HasSuffix(p, ".cxx")
}

func sliceOracleSourcePaths(sliceDir string, m *contract.Manifest) []string {
	if m.LegacyOracle == nil {
		return nil
	}
	out := make([]string, 0, len(m.LegacyOracle.Sources))
	for _, s := range m.LegacyOracle.Sources {
		out = append(out, filepath.Join(sliceDir, filepath.Clean(s)))
	}
	return out
}

func sliceOracleIncludeArgs(sliceDir string, m *contract.Manifest) []string {
	var args []string
	if m.LegacyOracle == nil {
		return nil
	}
	for _, idir := range m.LegacyOracle.IncludeDirs {
		args = append(args, "-I"+filepath.Join(sliceDir, filepath.Clean(idir)))
	}
	args = append(args, m.LegacyOracle.CFlags...)
	return args
}

// compileAndLinkDialect compiles mixed C/C++ sources + strict C89 runtime/tests under compilerFamily ("gcc" or "clang")
// and standard dialect ("c89", "c99", "c11", "gnu11", "c++17"), linking objects cleanly.
func compileAndLinkDialect(
	ctx context.Context,
	workDir, objDir, outBin, compilerFamily, dialect string,
	commonFlags, incArgs, sources, c89Tests, extraC89 []string,
) (cmdResult, string) {
	cBin := "gcc"
	cppBin := "g++"
	if strings.HasPrefix(compilerFamily, "clang") {
		cBin = "clang-20"
		cppBin = "clang++-20"
	}

	var cForeign, cppForeign []string
	for _, s := range sources {
		if isCppPath(s) {
			cppForeign = append(cppForeign, s)
		} else {
			cForeign = append(cForeign, s)
		}
	}

	// Fast single-command path when all files are C.
	if len(cppForeign) == 0 && dialect != "c++17" {
		args := []string{"-std=" + dialect}
		if dialect != "c89" && dialect != "" {
			args = append(args, "-DTARTARUS_NO_INLINE_RTMATH")
		}
		args = append(args, commonFlags...)
		args = append(args, incArgs...)
		args = append(args, cForeign...)
		args = append(args, c89Tests...)
		args = append(args, extraC89...)
		args = append(args, hostedRuntimeInputs("x86_64")...)
		args = append(args, "-o", outBin)
		return runCmd(ctx, CompileTimeout, nil, workDir, cBin, args...), cBin
	}

	// Mixed C89 tests/runtime + C++ implementation: compile .c as strict C89, .cpp as C++, link with C++ driver.
	_ = os.MkdirAll(objDir, 0755)
	var objs []string
	var totalDur time.Duration

	cRuntimeAndTests := make([]string, 0, len(c89Tests)+len(extraC89)+3)
	cRuntimeAndTests = append(cRuntimeAndTests, c89Tests...)
	cRuntimeAndTests = append(cRuntimeAndTests, extraC89...)
	cRuntimeAndTests = append(cRuntimeAndTests, hostedRuntimeInputs("x86_64")...)
	for i, cf := range cRuntimeAndTests {
		obj := filepath.Join(objDir, fmt.Sprintf("c89_%d.o", i))
		cArgs := cStdArgs(nil)
		cArgs = append(cArgs, commonFlags...)
		cArgs = append(cArgs, incArgs...)
		cArgs = append(cArgs, "-c", cf, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, workDir, cBin, cArgs...)
		totalDur += res.Duration
		if res.ExitCode != 0 {
			res.Duration = totalDur
			return res, cBin
		}
		objs = append(objs, obj)
	}

	for i, cf := range cForeign {
		cStd := dialect
		if cStd == "c++17" {
			cStd = "gnu11"
		}
		obj := filepath.Join(objDir, fmt.Sprintf("cf_%d.o", i))
		cArgs := []string{"-std=" + cStd}
		cArgs = append(cArgs, commonFlags...)
		cArgs = append(cArgs, incArgs...)
		cArgs = append(cArgs, "-c", cf, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, workDir, cBin, cArgs...)
		totalDur += res.Duration
		if res.ExitCode != 0 {
			res.Duration = totalDur
			return res, cBin
		}
		objs = append(objs, obj)
	}

	cppStd := dialect
	if !strings.HasPrefix(cppStd, "c++") && !strings.HasPrefix(cppStd, "gnu++") {
		cppStd = "c++17"
	}
	for i, pf := range cppForeign {
		obj := filepath.Join(objDir, fmt.Sprintf("cpp_%d.o", i))
		pArgs := []string{"-std=" + cppStd}
		pArgs = append(pArgs, commonFlags...)
		pArgs = append(pArgs, incArgs...)
		pArgs = append(pArgs, "-c", pf, "-o", obj)
		res := runCmd(ctx, CompileTimeout, nil, workDir, cppBin, pArgs...)
		totalDur += res.Duration
		if res.ExitCode != 0 {
			res.Duration = totalDur
			return res, cppBin
		}
		objs = append(objs, obj)
	}

	linkArgs := append([]string{}, commonFlags...)
	linkArgs = append(linkArgs, objs...)
	for _, fl := range incArgs {
		if fl == "-pthread" || strings.HasPrefix(fl, "-l") {
			linkArgs = append(linkArgs, fl)
		}
	}
	linkArgs = append(linkArgs, "-o", outBin)
	linkRes := runCmd(ctx, CompileTimeout, nil, workDir, cppBin, linkArgs...)
	linkRes.Duration += totalDur
	return linkRes, cppBin
}
