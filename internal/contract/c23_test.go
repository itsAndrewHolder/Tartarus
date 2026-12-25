package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loadEdited loads a copy of testdata/<fixture> whose manifest has been edited.
// The unedited copy must load, so an error afterwards comes from the edit.
func loadEdited(t *testing.T, fixture string, edit func(map[string]any)) error {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "slice")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "testdata", fixture))); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(dir); err != nil {
		t.Fatalf("testdata/%s does not load before the edit: %v", fixture, err)
	}
	path := filepath.Join(dir, ManifestFilename)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	if data, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = LoadManifest(dir)
	return err
}

// TestC23RejectsMisraClaim (CP 4.4, CP 9.13c): a slice of a tier MISRA C:2025
// does not cover is refused for claiming conformance, and says why. Until
// CP 9.13c this test wrote a manifest whose files did not exist, and the
// loader ignored every key it did not know, the claim included.
func TestC23RejectsMisraClaim(t *testing.T) {
	flag, pedantic := StdFlag(&Manifest{Compliance: ComplianceC23Strict})
	if flag != "-std=c23" || !pedantic {
		t.Fatalf("StdFlag(c23_strict) = (%q, %v), want (-std=c23, true)", flag, pedantic)
	}
	for _, tc := range []struct {
		name, fixture, key string
		value              any
		want               []string
	}{
		{"c23", "dialect_c23", "misra_claim", "MISRA C:2025", []string{`"misra_claim"`, `"c23_strict" can make no MISRA claim`, "C23 is outside MISRA C:2025"}},
		{"c23 other spelling", "dialect_c23", "Claim", "MISRA C:2025", []string{`"Claim"`, `"c23_strict" can make no MISRA claim`}},
		{"c23 floor", "dialect_c23", "misra_floor", true, []string{`"misra_floor"`, "C23 is outside MISRA C:2025"}},
		{"cxx", "dialect_cxx17", "misra_claim", "MISRA C:2025", []string{`"cxx17_strict" can make no MISRA claim`, "does not cover C++"}},
		{"covered tier", "floor_c99", "misra_claim", "MISRA C:2025", []string{`"misra_claim"`, "computed from the compliance tier"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := loadEdited(t, tc.fixture, func(m map[string]any) { m[tc.key] = tc.value })
			if err == nil {
				t.Fatalf("key %q was accepted", tc.key)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not say %q", err, w)
				}
			}
			if strings.Contains(err.Error(), "unknown field") {
				t.Errorf("refused as an unknown key, not as a claim: %v", err)
			}
		})
	}

	// testdata/dialect_c23/ exercises the constructs CP 4.4 step 8 names,
	// except typeof: the scanner counts it as a GNU extension, so a c23_strict
	// file that uses it fails T-STAMP-UNJUSTIFIED (its text says so).
	src := ""
	for _, f := range []string{"d23.h", "d23.c"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dialect_c23", f))
		if err != nil {
			t.Fatalf("read testdata/dialect_c23/%s: %v", f, err)
		}
		src += string(b)
	}
	for _, tok := range []string{"nullptr", "constexpr", "[[maybe_unused]]", "0b1010U", "1'000U", "bool", "true", "false"} {
		if !strings.Contains(src, tok) {
			t.Errorf("testdata/dialect_c23 missing C23 construct %q", tok)
		}
	}
}

// TestManifestUnknownKeyRefused (CP 9.13c): a misspelled key is an error at
// any depth, never a limit that is silently absent.
func TestManifestUnknownKeyRefused(t *testing.T) {
	for name, edit := range map[string]func(map[string]any){
		`unknown field "stack_buget"`:        func(m map[string]any) { m["stack_buget"] = 64 },
		`"Proof_Gaps" is written proof_gaps`: func(m map[string]any) { m["Proof_Gaps"] = []any{} },
		`"Expr" is written expr`:             func(m map[string]any) { m["static_checks"] = []any{map[string]any{"Expr": "1", "why": "w"}} },
		`unknown field "wehn"`:               func(m map[string]any) { m["static_checks"] = []any{map[string]any{"expr": "1", "why": "w", "wehn": 1}} },
	} {
		if err := loadEdited(t, "dialect_c23", edit); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("err = %v, want %s", err, name)
		}
	}
}
