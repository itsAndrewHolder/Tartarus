package gates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImplProfile (CP 2.10): docs/impl holds the probed profile
// (profile.json) and one generated doc per probed lane; every probed value
// appears in its lane's doc, the docs match what RenderImplDoc writes, and
// the trace parser needs every probe key.
func TestImplProfile(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "impl")
	b, err := os.ReadFile(filepath.Join(dir, "profile.json"))
	if err != nil {
		t.Fatalf("%v: run `tartarus doctor --impl-profile --write-docs docs/impl`", err)
	}
	var prof ImplProfile
	if err := json.Unmarshal(b, &prof); err != nil {
		t.Fatal(err)
	}
	if prof.Schema != ImplProfileSchema {
		t.Errorf("profile schema %d, want %d", prof.Schema, ImplProfileSchema)
	}
	specs := implLanes()
	if len(prof.Lanes) != len(specs) {
		t.Fatalf("profile has %d lanes, the lane table %d", len(prof.Lanes), len(specs))
	}
	docs := map[string]bool{}
	for i, l := range prof.Lanes {
		if l.Lane != specs[i].Lane || l.Gate != specs[i].Gate {
			t.Errorf("lane %d is %s/%s, want %s/%s", i, l.Lane, l.Gate, specs[i].Lane, specs[i].Gate)
		}
		if l.Error != "" {
			t.Errorf("%s: committed profile records a probe failure: %s", l.Lane, l.Error)
		}
		path := filepath.Join(dir, ImplDocName(l.Lane))
		if l.Values == nil {
			if l.NotProbed == "" {
				t.Errorf("%s: neither values nor a not-probed reason", l.Lane)
			}
			if _, err := os.Stat(path); err == nil {
				t.Errorf("%s: not probed but %s exists", l.Lane, path)
			}
			continue
		}
		docs[ImplDocName(l.Lane)] = true
		doc, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", l.Lane, err)
			continue
		}
		if string(doc) != RenderImplDoc(l) {
			t.Errorf("%s is out of date: run `tartarus doctor --impl-profile --write-docs docs/impl`", path)
		}
		if !strings.Contains(string(doc), ExtNameDeclaration) {
			t.Errorf("%s lacks the external-identifier declaration", path)
		}
		rows := map[string]string{}
		for _, line := range strings.Split(string(doc), "\n") {
			cells := strings.Split(line, " | ")
			if len(cells) == 4 && strings.HasPrefix(cells[1], "`") {
				rows[strings.Trim(cells[1], "`")] = cells[2]
			}
		}
		for _, it := range implItems() {
			if got, want := rows[it.Slug], it.Value(l.Values); got != want {
				t.Errorf("%s: row %s = %q, probed value %q", l.Lane, it.Slug, got, want)
			}
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") && !docs[e.Name()] {
			t.Errorf("docs/impl/%s belongs to no probed lane", e.Name())
		}
	}

	// The parser turns probe lines into values and refuses partial output.
	lines := []string{
		"T_DIFF:char_bits=8", "T_DIFF:char_min=-128", "T_DIFF:short_size=2", "T_DIFF:int_size=2",
		"T_DIFF:long_size=4", "T_DIFF:pointer_size=4", "T_DIFF:size_t_size=2",
		"T_DIFF:shift_neg8_right1=-4", "T_DIFF:div_neg7_by2=-3", "T_DIFF:mod_neg7_by2=-1",
		"T_DIFF:long_align=2", "T_DIFF:pointer_align=2", "T_DIFF:first_byte_of_0x01020304=1",
		"T_DIFF:float_available=0", "T_DIFF:ext_name_31_distinct=1", "T_DIFF:ext_name_31_case_distinct=0",
	}
	v, err := ParseImplTrace(lines)
	if err != nil {
		t.Fatal(err)
	}
	if v.IntWidth != 16 || v.LongWidth != 32 || !v.CharSigned || v.ByteOrder != "big-endian" ||
		v.DivRounding.Mode != "toward zero" || v.ExtNameSignificance.Significant != 31 || v.ExtNameSignificance.CaseSensitive ||
		v.FloatAvailable || v.MaxAlign != 2 {
		t.Errorf("parsed %+v", *v)
	}
	if !strings.Contains(RenderImplDoc(ImplLane{Lane: "x", Values: v}), "does NOT meet it") {
		t.Error("a case-folding lane must be called out in its doc")
	}
	if _, err := ParseImplTrace(lines[1:]); err == nil {
		t.Error("output without char_bits must be refused")
	}
	withFloat := append(append([]string{}, lines[:len(lines)-3]...), "T_DIFF:float_available=1",
		"T_DIFF:ext_name_31_distinct=1", "T_DIFF:ext_name_31_case_distinct=1")
	if _, err := ParseImplTrace(withFloat); err == nil {
		t.Error("float_available=1 without the float keys must be refused")
	}
}
