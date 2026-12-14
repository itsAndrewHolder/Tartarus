package contract

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaintSanitizers(t *testing.T) {
	base := filepath.Join("..", "..", "testdata", "misra25", "d4_14")
	m, err := LoadManifest(filepath.Join(base, "pos_listed_sanitizer"))
	if err != nil {
		t.Fatal(err)
	}
	hash, err := m.CanonicalHash()
	if err != nil {
		t.Fatal(err)
	}
	m.TaintSanitizers = nil
	plain, err := m.CanonicalHash()
	if err != nil || plain == hash {
		t.Fatalf("sanitizer not hashed: %v", err)
	}
	if _, err := LoadManifest(filepath.Join(base, "neg_bad_sanitizer_name")); err == nil || ManifestRuleID(err) != "T-L0-MANIFEST" || !strings.Contains(err.Error(), "missing_check") {
		t.Fatalf("bad name: %v", err)
	}

	dir := t.TempDir()
	m.Deps = nil
	header := "/* void comment(void); */\n#define macro(x) x\nextern int variable;\ntypedef int alias(int);\nstatic int f(void) { return called(); }\n"
	for i := 0; i < 65; i++ {
		name := fmt.Sprintf("check_%d", i)
		header += "extern int\n" + name + "(int);\n"
		m.TaintSanitizers = append(m.TaintSanitizers, name)
	}
	if err := os.WriteFile(filepath.Join(dir, m.Header), []byte(header), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.validateSanitizers(dir, true); err == nil || !strings.Contains(err.Error(), "check_64") {
		t.Fatalf("65 names: %v", err)
	}
	m.TaintSanitizers = m.TaintSanitizers[:64]
	if err := m.validateSanitizers(dir, true); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"check_1", "bad-name", "0bad", "comment", "macro", "variable", "alias", "called"} {
		m.TaintSanitizers[0] = bad
		if err := m.validateSanitizers(dir, true); err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("bad entry %q: %v", bad, err)
		}
	}
	for _, bad := range []string{"null", "42", "[false]"} {
		if json.Unmarshal([]byte(bad), &m.TaintSanitizers) == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
