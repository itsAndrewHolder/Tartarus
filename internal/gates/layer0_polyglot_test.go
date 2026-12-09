package gates

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestTier0HeaderExternC(t *testing.T) {
	dir := t.TempDir()
	const header = "sample.h"
	body := "#ifndef SAMPLE_H\n#define SAMPLE_H\n#ifdef __cplusplus\nextern \"C\" {\n}\n#endif\n#endif\n"
	if err := os.WriteFile(filepath.Join(dir, header), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}

	m := &contract.Manifest{Header: header, Mode: "greenfield", Triage: "tartarus_core"}
	if d := tier0HeaderExternC(dir, m); d == nil || d.Line != 4 || d.RuleID != "T-L0-HEADER-POLYGLOT" {
		t.Fatalf("portable Tier 0 diagnostic = %+v", d)
	}

	m.Triage = "foreign_quarantine"
	if d := tier0HeaderExternC(dir, m); d != nil {
		t.Fatalf("foreign quarantine diagnostic = %+v", d)
	}
}
