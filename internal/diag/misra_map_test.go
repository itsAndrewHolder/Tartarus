package diag

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// legacyCppcheckID builds a Cppcheck MISRA addon ID for tests; only this file
// and misra_map.go spell the addon's legacy prefix.
func legacyCppcheckID(num string) string {
	return cppcheckLegacyPrefix + num
}

// TestRekeyLegacyIDs (CP 2.8): addon IDs come out with MISRA C:2025 numbers;
// non-C90 guidelines are dropped.
func TestRekeyLegacyIDs(t *testing.T) {
	for in, want := range map[string]string{
		"11.7": "T-MISRA-11.4", "17.6": "T-MISRA-17.5", "21.1": "T-MISRA-20.15",
		"21.2": "T-MISRA-5.10", "1.2": "T-MISRA-DIR-1.2", "10.8": "T-MISRA-10.8", "17.2": "T-MISRA-17.2",
	} {
		if got, _, _ := TranslateCppcheckID(legacyCppcheckID(in), "msg"); got != want {
			t.Errorf("addon %s -> %s, want %s", in, got, want)
		}
	}
	for _, in := range []string{"9.4", "18.8"} {
		if _, ok := legacyToC2025(legacyCppcheckID(in)); ok {
			t.Errorf("addon %s must not apply to C90", in)
		}
		if !IsMisraNotApplicable(legacyCppcheckID(in)) {
			t.Errorf("addon %s findings must be dropped as not applicable to C90", in)
		}
	}
	// CP 2.11: suppression is derived from the GRP (TestSuppressedDerivedFromGRP).
	for _, in := range []string{"8.4", "10.3", "11.7", "17.2", "15.1", "1.1", "1.2"} {
		if IsSuppressedMisraID(legacyCppcheckID(in)) {
			t.Errorf("addon %s must not be suppressed", in)
		}
	}
	if IsSuppressedMisraID("variableScope") {
		t.Error("non-MISRA ids are never suppressed by this list")
	}
	if _, ok := legacyToC2025("misra-config"); ok {
		t.Error("misra-config is not a guideline")
	}
	// Explain resolves 2025 ids and old addon-numbered ids alike.
	for in, want := range map[string]string{"T-MISRA-11.4": "T-MISRA-11.4", "T-MISRA-11.7": "T-MISRA-11.4", "T-MISRA-DIR-1.2": "T-MISRA-DIR-1.2"} {
		if doc, ok := LookupRule(in); !ok || doc.ID != want {
			t.Errorf("LookupRule(%s) = %q, %v; want %s", in, doc.ID, ok, want)
		}
	}
	// Every map entry is keyed by its own 2025 number.
	for k, tr := range cppcheckLegacyInputs {
		if tr.RuleID != misraOutputID(k) {
			t.Errorf("entry %s carries %s", k, tr.RuleID)
		}
	}
}

// sha256Token matches a SHA-256 digest written as 64 lowercase hex digits.
// A digest is never prose, and a generated one (internal/gates/closure_gen.go)
// can contain "2012" by chance (CP 8.21, Andrew: "Skip digests only").
var sha256Token = regexp.MustCompile(`\b[0-9a-f]{64}\b`)

// mentions2012 reports whether b mentions 2012 outside SHA-256 digests.
func mentions2012(b []byte) bool {
	return bytes.Contains(sha256Token.ReplaceAll(b, nil), []byte("2012"))
}

