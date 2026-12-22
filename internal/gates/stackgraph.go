package gates

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/arch"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// tuStackGraphFile matches the JSON emitted by tools/tartarus-lint/src/stackgraph.cpp
// into <outdir>/stackgraph.<sanitized_tu>.json (CP 9.10).
type tuStackGraphFile struct {
	TU                string             `json:"tu"`
	CallOverheadBytes uint64             `json:"call_overhead_bytes"`
	Functions         []tuStackFunction  `json:"functions"`
	AddressTaken      []tuStackAddrTaken `json:"address_taken"`
}

type tuStackFunction struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	File          string   `json:"file"`
	Line          int      `json:"line"`
	External      bool     `json:"external"`
	FrameBytes    uint64   `json:"frame_bytes"`
	HasVLA        bool     `json:"has_vla"`
	DirectCallees []string `json:"direct_callees"`
	IndirectSigs  []string `json:"indirect_sigs"`
}

type tuStackAddrTaken struct {
	ID  string `json:"id"`
	Sig string `json:"sig"`
}

type stackFuncDef struct {
	id            string
	name          string
	tu            string
	file          string
	line          int
	external      bool
	frame         uint64
	hasVLA        bool
	directCallees []string
	indirectSigs  []string
}

type stackEval struct {
	bytes     uint64
	unbounded bool
	reason    string
	path      []diag.StackPathFrame
}

