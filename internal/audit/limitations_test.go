package audit

import (
	"bytes"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// TestLimitations (CP 9.6): the weak-memory limitation is stated in every
// report, in the card's words, and names no tool Tartarus does not run.
func TestLimitations(t *testing.T) {
	list, err := LoadLimitations()
	if err != nil {
		t.Fatal(err)
	}
	lines := Limitations()
	weak := lines[0]
	if len(lines) != len(list) || !strings.HasPrefix(weak, "weak-memory: not model checked in v") ||
		!strings.HasSuffix(weak, "; ordering enforced statically") {
		t.Fatalf("Limitations() = %q, want the weak-memory line first", lines)
	}
	for _, l := range list {
		if l.Detail == "" || l.Owner == "" {
			t.Errorf("%s: detail and owner_checkpoint are required", l.ID)
		}
	}
	var buf bytes.Buffer
	WriteLimitations(&buf, lines)
	if got := buf.String(); got != "Limitation: "+weak+"\n" {
		t.Errorf("WriteLimitations = %q", got)
	}
	if r := BuildUB(&misra.UBLedger{}); len(r.Limitations) == 0 || r.Limitations[0] != weak {
		t.Errorf("UB report limitations = %q", r.Limitations)
	}
}