func TestMentions2012IgnoresOnlyDigests(t *testing.T) {
	for _, c := range []struct {
		text string
		want bool
	}{
		{`"layer1": "18c1a253400cfea120d2012cfed135fe3ab5a67729535d1e8c5b2592e0296fea",`, false},
		{"// MISRA C:2012 Rule 17.7", true},
		{`id := "misra-c2012-17.7"`, true},
		{"2012", true},
		{`"18c1a253400cfea120d2012cfed135fe3ab5a67729535d1e8c5b2592e0296fe"`, true},   // 63 digits: not a digest
		{`"18c1a253400cfea120d2012cfed135fe3ab5a67729535d1e8c5b2592e0296feaa"`, true}, // 65 digits: not a digest
		{`"18C1A253400CFEA120D2012CFED135FE3AB5A67729535D1E8C5B2592E0296FEA"`, true},  // upper case: not ours
		{"18c1a253400cfea120d2012cfed135fe3ab5a67729535d1e8c5b2592e0296fea MISRA C:2012", true},
	} {
		if got := mentions2012([]byte(c.text)); got != c.want {
			t.Errorf("mentions2012(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

// TestNoC2012InUserFacingText (CP 2.8): outside the adapter and its test, no
// Go source and no registered rule text mentions 2012 (SHA-256 digests aside).
func TestNoC2012InUserFacingText(t *testing.T) {
	root := filepath.Join("..", "..")
	re := regexp.MustCompile(`2012`) // rule text and docs: no digest exception
	for _, dir := range []string{"internal", "cmd"} {
		_ = filepath.Walk(filepath.Join(root, dir), func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.Contains(filepath.Base(p), "misra_map") {
				return nil
			}
			b, rerr := os.ReadFile(p)
			if rerr == nil && mentions2012(b) {
				t.Errorf("%s mentions 2012", p)
			}
			return nil
		})
	}
	for _, r := range AllRules() {
		for _, f := range []string{r.ID, r.Summary, r.Rationale, r.Hint, r.Example, r.NoMechanicalFix} {
			if re.MatchString(f) {
				t.Errorf("rule %s text mentions 2012: %q", r.ID, f)
			}
		}
	}
	for _, n := range []string{"11.7", "10.8", "99.9", "9.4", "18.8"} {
		id, desc, hint := TranslateCppcheckID(legacyCppcheckID(n), "m")
		if re.MatchString(id + desc + hint) {
			t.Errorf("translated addon %s output mentions 2012: %s %s %s", n, id, desc, hint)
		}
	}
	rulesDocPath := filepath.Join(root, "docs", "rules.md")
	b, err := os.ReadFile(rulesDocPath)
	if err != nil {
		t.Fatalf("read %s: %v", rulesDocPath, err)
	}
	if re.Match(b) {
		t.Errorf("docs/rules.md mentions 2012")
	}

	skillPath := filepath.Join(root, "skills", "tartarus", "SKILL.md")
	sb, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("read %s: %v", skillPath, err)
	}
	s := string(sb)
	const begin = "<!-- BEGIN GENERATED: skill-commands"
	const end = "<!-- END GENERATED: skill-commands -->"
	bi := strings.Index(s, begin)
	if bi < 0 {
		t.Errorf("%s missing begin marker %q", skillPath, begin)
	} else {
		ei := strings.Index(s[bi:], end)
		if ei < 0 {
			t.Errorf("%s missing end marker %q", skillPath, end)
		} else if re.MatchString(s[bi : bi+ei]) {
			t.Errorf("skills/tartarus/SKILL.md generated command block mentions 2012")
		}
	}
}

// TestSuppressedDerivedFromGRP (CP 2.11, Q39): an addon finding is silenced
// exactly when the GRP's Tier 0 category for its guideline is Disapplied;
// 8.7 is silenced only for identifiers the slice header exports.
func TestSuppressedDerivedFromGRP(t *testing.T) {
	res, err := misra.Tier0()
	if err != nil {
		t.Fatal(err)
	}
	disapplied := map[string]bool{}
	for id, r := range res {
		if r.Tier0 == misra.CatDisapplied {
			disapplied[id] = true
		}
	}
	for _, id := range []string{"Rule 15.5", "Rule 19.2", "Rule 8.7"} {
		if !disapplied[id] {
			t.Errorf("GRP must Disapply %s", id)
		}
	}
	for id, r := range res {
		n := strings.TrimPrefix(id, "Rule ")
		raw := cppcheckLegacyPrefix + n
		for legacy, c2025 := range legacyRenumbered {
			if c2025 == n {
				raw = cppcheckLegacyPrefix + legacy
			}
		}
		if got, ok := legacyToC2025(raw); !ok || got != n {
			continue // no addon input reports this guideline
		}
		if got := IsSuppressedMisraID(raw); got != (r.Tier0 == misra.CatDisapplied) {
			t.Errorf("%s (%s): suppressed=%v, Tier 0 category %s", id, raw, got, r.Tier0)
		}
	}
	for _, n := range []string{"15.1", "1.1", "1.2", "8.4"} {
		if IsSuppressedMisraID(legacyCppcheckID(n)) {
			t.Errorf("addon %s must not be silenced (not Disapplied in the GRP)", n)
		}
	}
	if MisraDisappliedScope(legacyCppcheckID("8.7")) == "" || MisraDisappliedScope(legacyCppcheckID("15.5")) != "" {
		t.Error("8.7 must carry its GRP scope; 15.5 must not")
	}

	dir := t.TempDir()
	mustWrite := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("rb.h", "/* rb_helper is private */\nt_u32 rb_count(void);\n")
	mustWrite("rb.c", "t_u32 rb_count(void)\n{\n    return rb_helper();\n}\nt_u32 rb_helper(void)\n{\n    return 0;\n}\n")
	xml := `<?xml version="1.0"?><results version="2"><errors>
<error id="` + legacyCppcheckID("8.7") + `" severity="style" msg="x"><location file="rb.c" line="1" column="7"/></error>
<error id="` + legacyCppcheckID("8.7") + `" severity="style" msg="x"><location file="rb.c" line="5" column="7"/></error>
</errors></results>`
	ds, err := ParseCppcheckXMLForSlice("L1-cppcheck-misra", dir, "rb.h", xml)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || ds[0].RuleID != "T-MISRA-8.7" || ds[0].Line != 5 {
		t.Fatalf("8.7 must be dropped for the header export rb_count and kept for rb_helper, got %+v", ds)
	}
}

// TestMisraMapCoversAddonRules (CP 8.16): every rule number the addon
// implements (docs/misra/cppcheck-addon-rules.txt) has a map entry in
// Tartarus's own words, or a written n/a reason that matches the drop list.
func TestMisraMapCoversAddonRules(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "misra", "cppcheck-addon-rules.txt"))
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		seen++
		fields := strings.Fields(line)
		num := fields[0]
		id, applicable := legacyToC2025(num)
		if len(fields) > 1 && fields[1] == "n/a:" {
			if applicable || !legacyNotC90[num] {
				t.Errorf("%s: n/a line must match the not-C90 drop list", num)
			}
			continue
		}
		if !applicable {
			t.Errorf("%s: dropped by the map but has no n/a reason", num)
			continue
		}
		if len(fields) == 3 && fields[1] == "->" {
			if want := strings.Join(fields[2:], " "); want != id {
				t.Errorf("%s: file says -> %s, map renumbers to %s", num, want, id)
			}
		} else if len(fields) == 4 && fields[1] == "->" {
			if want := fields[2] + " " + fields[3]; want != id {
				t.Errorf("%s: file says -> %s, map renumbers to %s", num, want, id)
			}
		} else if len(fields) != 1 {
			t.Errorf("%s: malformed line %q", num, line)
		} else if id != num {
			t.Errorf("%s: map renumbers to %s but the file has no '->'", num, id)
		}
		tr, ok := cppcheckLegacyInputs[id]
		if !ok {
			t.Errorf("addon %s (2025 %s) has no map entry", num, id)
			continue
		}
		if tr.RuleID != misraOutputID(id) || strings.TrimSpace(tr.Desc) == "" || strings.TrimSpace(tr.Hint) == "" {
			t.Errorf("addon %s: entry %+v needs the output id, a description and a hint", num, tr)
		}
	}
	if seen < 100 {
		t.Fatalf("only %d addon rule numbers listed; the inventory looks truncated", seen)
	}
}

