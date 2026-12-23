// Package coresize keeps docs/core-size.json (CP 9.13g): the own size of every
// core on every lane L4-size measures, with a digest of the core's code and the
// compilers that made it.
//
// A row holds the core's own bytes (diag.LaneSize.Own), not the program's: the
// test, the dependencies and the runtime of the same link are left out, so a
// row moves only when the core or its compiler does. The rows that must exist
// come from the cores' manifests and the gate's lanes, never from the table.
// scripts/strictness-check.sh (kind l) judges how the table may change.
package coresize

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

const (
	// TableRel is the table's path in the repository.
	TableRel = "docs/core-size.json"
	// Gate is the gate that measures.
	Gate   = "L4-size"
	schema = 1
	doc    = "CP 9.13g: the own .text, .rodata, .data and .bss bytes of every core on every lane L4-size measures, without its test, its dependencies and the runtime. `code` is the digest of the core's own code (internal/coresize), `reason` says why its sizes are what they are, `compilers` made them. Checked by make core-sizes (TestCoreSizesE2E); written only by make core-sizes-record CORES=\"t_x ...\" REASON=\"...\". A size that grows while the code stays is a loosening (scripts/strictness-check.sh, kind l)."
)

// Table is docs/core-size.json.
type Table struct {
	Schema    int               `json:"schema"`
	Doc       string            `json:"doc"`
	Gate      string            `json:"gate"`
	Compilers map[string]string `json:"compilers"`
	Cores     map[string]Core   `json:"cores"`
}

// Core is what the table holds of one core.
type Core struct {
	Code   string                       `json:"code"`
	Reason string                       `json:"reason"`
	Lanes  map[string]diag.SectionBytes `json:"lanes"`
}

// NewTable is a table without a row.
func NewTable() *Table {
	return &Table{Schema: schema, Doc: doc, Gate: Gate, Compilers: map[string]string{}, Cores: map[string]Core{}}
}

// Parse reads a table. It accepts only the form Format writes, so a missing
// section, a key given twice or an unknown one is an error, not a zero.
func Parse(raw []byte) (*Table, error) {
	t := NewTable()
	if err := json.Unmarshal(raw, t); err != nil {
		return nil, fmt.Errorf("%s: %w", TableRel, err)
	}
	if t.Schema != schema || t.Gate != Gate {
		return nil, fmt.Errorf("%s: schema %d of gate %q, want schema %d of %q", TableRel, t.Schema, t.Gate, schema, Gate)
	}
	if want := t.Format(); !bytes.Equal(raw, want) {
		a, b := bytes.Split(raw, []byte("\n")), bytes.Split(want, []byte("\n"))
		n := 0
		for n < len(a) && n < len(b) && bytes.Equal(a[n], b[n]) {
			n++
		}
		return nil, fmt.Errorf("%s:%d: not the form `make core-sizes-record` writes (a missing section, a key given twice, an unknown key or other spacing)", TableRel, n+1)
	}
	return t, nil
}

// Load reads the table of the repository at root.
func Load(root string) (*Table, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(TableRel)))
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

func quoted(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s) // a string always encodes
	return strings.TrimSpace(b.String())
}

// Format writes the table with one line for each row, so a diff names the rows
// that moved.
func (t *Table) Format() []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n \"schema\": %d,\n \"doc\": %s,\n \"gate\": %s,\n \"compilers\": {", t.Schema, quoted(t.Doc), quoted(t.Gate))
	for i, lane := range sortedKeys(t.Compilers) {
		fmt.Fprintf(&b, "%s\n  %s: %s", comma(i), quoted(lane), quoted(t.Compilers[lane]))
	}
	b.WriteString("\n },\n \"cores\": {")
	for i, name := range sortedKeys(t.Cores) {
		c := t.Cores[name]
		fmt.Fprintf(&b, "%s\n  %s: {\n   \"code\": %s,\n   \"reason\": %s,\n   \"lanes\": {", comma(i), quoted(name), quoted(c.Code), quoted(c.Reason))
		for j, lane := range sortedKeys(c.Lanes) {
			s := c.Lanes[lane]
			fmt.Fprintf(&b, "%s\n    %s: {\"text\": %d, \"rodata\": %d, \"data\": %d, \"bss\": %d}", comma(j), quoted(lane), s.Text, s.ROData, s.Data, s.BSS)
		}
		b.WriteString("\n   }\n  }")
	}
	b.WriteString("\n }\n}\n")
	return b.Bytes()
}

