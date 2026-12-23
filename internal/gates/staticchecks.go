package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

const staticCheckRule = "T-L1-STATIC-CHECK"

func staticCheckLanesWith(m *contract.Manifest, sdk bool) []lanes.Lane {
	compliance := m.EffectiveCompliance()
	crossLanes := asmCheckLanes(m)
	var selected []lanes.Lane
	for _, lane := range lanes.All() {
		if lane.Name == lanes.LaneAnalysis || lane.Kernel != nil ||
			(len(m.Targets) > 0 && !slices.Contains(m.Targets, lane.Name)) {
			// A real-kernel lane (CP 7.13d) compiles with the compiler and
			// data model of its family's user-mode lane, which is probed.
			continue
		}
		switch lane.Name {
		case lanes.LaneI386, lanes.LaneDOS16, lanes.LaneDOS32, lanes.LaneLeon3Bare, lanes.LaneSPARCUser, lanes.LaneSPARC64User:
			if !slices.Contains(crossLanes, lane.Name) {
				continue
			}
		case lanes.LaneX8664Musl:
			if Classify("L4-musl", compliance).Mode == ModeSkip {
				continue
			}
		case lanes.LaneWinLLP64MinGW, lanes.LaneWinLLP64ClangCL:
			if Classify("L4-win-llp64", compliance).Mode == ModeSkip ||
				(lane.Name == lanes.LaneWinLLP64ClangCL && !sdk) {
				continue
			}
		}
		selected = append(selected, lane)
	}
	return selected
}

// staticCheckProbe returns the translation unit and the manifest index for
// each declaration. The include is the only line before the declarations.
func staticCheckProbe(sliceDir string, m *contract.Manifest, lane lanes.Lane) (string, []int) {
	std, _ := contract.StdFlag(m)
	var indices []int
	var probe strings.Builder
	fmt.Fprintf(&probe, "#include %q\n", filepath.ToSlash(filepath.Join(sliceDir, m.Header)))
	for i, check := range m.StaticChecks {
		if !lane.Matches(check.When) {
			continue
		}
		indices = append(indices, i)
		if std == "-std=c23" || contract.IsCxxTier(m.EffectiveCompliance()) {
			fmt.Fprintf(&probe, "static_assert((%s), \"static_checks[%d]\");\n", check.Expr, i)
		} else {
			fmt.Fprintf(&probe, "typedef char t_sc_probe_%d[(%s) ? 1 : -1];\n", i, check.Expr)
		}
	}
	// Watcom requires an external definition even when checking syntax only.
	if lane.Name == lanes.LaneDOS16 || lane.Name == lanes.LaneDOS32 {
		probe.WriteString("int t_sc_probe_anchor = 0;\n")
	}
	return probe.String(), indices
}

func staticCheckCommand(sliceDir, src string, lane lanes.Lane, m *contract.Manifest) (string, []string) {
	inc := cIncludeRuntimeArgsForLane(sliceDir, m, lane.Name)
	for _, dir := range m.IncludeDirs {
		inc = append(inc, "-I"+filepath.Join(sliceDir, dir))
	}
	for _, def := range m.Defines {
		inc = append(inc, "-D"+def)
	}
	return laneSyntaxCommand(src, lane, m, inc)
}

// laneSyntaxCommand is the lane's compiler reading src without writing code.
func laneSyntaxCommand(src string, lane lanes.Lane, m *contract.Manifest, inc []string) (string, []string) {
	switch lane.Name {
	case lanes.LaneDOS16, lanes.LaneDOS32:
		args := []string{"-za", "-wx", "-we", "-zq", "-bt=dos", "-zs", "-i=/opt/watcom/h"}
		if lane.Name == lanes.LaneDOS16 {
			args = append(args, "-ml")
		}
		for _, arg := range inc {
			if dir, ok := strings.CutPrefix(arg, "-I"); ok {
				args = append(args, "-i="+dir)
			}
			if def, ok := strings.CutPrefix(arg, "-D"); ok {
				args = append(args, "-d"+def)
			}
		}
		return lane.Toolchain, append(args, src)
	case lanes.LaneWinLLP64ClangCL:
		args := append([]string{"-m64", "/WX", "/nologo", "/Zs", "-D_CRT_SECURE_NO_WARNINGS"}, clangClStdArgs(m)...)
		std, _ := contract.StdFlag(m)
		if contract.IsCxxTier(m.EffectiveCompliance()) {
			args = append(args, "/clang:"+std)
		}
		sdk := msvcSDKDir()
		for _, dir := range []string{"crt/include", "sdk/include/ucrt", "sdk/include/um", "sdk/include/shared"} {
			args = append(args, "/imsvc", filepath.Join(sdk, dir))
		}
		return lane.Toolchain, append(append(args, inc...), "--", src)
	}

	args := append(cStdArgs(m), "-Werror", "-Wvla", "-fsyntax-only")
	switch lane.Name {
	case lanes.LaneI386:
		args = append(append(args, "-m32"), i386FloatArgs...)
	case lanes.LaneLeon3Bare, lanes.LaneSPARCUser:
		args = append(args, "-m32", "-mcpu=v8")
	case lanes.LaneSPARC64User:
		args = append(args, "-m64")
	}
	if m.Env == "freestanding" || m.Env == "kernel" {
		args = append(args, "-ffreestanding")
	}
	if isKernelProfile(m) {
		args = append(args, "-fno-builtin", "-mgeneral-regs-only")
	}
	cc := lane.Toolchain
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		switch lane.Name {
		case lanes.LaneX8664GCC:
			cc = "g++"
		case lanes.LaneX8664Clang:
			cc = "clang++-20"
		case lanes.LaneWinLLP64MinGW:
			cc = "x86_64-w64-mingw32-g++"
		}
	}
	return cc, append(append(args, inc...), src)
}

