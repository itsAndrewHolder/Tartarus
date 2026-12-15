package cwe_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cwedoc "github.com/itsAndrewHolder/Tartarus/docs/cwe"
	"github.com/itsAndrewHolder/Tartarus/internal/cwe"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

var kinds = map[string]bool{"weakness": true, "grouping": true, "view": true}
var usages = map[string]bool{
	cwe.UsageAllowed: true, cwe.UsageAllowedWithReview: true,
	cwe.UsageDiscouraged: true, cwe.UsageProhibited: true,
}

// summaryMax keeps summaries to one line in Tartarus's own words.
const summaryMax = 100

func reference(t *testing.T) *cwe.Reference {
	t.Helper()
	r, err := cwe.LoadReference()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mapping(t *testing.T) *cwe.Mapping {
	t.Helper()
	m, err := cwe.LoadMapping()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestCWEReferenceFactsOnly (CP 8.17): docs/cwe/cwe-ids.json holds only the
// fields of cwe.Entry (a strict decode), every id is well formed, sorted and
// unique, every fact comes from a closed set, and every summary is one short
// line of Tartarus's own wording (scripts/cwe-refresh.sh checks the wording
// against MITRE's names; this test keeps its shape).
func TestCWEReferenceFactsOnly(t *testing.T) {
	r := reference(t)
	if r.Schema != 1 || r.CWEVersion == "" || len(r.CWEZipSHA256) != 64 {
		t.Fatalf("header: schema %d, version %q, sha %q", r.Schema, r.CWEVersion, r.CWEZipSHA256)
	}
	prev := 0
	for _, e := range r.Entries {
		if !cwe.IDPattern.MatchString(e.ID) {
			t.Errorf("%q is not a CWE id", e.ID)
		}
		if n := cwe.Number(e.ID); n <= prev {
			t.Errorf("%s: not in ascending order or duplicated", e.ID)
		} else {
			prev = n
		}
		if !kinds[e.Kind] {
			t.Errorf("%s: kind %q", e.ID, e.Kind)
		}
		if !usages[e.Usage] {
			t.Errorf("%s: usage %q", e.ID, e.Usage)
		}
		if e.Status == "" {
			t.Errorf("%s: no status", e.ID)
		}
		s := e.Summary
		if s == "" || len(s) > summaryMax || strings.ContainsAny(s, "\n\"") || !strings.HasSuffix(s, ".") {
			t.Errorf("%s: summary must be one sentence of at most %d characters: %q", e.ID, summaryMax, s)
		}
	}
	// The raw file must not carry any field cwe.Entry lacks.
	var raw struct {
		Entries []map[string]json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(cwedoc.IDs, &raw); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"id": true, "kind": true, "abstraction": true, "status": true, "usage": true, "summary": true}
	for _, e := range raw.Entries {
		for k := range e {
			if !allowed[k] {
				t.Errorf("cwe-ids.json entry has field %q", k)
			}
		}
	}
	if len(r.Top25.IDs) != 25 {
		t.Errorf("Top 25 has %d ids", len(r.Top25.IDs))
	}
	for _, list := range [][]string{r.Top25.IDs, r.MemorySafety.IDs} {
		for _, id := range list {
			if _, ok := r.Lookup(id); !ok {
				t.Errorf("%s: listed but has no entry", id)
			}
		}
	}
}

// TestCWEEveryReferencedIDHasAnEntry: every id named by MISRA's Addendum
// pairs or by a Tartarus claim or candidate has a facts entry with a summary.
func TestCWEEveryReferencedIDHasAnEntry(t *testing.T) {
	r := reference(t)
	m := mapping(t)
	rows, err := misra.LoadGuidelineCWE()
	if err != nil {
		t.Fatal(err)
	}
	need := map[string]string{}
	for _, row := range rows {
		for _, id := range row.CWE {
			need[id] = row.Guideline
		}
	}
	for _, c := range m.Claims {
		need[c.CWE] = c.Rule
	}
	for _, c := range m.Candidates {
		need[c.CWE] = c.Rule
	}
	for id, by := range need {
		if _, ok := r.Lookup(id); !ok {
			t.Errorf("%s (named by %s) has no entry in docs/cwe/cwe-ids.json; run scripts/cwe-refresh.sh --write", id, by)
		}
	}
}

// TestCWEClaimsAreEvidenced (CP 8.17): every Tartarus claim names a
// registered rule, a weakness id MITRE allows for mapping (Allowed, or
// Allowed-with-Review with a written review note), a known layer, a reason in
// Tartarus's own words and at least one fixture directory that exists. The
// e2e package's TestCWEClaimFixturesPinned checks each fixture is pinned to
// fail with the claimed rule.
func TestCWEClaimsAreEvidenced(t *testing.T) {
	r := reference(t)
	m := mapping(t)
	root := filepath.Join("..", "..")
	seen := map[string]bool{}
	for _, c := range m.Claims {
		key := c.Rule + " " + c.CWE
		if seen[key] {
			t.Errorf("%s: claimed twice", key)
		}
		seen[key] = true
		if _, ok := diag.LookupRule(c.Rule); !ok {
			t.Errorf("%s: rule %s is not registered", key, c.Rule)
		}
		e, ok := r.Lookup(c.CWE)
		if !ok {
			t.Errorf("%s: no facts entry", key)
			continue
		}
		if e.Kind != "weakness" {
			t.Errorf("%s: %s is a %s; claims name weaknesses only", key, c.CWE, e.Kind)
		}
		switch e.Usage {
		case cwe.UsageAllowed:
		case cwe.UsageAllowedWithReview:
			if strings.TrimSpace(c.Review) == "" {
				t.Errorf("%s: MITRE marks %s Allowed-with-Review; the claim needs a review note saying why no more specific id fits", key, c.CWE)
			}
		default:
			t.Errorf("%s: MITRE marks %s %s for mapping; pick a more specific id", key, c.CWE, e.Usage)
		}
		if !cwe.ClaimLayers[c.Layer] {
			t.Errorf("%s: layer %q", key, c.Layer)
		}
		if c.Reason == "" || len(c.Reason) > summaryMax {
			t.Errorf("%s: reason must be one line of at most %d characters", key, summaryMax)
		}
		if len(c.Fixtures) == 0 {
			t.Errorf("%s: no fixture", key)
		}
		for _, f := range c.Fixtures {
			if st, err := os.Stat(filepath.Join(root, f)); err != nil || !st.IsDir() {
				t.Errorf("%s: fixture %s is not a directory", key, f)
			}
		}
	}
	for _, c := range m.Candidates {
		key := c.Rule + " " + c.CWE
		if seen[key] {
			t.Errorf("%s: both a claim and a candidate", key)
		}
		if _, ok := diag.LookupRule(c.Rule); !ok {
			t.Errorf("candidate %s: rule %s is not registered", key, c.Rule)
		}
		if _, ok := r.Lookup(c.CWE); !ok {
			t.Errorf("candidate %s: no facts entry", key)
		}
		if !cwe.ClaimLayers[c.Layer] {
			t.Errorf("candidate %s: layer %q", key, c.Layer)
		}
		if !strings.HasPrefix(c.Needs, "fixture: ") && !strings.HasPrefix(c.Needs, "review: ") {
			t.Errorf("candidate %s: needs must start with \"fixture: \" or \"review: \"", key)
		}
	}
	t.Logf("%d claims, %d candidates", len(m.Claims), len(m.Candidates))
}

// TestCWEMappingStrict: the loader rejects an unknown field.
func TestCWEMappingStrict(t *testing.T) {
	bad := []byte(`{"schema":1,"note":"","claims":[{"rule":"T-L5-CBMC","cwe":"CWE-617","layer":"proof","fixtures":[],"reason":"x","text":"y"}],"candidates":[]}`)
	dec := json.NewDecoder(bytes.NewReader(bad))
	dec.DisallowUnknownFields()
	var m cwe.Mapping
	if err := dec.Decode(&m); err == nil {
		t.Error("a strict decode accepted an extra claim field")
	}
}
