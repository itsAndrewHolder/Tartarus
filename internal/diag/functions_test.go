package diag

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestFunctionProofs (CP 9.13l): the three numbers add up, an unknown word
// counts as nothing, and the report has them in both forms.
func TestFunctionProofs(t *testing.T) {
	p := &FunctionProofs{Exported: 4, Duties: []CallerDuty{{Function: "s_at", File: "s.c", Line: 7, Condition: "i < S_COUNT"}}}
	p.Add("s_at", ProvedEveryInput, "")
	p.Add("s_sum", ProvedTestValues, "v points to an object that the function reads")
	p.Add("s_ref", ProvedNothing, "no answer within 30s")
	p.Add("s_odd", "surely", "a word that nobody knows")
	if p.EveryInput != 1 || p.TestValues != 1 || p.NotAtAll != 2 || p.EveryInput+p.TestValues+p.NotAtAll != p.Exported {
		t.Errorf("%+v", p)
	}
	if len(p.Gaps) != 3 || p.Gaps[2].Proved != ProvedNothing {
		t.Errorf("gaps: %+v", p.Gaps)
	}
	rep := Report{Status: StatusPass, Phase: PhaseVerify, Gates: []GateResult{{Name: "L5-cbmc", Status: StatusSkipped, Summary: "x", Functions: p}}}
	Stamp(&rep)
	text := rep.FormatHuman()
	for _, want := range []string{
		"functions: 4 exported: 1 proved for every input (64-bit model), 1 for the tests' values only, 2 not at all\n",
		"duty of the caller: s_at: i < S_COUNT (s.c:7)\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	schema, err := LoadSchemaFile(filepath.Join("..", "..", "schemas", "report.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if errs := ValidateJSON(schema, doc); len(errs) != 0 {
		t.Errorf("schemas/report.v2.json: %v", errs)
	}
}
