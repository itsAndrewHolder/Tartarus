package cards

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestCapabilityTables (CP 8.21b, 8.21c): every row of the two capability
// tables in docs/runtime-markers.md names tests that exist, and every subtest
// or fixture a row names exists too.
func TestCapabilityTables(t *testing.T) {
	doc := read(t, "docs/runtime-markers.md")
	var code strings.Builder
	for _, f := range files(t, 100, "internal/**_test.go", "cmd/**_test.go") {
		code.WriteString(read(t, f))
	}
	all := code.String()
	fixtures := map[string]bool{}
	dirs, err := filepath.Glob(filepath.Join(root, "testdata", "negative", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		fixtures[filepath.Base(d)] = true
	}
	for _, sec := range []struct {
		title string
		rows  int
	}{{"## Linux assembly capabilities (CP 8.21b)", 11}, {"## DOS and LEON3 runtime capabilities (CP 8.21c)", 9}} {
		_, rest, ok := strings.Cut(doc, "\n"+sec.title+"\n")
		if !ok {
			t.Fatalf("docs/runtime-markers.md has no %q", sec.title)
		}
		rest, _, _ = strings.Cut(rest, "\n## ")
		rows := 0
		for _, line := range strings.Split(rest, "\n") {
			if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| :-") || strings.HasPrefix(line, "| Capability ") {
				continue
			}
			rows++
			for _, p := range capabilityProblems(line, all, fixtures) {
				t.Errorf("%s: %s", sec.title, p)
			}
		}
		if rows < sec.rows {
			t.Errorf("%s: %d rows, want at least %d", sec.title, rows, sec.rows)
		}
	}
	// The failing examples: no test, a test that is gone, a subtest that is
	// gone, a fixture that is gone.
	const known = "func TestReal(t *testing.T) { t.Run(\"sub\", nil) }"
	for _, row := range []string{
		"| a | b | by hand | c |", "| a | b | `TestGone` | c |", "| a | b | `TestReal/other` | c |", "| a | b | `TestReal` (`16_gone`) | c |",
	} {
		if len(capabilityProblems(row, known, fixtures)) != 1 {
			t.Errorf("the failing example %q is accepted", row)
		}
	}
	if p := capabilityProblems("| a | b | `TestReal`, `TestReal/sub` | c |", known, fixtures); len(p) != 0 {
		t.Errorf("the passing example is refused: %v", p)
	}
}

var (
	quoted      = regexp.MustCompile("`([^`]+)`")
	fixtureName = regexp.MustCompile(`^\d+_`)
)

func capabilityProblems(row, code string, fixtures map[string]bool) []string {
	cells := strings.Split(row, " | ")
	if len(cells) < 4 {
		return []string{"not a table row: " + row}
	}
	var out []string
	tests := 0
	for _, m := range quoted.FindAllStringSubmatch(cells[2], -1) {
		name, sub, hasSub := strings.Cut(m[1], "/")
		switch {
		case strings.HasPrefix(name, "Test"):
			tests++
			if !strings.Contains(code, "func "+name+"(t *testing.T)") {
				out = append(out, cells[0]+": no test "+name)
			} else if hasSub && !strings.Contains(code, `"`+sub+`"`) {
				out = append(out, cells[0]+": no subtest "+m[1])
			}
		case fixtureName.MatchString(name) && !fixtures[name]:
			out = append(out, cells[0]+": no fixture "+name)
		}
	}
	if tests == 0 {
		out = append(out, cells[0]+": names no test")
	}
	return out
}

// TestVerifyRunIsWhole (CP 8.21j, 9.13b, 9.13c): the trailing run is the whole
// suite on a fresh gate cache, with the 5% audit.
func TestVerifyRunIsWhole(t *testing.T) {
	mk := read(t, "Makefile")
	for _, p := range verifyRunProblems(mk) {
		t.Error(p)
	}
	for _, edit := range [][2]string{
		{`"$${TARTARUS_CACHE_AUDIT:-5}"`, `"$${TARTARUS_CACHE_AUDIT:-0}"`},
		{`TARTARUS_CACHE_DIR="$$RUN" $(MAKE) --no-print-directory dogfood`, `$(MAKE) --no-print-directory dogfood`},
		{`TARTARUS_CACHE_DIR="$$RUN" $(MAKE) --no-print-directory test-image`, `true`},
		{`--no-print-directory test-e2e || exit 1`, `--no-print-directory test-e2e-affected || exit 1`},
	} {
		broken := strings.Replace(mk, edit[0], edit[1], 1)
		if broken == mk || len(verifyRunProblems(broken)) == 0 {
			t.Errorf("a verify-run with %s is accepted", edit[1])
		}
	}
}

