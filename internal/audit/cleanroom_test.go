package audit

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func TestCleanRoomEvidenceAudit(t *testing.T) {
	root := filepath.Join("..", "..")

	repOK := BuildCleanRoom(CleanRoomInputs{
		SliceDir: filepath.Join(root, "testdata", "cleanroom_ok"),
	})
	if repOK.Status != "pass" {
		t.Fatalf("expected cleanroom_ok to pass, got %s: %+v", repOK.Status, repOK.Diagnostics)
	}

	repSpec := BuildCleanRoom(CleanRoomInputs{
		SliceDir: filepath.Join(root, "testdata", "negative", "90_cleanroom_spec_code"),
	})
	if repSpec.Status == "pass" || !hasRule(repSpec, "T-L0-CLEANROOM-SPEC") {
		t.Fatalf("expected 90_cleanroom_spec_code to fail T-L0-CLEANROOM-SPEC, got %+v", repSpec.Diagnostics)
	}

	cloneDir := filepath.Join(root, "testdata", "negative", "91_cleanroom_similarity_clone")
	repSim := BuildCleanRoom(CleanRoomInputs{
		SliceDir:     cloneDir,
		UpstreamPath: filepath.Join(cloneDir, "upstream.c"),
	})
	if repSim.Status == "pass" || !hasRule(repSim, "T-L0-CLEANROOM-SIMILARITY") {
		t.Fatalf("expected 91_cleanroom_similarity_clone to fail T-L0-CLEANROOM-SIMILARITY, got %+v", repSim.Diagnostics)
	}

	repEv := BuildCleanRoom(CleanRoomInputs{
		SliceDir: filepath.Join(root, "testdata", "negative", "92_cleanroom_missing_evidence"),
	})
	if repEv.Status == "pass" || !hasRule(repEv, "T-L0-CLEANROOM-EVIDENCE") {
		t.Fatalf("expected 92_cleanroom_missing_evidence to fail T-L0-CLEANROOM-EVIDENCE, got %+v", repEv.Diagnostics)
	}

	// Verify every clean-room report validates against schemas/report.v2.json.
	schema, err := diag.LoadSchemaFile(filepath.Join(root, "schemas", "report.v2.json"))
	if err != nil {
		t.Fatalf("load report.v2.json: %v", err)
	}
	for name, rep := range map[string]*diag.Report{
		"cleanroom_ok": repOK,
		"spec_code":    repSpec,
		"sim_clone":    repSim,
		"missing_ev":   repEv,
	} {
		raw, err := json.Marshal(rep)
		if err != nil {
			t.Fatalf("%s marshal: %v", name, err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s unmarshal: %v", name, err)
		}
		if errs := diag.ValidateJSON(schema, doc); len(errs) != 0 {
			t.Fatalf("%s failed report.v2.json schema validation: %v", name, errs)
		}
	}
}

func hasRule(rep *diag.Report, id string) bool {
	for _, d := range rep.Diagnostics {
		if d.RuleID == id {
			return true
		}
	}
	return false
}
