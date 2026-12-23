package diag

import (
	"os"
	"path/filepath"
	"testing"
)

// Found while CP 9.13h read the rows of
// docs/v0.4.0/research/guard-holes-2026-12-22.md: any word of the public header
// counted as an export, so a private function named like a parameter, a member
// or a type lost its finding.
func TestOnlyADeclarationIsAnExport(t *testing.T) {
	header := "#ifndef S_H\n#define S_H\ntypedef struct s_pair { int left; int right; } s_pair;\n" +
		"extern int s_total;\nextern const int s_table[4];\nint s_api(int count, s_pair *out);\n#endif\n"
	for name, want := range map[string]int{"count": 1, "left": 1, "s_pair": 1, "out": 1, "s_api": 0, "s_total": 0, "s_table": 0} {
		dir := t.TempDir()
		for file, text := range map[string]string{"s.h": header, "s.c": "int " + name + "(void)\n"} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		xml := `<results version="2"><errors><error id="` + legacyCppcheckID("8.7") + `" severity="style" msg="x"><location file="s.c" line="1" column="5"/></error></errors></results>`
		ds, err := ParseCppcheckXMLForSlice("L1-cppcheck-misra", dir, "s.h", xml)
		if err != nil || len(ds) != want {
			t.Errorf("%s: %d findings, want %d: %v", name, len(ds), want, err)
		}
	}
}

// Row 2: an answer without a result, or with half of one, is no answer.
func TestCppcheckAnswerMustBeWhole(t *testing.T) {
	for _, xml := range []string{"", "hello", `<?xml version="1.0"?><results version="2"><errors>`} {
		if _, err := ParseCppcheckXML("L1-cppcheck-misra", xml); err == nil {
			t.Errorf("%q was taken for an answer", xml)
		}
	}
	if ds, err := ParseCppcheckXML("L1-cppcheck-misra", `<results version="2"><errors/></results>`); err != nil || len(ds) != 0 {
		t.Errorf("an empty answer: %+v %v", ds, err)
	}
}