var staticCheckErrorLine = regexp.MustCompile(`probe\.(?:c|cpp)[:(]([0-9]+)`)

func staticCheckFailure(res cmdResult, indices []int) (int, string) {
	output := strings.TrimSpace(res.Stderr + "\n" + res.Stdout)
	line, _, _ := strings.Cut(output, "\n")
	for _, candidate := range strings.Split(output, "\n") {
		lower := strings.ToLower(candidate)
		if strings.Contains(lower, "error:") || strings.Contains(lower, "error!") ||
			strings.Contains(lower, "error c") {
			line = strings.TrimSpace(candidate)
			break
		}
	}
	index := -1
	if match := staticCheckErrorLine.FindStringSubmatch(line); match != nil {
		n, _ := strconv.Atoi(match[1])
		if n >= 2 && n-2 < len(indices) {
			index = indices[n-2]
		}
	}
	if line == "" {
		line = fmt.Sprint(res.Err)
	}
	return index, line
}

func staticCheckDiagnostic(m *contract.Manifest, lane, compiler string, index int, detail string) diag.Diagnostic {
	laneLabel := lane
	if record, ok := lanes.Get(lane); ok {
		// The diagnostic fingerprint normalizes digits in lane names.
		laneLabel += " (" + record.DataModel + ", " + record.Toolchain + ")"
	}
	message := fmt.Sprintf("static_checks probe on lane %s: %s", laneLabel, detail)
	if index >= 0 {
		check := m.StaticChecks[index]
		message = fmt.Sprintf("static_checks[%d] %q (%s) on lane %s: %s", index, check.Expr, check.Why, laneLabel, detail)
	}
	return diag.Diagnostic{
		Gate: "L1-tartarus-lint", RuleID: staticCheckRule, Severity: "error",
		File: "tartarus.json", Tool: compiler,
		Message: message,
		Hint:    "Fix the layout or the type, or correct the manifest entry.",
	}
}

// runStaticChecks compiles the manifest's static_checks on every lane the slice
// has and enters each lane whose compiler accepted them without a word.
func runStaticChecks(ctx context.Context, a *account, m *contract.Manifest) ([]diag.Diagnostic, time.Duration) {
	if len(m.StaticChecks) == 0 {
		return nil, 0
	}
	start := time.Now()
	absoluteDir, err := filepath.Abs(a.sliceDir)
	if err != nil {
		return []diag.Diagnostic{staticCheckDiagnostic(m, "selection", "tartarus", -1, err.Error())}, time.Since(start)
	}
	var findings []diag.Diagnostic
	for _, lane := range staticCheckLanes(m) {
		probe, indices := staticCheckProbe(absoluteDir, m, lane)
		if len(indices) == 0 {
			continue
		}
		if finding := compileStaticCheckProbe(ctx, absoluteDir, m, lane, probe, indices); finding != nil {
			findings = append(findings, *finding)
		} else {
			a.saw("static_checks:" + lane.Name)
		}
	}
	return findings, time.Since(start)
}

func compileStaticCheckProbe(ctx context.Context, sliceDir string, m *contract.Manifest, lane lanes.Lane, probe string, indices []int) *diag.Diagnostic {
	dir, err := os.MkdirTemp("", "tartarus-static-check-*")
	if err != nil {
		finding := staticCheckDiagnostic(m, lane.Name, "tartarus", -1, err.Error())
		return &finding
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "probe.c")
	if contract.IsCxxTier(m.EffectiveCompliance()) {
		src += "pp"
	}
	if err := os.WriteFile(src, []byte(probe), 0600); err != nil {
		finding := staticCheckDiagnostic(m, lane.Name, "tartarus", -1, err.Error())
		return &finding
	}
	cc, args := staticCheckCommand(sliceDir, filepath.Base(src), lane, m)
	res := runCmd(ctx, CompileTimeout, nil, dir, cc, args...)
	said := strings.TrimSpace(res.Stdout + res.Stderr)
	if res.ExitCode == 0 && !res.broken() && said == "" {
		return nil
	}
	index, detail := staticCheckFailure(res, indices)
	switch {
	case res.broken():
		detail = cc + " " + res.how()
	case res.ExitCode == 0:
		detail = cc + " ended without an error but said: " + firstLine(said)
	}
	finding := staticCheckDiagnostic(m, lane.Name, cc, index, detail)
	return &finding
}
