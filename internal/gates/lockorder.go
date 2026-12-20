package gates

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

type tuLockOrderFile struct {
	TU    string               `json:"tu"`
	Edges []diag.LockOrderEdge `json:"edges"`
	Notes []string             `json:"notes,omitempty"`
}

type lockOrderEdgeWithTU struct {
	edge diag.LockOrderEdge
	tu   string
}

// runLockOrderMerge reads every per-TU lockorder.<tu>.json file emitted by
// tartarus-lint in outDir, merges the lock acquisition edges, runs Tarjan SCC
// cycle detection, and emits T-L1-LOCK-ORDER for each cross-TU cycle.
// Single-TU cycles remain owned by T-L1-CONCURRENT-LOCK in tartarus-lint so
// existing single-TU fixtures keep identical diagnostics.
func runLockOrderMerge(outDir string) (*diag.LockOrderReport, []diag.Diagnostic, error) {
	paths, err := filepath.Glob(filepath.Join(outDir, "lockorder.*.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("glob lockorder files: %w", err)
	}
	sort.Strings(paths)

	var all []lockOrderEdgeWithTU
	noteSet := make(map[string]struct{})
	for _, p := range paths {
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil, nil, fmt.Errorf("read %s: %w", filepath.Base(p), rerr)
		}
		var doc tuLockOrderFile
		if uerr := json.Unmarshal(raw, &doc); uerr != nil {
			return nil, nil, fmt.Errorf("parse %s: %w", filepath.Base(p), uerr)
		}
		tu := doc.TU
		if tu == "" {
			tu = strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), "lockorder."), ".json")
		}
		for _, n := range doc.Notes {
			if strings.TrimSpace(n) != "" {
				noteSet[n] = struct{}{}
			}
		}
		for _, e := range doc.Edges {
			edgeTU := tu
			if edgeTU == "" {
				edgeTU = e.File
			}
			all = append(all, lockOrderEdgeWithTU{edge: e, tu: edgeTU})
		}
	}

	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.edge.From != b.edge.From {
			return a.edge.From < b.edge.From
		}
		if a.edge.To != b.edge.To {
			return a.edge.To < b.edge.To
		}
		if a.edge.File != b.edge.File {
			return a.edge.File < b.edge.File
		}
		if a.edge.Line != b.edge.Line {
			return a.edge.Line < b.edge.Line
		}
		if a.edge.Function != b.edge.Function {
			return a.edge.Function < b.edge.Function
		}
		if a.tu != b.tu {
			return a.tu < b.tu
		}
		return !a.edge.Unresolved && b.edge.Unresolved
	})

	// Deduplicate identical edges across TUs (e.g. a shared header included by
	// multiple TUs) so a single-header cycle is never mistaken for cross-TU.
	deduped := make([]lockOrderEdgeWithTU, 0, len(all))
	for _, item := range all {
		if len(deduped) > 0 && deduped[len(deduped)-1].edge == item.edge {
			continue
		}
		deduped = append(deduped, item)
	}

	edges := make([]diag.LockOrderEdge, 0, len(deduped))
	for _, item := range deduped {
		edges = append(edges, item.edge)
		if item.edge.Unresolved {
			// Ensure unresolved edges always carry a note even if the TU file omitted one.
			hasMention := false
			needle := item.edge.From + " -> " + item.edge.To
			for n := range noteSet {
				if strings.Contains(n, needle) {
					hasMention = true
					break
				}
			}
			if !hasMention {
				noteSet[fmt.Sprintf("edge %s -> %s at %s:%d (%s) passes through an unresolved mutex identity",
					item.edge.From, item.edge.To, item.edge.File, item.edge.Line, item.edge.Function)] = struct{}{}
			}
		}
	}

	notes := make([]string, 0, len(noteSet))
	for n := range noteSet {
		notes = append(notes, n)
	}
	sort.Strings(notes)

	// Build directed adjacency for Tarjan SCC over deterministic sorted vertices.
	nodeSet := make(map[string]struct{})
	adjSet := make(map[string]map[string]struct{})
	for _, item := range deduped {
		u, v := item.edge.From, item.edge.To
		nodeSet[u] = struct{}{}
		nodeSet[v] = struct{}{}
		if adjSet[u] == nil {
			adjSet[u] = make(map[string]struct{})
		}
		adjSet[u][v] = struct{}{}
	}
	nodes := make([]string, 0, len(nodeSet))
	for n := range nodeSet {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)

	adj := make(map[string][]string, len(adjSet))
	for u, vs := range adjSet {
		list := make([]string, 0, len(vs))
		for v := range vs {
			list = append(list, v)
		}
		sort.Strings(list)
		adj[u] = list
	}

	sccs := tarjanSCC(nodes, adj)
	// Sort cyclic SCCs deterministically by their lexicographically smallest node.
	var cyclicSCCs [][]string
	for _, scc := range sccs {
		sort.Strings(scc)
		if len(scc) > 1 {
			cyclicSCCs = append(cyclicSCCs, scc)
		}
	}
	sort.Slice(cyclicSCCs, func(i, j int) bool {
		return cyclicSCCs[i][0] < cyclicSCCs[j][0]
	})

	var cycles []diag.LockOrderCycle
	var diags []diag.Diagnostic
	for _, scc := range cyclicSCCs {
		inSCC := make(map[string]bool, len(scc))
		for _, n := range scc {
			inSCC[n] = true
		}
		var sccEdges []lockOrderEdgeWithTU
		fileSet := make(map[string]struct{})
		for _, item := range deduped {
			if inSCC[item.edge.From] && inSCC[item.edge.To] {
				sccEdges = append(sccEdges, item)
				fileSet[edgeOrigin(item)] = struct{}{}
			}
		}
		if len(fileSet) < 2 {
			// Purely single-file cycle: already reported by T-L1-CONCURRENT-LOCK.
			continue
		}
		cycleEdges := findCrossTUCycle(sccEdges)
		if len(cycleEdges) == 0 {
			continue
		}

		cycleNodes := make([]string, 0, len(cycleEdges)+1)
		outEdges := make([]diag.LockOrderEdge, 0, len(cycleEdges))
		siteDescs := make([]string, 0, len(cycleEdges))
		related := make([]diag.Location, 0, len(cycleEdges))
		for _, ce := range cycleEdges {
			cycleNodes = append(cycleNodes, ce.edge.From)
			outEdges = append(outEdges, ce.edge)
			siteDescs = append(siteDescs, fmt.Sprintf("%s -> %s at %s:%d (%s)",
				ce.edge.From, ce.edge.To, ce.edge.File, ce.edge.Line, ce.edge.Function))
			related = append(related, diag.Location{
				File:    ce.edge.File,
				Line:    ce.edge.Line,
				Column:  1,
				Message: fmt.Sprintf("acquires '%s' while holding '%s' in %s()", ce.edge.To, ce.edge.From, ce.edge.Function),
			})
		}
		cycleNodes = append(cycleNodes, cycleEdges[0].edge.From)

		cycles = append(cycles, diag.LockOrderCycle{
			Nodes: cycleNodes,
			Edges: outEdges,
		})
		diags = append(diags, diag.Diagnostic{
			Gate:     "L1-tartarus-lint",
			Tool:     "tartarus",
			RuleID:   "T-L1-LOCK-ORDER",
			Severity: "error",
			File:     cycleEdges[0].edge.File,
			Line:     cycleEdges[0].edge.Line,
			Column:   1,
			Message: fmt.Sprintf("Cross-TU lock-order cycle (Dir 5.2): %s (%s)",
				strings.Join(cycleNodes, " -> "), strings.Join(siteDescs, "; ")),
			Related: related,
		})
	}

	report := &diag.LockOrderReport{
		Edges:  edges,
		Cycles: cycles,
		Notes:  notes,
	}
	return report, diags, nil
}

