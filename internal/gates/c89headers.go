package gates

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// laterHeaders are the headers that a C standard after C89 added: the names of
// kLaterHeaders in tools/tartarus-lint/src/checks_misra25.cpp
// (TestLaterHeadersMatchLint).
var laterHeaders = map[string]bool{
	"stdint.h": true, "inttypes.h": true, "stdbool.h": true, "iso646.h": true,
	"fenv.h": true, "wchar.h": true, "wctype.h": true, "complex.h": true,
	"tgmath.h": true, "stdalign.h": true, "stdatomic.h": true, "stdnoreturn.h": true,
	"threads.h": true, "uchar.h": true, "stdbit.h": true, "stdckdint.h": true,
}

// plainHeader is the header a spelling names: case ignored, without "." and
// ".." steps, and without the folders of a path that leaves the slice.
func plainHeader(written string) string {
	name := strings.ToLower(path.Clean(written))
	if path.IsAbs(name) || strings.HasPrefix(name, "../") {
		return path.Base(name)
	}
	return name
}

var includeNameRe = regexp.MustCompile(`^\s*#\s*include\s*[<"]([^>"]+)[>"]`)

// harnessHeaderDiags is T-L1-C89-HEADER (CP 9.13f) for the proof harnesses and
// benchmarks of a portable slice, which tartarus-lint does not read. They are
// test code: a system header is allowed there, one of a later C is not.
func harnessHeaderDiags(sliceDir string, m *contract.Manifest) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, rel := range append(append([]string(nil), m.FormalHarnesses...), m.Benches...) {
		raw, err := os.ReadFile(filepath.Join(sliceDir, rel))
		if err != nil {
			continue // the contract check reports a missing file
		}
		inBlock := false
		for i, text := range strings.Split(string(raw), "\n") {
			var code string
			code, inBlock = stripCommentsKeepLiterals(text, inBlock)
			found := includeNameRe.FindStringSubmatch(code)
			if found == nil || !laterHeaders[plainHeader(found[1])] {
				continue
			}
			ds = append(ds, diag.Diagnostic{
				Gate: "L1-tartarus-lint", Tool: "tartarus", RuleID: "T-L1-C89-HEADER",
				Severity: "error", File: filepath.ToSlash(rel), Line: i + 1,
				Message: fmt.Sprintf("<%s> is not a C89 header.", found[1]),
				Hint:    "Use the sized types and t_bool of tartarus_types.h; proof harnesses and benchmarks are C89 too.",
			})
		}
	}
	return ds
}
