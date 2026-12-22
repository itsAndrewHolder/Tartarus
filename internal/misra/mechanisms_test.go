package misra

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	misradoc "github.com/itsAndrewHolder/Tartarus/docs/misra"
)

// TestMechanismRefsResolve (CP 2.14, Q39): every checkpoint a mechanism
// names exists in the checkpoint index, every guideline it meets exists in
// the facts table and applies to C90, every row has reasoning, and no
// permit, deviation or DP-prefixed identifier appears outside the free-text
// replaces_removed_scheme field.
func TestMechanismRefsResolve(t *testing.T) {
	ms, err := LoadMechanisms()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 8 {
		t.Fatalf("catalogue has %d rows, want at least 8", len(ms))
	}
	idx, err := os.ReadFile(filepath.Join("..", "..", "docs", "v0.4.0", "checkpoints", "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\| (\d+\.\d+[a-z]?) \|`).FindAllStringSubmatch(string(idx), -1) {
		ids[m[1]] = true
	}
	tb, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	forbidden := regexp.MustCompile(`(?i)permit|deviat|\bDP[-_0-9A-Z]`)
	kinds := map[string]bool{EvidenceStatic: true, "static-undecidable": true, EvidenceDynamic: true,
		EvidenceFormal: true, EvidenceReview: true, EvidenceCompiler: true}
	seen := map[string]bool{}
	for _, m := range ms {
		if m.ID == "" || seen[m.ID] {
			t.Errorf("empty or duplicate id %q", m.ID)
		}
		seen[m.ID] = true
		if strings.TrimSpace(m.Need) == "" || strings.TrimSpace(m.Mechanism) == "" || strings.TrimSpace(m.ComplianceReasoning) == "" {
			t.Errorf("%s: need, mechanism and compliance_reasoning are required", m.ID)
		}
		// CP 2.14: banned loopholes "where applicable": every mechanism but the
		// tagged variants, whose Tartarus rule is itself the ban.
		if (len(m.BannedLoopholes) == 0) != (m.ID == "mech-tagged-variants") {
			t.Errorf("%s: %d banned loopholes", m.ID, len(m.BannedLoopholes))
		}
		if len(m.BuiltByCheckpoint) == 0 || len(m.GuidelinesAvoided) == 0 {
			t.Errorf("%s: needs built_by_checkpoint and guidelines_avoided", m.ID)
		}
		for _, cp := range m.BuiltByCheckpoint {
			if !ids[cp] {
				t.Errorf("%s: checkpoint %q is not in checkpoints/index.md", m.ID, cp)
			}
		}
		for _, g := range m.GuidelinesAvoided {
			gl, ok := tb.Lookup(g)
			if !ok || !gl.AppliesTo.C90 {
				t.Errorf("%s: guideline %q is not a C90 guideline in the facts table", m.ID, g)
			}
		}
		if !kinds[m.EvidenceKind] {
			t.Errorf("%s: evidence_kind %q", m.ID, m.EvidenceKind)
		}
		fields := append([]string{m.ID, m.Need, m.Mechanism, m.ComplianceReasoning, m.EvidenceKind},
			append(m.BannedLoopholes, m.GuidelinesAvoided...)...)
		for _, f := range fields {
			if forbidden.MatchString(f) {
				t.Errorf("%s: %q names a permit or deviation (only replaces_removed_scheme may)", m.ID, f)
			}
		}
	}
	// No field may be named for one either: the raw JSON, minus the
	// replaces_removed_scheme key and its values, has no such word.
	raw := strings.ReplaceAll(string(misradoc.Mechanisms), `"replaces_removed_scheme"`, "")
	for _, m := range ms {
		if m.ReplacesRemovedScheme != "" {
			raw = strings.ReplaceAll(raw, m.ReplacesRemovedScheme, "")
		}
	}
	if loc := forbidden.FindStringIndex(raw); loc != nil {
		t.Errorf("mechanisms.json names a permit or deviation near %q", raw[max(0, loc[0]-30):min(len(raw), loc[1]+30)])
	}
}

// TestMechanismsMDInSync: docs/misra/mechanisms.md is generated from the
// JSON (scripts/gen-mechanisms.sh).
func TestMechanismsMDInSync(t *testing.T) {
	ms, err := LoadMechanisms()
	if err != nil {
		t.Fatal(err)
	}
	fresh := RenderMechanismsMD(ms)
	path := filepath.Join("..", "..", "docs", "misra", "mechanisms.md")
	if os.Getenv("TARTARUS_UPDATE_MECHANISMS") == "1" {
		if err := os.WriteFile(path, []byte(fresh), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: run scripts/gen-mechanisms.sh", err)
	}
	if string(onDisk) != fresh {
		t.Errorf("docs/misra/mechanisms.md is out of date: run scripts/gen-mechanisms.sh\n%s", diffHint(string(onDisk), fresh))
	}
}
