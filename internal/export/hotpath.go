package export

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/hotproof"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// RemovedSite is a t_hot_assert statement `export --release-hotpath`
// deleted from the exported copy (CP 6.8).
type RemovedSite struct {
	Site     string `json:"site"`
	Key      string `json:"key"`
	CondText string `json:"cond_text"`
}

// KeptSite is a t_hot_assert statement the export kept, with the reason.
type KeptSite struct {
	Site     string   `json:"site"`
	Action   string   `json:"action"`
	Reason   string   `json:"reason"`
	CondText string   `json:"cond_text"`
	Status   string   `json:"status,omitempty"`
	Detail   string   `json:"detail,omitempty"`
	Unused   []string `json:"unused,omitempty"`
}

// Reasons a site is kept besides the refusal rule.
const (
	KeptNoProof    = "no_proof"
	KeptStaleProof = "stale_proof"
	KeptNotProven  = "not_proven"
	// KeptDropped: a proven, key-matched site the deleting pass never
	// reported (neither removed nor refused); kept, never guessed.
	KeptDropped = "dropped_by_lowering"
)

// Precondition is one docs/zeus/preconditions.json entry (CP 6.8; read by CP
// 14.6), keyed by site id in the file.
type Precondition struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Function string `json:"function"`
	CondText string `json:"cond_text"`
	Status   string `json:"status"`
	Action   string `json:"action"`
}

// PreconditionsFile is the evidence file name of the precondition table.
const PreconditionsFile = "preconditions.json"

type hotpathOutcome struct {
	removed       []RemovedSite
	kept          []KeptSite
	preconditions map[string]Precondition
}

// planHotpath runs the fresh proof, matches every record against the key of
// the exact export input, and asks the deleting overlay for the proven sites.
// It sets opts.assertOverlay, so openCodeAssertions is skipped.
func (opts *Options) planHotpath(m *contract.Manifest, deps []contract.ResolvedDep) (*hotpathOutcome, error) {
	keyed := *m
	keyed.ResolvedDeps = deps
	api, _, err := hotproof.ForSlice(opts.SliceDir, &keyed)
	if err != nil {
		return nil, err
	}
	keyer, err := hotproof.NewKeyer(opts.SliceDir, &keyed, api)
	if err != nil {
		return nil, err
	}
	var records []diag.ProvenAssert
	if opts.HotProofs != nil {
		if records, err = opts.HotProofs(); err != nil {
			return nil, fmt.Errorf("fresh L5 proof run: %w", err)
		}
	}
	byID := map[string]diag.ProvenAssert{}
	var del []string
	for _, r := range records {
		byID[r.Site] = r
		if r.Status == hotproof.StatusProven && r.Key == keyer.Key(r.Site) {
			del = append(del, r.Site)
		}
	}
	sort.Strings(del)

	if opts.HotpathOverlay == nil {
		return nil, errors.New("--release-hotpath requires a Tartarus build sandbox")
	}
	overlay, err := opts.HotpathOverlay(del)
	if err != nil {
		return nil, err
	}
	if overlay.Table == nil {
		overlay.Table = sites.NewTable(m.Name)
	}
	opts.assertOverlay = overlay

	out := &hotpathOutcome{preconditions: map[string]Precondition{}}
	own := func(s sites.Site) bool {
		return slices.Contains(m.AllSources(), strings.TrimPrefix(s.File, m.Name+"/"))
	}
	status := func(id string) string {
		if r, ok := byID[id]; ok {
			return r.Status
		}
		return hotproof.StatusNotChecked
	}
	for id, s := range overlay.Removed {
		out.removed = append(out.removed, RemovedSite{Site: id, Key: byID[id].Key, CondText: s.CondText})
		out.preconditions[id] = Precondition{File: s.File, Line: s.Line, Function: s.Function, CondText: s.CondText,
			Status: status(id), Action: "removed"}
	}
	for id, s := range overlay.Table.Sites {
		if s.Kind != "hot" || !own(s) {
			continue
		}
		k := KeptSite{Site: id, Action: "kept", CondText: s.CondText, Status: status(id)}
		r, has := byID[id]
		switch refusal, refused := overlay.Kept[id]; {
		case refused:
			k.Reason, k.Unused = refusal.Reason, refusal.Unused
		case slices.Contains(del, id):
			k.Reason = KeptDropped
		case !has:
			k.Reason = KeptNoProof
		case r.Status == hotproof.StatusProven:
			k.Reason, k.Detail = KeptStaleProof, "proof key does not match the export input"
		default:
			k.Reason, k.Detail = KeptNotProven, r.Reason
		}
		out.kept = append(out.kept, k)
		out.preconditions[id] = Precondition{File: s.File, Line: s.Line, Function: s.Function, CondText: s.CondText,
			Status: k.Status, Action: "kept"}
	}
	sort.Slice(out.removed, func(i, j int) bool { return out.removed[i].Site < out.removed[j].Site })
	sort.Slice(out.kept, func(i, j int) bool { return out.kept[i].Site < out.kept[j].Site })
	return out, nil
}

// writePreconditions writes the precondition table to evidence/ and, when
// asked, to opts.PreconditionsOut (docs/zeus/preconditions.json).
func (opts Options) writePreconditions(table map[string]Precondition) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(table); err != nil {
		return "", err
	}
	raw := buf.Bytes()
	rel := filepath.Join("evidence", PreconditionsFile)
	if err := os.MkdirAll(filepath.Join(opts.OutDir, "evidence"), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(opts.OutDir, rel), raw, 0o644); err != nil {
		return "", err
	}
	if opts.PreconditionsOut != "" {
		if err := os.MkdirAll(filepath.Dir(opts.PreconditionsOut), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(opts.PreconditionsOut, raw, 0o644); err != nil {
			return "", err
		}
	}
	return rel, nil
}