func comma(i int) string {
	if i == 0 {
		return ""
	}
	return ","
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Info is what a core's own folder says about it: the digest of its code and
// the lanes that must have a row.
type Info struct {
	Code  string
	Lanes []string
}

// Cores reads every core of the repository at root: every folder of core/ with
// a manifest.
func Cores(root string) (map[string]Info, error) {
	dirs, err := filepath.Glob(filepath.Join(root, "core", "*", contract.ManifestFilename))
	if err != nil {
		return nil, err
	}
	out := map[string]Info{}
	for _, p := range dirs {
		dir := filepath.Dir(p)
		m, err := contract.LoadManifest(dir)
		if err != nil {
			return nil, err
		}
		if m.ResolvedDeps == nil {
			if m.ResolvedDeps, err = contract.ResolveDeps(dir, m); err != nil {
				return nil, err
			}
		}
		code, err := Digest(dir, m)
		if err != nil {
			return nil, err
		}
		out[m.Name] = Info{Code: code, Lanes: gates.SizeLanes(dir, m, true)}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no core under %s", filepath.Join(root, "core"))
	}
	return out, nil
}

// dosRow is the lane of a core's one DOS row: dos16, or dos32 for a core that
// does not fit 16 bits.
func dosRow[V any](have map[string]V, lane string) string {
	if lane == lanes.LaneDOS16 {
		if _, ok := have[lane]; !ok {
			if _, ok := have[lanes.LaneDOS32]; ok {
				return lanes.LaneDOS32
			}
		}
	}
	return lane
}

// CheckRows compares the table with the cores: every core, every lane that
// measures it and no other, today's code, a reason, and a compiler for each
// lane.
func (t *Table) CheckRows(cores map[string]Info) []string {
	var bad []string
	used := map[string]bool{}
	for _, name := range sortedKeys(cores) {
		row, ok := t.Cores[name]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s: no entry for the core", name))
			continue
		}
		want := map[string]bool{}
		for _, lane := range cores[name].Lanes {
			lane = dosRow(row.Lanes, lane)
			want[lane], used[lane] = true, true
			if _, ok := row.Lanes[lane]; !ok {
				bad = append(bad, fmt.Sprintf("%s %s: no row", name, lane))
			}
		}
		for _, lane := range sortedKeys(row.Lanes) {
			if !want[lane] {
				bad = append(bad, fmt.Sprintf("%s %s: a row, but %s does not measure the core there", name, lane, Gate))
			}
		}
		if row.Code != cores[name].Code {
			bad = append(bad, fmt.Sprintf("%s: the core's code changed since its sizes were recorded", name))
		}
		if strings.TrimSpace(row.Reason) == "" {
			bad = append(bad, fmt.Sprintf("%s: no reason", name))
		}
	}
	for _, name := range sortedKeys(t.Cores) {
		if _, ok := cores[name]; !ok {
			bad = append(bad, fmt.Sprintf("%s: an entry, but no such core", name))
		}
	}
	for _, lane := range sortedKeys(used) {
		if t.Compilers[lane] == "" {
			bad = append(bad, fmt.Sprintf("%s: no compiler version", lane))
		}
	}
	for _, lane := range sortedKeys(t.Compilers) {
		if !used[lane] {
			bad = append(bad, fmt.Sprintf("%s: a compiler, but no core has a row there", lane))
		}
	}
	return bad
}

// Measured is one core's own sizes and compilers, by lane.
type Measured struct {
	Lanes     map[string]diag.SectionBytes
	Compilers map[string]string
}

// FromReport takes the own sizes out of a check report.
func FromReport(rep diag.Report) (Measured, error) {
	got := Measured{Lanes: map[string]diag.SectionBytes{}, Compilers: map[string]string{}}
	for _, g := range rep.Gates {
		if g.Name != Gate {
			continue
		}
		if g.Status != diag.StatusPass {
			return got, fmt.Errorf("%s: %s %s: %s", rep.Slice, Gate, g.Status, g.Summary)
		}
		for _, s := range g.Sizes {
			if s.Own == nil {
				return got, fmt.Errorf("%s %s: the link does not show the core's own share", rep.Slice, s.Lane)
			}
			if _, twice := got.Lanes[s.Lane]; twice {
				return got, fmt.Errorf("%s %s: measured twice", rep.Slice, s.Lane)
			}
			got.Lanes[s.Lane] = *s.Own
		}
		for _, p := range g.Provenance {
			if p.ToolchainVersion == "" {
				return got, fmt.Errorf("%s %s: the compiler %s gave no version", rep.Slice, p.Lane, p.Toolchain)
			}
			version := p.Toolchain + ": " + p.ToolchainVersion
			if was, twice := got.Compilers[p.Lane]; twice && was != version {
				return got, fmt.Errorf("%s %s: two compilers, %q and %q", rep.Slice, p.Lane, was, version)
			}
			got.Compilers[p.Lane] = version
		}
	}
	for _, lane := range sortedKeys(got.Lanes) {
		if got.Compilers[lane] == "" {
			return got, fmt.Errorf("%s %s: the report names no compiler", rep.Slice, lane)
		}
	}
	if len(got.Lanes) == 0 {
		return got, fmt.Errorf("%s: %s measured nothing", rep.Slice, Gate)
	}
	return got, nil
}

