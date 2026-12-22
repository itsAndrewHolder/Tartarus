package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// TestCLIPromises (CP 9.13c): what finished cards promised of a command that
// needs no sandbox. Before, only their own Verify blocks, which never run
// again, looked at the command's output.
func TestCLIPromises(t *testing.T) {
	notes := filepath.Join(t.TempDir(), "my.misra-notes.json")
	if err := os.WriteFile(notes, []byte(`{"8.1":"my own note"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	slice := filepath.Join("..", "..", "core", "t_lock")
	for _, tc := range []struct {
		card   string
		env    string
		args   []string
		exit   int
		stdout []string // each a regular expression that must match
		stderr []string
		not    []string // none may match either stream
	}{
		{card: "0.1 0.8", args: []string{"version"}, stdout: []string{`^tartarus v` + regexp.QuoteMeta(version.Number) + `\n$`}},
		{card: "1.7", args: []string{"check", slice, "--only", "bogus"}, exit: 2, stderr: []string{`unknown gate "bogus"`, regexp.QuoteMeta(strings.Join(gates.VerifyGateNames, ", "))}},
		{card: "2.6", env: notes, args: []string{"explain", "8.1"}, stdout: []string{regexp.QuoteMeta(diag.MisraLocalBlockTitle), `my own note`}},
		{card: "2.6", args: []string{"explain", "8.1"}, not: []string{regexp.QuoteMeta(diag.MisraLocalBlockTitle)}},
		{card: "2.7", args: []string{"explain", "--misra", "17.2"}, stdout: []string{`Category: +required`, `Status: +enforced`, `Evidence: +static-decidable`, `T-L1-NO-RECURSION`}},
		{card: "2.9", args: []string{"explain", "--misra", "8.1"}, stdout: []string{`Category: +required \(original\)`, `Tier 0: +mandatory`}},
		{card: "8.44", args: []string{"explain", "T-L0-FEATURE-MACRO"}, stdout: []string{`Summary: +\S`, `Rationale: +\S`, `Fix Hint: +\S`, `Example:\n +Bad: +\S.*\n +Good: +\S`}},
		{card: "3.2 4.6d", args: []string{"explain", "--tiers"}, stdout: []string{`(?m)^gate +.* X17 +X20 +X23 +GX17 +GX20 +GX23 *$`}},
	} {
		t.Setenv(diag.MisraTextsEnv, tc.env)
		stdout, stderr, rc := captureStreams(t, func() int { return runCLI(tc.args) })
		if rc != tc.exit {
			t.Errorf("CP %s: %v exits %d, want %d\n%s", tc.card, tc.args, rc, tc.exit, stderr)
		}
		for out, res := range map[*string][]string{&stdout: tc.stdout, &stderr: tc.stderr} {
			for _, re := range res {
				if !regexp.MustCompile(re).MatchString(*out) {
					t.Errorf("CP %s: %v does not print %q:\n%s", tc.card, tc.args, re, *out)
				}
			}
		}
		for _, re := range tc.not {
			if regexp.MustCompile(re).MatchString(stdout + stderr) {
				t.Errorf("CP %s: %v prints %q", tc.card, tc.args, re)
			}
		}
	}

	// CP 0.1: the version printed is the build's, not a literal.
	old := Version
	Version = "v9.9.9-scratch"
	stdout, _, _ := captureStreams(t, func() int { return runCLI([]string{"version"}) })
	Version = old
	if stdout != "tartarus v9.9.9-scratch\n" {
		t.Errorf("CP 0.1: a scratch version prints %q", stdout)
	}
	mk, err := os.ReadFile("../../Makefile")
	if err != nil || !regexp.MustCompile(`-X main\.Version=\$\((VERSION_TAG|VERSION)\)`).Match(mk) {
		t.Errorf("CP 0.1: make build no longer sets main.Version (%v)", err)
	}

	// CP 2.7: one line per guideline of the table, the 173 of C90 among them.
	cov, err := misra.LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	list, _, _ := captureStreams(t, func() int { return runCLI([]string{"explain", "--misra", "--list"}) })
	lines := strings.Split(strings.TrimSpace(list), "\n")
	if len(lines) != len(cov.Rows) || len(lines) < 173 {
		t.Errorf("CP 2.7: explain --misra --list prints %d lines for %d rows", len(lines), len(cov.Rows))
	}
}

// TestCLIJSONPromises (CP 9.13c): the same for --json output. Every document
// carries report_schema (CP 1.1).
func TestCLIJSONPromises(t *testing.T) {
	count := func(v any) int { l, _ := v.([]any); return len(l) }
	for _, tc := range []struct {
		card string
		args []string
		want func(map[string]any) bool
	}{
		{"2.15", []string{"audit", "--ub", "--json"}, func(m map[string]any) bool {
			total, _ := m["total"].(float64)
			return count(m["covered"]) >= 67 && count(m["covered"])+count(m["residual"]) == int(total)
		}},
		{"8.17", []string{"explain", "--misra", "17.7", "--json"}, func(m map[string]any) bool { return count(m["cwe"]) > 0 }},
		{"3.2 4.6a", []string{"explain", "--tiers", "--json"}, func(m map[string]any) bool {
			var names []string
			tiers, _ := m["compliances"].([]any)
			for _, c := range tiers {
				s, _ := c.(string)
				names = append(names, s)
			}
			return count(m["gates"]) == len(gates.AllGateNames()) && slices.Equal(names, contract.ComplianceNames)
		}},
		{"1.1", []string{"guide", "--json"}, nil},
		{"1.1", []string{"guide", "--persona", "list", "--json"}, func(m map[string]any) bool { return count(m["items"]) >= 10 }},
		{"1.1", []string{"explain", "--list", "--json"}, func(m map[string]any) bool { return count(m["items"]) == len(diag.AllRules()) }},
		{"1.1", []string{"explain", "--misra", "--list", "--json"}, func(m map[string]any) bool { return count(m["items"]) >= 173 }},
		{"1.1", []string{"explain", "--cwe", "--list", "--json"}, func(m map[string]any) bool { return count(m["items"]) > 0 }},
		{"1.1", []string{"help", "--json"}, nil},
		{"1.1", []string{"explain", "--misra", "8.1", "--json"}, nil},
		{"1.1", []string{"gen", "check", filepath.Join("..", "..", "testdata", "gen_container"), "--json"}, nil},
	} {
		out, stderr, rc := captureStreams(t, func() int { return runCLI(tc.args) })
		var m map[string]any
		if err := json.Unmarshal([]byte(out), &m); err != nil || rc != 0 {
			t.Errorf("CP %s: %v: exit %d, %v\n%s", tc.card, tc.args, rc, err, stderr)
			continue
		}
		if m["report_schema"] != float64(diag.ReportSchemaVersion) {
			t.Errorf("CP 1.1: %v has report_schema %v", tc.args, m["report_schema"])
		}
		if tc.want != nil && !tc.want(m) {
			t.Errorf("CP %s: %v prints an unexpected document:\n%.600s", tc.card, tc.args, out)
		}
	}
}

// TestJSONOut: the one writer of --json documents stamps an object that has no
// report_schema, leaves any other value alone, and is the only one.
func TestJSONOut(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want string
	}{
		{struct{}{}, "{\n  \"report_schema\": 2\n}\n"},
		{map[string]any{"a": "<b>"}, "{\n  \"report_schema\": 2,\n  \"a\": \"\\u003cb\\u003e\"\n}\n"},
		{diag.Report{ReportSchema: 7}, ""},
		{[]int{1}, "{\n  \"report_schema\": 2,\n  \"items\": [\n    1\n  ]\n}\n"},
	} {
		got, _, _ := captureStreams(t, func() int {
			if err := printJSON(tc.in); err != nil {
				t.Error(err)
			}
			return 0
		})
		if tc.want == "" {
			want, _ := json.MarshalIndent(tc.in, "", "  ")
			tc.want = string(want) + "\n"
		}
		if got != tc.want {
			t.Errorf("printJSON(%+v) = %q, want %q", tc.in, got, tc.want)
		}
	}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(f, "_test.go") && strings.Contains(string(raw), "json.NewEncoder(os.Stdout)") {
			t.Errorf("%s writes JSON to stdout itself: use newJSONOut", f)
		}
	}
}
