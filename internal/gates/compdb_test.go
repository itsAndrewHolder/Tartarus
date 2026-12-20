package gates

// TestCompdbImport (CP 4.8) covers `tartarus triage --compdb`.
// Exit codes: 0 = proposal clean, 1 = contract finding (e.g. dialect mismatch),
// 2 = malformed/empty/unreadable compdb. Rule IDs are `T-L0-COMPDB` and
// `T-L0-COMPDB-DIALECT`, FaultClass is diag.FaultContract.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// runCompdb fails the test instead of crashing the suite if the importer panics.
func runCompdb(t *testing.T, opts CompdbOptions) (rep TriageReport, code int) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("RunTriageCompdb(%q) panicked: %v", opts.CompdbPath, r)
		}
	}()
	return RunTriageCompdb(opts)
}

func compdbFixture(t *testing.T, parts ...string) string {
	t.Helper()
	return filepath.Join(append([]string{"..", "..", "testdata"}, parts...)...)
}

func hasString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func hasSubstring(list []string, sub string) bool {
	for _, v := range list {
		if strings.Contains(v, sub) {
			return true
		}
	}
	return false
}

// sliceText flattens every string field of a ProposedSlice for leak checks.
func sliceText(s ProposedSlice) string {
	parts := []string{
		s.Name, s.Directory, s.Compliance, s.Dialect, s.Language, s.Triage,
		strings.Join(s.Sources, " "),
		strings.Join(s.IncludeDirs, " "),
		strings.Join(s.Defines, " "),
		strings.Join(s.Undefines, " "),
		strings.Join(s.ForcedIncludes, " "),
		strings.Join(s.Notes, " "),
	}
	return strings.Join(parts, " ")
}

func sliceForSource(t *testing.T, rep TriageReport, sourceSuffix string) ProposedSlice {
	t.Helper()
	for _, s := range rep.ProposedSlices {
		for _, src := range s.Sources {
			full := filepath.ToSlash(filepath.Join(s.Directory, src))
			if src == sourceSuffix || strings.HasSuffix(src, "/"+sourceSuffix) ||
				full == sourceSuffix || strings.HasSuffix(full, "/"+sourceSuffix) {
				return s
			}
		}
	}
	t.Fatalf("no proposed slice contains source %q; slices=%v", sourceSuffix, sliceNames(rep))
	return ProposedSlice{}
}

func slicesForGroup(rep TriageReport, group string) []ProposedSlice {
	var out []ProposedSlice
	for _, s := range rep.ProposedSlices {
		if s.Name == group || s.Directory == group ||
			filepath.Base(filepath.Clean(s.Directory)) == group ||
			strings.HasSuffix(strings.TrimSuffix(filepath.ToSlash(s.Directory), "/"), "/"+group) {
			out = append(out, s)
		}
	}
	return out
}

func sliceForGroup(t *testing.T, rep TriageReport, group string) ProposedSlice {
	t.Helper()
	got := slicesForGroup(rep, group)
	if len(got) == 0 {
		t.Fatalf("no proposed slice for group %q; slices=%v", group, sliceNames(rep))
	}
	return got[0]
}

func sliceNames(rep TriageReport) []string {
	out := make([]string, 0, len(rep.ProposedSlices))
	for _, s := range rep.ProposedSlices {
		out = append(out, s.Name+"["+strings.Join(s.Sources, ",")+"]")
	}
	return out
}

func compdbDiags(rep TriageReport, rulePrefix string) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range rep.Diagnostics {
		if strings.HasPrefix(d.RuleID, rulePrefix) {
			out = append(out, d)
		}
	}
	return out
}

