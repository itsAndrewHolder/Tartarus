package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// GNU extension patterns scanned by L1-gnu-inventory (CP 4.5, U7).
var gnuExtPatterns = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"__attribute__", regexp.MustCompile(`\b__attribute(?:__)?\b`)},
	{"statement_expr", regexp.MustCompile(`\(\s*\{`)},
	{"typeof", regexp.MustCompile(`\b(?:__)?typeof(?:__)?\b`)},
	{"computed_goto", regexp.MustCompile(`\bgoto\s*\*`)},
	{"case_range", regexp.MustCompile(`\bcase\s+[^:]+\s*\.\.\.\s*[^:]+:`)},
	{"__builtin_", regexp.MustCompile(`\b__builtin_[A-Za-z0-9_]+\b`)},
	{"zero_length_array", regexp.MustCompile(`\[\s*0\s*\]\s*;`)},
}

// isGNUTier reports whether compliance is one of the Tier 3 GNU C tiers.
func isGNUTier(compliance string) bool {
	return strings.HasPrefix(compliance, "gnu")
}

// scanGNUExtensions scans C source text (outside comments and string/char
// literals) and returns a map of extension kind -> 1-based line numbers.
func scanGNUExtensions(src string) map[string][]int {
	hits := make(map[string][]int)
	inBlock := false
	for i, text := range strings.Split(src, "\n") {
		code, _, stillBlock := splitCLine(text, inBlock)
		inBlock = stillBlock
		if strings.TrimSpace(code) == "" {
			continue
		}
		for _, p := range gnuExtPatterns {
			if p.re.MatchString(code) {
				hits[p.kind] = append(hits[p.kind], i+1)
			}
		}
	}
	return hits
}

// gnuInventoryGate counts GNU extensions; it runs for GNU tiers only.
const gnuInventoryGate = "L1-gnu-inventory"

// runL1GNUInventory counts GNU extension uses in a Tier 3 (gnu*) slice and
// emits informational findings plus a structured inventory (CP 4.5, U7).
func runL1GNUInventory(sliceDir string, m *contract.Manifest) (gateOutput, []diag.GNUInventoryEntry) {
	start := time.Now()
	g := diag.GateResult{Name: gnuInventoryGate, Status: diag.StatusPass}

	byKind := make(map[string][]string)
	var ds []diag.Diagnostic

	files := append(append([]string{m.Header}, m.AllSources()...), m.GeneratedHeaders()...)
	seen := make(map[string]bool)
	for _, rel := range files {
		if rel == "" {
			continue
		}
		clean := filepath.Clean(rel)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		b, err := os.ReadFile(filepath.Join(sliceDir, clean))
		if err != nil {
			continue
		}
		for kind, lines := range scanGNUExtensions(string(b)) {
			for _, ln := range lines {
				loc := fmt.Sprintf("%s:%d", filepath.ToSlash(clean), ln)
				byKind[kind] = append(byKind[kind], loc)
				ds = append(ds, diag.Diagnostic{
					Gate:     gnuInventoryGate,
					Tool:     "tartarus",
					RuleID:   "T-L1-GNU-INVENTORY",
					Severity: "info",
					File:     filepath.ToSlash(clean),
					Line:     ln,
					Message:  fmt.Sprintf("GNU extension %q used (drops MISRA C:2025 claim for this Tier 3 slice)", kind),
					Hint:     "Replace GNU extensions with ISO C if a MISRA C:2025 claim is required.",
				})
			}
		}
	}

	kinds := make([]string, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)

	inv := make([]diag.GNUInventoryEntry, 0, len(kinds))
	total := 0
	for _, k := range kinds {
		locs := byKind[k]
		total += len(locs)
		inv = append(inv, diag.GNUInventoryEntry{
			Kind:      k,
			Count:     len(locs),
			Locations: locs,
		})
	}
	if total == 0 {
		g.Summary = "0 GNU extensions (MISRA C:2025 claim intact)"
	} else {
		g.Summary = fmt.Sprintf("%d GNU extension use(s): %s", total, strings.Join(kinds, ", "))
	}
	g.DurationMs = time.Since(start).Milliseconds()
	return gateOutput{Gate: g, Diags: ds}, inv
}