// unmeasurable says that a lane's compiler is not on this computer: only the
// lane that needs the user's own Microsoft SDK, and only without that SDK.
func unmeasurable(lane string, sdk bool) bool {
	return lane == lanes.LaneWinLLP64ClangCL && !sdk
}

// CheckSizes compares one core's row with what was measured, both ways: a core
// that shrank and kept its old row could grow back unseen.
func (t *Table) CheckSizes(name string, info Info, got Measured, sdk bool) []string {
	var bad []string
	row := t.Cores[name]
	expected := map[string]bool{}
	for _, lane := range info.Lanes {
		lane = dosRow(got.Lanes, lane)
		expected[lane] = true
		have, measured := got.Lanes[lane]
		if !measured {
			if !unmeasurable(lane, sdk) {
				bad = append(bad, fmt.Sprintf("%s %s: not measured", name, lane))
			}
			continue
		}
		want, ok := row.Lanes[lane]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s %s: no row", name, lane))
			continue
		}
		for _, s := range sections(want, have) {
			if s.now != s.was {
				verb := "grew"
				if s.now < s.was {
					verb = "shrank"
				}
				bad = append(bad, fmt.Sprintf("%s %s .%s %s: %d -> %d bytes", name, lane, s.name, verb, s.was, s.now))
			}
		}
		if t.Compilers[lane] != got.Compilers[lane] {
			bad = append(bad, fmt.Sprintf("%s %s: compiled by %q, recorded with %q", name, lane, got.Compilers[lane], t.Compilers[lane]))
		}
	}
	for _, lane := range sortedKeys(got.Lanes) {
		if !expected[lane] {
			bad = append(bad, fmt.Sprintf("%s %s: measured, but the core should have no row there", name, lane))
		}
	}
	return bad
}

type section struct {
	name     string
	was, now uint64
}

func sections(was, now diag.SectionBytes) []section {
	return []section{
		{"text", was.Text, now.Text}, {"rodata", was.ROData, now.ROData},
		{"data", was.Data, now.Data}, {"bss", was.BSS, now.BSS},
	}
}

func grew(was, now diag.SectionBytes) bool {
	return slices.ContainsFunc(sections(was, now), func(s section) bool { return s.now > s.was })
}

// Record writes the measured rows of the named cores into the table. A core
// that grew with new code needs a reason that is not its old one; a core whose
// code stayed keeps its reason, because its change is explained in the ledger
// entry it needs. A new compiler moves every core at once.
func (t *Table) Record(names []string, reason string, cores map[string]Info, got map[string]Measured) error {
	reason = strings.TrimSpace(reason)
	compilers := map[string]string{}
	for lane, version := range t.Compilers {
		compilers[lane] = version
	}
	next := map[string]Core{}
	seen := map[string]string{} // the compilers of this measurement
	var changed []string
	for _, name := range names {
		info, ok := cores[name]
		if !ok {
			return fmt.Errorf("%s is not a core", name)
		}
		old, known := t.Cores[name]
		row := Core{Code: info.Code, Reason: old.Reason, Lanes: map[string]diag.SectionBytes{}}
		grown := !known
		for _, lane := range info.Lanes {
			lane = dosRow(got[name].Lanes, lane)
			size, ok := got[name].Lanes[lane]
			if !ok {
				return fmt.Errorf("%s %s was not measured; a record needs every lane, the Microsoft SDK's too", name, lane)
			}
			row.Lanes[lane] = size
			grown = grown || grew(old.Lanes[lane], size)
			version := got[name].Compilers[lane]
			if other, ok := seen[lane]; ok && other != version {
				return fmt.Errorf("%s: two compilers in one measurement: %q and %q", lane, other, version)
			}
			seen[lane] = version
			if was := compilers[lane]; was != "" && was != version {
				changed = append(changed, lane)
			}
			compilers[lane] = version
		}
		if info.Code != old.Code {
			if grown && (reason == "" || reason == old.Reason) {
				return fmt.Errorf("%s grew with new code: give a REASON of its own", name)
			}
			if reason != "" {
				row.Reason = reason
			}
		}
		next[name] = row
	}
	if len(changed) > 0 {
		for name := range cores {
			if _, ok := next[name]; !ok {
				return fmt.Errorf("the compiler of %s changed: record every core at once (CORES=all), %s is missing", strings.Join(changed, ", "), name)
			}
		}
	}
	t.Compilers = compilers
	for name, row := range next {
		t.Cores[name] = row
	}
	for name := range t.Cores {
		if _, ok := cores[name]; !ok {
			delete(t.Cores, name)
		}
	}
	for lane := range t.Compilers {
		if !slices.ContainsFunc(sortedKeys(t.Cores), func(name string) bool { _, ok := t.Cores[name].Lanes[lane]; return ok }) {
			delete(t.Compilers, lane) // the last core with a row there is gone
		}
	}
	return nil
}