func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestCompdbImport(t *testing.T) {
	t.Run("tok", func(t *testing.T) {
		path := compdbFixture(t, "compdb_tok", "compile_commands.json")
		rep, code := runCompdb(t, CompdbOptions{CompdbPath: path})
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (status=%q err=%q diags=%v)", code, rep.Status, rep.Error, rep.Diagnostics)
		}
		if rep.Status != diag.StatusPass {
			t.Fatalf("status = %q, want %q", rep.Status, diag.StatusPass)
		}
		if len(rep.ProposedSlices) < 2 {
			t.Fatalf("expected >= 2 proposed slices, got %d: %v", len(rep.ProposedSlices), sliceNames(rep))
		}

		tok := sliceForSource(t, rep, "tok.c")
		if tok.Compliance != contract.ComplianceC89LP64 {
			t.Errorf("tok slice compliance = %q, want %q", tok.Compliance, contract.ComplianceC89LP64)
		}
		if tok.Dialect != "c89" {
			t.Errorf("tok slice dialect = %q, want %q", tok.Dialect, "c89")
		}
		if !hasString(tok.Defines, "TOK_STRICT") {
			t.Errorf("tok slice defines = %v, want TOK_STRICT", tok.Defines)
		}
		if !hasString(tok.IncludeDirs, ".") {
			t.Errorf("tok slice include dirs = %v, want \".\"", tok.IncludeDirs)
		}
		for _, leaked := range []string{"-O2", "-Wall", "-Wextra", "-lm"} {
			if strings.Contains(sliceText(tok), leaked) {
				t.Errorf("tok slice leaked build-only flag %q: %s", leaked, sliceText(tok))
			}
		}

		examples := sliceForSource(t, rep, "examples/simple.c")
		if examples.Compliance != contract.ComplianceC99Strict {
			t.Errorf("examples slice compliance = %q, want %q", examples.Compliance, contract.ComplianceC99Strict)
		}
		if examples.Dialect != "c99" {
			t.Errorf("examples slice dialect = %q, want %q", examples.Dialect, "c99")
		}
		if strings.Contains(sliceText(examples), "-Wl,-z,relro") {
			t.Errorf("examples slice leaked linker flags: %s", sliceText(examples))
		}
	})

	t.Run("make_bear", func(t *testing.T) {
		path := compdbFixture(t, "compdb_make", "compile_commands.json")
		rep, code := runCompdb(t, CompdbOptions{CompdbPath: path})
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (status=%q err=%q diags=%v)", code, rep.Status, rep.Error, rep.Diagnostics)
		}
		if rep.Status != diag.StatusPass {
			t.Fatalf("status = %q, want %q", rep.Status, diag.StatusPass)
		}
		if len(rep.ProposedSlices) != 3 {
			t.Fatalf("expected 3 proposed slices, got %d: %v", len(rep.ProposedSlices), sliceNames(rep))
		}

		core := sliceForGroup(t, rep, "core")
		if core.Compliance != contract.ComplianceC89LP64 {
			t.Errorf("core slice compliance = %q, want %q (no -std)", core.Compliance, contract.ComplianceC89LP64)
		}
		if core.Dialect != "c89" {
			t.Errorf("core slice dialect = %q, want %q", core.Dialect, "c89")
		}
		if !hasString(core.Defines, "APP_VER=1") {
			t.Errorf("core slice defines = %v, want APP_VER=1", core.Defines)
		}

		lib := sliceForGroup(t, rep, "lib")
		if lib.Compliance != contract.ComplianceC99Strict {
			t.Errorf("lib slice compliance = %q, want %q", lib.Compliance, contract.ComplianceC99Strict)
		}
		if lib.Dialect != "c99" {
			t.Errorf("lib slice dialect = %q, want %q", lib.Dialect, "c99")
		}
		if !hasString(lib.Undefines, "DEBUG") {
			t.Errorf("lib slice undefines = %v, want [DEBUG]", lib.Undefines)
		}
		if !hasString(lib.ForcedIncludes, "include/mylib.h") {
			t.Errorf("lib slice forced includes = %v, want [include/mylib.h]", lib.ForcedIncludes)
		}
		for _, leaked := range []string{"-flto", "-lm"} {
			if strings.Contains(sliceText(lib), leaked) {
				t.Errorf("lib slice leaked flag %q: %s", leaked, sliceText(lib))
			}
		}

		linux := sliceForGroup(t, rep, "linux")
		if linux.Compliance != contract.ComplianceGNU11Linux {
			t.Errorf("linux slice compliance = %q, want %q", linux.Compliance, contract.ComplianceGNU11Linux)
		}
		if linux.Dialect != "gnu11" {
			t.Errorf("linux slice dialect = %q, want %q", linux.Dialect, "gnu11")
		}
		if !hasString(linux.Defines, "_GNU_SOURCE") {
			t.Errorf("linux slice defines = %v, want _GNU_SOURCE", linux.Defines)
		}
	})

	t.Run("malformed_exit_2", func(t *testing.T) {
		dir := t.TempDir()

		cases := []struct {
			name    string
			content string
		}{
			{"invalid_json", `[{"directory": ".", "file": "a.c", "command": "cc -c a.c"`},
			{"empty_array", `[]`},
			{"json_object", `{}`},
			{"json_null", `null`},
			{"missing_file", `[{"directory": ".", "command": "cc -c a.c -o a.o"}]`},
			{"missing_command", `[{"directory": ".", "file": "a.c"}]`},
			{"unclosed_quote", `[{"directory": ".", "file": "a.c", "command": "cc -c a.c -o \"a.o"}]`},
		}
		for _, tc := range cases {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(dir, tc.name+".json")
				writeFixtureFile(t, path, tc.content)

				rep, code := runCompdb(t, CompdbOptions{CompdbPath: path})
				if code != 2 {
					t.Fatalf("exit code = %d, want 2 (status=%q err=%q)", code, rep.Status, rep.Error)
				}
				if rep.Status != diag.StatusFail {
					t.Fatalf("status = %q, want %q", rep.Status, diag.StatusFail)
				}
				if rep.Error == "" {
					t.Fatalf("expected non-empty report.Error for malformed compdb %q", tc.name)
				}
				diags := compdbDiags(rep, "T-L0-COMPDB")
				if len(diags) == 0 {
					t.Fatalf("expected at least one T-L0-COMPDB diagnostic, got %v", rep.Diagnostics)
				}
				for _, d := range diags {
					if d.Fingerprint == "" {
						t.Errorf("diagnostic %s has empty fingerprint", d.RuleID)
					}
					if d.FaultClass != diag.FaultContract {
						t.Errorf("diagnostic %s fault class = %q, want %q", d.RuleID, d.FaultClass, diag.FaultContract)
					}
				}
			})
		}

		t.Run("nonexistent_file", func(t *testing.T) {
			rep, code := runCompdb(t, CompdbOptions{CompdbPath: filepath.Join(dir, "does_not_exist", "compile_commands.json")})
			if code != 2 {
				t.Fatalf("exit code = %d, want 2 (status=%q err=%q)", code, rep.Status, rep.Error)
			}
			if rep.Status != diag.StatusFail {
				t.Fatalf("status = %q, want %q", rep.Status, diag.StatusFail)
			}
			if rep.Error == "" {
				t.Fatalf("expected non-empty report.Error for a missing compile_commands.json")
			}
			diags := compdbDiags(rep, "T-L0-COMPDB")
			if len(diags) == 0 {
				t.Fatalf("expected at least one T-L0-COMPDB diagnostic, got %v", rep.Diagnostics)
			}
			if diags[0].Fingerprint == "" || diags[0].FaultClass != diag.FaultContract {
				t.Fatalf("malformed diagnostic = %+v, want fingerprint + fault_class=%q", diags[0], diag.FaultContract)
			}
		})
	})

	t.Run("dialect_mismatch", func(t *testing.T) {
		path := compdbFixture(t, "compdb_c23_mixed", "compile_commands.json")
		rep, code := runCompdb(t, CompdbOptions{CompdbPath: path})
		if code != 1 {
			t.Fatalf("exit code = %d, want 1 (status=%q err=%q diags=%v)", code, rep.Status, rep.Error, rep.Diagnostics)
		}
		if rep.Status != diag.StatusFail {
			t.Fatalf("status = %q, want %q", rep.Status, diag.StatusFail)
		}

		only := sliceForGroup(t, rep, "c23_only")
		if only.Compliance != contract.ComplianceC23Strict {
			t.Errorf("c23_only slice compliance = %q, want %q", only.Compliance, contract.ComplianceC23Strict)
		}
		if only.Dialect != "c23" {
			t.Errorf("c23_only slice dialect = %q, want %q", only.Dialect, "c23")
		}

		mixed := sliceForGroup(t, rep, "mixed")
		if mixed.Compliance != contract.ComplianceC99Strict {
			t.Errorf("mixed slice compliance = %q, want %q", mixed.Compliance, contract.ComplianceC99Strict)
		}
		if mixed.Dialect != "c99" {
			t.Errorf("mixed slice dialect = %q, want %q", mixed.Dialect, "c99")
		}

		var dialectDiags []diag.Diagnostic
		for _, d := range compdbDiags(rep, "T-L0-COMPDB") {
			if d.RuleID == "T-L0-COMPDB-DIALECT" {
				dialectDiags = append(dialectDiags, d)
			}
		}
		if len(dialectDiags) == 0 {
			t.Fatalf("expected a T-L0-COMPDB-DIALECT diagnostic, got %v", rep.Diagnostics)
		}
		found := false
		for _, d := range dialectDiags {
			if d.Severity != "error" {
				t.Errorf("dialect diagnostic severity = %q, want error", d.Severity)
			}
			if d.FaultClass != diag.FaultContract {
				t.Errorf("dialect diagnostic fault class = %q, want %q", d.FaultClass, diag.FaultContract)
			}
			if d.Fingerprint == "" {
				t.Errorf("dialect diagnostic has empty fingerprint")
			}
			text := d.File + " " + d.Message
			if strings.Contains(text, "modern.c") && strings.Contains(text, "c23") && strings.Contains(text, contract.ComplianceC99Strict) {
				found = true
			}
			if strings.Contains(text, "feat.c") {
				t.Errorf("dialect diagnostic wrongly flags the clean c23_only TU: %+v", d)
			}
		}
		if !found {
			t.Fatalf("no T-L0-COMPDB-DIALECT diagnostic names mixed/modern.c, c23 and %q: %v",
				contract.ComplianceC99Strict, dialectDiags)
		}

		t.Run("manifest_declared_c99", func(t *testing.T) {
			dir := t.TempDir()
			writeFixtureFile(t, filepath.Join(dir, "tartarus.json"), `{
  "schema_version": 2,
  "name": "declared_c99",
  "mode": "adopted",
  "triage": "tier_1a_modern_c",
  "purpose": "fixture slice",
  "env": "host",
  "concurrency": "single",
  "memory": "static",
  "compliance": "c99_strict",
  "header": "decl_c99.h",
  "sources": ["decl_c99.c"],
  "tests": ["test_decl_c99.c"],
  "unverified_boundary": "none",
  "max_retries": 3,
  "max_amendments": 5
}`)
			writeFixtureFile(t, filepath.Join(dir, "decl_c99.h"), "#ifndef DECL_C99_H\n#define DECL_C99_H\nint decl_c99(void);\n#endif\n")
			writeFixtureFile(t, filepath.Join(dir, "decl_c99.c"), "#include \"decl_c99.h\"\nint decl_c99(void) { return 0; }\n")
			writeFixtureFile(t, filepath.Join(dir, "test_decl_c99.c"), "#include \"decl_c99.h\"\nint main(void) { return decl_c99() == 0 ? 0 : 1; }\n")
			writeFixtureFile(t, filepath.Join(dir, "compile_commands.json"), `[
  {"directory": ".", "file": "decl_c99.c", "command": "cc -std=c23 -I. -c decl_c99.c -o decl_c99.o"}
]`)

			rep2, code2 := runCompdb(t, CompdbOptions{
				CompdbPath: filepath.Join(dir, "compile_commands.json"),
				RootDir:    dir,
			})
			if code2 != 1 {
				t.Fatalf("exit code = %d, want 1 (status=%q err=%q diags=%v)", code2, rep2.Status, rep2.Error, rep2.Diagnostics)
			}
			if rep2.Status != diag.StatusFail {
				t.Fatalf("status = %q, want %q", rep2.Status, diag.StatusFail)
			}
			found := false
			for _, d := range compdbDiags(rep2, "T-L0-COMPDB") {
				if d.RuleID != "T-L0-COMPDB-DIALECT" {
					continue
				}
				text := d.File + " " + d.Message
				if strings.Contains(text, "decl_c99.c") &&
					strings.Contains(text, "c23") &&
					strings.Contains(text, contract.ComplianceC99Strict) {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected T-L0-COMPDB-DIALECT naming decl_c99.c, c23 and %q; got %v",
					contract.ComplianceC99Strict, rep2.Diagnostics)
			}
		})
	})

	t.Run("cxx_group", func(t *testing.T) {
		path := compdbFixture(t, "compdb_cxx_mixed", "compile_commands.json")
		rep, code := runCompdb(t, CompdbOptions{CompdbPath: path})
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (status=%q err=%q diags=%v)", code, rep.Status, rep.Error, rep.Diagnostics)
		}
		if rep.Status != diag.StatusPass {
			t.Fatalf("status = %q, want %q", rep.Status, diag.StatusPass)
		}
		for _, s := range rep.ProposedSlices {
			if s.Triage == "foreign_quarantine" {
				t.Errorf("slice %q triaged as foreign_quarantine; C/C++ TUs get *_strict QC, not quarantine", s.Name)
			}
		}

		cSlice := sliceForSource(t, rep, "c_part.c")
		if cSlice.Compliance != contract.ComplianceC99Strict {
			t.Errorf("mixed C slice compliance = %q, want %q", cSlice.Compliance, contract.ComplianceC99Strict)
		}
		if len(cSlice.Sources) != 1 || !hasString(cSlice.Sources, "c_part.c") {
			t.Errorf("mixed C slice sources = %v, want [c_part.c]", cSlice.Sources)
		}

		cxxSlice := sliceForSource(t, rep, "cpp_part.cpp")
		if cxxSlice.Compliance != contract.ComplianceCxx20Strict {
			t.Errorf("mixed C++ slice compliance = %q, want %q", cxxSlice.Compliance, contract.ComplianceCxx20Strict)
		}
		if !hasString(cxxSlice.Sources, "cpp_part.cpp") || !hasString(cxxSlice.Sources, "extra.cc") {
			t.Errorf("mixed C++ slice sources = %v, want cpp_part.cpp and extra.cc in one slice", cxxSlice.Sources)
		}
		if hasString(cxxSlice.Sources, "c_part.c") {
			t.Errorf("mixed group did not split by language: %v", cxxSlice.Sources)
		}

		legacy := sliceForGroup(t, rep, "legacy_cxx")
		if legacy.Compliance != contract.ComplianceCxx17Strict {
			t.Errorf("legacy_cxx compliance = %q, want %q", legacy.Compliance, contract.ComplianceCxx17Strict)
		}
		notes := strings.ToLower(strings.Join(legacy.Notes, " | "))
		if !strings.Contains(notes, "c++14") {
			t.Errorf("legacy_cxx notes = %v, want a note recording c++14", legacy.Notes)
		}
		if !strings.Contains(notes, "-std") || !(strings.Contains(notes, "missing") || strings.Contains(notes, "no -std")) {
			t.Errorf("legacy_cxx notes = %v, want a note recording the missing -std", legacy.Notes)
		}

		modern := sliceForGroup(t, rep, "modern_cxx")
		if modern.Compliance != contract.ComplianceCxx23Strict {
			t.Errorf("modern_cxx compliance = %q, want %q", modern.Compliance, contract.ComplianceCxx23Strict)
		}
	})

	t.Run("write_drafts", func(t *testing.T) {
		dir := t.TempDir()

		writeFixtureFile(t, filepath.Join(dir, "compile_commands.json"), `[
  {"directory": "alpha", "file": "alpha.c", "arguments": ["cc", "-std=c99", "-I.", "-c", "alpha.c", "-o", "alpha.o"]},
  {"directory": "beta", "file": "beta.c", "command": "cc -I. -c beta.c -o beta.o"}
]`)
		writeFixtureFile(t, filepath.Join(dir, "alpha", "alpha.h"), "#ifndef ALPHA_H\n#define ALPHA_H\nint alpha(void);\n#endif\n")
		writeFixtureFile(t, filepath.Join(dir, "alpha", "alpha.c"), "#include \"alpha.h\"\nint alpha(void) { return 1; }\n")
		writeFixtureFile(t, filepath.Join(dir, "alpha", "test_alpha.c"), "#include \"alpha.h\"\nint main(void) { return alpha() == 1 ? 0 : 1; }\n")
		writeFixtureFile(t, filepath.Join(dir, "beta", "beta.h"), "#ifndef BETA_H\n#define BETA_H\nint beta(void);\n#endif\n")
		writeFixtureFile(t, filepath.Join(dir, "beta", "beta.c"), "#include \"beta.h\"\nint beta(void) { return 2; }\n")
		writeFixtureFile(t, filepath.Join(dir, "beta", "test_beta.c"), "#include \"beta.h\"\nint main(void) { return beta() == 2 ? 0 : 1; }\n")

		opts := CompdbOptions{CompdbPath: filepath.Join(dir, "compile_commands.json"), RootDir: dir, Write: true}
		rep, code := runCompdb(t, opts)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (status=%q err=%q diags=%v)", code, rep.Status, rep.Error, rep.Diagnostics)
		}
		if rep.Status != diag.StatusPass {
			t.Fatalf("status = %q, want %q", rep.Status, diag.StatusPass)
		}
		if len(rep.ProposedSlices) != 2 {
			t.Fatalf("expected 2 proposed slices, got %d: %v", len(rep.ProposedSlices), sliceNames(rep))
		}

		drafts := map[string][]byte{}
		for _, s := range rep.ProposedSlices {
			path := findDraft(t, dir, s)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read draft %s: %v", path, err)
			}
			var parsed map[string]any
			if err := json.Unmarshal(raw, &parsed); err != nil {
				t.Fatalf("draft %s is not valid JSON: %v\n%s", path, err, raw)
			}
			if _, err := contract.LoadManifest(filepath.Dir(path)); err != nil {
				t.Fatalf("draft %s does not pass contract.LoadManifest: %v\n%s", path, err, raw)
			}
			drafts[path] = raw
		}

		rep2, code2 := runCompdb(t, opts)
		if code2 != 0 {
			t.Fatalf("second run exit code = %d, want 0 (status=%q err=%q)", code2, rep2.Status, rep2.Error)
		}
		skipped := false
		for _, s := range rep2.ProposedSlices {
			if strings.Contains(strings.ToLower(strings.Join(s.Notes, " ")), "skip") {
				skipped = true
			}
		}
		if !skipped {
			t.Errorf("second --write run recorded no skip note: %v", rep2.ProposedSlices)
		}
		for path, before := range drafts {
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("re-read draft %s: %v", path, err)
			}
			if string(before) != string(after) {
				t.Fatalf("second --write run clobbered existing draft %s", path)
			}
		}
	})
}