var leon3StackAssignRe = regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*\.\s*;\s*\.\s*\+=\s*([^;]+)\s*;`)

// parseLeon3StackBytes reads the LEON3 main stack (_stack_limit) and trap stack
// (_trap_stack_bottom) sizes directly from arch/leon3/leon3.ld (CP 9.10, A4).
func parseLeon3StackBytes(ld []byte) (mainBytes, trapBytes uint64, err error) {
	matches := leon3StackAssignRe.FindAllSubmatch(ld, -1)
	if len(matches) == 0 {
		return 0, 0, fmt.Errorf("leon3 linker script: no stack size assignments found")
	}
	var haveMain, haveTrap bool
	for _, m := range matches {
		name := string(m[1])
		switch name {
		case "_stack_limit":
			v, perr := parseStackNumber(string(m[2]))
			if perr != nil {
				return 0, 0, fmt.Errorf("leon3 linker script: _stack_limit: %w", perr)
			}
			mainBytes, haveMain = v, true
		case "_trap_stack_bottom":
			v, perr := parseStackNumber(string(m[2]))
			if perr != nil {
				return 0, 0, fmt.Errorf("leon3 linker script: _trap_stack_bottom: %w", perr)
			}
			trapBytes, haveTrap = v, true
		}
	}
	if !haveMain {
		return 0, 0, fmt.Errorf("leon3 linker script: missing _stack_limit assignment")
	}
	if !haveTrap {
		return 0, 0, fmt.Errorf("leon3 linker script: missing _trap_stack_bottom assignment")
	}
	if mainBytes == 0 {
		return 0, 0, fmt.Errorf("leon3 linker script: _stack_limit must be positive")
	}
	if trapBytes == 0 {
		return 0, 0, fmt.Errorf("leon3 linker script: _trap_stack_bottom must be positive")
	}
	return mainBytes, trapBytes, nil
}

func parseStackNumber(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		v, err := strconv.ParseUint(s[2:], 16, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid hex %q: %w", s, err)
		}
		return v, nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid decimal %q: %w", s, err)
	}
	return v, nil
}

// applicableLaneStackBounds returns the real stack sizes of every applicable
// lane that declares a fixed stack size, read from one place per lane
// (CP 9.10, Assembly ruling A4).
func applicableLaneStackBounds(m *contract.Manifest) ([]diag.StackLaneBound, error) {
	if m == nil || m.Triage == "foreign_quarantine" {
		return nil, nil
	}
	var bounds []diag.StackLaneBound
	compliance := m.EffectiveCompliance()

	if Classify("L2-dos", compliance).Mode != ModeSkip &&
		!dosSkippedForConcurrentHosted(m) &&
		(len(m.Targets) == 0 || slices.Contains(m.Targets, lanes.LaneDOS16)) {
		bounds = append(bounds, diag.StackLaneBound{
			Lane:       lanes.LaneDOS16,
			StackBytes: dos16StackBytes,
			Source:     "internal/gates/layer2.go:dos16StackBytes",
		})
	}

	if m.Env == "freestanding" &&
		Classify("L3-sparc-leon3", compliance).Mode != ModeSkip &&
		(len(m.Targets) == 0 || slices.Contains(m.Targets, lanes.LaneLeon3Bare)) {
		// trapBytes (4096 B) is validated here as part of leon3.ld integrity
		// and reserved for CP 9.23 ISR stack accounting (Q18).
		mainBytes, _, err := parseLeon3StackBytes(arch.Leon3LinkerScript)
		if err != nil {
			return nil, err
		}
		bounds = append(bounds, diag.StackLaneBound{
			Lane:       lanes.LaneLeon3Bare,
			StackBytes: mainBytes,
			Source:     "arch/leon3/leon3.ld:_stack_limit",
		})
	}

	sort.Slice(bounds, func(i, j int) bool { return bounds[i].Lane < bounds[j].Lane })
	return bounds, nil
}

// runStackGraphMerge reads every stackgraph.<tu>.json in outDir, merges the
// cross-TU call graph, computes worst-case cumulative stack per external entry
// point, checks profile/manifest and per-lane bounds, and emits
// T-L1-STACK-CALLGRAPH on violations (CP 9.10, Q27, A4). When expectArtifacts
// is true (slice has production C/C++ sources), zero artifacts fail closed so a
// stale lint image can never silently bypass stack checking.
type mergedCallGraph struct {
	defsByID        map[string][]stackFuncDef
	allIDs          []string
	adj             map[string][]string
	conservativeAdj map[string][]string
	selfLoop        map[string]bool
	overhead        uint64
	resolveIndirect func(def stackFuncDef, sig string) []string
}

func runStackGraphMerge(outDir string, m *contract.Manifest, expectArtifacts bool) (*diag.StackReport, []diag.Diagnostic, error) {
	bounds, err := applicableLaneStackBounds(m)
	if err != nil {
		return nil, nil, err
	}
	return mergeStackGraphWithBounds(outDir, m, bounds, expectArtifacts)
}

func loadCallGraph(outDir string, expectArtifacts bool) (*mergedCallGraph, error) {
	paths, err := filepath.Glob(filepath.Join(outDir, "stackgraph.*.json"))
	if err != nil {
		return nil, fmt.Errorf("glob stackgraph files: %w", err)
	}
	sort.Strings(paths)
	if expectArtifacts && len(paths) == 0 {
		return nil, fmt.Errorf("no stackgraph.*.json artifacts emitted by tartarus-lint (rebuild tartarus:dev image)")
	}

	defsByID := make(map[string][]stackFuncDef)
	addrTakenByTU := make(map[string]map[string][]string)
	addrTakenGlobal := make(map[string][]string)
	overhead := uint64(contract.StackCallOverheadBytes)

	for _, p := range paths {
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil, fmt.Errorf("read %s: %w", filepath.Base(p), rerr)
		}
		var doc tuStackGraphFile
		if uerr := json.Unmarshal(raw, &doc); uerr != nil {
			return nil, fmt.Errorf("parse %s: %w", filepath.Base(p), uerr)
		}
		tu := strings.TrimSpace(doc.TU)
		if tu == "" {
			return nil, fmt.Errorf("parse %s: missing 'tu' field", filepath.Base(p))
		}
		if doc.CallOverheadBytes > 0 {
			overhead = doc.CallOverheadBytes
		}
		if len(doc.AddressTaken) > 0 && addrTakenByTU[tu] == nil {
			addrTakenByTU[tu] = make(map[string][]string)
		}
		for _, at := range doc.AddressTaken {
			if at.ID == "" || at.Sig == "" {
				continue
			}
			addrTakenByTU[tu][at.Sig] = append(addrTakenByTU[tu][at.Sig], at.ID)
			addrTakenGlobal[at.Sig] = append(addrTakenGlobal[at.Sig], at.ID)
		}
		for _, fn := range doc.Functions {
			if strings.TrimSpace(fn.Name) == "" {
				continue
			}
			id := fn.ID
			if id == "" {
				if fn.External {
					id = fn.Name
				} else {
					id = "static:" + tu + ":" + fn.Name
				}
			}
			defsByID[id] = append(defsByID[id], stackFuncDef{
				id:            id,
				name:          fn.Name,
				tu:            tu,
				file:          fn.File,
				line:          fn.Line,
				external:      fn.External,
				frame:         fn.FrameBytes,
				hasVLA:        fn.HasVLA,
				directCallees: dedupSorted(fn.DirectCallees),
				indirectSigs:  dedupSorted(fn.IndirectSigs),
			})
		}
	}

	for tu, sigMap := range addrTakenByTU {
		for sig, ids := range sigMap {
			addrTakenByTU[tu][sig] = dedupSorted(ids)
		}
	}
	for sig, ids := range addrTakenGlobal {
		addrTakenGlobal[sig] = dedupSorted(ids)
	}
	for id := range defsByID {
		defs := defsByID[id]
		sort.Slice(defs, func(i, j int) bool {
			if defs[i].tu != defs[j].tu {
				return defs[i].tu < defs[j].tu
			}
			if defs[i].file != defs[j].file {
				return defs[i].file < defs[j].file
			}
			return defs[i].line < defs[j].line
		})
		defsByID[id] = defs
	}

	// Build resolved adjacency over function IDs so Tarjan SCC classifies all
	// direct, cross-TU, and indirect-call cycles cleanly before DAG DP.
	allIDs := make([]string, 0, len(defsByID))
	for id := range defsByID {
		allIDs = append(allIDs, id)
	}
	sort.Strings(allIDs)

	resolveIndirect := func(def stackFuncDef, sig string) []string {
		if targets := addrTakenByTU[def.tu][sig]; len(targets) > 0 {
			return targets
		}
		return addrTakenGlobal[sig]
	}

	adj := make(map[string][]string, len(allIDs))
	conservativeAdj := make(map[string][]string, len(allIDs))
	selfLoop := make(map[string]bool)
	for _, id := range allIDs {
		edgeSet := make(map[string]struct{})
		consSet := make(map[string]struct{})
		for _, def := range defsByID[id] {
			for _, callee := range def.directCallees {
				if _, defined := defsByID[callee]; defined {
					edgeSet[callee] = struct{}{}
					consSet[callee] = struct{}{}
					if callee == id {
						selfLoop[id] = true
					}
				}
			}
			for _, sig := range def.indirectSigs {
				for _, target := range resolveIndirect(def, sig) {
					if _, defined := defsByID[target]; defined {
						edgeSet[target] = struct{}{}
						if target == id {
							selfLoop[id] = true
						}
					}
				}
				// Conservative cross-TU indirect targets for security reachability
				// (Dir 5.3): a TU-local callback with matching signature must not
				// mask a remote address-taken target in another TU.
				for _, target := range addrTakenGlobal[sig] {
					if _, defined := defsByID[target]; defined {
						consSet[target] = struct{}{}
					}
				}
			}
		}
		list := make([]string, 0, len(edgeSet))
		for w := range edgeSet {
			list = append(list, w)
		}
		sort.Strings(list)
		adj[id] = list

		consList := make([]string, 0, len(consSet))
		for w := range consSet {
			consList = append(consList, w)
		}
		sort.Strings(consList)
		conservativeAdj[id] = consList
	}

	return &mergedCallGraph{
		defsByID:        defsByID,
		allIDs:          allIDs,
		adj:             adj,
		conservativeAdj: conservativeAdj,
		selfLoop:        selfLoop,
		overhead:        overhead,
		resolveIndirect: resolveIndirect,
	}, nil
}

func mergeStackGraphWithBounds(outDir string, m *contract.Manifest, bounds []diag.StackLaneBound, expectArtifacts bool) (*diag.StackReport, []diag.Diagnostic, error) {
	graph, err := loadCallGraph(outDir, expectArtifacts)
	if err != nil {
		return nil, nil, err
	}
	return graph.evaluateStack(m, bounds)
}

func (cg *mergedCallGraph) evaluateStack(m *contract.Manifest, bounds []diag.StackLaneBound) (*diag.StackReport, []diag.Diagnostic, error) {
	defsByID := cg.defsByID
	allIDs := cg.allIDs
	adj := cg.adj
	selfLoop := cg.selfLoop
	overhead := cg.overhead
	resolveIndirect := cg.resolveIndirect
	noteSet := make(map[string]struct{})

	inCycle := make(map[string]bool)
	for _, scc := range tarjanSCC(allIDs, adj) {
		if len(scc) > 1 {
			for _, id := range scc {
				inCycle[id] = true
			}
		} else if len(scc) == 1 && selfLoop[scc[0]] {
			inCycle[scc[0]] = true
		}
	}

	frameOf := func(def stackFuncDef) diag.StackPathFrame {
		return diag.StackPathFrame{
			Function:      def.name,
			File:          def.file,
			Line:          def.line,
			FrameBytes:    def.frame,
			OverheadBytes: overhead,
		}
	}

	// Find a concrete simple cycle starting at startID (used only when inCycle[startID]).
	findCyclePath := func(startID string) []diag.StackPathFrame {
		visited := map[string]bool{startID: true}
		parent := make(map[string]string)
		queue := []string{}
		for _, nxt := range adj[startID] {
			if nxt == startID {
				f := frameOf(defsByID[startID][0])
				return []diag.StackPathFrame{f, f}
			}
			if inCycle[nxt] && !visited[nxt] {
				visited[nxt] = true
				parent[nxt] = startID
				queue = append(queue, nxt)
			}
		}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, nxt := range adj[cur] {
				if nxt == startID {
					rev := []string{startID, cur}
					for p := parent[cur]; p != "" && p != startID; p = parent[p] {
						rev = append(rev, p)
					}
					rev = append(rev, startID)
					frames := make([]diag.StackPathFrame, 0, len(rev))
					for i := len(rev) - 1; i >= 0; i-- {
						frames = append(frames, frameOf(defsByID[rev[i]][0]))
					}
					return frames
				}
				if inCycle[nxt] && !visited[nxt] {
					visited[nxt] = true
					parent[nxt] = cur
					queue = append(queue, nxt)
				}
			}
		}
		f := frameOf(defsByID[startID][0])
		return []diag.StackPathFrame{f, f}
	}

	combine := func(a, b stackEval) stackEval {
		if a.unbounded && !b.unbounded {
			return a
		}
		if b.unbounded && !a.unbounded {
			return b
		}
		if a.unbounded && b.unbounded {
			if lessPath(b.path, a.path) {
				return b
			}
			return a
		}
		if b.bytes > a.bytes {
			return b
		}
		if b.bytes < a.bytes {
			return a
		}
		if lessPath(b.path, a.path) {
			return b
		}
		return a
	}

	memo := make(map[string]stackEval, len(allIDs))

	var evalID func(id string) stackEval
	evalDef := func(def stackFuncDef) stackEval {
		selfFrame := frameOf(def)
		self := stackEval{
			bytes: def.frame + overhead,
			path:  []diag.StackPathFrame{selfFrame},
		}
		if def.hasVLA {
			self.unbounded = true
			self.reason = "VLA"
			return self
		}
		best := self
		for _, callee := range def.directCallees {
			if _, defined := defsByID[callee]; !defined {
				// Direct calls to slice-external declarations (e.g. t_assert_fail
				// or dependency APIs) are accounted for in their own slice's
				// stack.by_entry[] for M11 workspace composition.
				continue
			}
			sub := evalID(callee)
			cand := stackEval{
				bytes:     self.bytes + sub.bytes,
				unbounded: sub.unbounded,
				reason:    sub.reason,
				path:      append([]diag.StackPathFrame{selfFrame}, sub.path...),
			}
			if cand.unbounded {
				cand.bytes = 0
			}
			best = combine(best, cand)
		}
		for _, sig := range def.indirectSigs {
			targets := resolveIndirect(def, sig)
			if len(targets) == 0 {
				noteSet[fmt.Sprintf("function %s (%s:%d) makes an indirect call with signature '%s' matching no address-taken target; charging %d B call overhead",
					def.name, def.file, def.line, sig, overhead)] = struct{}{}
				cand := stackEval{
					bytes: self.bytes + overhead,
					path: []diag.StackPathFrame{
						selfFrame,
						{Function: "<indirect:" + sig + ">", File: def.file, Line: def.line, FrameBytes: 0, OverheadBytes: overhead},
					},
				}
				best = combine(best, cand)
				continue
			}
			var maxSub stackEval
			have := false
			for _, target := range targets {
				var sub stackEval
				if _, defined := defsByID[target]; defined {
					sub = evalID(target)
				} else {
					// Address-taken external function declared outside this slice:
					// charge its call overhead conservatively.
					sub = stackEval{
						bytes: overhead,
						path:  []diag.StackPathFrame{{Function: target, File: def.file, Line: def.line, FrameBytes: 0, OverheadBytes: overhead}},
					}
				}
				if !have {
					maxSub, have = sub, true
				} else {
					maxSub = combine(maxSub, sub)
				}
			}
			if have {
				cand := stackEval{
					bytes:     self.bytes + maxSub.bytes,
					unbounded: maxSub.unbounded,
					reason:    maxSub.reason,
					path:      append([]diag.StackPathFrame{selfFrame}, maxSub.path...),
				}
				if cand.unbounded {
					cand.bytes = 0
				}
				best = combine(best, cand)
			}
		}
		return best
	}

	evalID = func(id string) stackEval {
		if v, ok := memo[id]; ok {
			return v
		}
		defs := defsByID[id]
		if len(defs) == 0 {
			return stackEval{}
		}
		if inCycle[id] {
			res := stackEval{
				unbounded: true,
				reason:    "recursion cycle",
				path:      findCyclePath(id),
			}
			memo[id] = res
			return res
		}
		var best stackEval
		for i, def := range defs {
			cand := evalDef(def)
			if i == 0 {
				best = cand
			} else {
				best = combine(best, cand)
			}
		}
		memo[id] = best
		return best
	}

	budget := uint64(contract.StackCeilingFreestanding)
	ceiling := uint64(contract.StackCeilingFreestanding)
	profileLabel := "freestanding"
	if m != nil {
		budget = uint64(m.EffectiveStackBudget())
		ceiling = uint64(m.StackCeiling())
		profileLabel = m.StackProfileLabel()
	}

	entryIDs := make([]string, 0)
	for _, id := range allIDs {
		for _, def := range defsByID[id] {
			if def.external {
				entryIDs = append(entryIDs, id)
				break
			}
		}
	}
	sort.Strings(entryIDs)

	entries := make([]diag.StackEntry, 0, len(entryIDs))
	for _, id := range entryIDs {
		ev := evalID(id)
		first := defsByID[id][0]
		entryFile, entryLine := first.file, first.line
		if len(ev.path) > 0 {
			entryFile, entryLine = ev.path[0].File, ev.path[0].Line
		}
		path := ev.path
		if len(path) == 0 {
			path = []diag.StackPathFrame{frameOf(first)}
		}
		entries = append(entries, diag.StackEntry{
			Entry:           first.name,
			File:            entryFile,
			Line:            entryLine,
			WorstBytes:      ev.bytes,
			Unbounded:       ev.unbounded,
			UnboundedReason: ev.reason,
			Path:            path,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Entry < entries[j].Entry })

	notes := make([]string, 0, len(noteSet))
	for n := range noteSet {
		notes = append(notes, n)
	}
	sort.Strings(notes)

	// Sort lane bounds by Lane for deterministic reporting; check violations
	// against the tightest violated lane.
	sortedBounds := append([]diag.StackLaneBound(nil), bounds...)
	sort.Slice(sortedBounds, func(i, j int) bool { return sortedBounds[i].Lane < sortedBounds[j].Lane })

	report := &diag.StackReport{
		BudgetBytes:       budget,
		CeilingBytes:      ceiling,
		CallOverheadBytes: overhead,
		LaneBounds:        sortedBounds,
		ByEntry:           entries,
		Notes:             notes,
	}

	var diags []diag.Diagnostic
	for _, e := range entries {
		pathText := formatStackPath(e.Path)
		switch {
		case e.Unbounded:
			diags = append(diags, diag.Diagnostic{
				Gate:     "L1-tartarus-lint",
				Tool:     "tartarus",
				RuleID:   "T-L1-STACK-CALLGRAPH",
				Severity: "error",
				File:     e.File,
				Line:     e.Line,
				Column:   1,
				Message: fmt.Sprintf("Entry '%s' has unbounded cumulative stack depth (%s: %s); %s budget is %d bytes",
					e.Entry, e.UnboundedReason, pathText, profileLabel, budget),
				Related: stackRelated(e.Path),
			})
		case e.WorstBytes > budget:
			diags = append(diags, diag.Diagnostic{
				Gate:     "L1-tartarus-lint",
				Tool:     "tartarus",
				RuleID:   "T-L1-STACK-CALLGRAPH",
				Severity: "error",
				File:     e.File,
				Line:     e.Line,
				Column:   1,
				Message: fmt.Sprintf("Entry '%s' worst-case cumulative stack is %d bytes (exceeds %s budget of %d bytes); worst path: %s",
					e.Entry, e.WorstBytes, profileLabel, budget, pathText),
				Related: stackRelated(e.Path),
			})
		default:
			var tightest *diag.StackLaneBound
			for i := range sortedBounds {
				lb := &sortedBounds[i]
				if e.WorstBytes > lb.StackBytes {
					if tightest == nil || lb.StackBytes < tightest.StackBytes {
						tightest = lb
					}
				}
			}
			if tightest != nil {
				diags = append(diags, diag.Diagnostic{
					Gate:     "L1-tartarus-lint",
					Tool:     "tartarus",
					RuleID:   "T-L1-STACK-CALLGRAPH",
					Severity: "error",
					File:     e.File,
					Line:     e.Line,
					Column:   1,
					Message: fmt.Sprintf("Entry '%s' worst-case cumulative stack is %d bytes (exceeds lane '%s' stack of %d bytes from %s); worst path: %s",
						e.Entry, e.WorstBytes, tightest.Lane, tightest.StackBytes, tightest.Source, pathText),
					Related: stackRelated(e.Path),
				})
			}
		}
	}

	return report, diags, nil
}

func dedupSorted(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	cp := append([]string{}, in...)
	sort.Strings(cp)
	out := cp[:0]
	for _, s := range cp {
		if s == "" {
			continue
		}
		if len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}

func lessPath(a, b []diag.StackPathFrame) bool {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i].Function != b[i].Function {
			return a[i].Function < b[i].Function
		}
		if a[i].File != b[i].File {
			return a[i].File < b[i].File
		}
		if a[i].Line != b[i].Line {
			return a[i].Line < b[i].Line
		}
	}
	return len(a) < len(b)
}

func formatStackPath(p []diag.StackPathFrame) string {
	if len(p) == 0 {
		return "<empty>"
	}
	parts := make([]string, 0, len(p))
	for _, f := range p {
		parts = append(parts, fmt.Sprintf("%s(%dB)", f.Function, f.FrameBytes+f.OverheadBytes))
	}
	return strings.Join(parts, " -> ")
}

func stackRelated(p []diag.StackPathFrame) []diag.Location {
	out := make([]diag.Location, 0, len(p))
	for _, f := range p {
		out = append(out, diag.Location{
			File:    f.File,
			Line:    f.Line,
			Column:  1,
			Message: fmt.Sprintf("%s() uses %d B locals + %d B call overhead", f.Function, f.FrameBytes, f.OverheadBytes),
		})
	}
	return out
}