func verifyRunProblems(mk string) []string {
	_, recipe, _ := strings.Cut(mk, "\nverify-run: build\n")
	if i := regexp.MustCompile(`\n[^\t\n]`).FindStringIndex(recipe); i != nil {
		recipe = recipe[:i[0]]
	}
	var out []string
	want := []string{
		`RUN=$$(mktemp -d "$$HOME/.cache/tartarus/runs/run-XXXXXX") || exit 1;`,
		`export TARTARUS_CACHE_AUDIT="$${TARTARUS_CACHE_AUDIT:-5}";`,
	}
	for _, step := range []string{"dogfood", "test-e2e", "test-image"} {
		want = append(want, `TARTARUS_CACHE_DIR="$$RUN" $(MAKE) --no-print-directory `+step+` || exit 1`)
	}
	for _, w := range want {
		if !strings.Contains(recipe, w) {
			out = append(out, "make verify-run has no step "+w)
		}
	}
	return out
}

// TestVerifyUnitsIsWhole (CP 9.19a): make verify-units runs what verify-run
// leaves out (every Go test on the image of the commit, the three lints);
// scripts/test-trailing-verify.sh holds that the trailing run starts both. And
// make dogfood checks every core: one out of its list was verified by nothing.
func TestVerifyUnitsIsWhole(t *testing.T) {
	mk := read(t, "Makefile")
	dirs, err := filepath.Glob("../../core/*/tartarus.json")
	if err != nil || len(dirs) < 30 {
		t.Fatalf("%d cores (%v)", len(dirs), err)
	}
	var cores []string
	for _, d := range dirs {
		cores = append(cores, filepath.Base(filepath.Dir(d)))
	}
	for _, p := range verifyUnitsProblems(mk, cores) {
		t.Error(p)
	}
	for _, edit := range [][2]string{
		{"\tTARTARUS_IMAGE=\"$(IMAGE)\" go test -count=1 ./...\n", ""},
		{"go test -count=1 ./...", "go test -count=1 -short ./..."},
		{"go test -count=1 ./...", "go test ./..."},
		{"\tTARTARUS_IMAGE=\"$(IMAGE)\" go test", "\t-TARTARUS_IMAGE=\"$(IMAGE)\" go test"},
		{"\t$(MAKE) --no-print-directory lint-runtimes\n", ""},
		{"for s in t_rtmath t_cscan", "for s in t_cscan"},
	} {
		broken := strings.Replace(mk, edit[0], edit[1], 1)
		if broken == mk || len(verifyUnitsProblems(broken, cores)) == 0 {
			t.Errorf("a Makefile with %q for %q is accepted", edit[1], edit[0])
		}
	}
	if len(verifyUnitsProblems(mk, append(cores, "t_new"))) == 0 {
		t.Error("a core that dogfood does not check is accepted")
	}
}

func verifyUnitsProblems(mk string, cores []string) []string {
	const want = "\nverify-units: build\n\tTARTARUS_IMAGE=\"$(IMAGE)\" go test -count=1 ./...\n" +
		"\t$(MAKE) --no-print-directory lint-go\n\t$(MAKE) --no-print-directory lint-docs\n" +
		"\t$(MAKE) --no-print-directory lint-runtimes\n\n"
	var out []string
	if !strings.Contains(mk, want) {
		out = append(out, "make verify-units is not go test ./... and the three lints, each on a line of its own")
	}
	list := regexp.MustCompile(`(?s)\ndogfood: build\n.*?\bfor s in ([^;]+); do`).FindStringSubmatch(mk)
	if list == nil {
		return append(out, "make dogfood has no list of cores")
	}
	have := strings.Fields(list[1])
	slices.Sort(have)
	cores = slices.Sorted(slices.Values(cores))
	if !slices.Equal(have, cores) {
		out = append(out, fmt.Sprintf("make dogfood checks %v, core/ has %v", have, cores))
	}
	return out
}