// TestMisraMapCannedXML (CP 8.16): a canned Cppcheck finding for each entry
// added by CP 8.16 comes out as T-MISRA-<2025> with a non-empty hint; a
// guideline the GRP disapplies is dropped, and still translates on request.
func TestMisraMapCannedXML(t *testing.T) {
	added := []string{"1.2", "1.4", "3.1", "3.2", "4.1", "4.2", "8.1", "8.6", "8.10", "8.14", "9.5", "10.2", "10.5",
		"11.1", "11.2", "13.1", "14.1", "15.1", "15.5", "17.1", "17.3", "18.7", "19.2", "20.1", "20.2", "20.3", "20.8",
		"20.9", "20.11", "20.12", "20.13", "20.14", "21.1", "21.2", "21.11", "21.12", "21.14", "21.15", "21.16", "21.19",
		"21.20", "21.21", "22.5", "22.7", "22.8", "22.9", "22.10"}
	for _, num := range added {
		id, _ := legacyToC2025(num)
		want := misraOutputID(id)
		xml := `<?xml version="1.0"?><results version="2"><errors>
<error id="` + legacyCppcheckID(num) + `" severity="style" msg="addon text"><location file="s.c" line="3" column="1"/></error>
</errors></results>`
		ds, err := ParseCppcheckXML("L1-cppcheck-misra", xml)
		if err != nil {
			t.Fatal(err)
		}
		gotID, desc, hint := TranslateCppcheckID(legacyCppcheckID(num), "addon text")
		if gotID != want || hint == "" || strings.Contains(desc, "Strict C safety rule violation") {
			t.Errorf("addon %s: translate -> %q %q %q, want %s with own wording and a hint", num, gotID, desc, hint, want)
		}
		if IsSuppressedMisraID(legacyCppcheckID(num)) {
			if len(ds) != 0 {
				t.Errorf("addon %s is disapplied in the GRP but produced %+v", num, ds)
			}
			continue
		}
		if len(ds) != 1 || ds[0].RuleID != want || strings.TrimSpace(ds[0].Hint) == "" {
			t.Errorf("addon %s: got %+v, want one %s with a hint", num, ds, want)
		}
	}
}
