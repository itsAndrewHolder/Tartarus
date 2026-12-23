package gates

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// probeTimeout bounds one tool version probe. A hung emulator must never
// stretch a verify run, so the probe is short and its failure is silent.
const probeTimeout = 10 * time.Second

// versionCache memoises toolVersion per tool for the life of the process.
var versionCache sync.Map // tool name -> string

// probeVersion is the injectable version probe: tests stub it to count calls.
var probeVersion = toolVersion

// watcomTool says that a tool prints its version on its banner's second line.
func watcomTool(tool string) bool {
	base := filepath.Base(tool)
	return base == "wcc" || base == "wcc386"
}

// versionLine takes a tool's version from what it printed: the first line, and
// for Open Watcom the second one too, whose first line names no version (CP
// 9.13g: without it a new Open Watcom looked like the old one).
func versionLine(tool, out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	first := strings.TrimSpace(lines[0])
	if watcomTool(tool) && len(lines) > 1 {
		return first + ", " + strings.TrimSpace(lines[1])
	}
	return first
}

// toolVersion returns the version line of `<tool> --version`, cached for
// the process. It runs inside the sandbox (RunVerify executes there, see
// cmd/tartarus-runner), i.e. where the tools actually live. `wcc` (Open Watcom)
// has no --version flag, so it is invoked with no arguments and its banner is
// used. Any failure yields "" rather than failing the gate.
func toolVersion(ctx context.Context, tool string) string {
	if tool == "" {
		return ""
	}
	if v, ok := versionCache.Load(tool); ok {
		return v.(string)
	}
	if tool == lanes.ToolchainTartarus {
		return version.Tag // the runner is this build; nothing to probe
	}

	args := []string{"--version"}
	if watcomTool(tool) {
		args = nil // wcc/wcc386 print their banner and exit; no --version flag exists
	}
	res := runCmd(ctx, probeTimeout, nil, "", tool, args...)
	out := strings.TrimSpace(res.Stdout)
	if out == "" {
		out = strings.TrimSpace(res.Stderr)
	}
	line := versionLine(tool, out)
	versionCache.Store(tool, line)
	return line
}

// sdkPresent reports whether the user-supplied MSVC UCRT SDK is installed
// (setup-msvc). It is the same test layer4.go:260 uses to upgrade
// L4-win-llp64 to clang-cl, factored out so provenance agrees with what ran.
func sdkPresent() bool {
	_, err := os.Stat(filepath.Join(msvcSDKDir(), "crt", "include"))
	return err == nil
}

// stampProvenance fills GateResult.Provenance after the gates finished (D18).
// Every result gets at least one entry naming its lane and toolchain source;
// versions are probed once per tool per call and only for gates that ran.
// Entries from different lane names are never merged (user_supplied stays
// distinct from pinned_image).
// cxxDriverForTool maps C compiler tool names to their C++ driver counterparts
// so gate provenance on C++ tiers records the C++ driver and its version (CP 4.6b).
func cxxDriverForTool(tool string) string {
	switch tool {
	case "gcc":
		return "g++"
	case "clang", "clang-20":
		return "clang++-20"
	default:
		return tool
	}
}

func stampProvenance(ctx context.Context, results []diag.GateResult, sdk bool) {
	stampProvenanceFor(ctx, results, sdk, false)
}

func stampProvenanceFor(ctx context.Context, results []diag.GateResult, sdk, isCxx bool) {
	cache := make(map[string]string, 4)
	ver := func(tool string) string {
		if tool == "" {
			return ""
		}
		if v, ok := cache[tool]; ok {
			return v
		}
		v := probeVersion(ctx, tool)
		cache[tool] = v
		return v
	}

	for i := range results {
		g := &results[i]
		if len(g.Provenance) > 0 {
			continue // already stamped (RunVerifyOnly reruns RunVerify)
		}
		names := lanes.ForGate(g.Name, sdk)
		if g.Name == sizeGate && len(g.Sizes) > 0 {
			names = nil
			for _, size := range g.Sizes {
				names = append(names, size.Lane)
			}
		}
		if len(names) == 0 {
			continue
		}
		entries := make([]diag.ProvenanceEntry, 0, len(names))
		for _, name := range names {
			l, ok := lanes.Get(name)
			if !ok {
				continue
			}
			tool := lanes.ToolFor(g.Name)
			if tool == "" {
				tool = l.Toolchain
			}
			if isCxx {
				tool = cxxDriverForTool(tool)
			}
			e := diag.ProvenanceEntry{
				Lane:            name,
				Toolchain:       tool,
				ToolchainSource: l.ToolchainSource,
				Emulator:        l.Emulator,
			}
			if g.Status != diag.StatusSkipped {
				e.ToolchainVersion = ver(tool)
				if l.Emulator != "" {
					e.EmulatorVersion = ver(l.Emulator)
				}
			}
			entries = append(entries, e)
		}
		g.Provenance = entries
	}
}

// StampHostProvenance fills provenance for gates the host CLI adds itself
// (L0 contract-lock, deps, manifest, state, ratchet and circuit-breaker
// results in cmd/tartarus). Those gates run no sandbox tool: the Tartarus
// binary is the toolchain, so each gets its registry lane with toolchain
// "tartarus" at the CLI's version. Results that already carry provenance
// (stamped inside the sandbox) are left untouched.
func StampHostProvenance(results []diag.GateResult, tartarusVersion string) {
	for i := range results {
		g := &results[i]
		if len(g.Provenance) > 0 {
			continue
		}
		for _, name := range lanes.ForGate(g.Name, false) {
			l, ok := lanes.Get(name)
			if !ok {
				continue
			}
			g.Provenance = append(g.Provenance, diag.ProvenanceEntry{
				Lane:             name,
				Toolchain:        lanes.ToolchainTartarus,
				ToolchainVersion: tartarusVersion,
				ToolchainSource:  l.ToolchainSource,
			})
		}
	}
}