// tarjanSCC computes strongly connected components on a deterministic graph.
func tarjanSCC(nodes []string, adj map[string][]string) [][]string {
	index := make(map[string]int, len(nodes))
	lowlink := make(map[string]int, len(nodes))
	onStack := make(map[string]bool, len(nodes))
	var stack []string
	var sccs [][]string
	nextIdx := 0

	var strongConnect func(v string)
	strongConnect = func(v string) {
		index[v] = nextIdx
		lowlink[v] = nextIdx
		nextIdx++
		stack = append(stack, v)
		onStack[v] = true

		for _, w := range adj[v] {
			if _, visited := index[w]; !visited {
				strongConnect(w)
				if lowlink[w] < lowlink[v] {
					lowlink[v] = lowlink[w]
				}
			} else if onStack[w] {
				if index[w] < lowlink[v] {
					lowlink[v] = index[w]
				}
			}
		}

		if lowlink[v] == index[v] {
			var scc []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			sccs = append(sccs, scc)
		}
	}

	for _, n := range nodes {
		if _, visited := index[n]; !visited {
			strongConnect(n)
		}
	}
	return sccs
}

func edgeOrigin(item lockOrderEdgeWithTU) string {
	if item.edge.File != "" {
		return item.edge.File
	}
	return item.tu
}

// findCrossTUCycle finds a shortest simple directed cycle inside an SCC that
// uses edges from at least two distinct acquisition files. sccEdges must be
// sorted deterministically.
func findCrossTUCycle(sccEdges []lockOrderEdgeWithTU) []lockOrderEdgeWithTU {
	out := make(map[string][]lockOrderEdgeWithTU)
	for _, e := range sccEdges {
		out[e.edge.From] = append(out[e.edge.From], e)
	}

	type bfsState struct {
		node  string
		other bool
	}
	type parentStep struct {
		prev bfsState
		edge lockOrderEdgeWithTU
	}

	for _, startEdge := range sccEdges {
		if startEdge.edge.From == startEdge.edge.To {
			continue
		}
		target := startEdge.edge.From
		startOrigin := edgeOrigin(startEdge)
		initState := bfsState{node: startEdge.edge.To, other: false}
		queue := []bfsState{initState}
		visited := map[bfsState]bool{initState: true}
		parent := make(map[bfsState]parentStep)

		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, e := range out[cur.node] {
				if e.edge.From == e.edge.To {
					continue
				}
				nextOther := cur.other || (edgeOrigin(e) != startOrigin)
				if e.edge.To == target {
					if !nextOther {
						continue // never walk back through target; keeps the cycle simple
					}
					// Reconstruct path from initState -> cur, plus e, prefixed by startEdge.
					var rev []lockOrderEdgeWithTU
					rev = append(rev, e)
					s := cur
					for s != initState {
						p := parent[s]
						rev = append(rev, p.edge)
						s = p.prev
					}
					rev = append(rev, startEdge)
					for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
						rev[l], rev[r] = rev[r], rev[l]
					}
					return rev
				}
				ns := bfsState{node: e.edge.To, other: nextOther}
				if !visited[ns] {
					visited[ns] = true
					parent[ns] = parentStep{prev: cur, edge: e}
					queue = append(queue, ns)
				}
			}
		}
	}
	return nil
}