// TestPromisedFacts: single facts of committed files.
func TestPromisedFacts(t *testing.T) {
	// CP 7.27: no hint sends anyone to a permit.
	permit := regexp.MustCompile(`(?i)\b(permits?\[\]|permits? (entry|entries|block|row|id)|add a permit|explicit_allocator|strtol)\b`)
	if !permit.MatchString("record it as a permit entry") {
		t.Error("CP 7.27: the pattern misses its failing example")
	}
	if n := len(diag.AllRules()); n < 100 {
		t.Errorf("CP 7.27: only %d rules read", n)
	}
	for _, r := range diag.AllRules() {
		if permit.MatchString(r.Hint) {
			t.Errorf("CP 7.27: the hint of %s names a permit or a banned helper: %q", r.ID, r.Hint)
		}
	}
	// CP 4.0b: the proof bound of t_sha256.
	var sha struct {
		Unwind int `json:"cbmc_unwind"`
	}
	if err := json.Unmarshal([]byte(read(t, "core/t_sha256/tartarus.json")), &sha); err != nil || sha.Unwind < 1 || sha.Unwind >= 66 {
		t.Errorf("CP 4.0b: cbmc_unwind of t_sha256 is %d (%v), want 1 to 65", sha.Unwind, err)
	}
	// CP 4.0b: no function of t_sha256 is longer than 40 lines.
	src := strings.Split(read(t, "core/t_sha256/t_sha256.c"), "\n")
	if long := longFunctions(src, 40); len(long) != 0 {
		t.Errorf("CP 4.0b: t_sha256.c has functions over 40 lines at lines %v", long)
	}
	if long := longFunctions(src, 30); len(long) == 0 {
		t.Error("CP 4.0b: the length check finds nothing at 30 lines, so it proves nothing at 40")
	}
	// CP 6.8: one entry for each hot site of the fixture, keyed by site id.
	var pre map[string]struct {
		File     string
		Line     int
		CondText string `json:"cond_text"`
	}
	if err := json.Unmarshal([]byte(read(t, "docs/zeus/preconditions.json")), &pre); err != nil {
		t.Fatal(err)
	}
	var lines, want []int
	hot, id8 := regexp.MustCompile(`^\s+t_hot_assert\(`), regexp.MustCompile(`^[0-9a-f]{8}$`)
	for i, l := range strings.Split(read(t, "testdata/hot_assert/hot_assert.c"), "\n") {
		if hot.MatchString(l) {
			want = append(want, i+1)
		}
	}
	for id, e := range pre {
		if !id8.MatchString(id) || e.File != "hot_assert/hot_assert.c" || e.CondText == "" {
			t.Errorf("CP 6.8: preconditions.json entry %q is no site of the fixture: %+v", id, e)
		}
		lines = append(lines, e.Line)
	}
	slices.Sort(lines)
	if len(want) < 4 || !slices.Equal(lines, want) {
		t.Errorf("CP 6.8: preconditions.json covers lines %v of hot_assert.c, want %v", lines, want)
	}
	// CP 8.33: one failing sizeof fixture is a Tier 1 slice.
	var tier struct{ Compliance string }
	if err := json.Unmarshal([]byte(read(t, "testdata/misra25/r12_5/neg_sizeof_param_tier1/tartarus.json")), &tier); err != nil || tier.Compliance != "c89_lp64" {
		t.Errorf("CP 8.33: neg_sizeof_param_tier1 has compliance %q (%v)", tier.Compliance, err)
	}
	// CP 8.11c: the retired exemption stays retired.
	if regexp.MustCompile(`"id":\s*"L-010"`).MatchString(read(t, "docs/loosening-ledger.json")) {
		t.Error("CP 8.11c: L-010 is back in the loosening ledger")
	}
	// CP 8.27b: a sandbox's deadline starts after its slot and its tokens.
	run := read(t, "internal/docker/runner.go")
	slot, tokens := strings.Index(run, "acquireSandboxSlot(ctx)"), strings.Index(run, "acquireSandboxTokens(ctx, ")
	deadline := strings.Index(run, "context.WithTimeout(ctx, sandboxTimeout)")
	if slot < 0 || tokens < slot || deadline < tokens {
		t.Errorf("CP 8.27b: the sandbox deadline (at %d) must start after the slot (%d) and the tokens (%d)", deadline, slot, tokens)
	}
	// CP 8.21l: the hand-written paired rules judge through JudgeWithRetry.
	for _, f := range []string{
		"internal/gates/siteassert_test.go", "internal/export/inline_test.go",
		"internal/export/restrict_test.go", "internal/e2e/objconst_test.go",
	} {
		if n := strings.Count(read(t, f), "timing.JudgeWith"+"Retry("); n != 1 {
			t.Errorf("CP 8.21l: %s calls timing.JudgeWithRetry %d times, want 1", f, n)
		}
	}
}

// longFunctions returns the first line of every function body, its signature
// included, that has more than max lines (house style: braces in column 1).
func longFunctions(lines []string, max int) []int {
	var out []int
	start := 0
	for i, l := range lines {
		switch {
		case l == "{":
			for start = i; start > 0 && lines[start-1] != "" && !strings.HasSuffix(lines[start-1], "*/"); start-- {
			}
		case l == "}" && i-start+1 > max:
			out = append(out, start+1)
		}
	}
	return out
}
