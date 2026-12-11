package gates

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// CP 7.13: a lane profile is a test-only override of the posix lanes'
// os_decl.<fn> facts (check --lane-profile <dir>, read from
// <dir>/os_decls.json). selectionLane applies it through lanes.Lane.WithFacts,
// so every gate builds the thunk version of each function the profile marks
// thunk. It never changes a shipped lane, and a profile run is never cached
// or recorded as the lane's result.

// LaneProfileFile is the table a profile directory holds.
const LaneProfileFile = "os_decls.json"

var laneProfile struct {
	sync.RWMutex
	// lanes holds, per posix lane name, the lane with the profile's facts
	// applied; nil when no profile is active.
	lanes map[string]lanes.Lane
}

// profiledLanes applies facts to every posix lane of the registry. Any
// lane that refuses them makes the whole profile an error, so applying an
// accepted profile can never fail inside a gate (review B1).
func profiledLanes(facts map[string]string) (map[string]lanes.Lane, error) {
	out := map[string]lanes.Lane{}
	for _, l := range lanes.All() {
		if l.OSBackend != lanes.OSPosix {
			continue
		}
		pl, err := l.WithFacts(facts)
		if err != nil {
			return nil, err
		}
		out[l.Name] = pl
	}
	return out, nil
}

// SetLaneProfile activates facts (os_decl.<fn> -> libc|thunk) for every
// selection in this process and returns the function that restores the
// previous profile. The facts must suit every posix lane (WithFacts on
// each); otherwise it is an error and nothing changes.
func SetLaneProfile(facts map[string]string) (func(), error) {
	var next map[string]lanes.Lane
	if len(facts) > 0 {
		var err error
		if next, err = profiledLanes(facts); err != nil {
			return nil, err
		}
	}
	laneProfile.Lock()
	prev := laneProfile.lanes
	laneProfile.lanes = next
	laneProfile.Unlock()
	return func() {
		laneProfile.Lock()
		laneProfile.lanes = prev
		laneProfile.Unlock()
	}, nil
}

// applyLaneProfile gives a posix lane the active profile's facts; with no
// profile, and on a lane with no os_decls table, l is returned unchanged.
// The profiled lanes were built once by SetLaneProfile, so nothing here can
// fail and no caller can alter the active profile.
func applyLaneProfile(l lanes.Lane) lanes.Lane {
	laneProfile.RLock()
	defer laneProfile.RUnlock()
	if pl, ok := laneProfile.lanes[l.Name]; ok && l.OSBackend == lanes.OSPosix {
		return pl
	}
	return l
}

// ReadLaneProfile reads <dir>/os_decls.json in the committed table form
// (optional "lane" and "comment", then function: libc|thunk) and returns
// its os_decl.<fn> facts.
func ReadLaneProfile(dir string) (map[string]string, error) {
	p := filepath.Join(dir, LaneProfileFile)
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("lane profile: %w", err)
	}
	var table map[string]string
	if err := json.Unmarshal(raw, &table); err != nil {
		return nil, fmt.Errorf("lane profile %s: %w", p, err)
	}
	facts := map[string]string{}
	keys := make([]string, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k == "lane" || k == "comment" {
			continue
		}
		if !slices.ContainsFunc(lanes.OSDeclFuncs, func(f lanes.OSDeclFunc) bool { return f.Name == k }) {
			return nil, fmt.Errorf("lane profile %s: unknown key %q (want \"lane\", \"comment\" or a function of the os_decls list)", p, k)
		}
		facts[lanes.OSDeclFactPrefix+k] = table[k]
	}
	if len(facts) == 0 {
		return nil, fmt.Errorf("lane profile %s names no function", p)
	}
	if _, err := profiledLanes(facts); err != nil {
		return nil, fmt.Errorf("lane profile %s: %w", p, err)
	}
	return facts, nil
}

// EncodeLaneProfile is the runner argument form of a profile:
// os_decl.<fn>=<value> pairs, sorted, comma-separated.
func EncodeLaneProfile(facts map[string]string) string {
	keys := make([]string, 0, len(facts))
	for k := range facts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + facts[k]
	}
	return strings.Join(parts, ",")
}

// DecodeLaneProfile parses EncodeLaneProfile's form.
func DecodeLaneProfile(s string) (map[string]string, error) {
	facts := map[string]string{}
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(part, "=")
		if !ok || k == "" || v == "" {
			return nil, fmt.Errorf("lane profile: %q is not key=value", part)
		}
		facts[k] = v
	}
	if _, err := profiledLanes(facts); err != nil {
		return nil, fmt.Errorf("lane profile: %w", err)
	}
	return facts, nil
}

// treeSourcePath is where a gate reads a tree source: the image's arch
// directory.
func treeSourcePath(t string) string {
	return filepath.Join(archDir(), filepath.FromSlash(contract.TreeSourceArchRel(t)))
}

// treeAsmPaths returns the tree sources of the slice and its dependencies
// that a build for the lane with facts l links.
func treeAsmPaths(m *contract.Manifest, l lanes.Lane) []string {
	var out []string
	for _, t := range m.TreeSourcesOnLaneFacts(l) {
		out = append(out, treeSourcePath(t))
	}
	for _, d := range m.ResolvedDeps {
		if d.Manifest == nil {
			continue
		}
		for _, t := range d.Manifest.TreeSourcesOnLaneFacts(l) {
			out = append(out, treeSourcePath(t))
		}
	}
	return out
}

// selectedTreeSources returns the tree sources of the slice and its
// dependencies that some executing lane links under the active profile, in
// order and deduplicated. With no profile no shipped lane selects one, so
// L5 and the hot-proof keep exactly their pre-7.13 inputs.
func selectedTreeSources(m *contract.Manifest) []string {
	var out []string
	add := func(mf *contract.Manifest) {
		for _, t := range mf.TreeSources {
			if slices.Contains(out, t) {
				continue
			}
			for _, l := range lanes.All() {
				if l.Name != lanes.LaneAnalysis && mf.SourceOnLaneFacts(t, selectionLane(l.Name)) {
					out = append(out, t)
					break
				}
			}
		}
	}
	add(m)
	for _, d := range m.ResolvedDeps {
		if d.Manifest != nil {
			add(d.Manifest)
		}
	}
	return out
}
