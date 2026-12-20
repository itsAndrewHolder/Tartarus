package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/cwe"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// withGuidelineCWE fills a guideline view's CWE fields (CP 8.17): MISRA C:2025
// Addendum 5's ids for the guideline, and Tartarus's own proven claims on the
// rules enforcing it. Empty lists, never null, so JSON consumers can count.
func withGuidelineCWE(v misraCoverageView, enforcing []string) misraCoverageView {
	v.CWEMisra = append([]string{}, misra.CWEFor(v.ID)...)
	v.CWETartarus = []cwe.Claim{}
	all := append([]string{}, v.CWEMisra...)
	if m, err := cwe.LoadMapping(); err == nil {
		seen := map[string]bool{}
		for _, rule := range enforcing {
			if seen[rule] {
				continue
			}
			seen[rule] = true
			for _, c := range m.ClaimsForRule(rule) {
				v.CWETartarus = append(v.CWETartarus, c)
				all = append(all, c.CWE)
			}
		}
	}
	v.CWE = cwe.SortIDs(all)
	return v
}

// cweGuidelineRef is one MISRA guideline Addendum 5 maps to a CWE id, with
// Tartarus's coverage status for it.
type cweGuidelineRef struct {
	Guideline string `json:"guideline"`
	Status    string `json:"status"`
}

// cweView is `tartarus explain --cwe <id> --json` (CP 8.17).
type cweView struct {
	ID           string            `json:"id"`
	Summary      string            `json:"summary"`
	Kind         string            `json:"kind"`
	Abstraction  string            `json:"abstraction,omitempty"`
	Status       string            `json:"status"`
	Usage        string            `json:"usage"`
	Top25Rank    int               `json:"top25_rank,omitempty"`
	MemorySafety bool              `json:"memory_safety"`
	Misra        []cweGuidelineRef `json:"misra"`
	Tartarus     []cwe.Claim       `json:"tartarus"`
	Candidates   []cwe.Candidate   `json:"candidates"`
	CWEVersion   string            `json:"cwe_version"`
}

func normalizeCWEID(arg string) string {
	a := strings.ToUpper(strings.TrimSpace(arg))
	a = strings.TrimPrefix(a, "CWE-")
	a = strings.TrimPrefix(a, "CWE")
	n, err := strconv.Atoi(a)
	if err != nil || n <= 0 {
		return ""
	}
	return "CWE-" + strconv.Itoa(n)
}

func buildCWEView(ref *cwe.Reference, m *cwe.Mapping, cov *misra.Coverage, e cwe.Entry) cweView {
	v := cweView{
		ID: e.ID, Summary: e.Summary, Kind: e.Kind, Abstraction: e.Abstraction,
		Status: e.Status, Usage: e.Usage, Top25Rank: ref.Top25Rank(e.ID),
		MemorySafety: ref.MemorySafe(e.ID), Misra: []cweGuidelineRef{},
		Tartarus: m.ClaimsForCWE(e.ID), Candidates: m.CandidatesForCWE(e.ID),
		CWEVersion: ref.CWEVersion,
	}
	if v.Tartarus == nil {
		v.Tartarus = []cwe.Claim{}
	}
	if v.Candidates == nil {
		v.Candidates = []cwe.Candidate{}
	}
	if rows, err := misra.LoadGuidelineCWE(); err == nil {
		for _, r := range rows {
			for _, id := range r.CWE {
				if id != e.ID {
					continue
				}
				st := ""
				if cov != nil {
					if row, ok := cov.Row(r.Guideline); ok {
						st = row.Status
					}
				}
				v.Misra = append(v.Misra, cweGuidelineRef{Guideline: r.Guideline, Status: st})
			}
		}
	}
	return v
}

// explainCWE implements `tartarus explain --cwe <id>` and
// `explain --cwe --list` (CP 8.17): the reverse lookup from a weakness to the
// MISRA guidelines and Tartarus rules that cover it, each with its source.
func explainCWE(pos []string, list, asJSON bool) int {
	ref, err := cwe.LoadReference()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	m, err := cwe.LoadMapping()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	// Coverage only adds each guideline's Tartarus status: best effort.
	cov, err := misra.LoadCoverage()
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning:", err)
		cov = nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if list {
		views := make([]cweView, 0, len(ref.Entries))
		for _, e := range ref.Entries {
			if e.Kind == "weakness" {
				views = append(views, buildCWEView(ref, m, cov, e))
			}
		}
		if asJSON {
			_ = enc.Encode(views)
			return 0
		}
		for _, v := range views {
			fmt.Printf("%-9s %-8s misra %-2d tartarus %-2d %s\n", v.ID, cweMark(v), len(v.Misra), len(v.Tartarus), v.Summary)
		}
		return 0
	}
	if len(pos) < 1 {
		fmt.Fprintln(os.Stderr, "usage: tartarus explain --cwe <CWE-id> [--json] | tartarus explain --cwe --list [--json]")
		return 2
	}
	id := normalizeCWEID(pos[0])
	if id == "" {
		fmt.Fprintf(os.Stderr, "%q is not a CWE id (try 787 or CWE-787)\n", pos[0])
		return 1
	}
	e, ok := ref.Lookup(id)
	if !ok {
		fmt.Fprintf(os.Stderr, "CWE id %q is not one Tartarus tracks (run 'tartarus explain --cwe --list')\n", pos[0])
		return 1
	}
	v := buildCWEView(ref, m, cov, e)
	if asJSON {
		_ = enc.Encode(v)
		return 0
	}
	fmt.Printf("%s (CWE %s)\n\n  %s\n\n", v.ID, v.CWEVersion, v.Summary)
	kind := v.Kind
	if v.Abstraction != "" {
		kind += ", " + v.Abstraction
	}
	fmt.Printf("  Kind:         %s\n  Mapping use:  %s\n", kind, v.Usage)
	if v.Top25Rank > 0 {
		fmt.Printf("  Top 25:       #%d (%d)\n", v.Top25Rank, ref.Top25.Year)
	}
	if v.MemorySafety {
		fmt.Printf("  Memory safety: yes\n")
	}
	if len(v.Misra) == 0 {
		fmt.Printf("  MISRA C:2025 Addendum 5: no guideline mapped\n")
	}
	for _, g := range v.Misra {
		fmt.Printf("  MISRA C:2025 Addendum 5: %s (Tartarus coverage: %s)\n", g.Guideline, g.Status)
	}
	if len(v.Tartarus) == 0 {
		fmt.Printf("  Tartarus:     no rule proven by a fixture yet\n")
	}
	for _, c := range v.Tartarus {
		fmt.Printf("  Tartarus (%s): %s, proven by %s\n", c.Layer, c.Rule, strings.Join(c.Fixtures, ", "))
	}
	for _, c := range v.Candidates {
		fmt.Printf("  Candidate (%s): %s, needs %s\n", c.Layer, c.Rule, strings.TrimSpace(c.Needs))
	}
	return 0
}

func cweMark(v cweView) string {
	var b []string
	if v.Top25Rank > 0 {
		b = append(b, "top"+strconv.Itoa(v.Top25Rank))
	}
	if v.MemorySafety {
		b = append(b, "mem")
	}
	if len(b) == 0 {
		return "-"
	}
	return strings.Join(b, ",")
}
