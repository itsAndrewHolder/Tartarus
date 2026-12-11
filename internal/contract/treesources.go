package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/arch"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// CP 7.13: tree_sources names files of the Tartarus tree, outside the slice,
// that the slice links on some lanes: today the generated OS-call thunks
// arch/<os>/t_os_sys_<fn>.<cpu>.S of core/t_os. Each is isolated assembly,
// must carry a source_when predicate (a tree source is never linked by
// default), and is selected by the one decision, SourceOnLaneFacts, like a
// slice source. Its bytes come from the arch tree built into Tartarus
// (arch.TreeSources) for the lock, the review covers and the export, and
// from the image's arch directory for the gates; both are the same tree.

// TreeSourcePrefix is the directory every tree_sources path starts with.
const TreeSourcePrefix = "arch/"

// TreeSourceBytes returns the content of a tree_sources path (arch/...).
func TreeSourceBytes(p string) ([]byte, error) {
	rel, ok := strings.CutPrefix(p, TreeSourcePrefix)
	if !ok {
		return nil, fmt.Errorf("tree source %q is not under %s", p, TreeSourcePrefix)
	}
	return fs.ReadFile(arch.TreeSources, rel)
}

// TreeSourceArchRel is a tree_sources path relative to the arch directory.
func TreeSourceArchRel(p string) string {
	return strings.TrimPrefix(p, TreeSourcePrefix)
}

// validateTreeSources checks tree_sources: clean arch/ paths to isolated
// GNU assembly with a valid arch token, present in the built-in arch tree,
// unique, with a basename no slice source shares (the export writes every
// file flat), and each with a source_when predicate.
func (m *Manifest) validateTreeSources() error {
	seen := map[string]bool{}
	bases := map[string]string{}
	for _, s := range m.AllSources() {
		bases[path.Base(strings.ReplaceAll(s, "\\", "/"))] = s
	}
	for _, t := range m.TreeSources {
		if t == "" || path.Clean(t) != t || strings.Contains(t, "\\") || strings.HasPrefix(t, "/") {
			return fmt.Errorf("tree_sources: %q must be a clean, relative, slash-separated path", t)
		}
		if !strings.HasPrefix(t, TreeSourcePrefix) || strings.Contains(t, "..") {
			return fmt.Errorf("tree_sources: %q must name a file under %s", t, TreeSourcePrefix)
		}
		if !strings.HasSuffix(t, ".S") || AsmArch(t) == "" {
			return fmt.Errorf("tree_sources: %q must be isolated assembly <name>.<arch>.S with arch one of %s", t, strings.Join(AsmArches, ", "))
		}
		if seen[t] {
			return fmt.Errorf("tree_sources: %q is listed twice", t)
		}
		seen[t] = true
		if prev, dup := bases[path.Base(t)]; dup {
			return fmt.Errorf("tree_sources: %q has the same file name as %q", t, prev)
		}
		bases[path.Base(t)] = t
		if _, err := TreeSourceBytes(t); err != nil {
			return fmt.Errorf("tree_sources: %q is not a file of the Tartarus arch tree: %v", t, err)
		}
		if _, ok := m.SourceCondition(t); !ok {
			return fmt.Errorf("tree_sources: %q needs a source_when predicate (a tree source is never linked by default)", t)
		}
	}
	return nil
}

// TreeSourcesOnLaneFacts returns the tree sources a build for the lane with
// facts l links (SourceOnLaneFacts), in manifest order.
func (m *Manifest) TreeSourcesOnLaneFacts(l lanes.Lane) []string {
	var out []string
	for _, t := range m.TreeSources {
		if m.SourceOnLaneFacts(t, l) {
			out = append(out, t)
		}
	}
	return out
}

// TreeSourcesForLaneFacts returns the tree sources in the file set of the
// lane with facts l (SourceInLaneSet: every arch's assembly whose own
// predicate holds, as the export ships slice assembly).
func (m *Manifest) TreeSourcesForLaneFacts(l lanes.Lane) []string {
	var out []string
	for _, t := range m.TreeSources {
		if m.SourceInLaneSet(t, l) {
			out = append(out, t)
		}
	}
	return out
}

// treeSourceHashes is the SHA-256 of every tree source, keyed by its path:
// pinned beside the lock digest (CP 7.13, watch item (b)), so a thunk cannot
// change under a locked contract and core/t_lock keeps its digest recipe.
func treeSourceHashes(m *Manifest) (map[string]string, error) {
	if len(m.TreeSources) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(m.TreeSources))
	keys := append([]string(nil), m.TreeSources...)
	sort.Strings(keys)
	for _, t := range keys {
		raw, err := TreeSourceBytes(t)
		if err != nil {
			return nil, fmt.Errorf("hash tree source %s: %w", t, err)
		}
		out[t] = sha256Hex(raw)
	}
	return out, nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