// findDraft locates the tartarus.json draft for one proposed slice, honouring
// the optional DraftPath and falling back to <root>/<slice>/tartarus.json.
func findDraft(t *testing.T, root string, s ProposedSlice) string {
	t.Helper()
	candidates := make([]string, 0, 2)
	if s.Name != "" {
		candidates = append(candidates, filepath.Join(root, s.Name, "tartarus.json"))
	}
	if s.Directory != "" {
		candidates = append(candidates, filepath.Join(root, s.Directory, "tartarus.json"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	t.Fatalf("no tartarus.json draft written for slice %q (tried %v)", s.Name, candidates)
	return ""
}

func TestSplitShellCommand(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{
			name: "plain",
			in:   "cc -std=c99 -Iinclude -c core/calc.c -o core/calc.o",
			want: []string{"cc", "-std=c99", "-Iinclude", "-c", "core/calc.c", "-o", "core/calc.o"},
		},
		{
			name: "double_quotes",
			in:   `cc "-DA B=1" -c "path with space/x.c"`,
			want: []string{"cc", "-DA B=1", "-c", "path with space/x.c"},
		},
		{
			name: "single_quotes",
			in:   `cc '-DX=a b' -c 'a b.c'`,
			want: []string{"cc", "-DX=a b", "-c", "a b.c"},
		},
		{
			name: "adjacent_define_equals_quoted",
			in:   `cc -DFOO="a b" -c x.c`,
			want: []string{"cc", "-DFOO=a b", "-c", "x.c"},
		},
		{
			name: "backslash_escapes",
			in:   `cc a\ b.c -DX=\"y\" -include inc/m.h`,
			want: []string{"cc", "a b.c", `-DX="y"`, "-include", "inc/m.h"},
		},
		{
			name: "escaped_quote_in_double_quotes",
			in:   `cc "-DS=\"lit\"" -c x.c`,
			want: []string{"cc", `-DS="lit"`, "-c", "x.c"},
		},
		{
			name: "extra_whitespace",
			in:   "  cc\t-c   x.c  ",
			want: []string{"cc", "-c", "x.c"},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got, err := splitShellCommand(tc.in)
			if err != nil {
				t.Fatalf("splitShellCommand(%q) error: %v", tc.in, err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("splitShellCommand(%q) = %q, want %q", tc.in, got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("splitShellCommand(%q) = %q, want %q", tc.in, got, tc.want)
				}
			}
		})
	}

	for _, bad := range []string{`cc "-DX=1`, `cc -c x.c '`, `cc "a`} {
		if _, err := splitShellCommand(bad); err == nil {
			t.Fatalf("splitShellCommand(%q) = nil error, want unclosed-quote error", bad)
		}
	}
}

func TestExtractCompdbFlags(t *testing.T) {
	cases := []struct {
		name      string
		lang      string
		args      []string
		wantStd   string
		wantFlag  string
		wantIncs  []string
		wantDefs  []string
		wantUndef []string
		wantForce []string
	}{
		{
			name:      "wrappers_and_attached_separated",
			lang:      "c",
			args:      []string{"xcrun", "-sdk", "macosx", "env", "-u", "FOO", "BAR=1", "ccache", "clang", "-std=c99", "-std", "c11", "-Iinc1", "-I", "inc2", "-isystem", "sys", "-iquote", "q", "-DFOO=1", "-D", "BAR", "-UOLD", "-U", "OLDER", "-include", "pre.h", "-include2.h", "-O2", "-o", "-weird.o", "-c", "a.c"},
			wantStd:   "c11",
			wantFlag:  "-std=c11",
			wantIncs:  []string{"inc1", "inc2", "sys", "q"},
			wantDefs:  []string{"FOO=1", "BAR"},
			wantUndef: []string{"OLD", "OLDER"},
			wantForce: []string{"pre.h", "2.h"},
		},
		{
			name:     "nice_wrapper_and_ansi",
			lang:     "c",
			args:     []string{"nice", "-n", "10", "gcc", "-ansi", "-D", "-c", "a.c"},
			wantStd:  "c89",
			wantFlag: "-ansi",
		},
		{
			name:     "cxx_double_dash_std",
			lang:     "c++",
			args:     []string{"clang++", "--std=c++20", "-I.", "-c", "x.cpp"},
			wantStd:  "c++20",
			wantFlag: "-std=c++20",
			wantIncs: []string{"."},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := extractCompdbFlags(tc.args, tc.lang)
			if got.Std != tc.wantStd || got.StdFlag != tc.wantFlag {
				t.Errorf("std = (%q, %q), want (%q, %q)", got.Std, got.StdFlag, tc.wantStd, tc.wantFlag)
			}
			if !reflect.DeepEqual(got.IncludeDirs, tc.wantIncs) {
				t.Errorf("IncludeDirs = %v, want %v", got.IncludeDirs, tc.wantIncs)
			}
			if !reflect.DeepEqual(got.Defines, tc.wantDefs) {
				t.Errorf("Defines = %v, want %v", got.Defines, tc.wantDefs)
			}
			if !reflect.DeepEqual(got.Undefines, tc.wantUndef) {
				t.Errorf("Undefines = %v, want %v", got.Undefines, tc.wantUndef)
			}
			if !reflect.DeepEqual(got.ForcedIncludes, tc.wantForce) {
				t.Errorf("ForcedIncludes = %v, want %v", got.ForcedIncludes, tc.wantForce)
			}
		})
	}
}

func TestParseCompdbAndDeterminism(t *testing.T) {
	entries, err := ParseCompdb([]byte(`[{"directory":".","file":"a.c","arguments":["cc","-c","a.c"]}]`))
	if err != nil || len(entries) != 1 {
		t.Fatalf("ParseCompdb valid arguments failed: entries=%v err=%v", entries, err)
	}
	if _, err := ParseCompdb([]byte("   \n\t  ")); err == nil {
		t.Fatalf("expected error on whitespace-only compdb")
	}

	path := compdbFixture(t, "compdb_cxx_mixed", "compile_commands.json")
	rep1, code1 := runCompdb(t, CompdbOptions{CompdbPath: path})
	rep2, code2 := runCompdb(t, CompdbOptions{CompdbPath: path})
	if code1 != 0 || code2 != 0 || !reflect.DeepEqual(rep1, rep2) {
		t.Fatalf("non-deterministic compdb output across runs: code=(%d,%d)", code1, code2)
	}

	// Verify dialect mismatch diagnostic pins exact relative file path.
	c23Path := compdbFixture(t, "compdb_c23_mixed", "compile_commands.json")
	c23Rep, c23Code := runCompdb(t, CompdbOptions{CompdbPath: c23Path})
	if c23Code != 1 || len(c23Rep.Diagnostics) != 1 || c23Rep.Diagnostics[0].File != "mixed/modern.c" {
		t.Fatalf("expected exact File=mixed/modern.c mismatch diag, got code=%d diags=%+v", c23Code, c23Rep.Diagnostics)
	}

	// Verify per-slice tartarus.<name>.json reconciliation in a multi-slice dir.
	dir := t.TempDir()
	writeFixtureFile(t, filepath.Join(dir, "mix", "a.c"), "int a(void) { return 1; }\n")
	writeFixtureFile(t, filepath.Join(dir, "mix", "b.cpp"), "int b() { return 2; }\n")
	writeFixtureFile(t, filepath.Join(dir, "mix", "tartarus.mix_c.json"), `{"schema_version":2,"compliance":"c99_strict"}`)
	writeFixtureFile(t, filepath.Join(dir, "compile_commands.json"), `[
	  {"directory":".","file":"mix/a.c","command":"cc -std=c23 -c mix/a.c"},
	  {"directory":".","file":"mix/b.cpp","command":"c++ -std=c++20 -c mix/b.cpp"}
	]`)
	mRep, mCode := runCompdb(t, CompdbOptions{CompdbPath: filepath.Join(dir, "compile_commands.json"), RootDir: dir})
	if mCode != 1 || len(compdbDiags(mRep, "T-L0-COMPDB-DIALECT")) != 1 {
		t.Fatalf("expected per-slice tartarus.mix_c.json reconciliation to fire T-L0-COMPDB-DIALECT, got code=%d diags=%+v", mCode, mRep.Diagnostics)
	}
}

// TestCompdbFeatureTestMacros (CP 8.44, Q39b): compile_commands.json imports
// reject feature-test macros for Tier 0 slices with T-L0-FEATURE-MACRO, while
// Tiers 1-3 keep their flags.
func TestCompdbFeatureTestMacros(t *testing.T) {
	t.Run("tier0_rejected", func(t *testing.T) {
		dir := t.TempDir()
		writeFixtureFile(t, filepath.Join(dir, "core", "a.c"), "int a(void) { return 1; }\n")
		writeFixtureFile(t, filepath.Join(dir, "core", "tartarus.json"), `{"schema_version":2,"compliance":"portable"}`)
		writeFixtureFile(t, filepath.Join(dir, "compile_commands.json"), `[
		  {"directory":".","file":"core/a.c","command":"cc -std=c89 -D_POSIX_C_SOURCE=200809L -Wp,-D__STDC_WANT_LIB_EXT1__=1 -Xpreprocessor -D_GNU_SOURCE -c core/a.c"}
		]`)
		rep, code := runCompdb(t, CompdbOptions{CompdbPath: filepath.Join(dir, "compile_commands.json"), RootDir: dir})
		if code != 1 {
			t.Fatalf("Tier 0 compdb with feature-test macros exit = %d, want 1 (diags=%+v)", code, rep.Diagnostics)
		}
		fms := compdbDiags(rep, contract.FeatureMacroRuleID)
		if len(fms) != 3 {
			t.Fatalf("got %d %s diagnostics, want 3: %+v", len(fms), contract.FeatureMacroRuleID, rep.Diagnostics)
		}
		for _, want := range []string{"_POSIX_C_SOURCE", "__STDC_WANT_LIB_EXT1__", "_GNU_SOURCE"} {
			found := false
			for _, d := range fms {
				if strings.Contains(d.Message, want) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("missing %s diagnostic for %q in %+v", contract.FeatureMacroRuleID, want, fms)
			}
		}
	})

	t.Run("tier1_kept", func(t *testing.T) {
		dir := t.TempDir()
		writeFixtureFile(t, filepath.Join(dir, "tier1", "a.c"), "int a(void) { return 1; }\n")
		writeFixtureFile(t, filepath.Join(dir, "tier1", "tartarus.json"), `{"schema_version":2,"compliance":"c11_strict","compliance_reason":"uses C11 and POSIX"}`)
		writeFixtureFile(t, filepath.Join(dir, "compile_commands.json"), `[
		  {"directory":".","file":"tier1/a.c","command":"cc -std=c11 -D_POSIX_C_SOURCE=200809L -D_GNU_SOURCE -c tier1/a.c"}
		]`)
		rep, code := runCompdb(t, CompdbOptions{CompdbPath: filepath.Join(dir, "compile_commands.json"), RootDir: dir})
		if code != 0 {
			t.Fatalf("Tier 1 compdb with feature-test macros exit = %d, want 0 (diags=%+v)", code, rep.Diagnostics)
		}
		if fms := compdbDiags(rep, contract.FeatureMacroRuleID); len(fms) != 0 {
			t.Fatalf("Tier 1 compdb must not emit %s: %+v", contract.FeatureMacroRuleID, fms)
		}
		s := sliceForGroup(t, rep, "tier1")
		if !hasString(s.Defines, "_POSIX_C_SOURCE=200809L") || !hasString(s.Defines, "_GNU_SOURCE") {
			t.Fatalf("Tier 1 compdb must preserve feature-test defines, got %v", s.Defines)
		}
	})
}
