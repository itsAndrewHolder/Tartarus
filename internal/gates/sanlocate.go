package gates

import (
	"fmt"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// llvmSymbolizer is the symbolizer from the pinned llvm-20 package (CP 2.1,
// Q26: no new package). The sanitizer runtimes call it in-process.
const llvmSymbolizer = "/usr/lib/llvm-20/bin/llvm-symbolizer"

// symbolizeOpts is appended to every <TOOL>_OPTIONS value.
const symbolizeOpts = ":symbolize=1:external_symbolizer_path=" + llvmSymbolizer

// symbolizerEnv names the symbolizer for every sanitizer runtime that reads
// a per-tool variable; harmless for the others.
var symbolizerEnv = []string{
	"LLVM_SYMBOLIZER_PATH=" + llvmSymbolizer,
	"ASAN_SYMBOLIZER_PATH=" + llvmSymbolizer,
	"MSAN_SYMBOLIZER_PATH=" + llvmSymbolizer,
	"TSAN_SYMBOLIZER_PATH=" + llvmSymbolizer,
	"UBSAN_SYMBOLIZER_PATH=" + llvmSymbolizer,
}

// withSymbolizer returns env with symbolization switched on: every
// *_OPTIONS entry gains symbolize=1 and the symbolizer path, and the
// per-tool path variables are added.
func withSymbolizer(env []string) []string {
	out := make([]string, 0, len(env)+len(symbolizerEnv))
	for _, e := range env {
		if k, _, ok := strings.Cut(e, "="); ok && strings.HasSuffix(k, "SAN_OPTIONS") {
			e += symbolizeOpts
		}
		out = append(out, e)
	}
	return append(out, symbolizerEnv...)
}

// sanitizerDiagnostic builds the failure diagnostic of a sanitizer run
// (CP 2.1, D4): the first in-slice frame becomes file/line/column, the other
// frames become related[], and the message is the report's first line. When
// no in-slice frame exists the location stays empty and the message keeps
// the truncated raw output, as before.
func sanitizerDiagnostic(gate, tool, rule, stdout, stderr string, exitCode int, tmpDir string, table ...*sites.Table) diag.Diagnostic {
	detail := strings.TrimSpace(stderr)
	if detail == "" {
		detail = strings.TrimSpace(stdout)
	}
	if detail == "" {
		detail = fmt.Sprintf("test binary exited with code %d", exitCode)
	}
	d := diag.Diagnostic{Gate: gate, Tool: tool, RuleID: rule, Severity: "error"}
	primary, rest := ParseSanitizerTrace(stdout+"\n"+stderr, tmpDir)
	d.Related = rest
	// CP 2.2: a host-side t_assert failure prints the guest marker; its
	// file:line is the fault, any parsed frames stay in related[].
	if f, l, expr, ok := ParseAssertMarker(stdout+"\n"+stderr, table...); ok {
		d.File, d.Line, d.Message = diag.CleanSlicePath(strings.TrimPrefix(f, tmpDir+"/")), l, assertMessage(expr)
		return d
	}
	if primary != nil {
		d.File, d.Line, d.Column = primary.File, primary.Line, primary.Column
		if h := sanitizerHeadline(stdout + "\n" + stderr); h != "" {
			d.Message = h
			return d
		}
	}
	if len(detail) > 2000 {
		detail = detail[:2000] + "\n... (truncated)"
	}
	d.Message = detail
	return d
}
