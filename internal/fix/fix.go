// Package fix turns the machine-applicable fixes attached to Tartarus
// diagnostics into a reviewable, deterministic patch plan (CP 1.5, D14).
//
// The default is a dry run: Plan.Diff renders a unified diff and never touches
// the workspace. Plan.Apply is the only writer, and Build refuses to emit an
// edit for any file the L0 contract lock protects, so a fix can never silently
// rewrite a locked manifest, header, test or formal harness.
package fix

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const (
	// StampPrefix marks line 1 of a file that already carries the provenance
	// stamp, so a re-run replaces it instead of stacking a second one.
	StampPrefix = "/* @tartarus-file"

	// StampRuleID is the L1 rule whose machine fix (re)writes the stamp.
	StampRuleID = "T-L1-PROVENANCE-STAMP"
	// StampFixID is the id of the generated stamp fix.
	StampFixID = "provenance-stamp"
	// LockedRuleID is the rule id of a refusal to edit an L0-locked file.
	LockedRuleID = "T-FIX-LOCKED"

	// diffContext is how many unchanged lines surround each unified-diff hunk.
	diffContext = 3
)

// workspacePrefixes are the container/sandbox roots tools prepend to paths in
// their output; they are stripped so every path is slice-relative.
var workspacePrefixes = []string{"/workspace/src/", "/workspace/", "/src/"}

// StampLine renders the CP 1.5 provenance stamp line (no trailing newline).
func StampLine(version, env, mem string) string {
	return contract.StampLineV1(version, env, mem)
}

// StampLineV2 renders the CP 3.8 schema=2 stamp for a schema_version 2
// manifest: compliance=portable, or compliance=non_portable with the tier as
// profile and the manifest's compliance_reason as reason. The reason is put on
// one line and can never close the comment early.
func StampLineV2(version, env, mem, compliance, reason string) string {
	return contract.StampLineV2(version, env, mem, compliance, reason)
}

// StampFor picks the stamp a manifest wants: schema=1 for schema_version 1,
// schema=2 (with the compliance fields) otherwise.
func StampFor(version string, schemaVersion int, env, mem, compliance, reason string) string {
	if schemaVersion >= 2 {
		return StampLineV2(version, env, mem, compliance, reason)
	}
	return StampLine(version, env, mem)
}

// AttachStampFixes gives every T-L1-PROVENANCE-STAMP diagnostic that carries no
// fix yet a machine-applicable stamp fix. Line 1 that already starts with
// StampPrefix is replaced in place; otherwise the stamp is inserted at the very
// top of the file. A file that cannot be read is skipped (no fix attached).
func AttachStampFixes(rep *diag.Report, dir, stamp string) {
	if rep == nil {
		return
	}
	for i := range rep.Diagnostics {
		d := &rep.Diagnostics[i]
		if d.RuleID != StampRuleID || len(d.Fixes) > 0 {
			continue
		}
		rel := RelPath(dir, d.File)
		if rel == "" || rel == "." {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		f := diag.Fix{
			ID:            StampFixID,
			Applicability: diag.ApplicabilityMachine,
		}
		first := firstLine(string(data))
		if strings.HasPrefix(first, StampPrefix) {
			f.Range = diag.Range{StartLine: 1, StartCol: 1, EndLine: 1, EndCol: len(first) + 1}
			f.Replacement = stamp
		} else {
			f.Range = diag.Range{StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 1}
			f.Replacement = stamp + "\n"
		}
		d.Fixes = append(d.Fixes, f)
	}
}

// RelPath normalizes a diagnostic path into a clean, slash-separated path
// relative to the slice directory dir. Workspace prefixes are stripped first;
// an absolute path that lives under dir is made relative to it.
func RelPath(dir, file string) string {
	p := strings.TrimSpace(filepath.ToSlash(file))
	if p == "" {
		return ""
	}
	for _, prefix := range workspacePrefixes {
		if strings.HasPrefix(p, prefix) {
			p = strings.TrimPrefix(p, prefix)
			break
		}
	}
	if dir != "" && path.IsAbs(p) {
		if absDir, err := filepath.Abs(dir); err == nil {
			absDir = strings.TrimSuffix(filepath.ToSlash(absDir), "/")
			switch {
			case p == absDir:
				p = "."
			case strings.HasPrefix(p, absDir+"/"):
				p = p[len(absDir)+1:]
			}
		}
	}
	return path.Clean(p)
}

// LockedFiles is the set of L0-locked, slice-relative paths: the manifest, the
// lock and state files, the canonical header, every test source and every
// formal harness that ComputeLock hashes into the lock digest.
func LockedFiles(dir string, m *contract.Manifest) map[string]bool {
	locked := make(map[string]bool, 8)
	add := func(p string) {
		if strings.TrimSpace(p) == "" {
			return
		}
		locked[RelPath(dir, p)] = true
	}
	add(contract.ManifestFilename)
	add(contract.LockFilename)
	add(contract.StateFilename)
	add(contract.TierRatchetFilename)
	if m == nil {
		return locked
	}
	add(m.Header)
	for _, tf := range m.Tests {
		add(tf)
	}
	for _, bench := range m.Benches {
		add(bench)
	}
	for _, fh := range m.FormalHarnesses {
		add(fh)
	}
	for _, fm := range m.FormalModels {
		add(fm)
	}
	// The lock also hashes the legacy-oracle inputs (Layer 0B).
	if m.LegacyOracle != nil {
		for _, src := range m.LegacyOracle.Sources {
			add(src)
		}
	}
	// CP 4.11: the lock hashes every exec_oracle corpus file, so fix may not touch
	// any existing or newly added path under exec_oracle.corpus_dir.
	if m.ExecOracle != nil {
		if corpusRel := RelPath(dir, m.ExecOracle.CorpusDir); corpusRel != "" && corpusRel != "." {
			locked[strings.TrimSuffix(corpusRel, "/")+"/"] = true
		}
		if files, err := contract.ExecOracleCorpusFiles(dir, m); err == nil {
			for _, f := range files {
				add(f)
			}
		}
	}
	return locked
}

// isLockedPath reports whether rel matches a locked file or falls inside a
// locked directory prefix (marked by a trailing "/").
func isLockedPath(rel string, locked map[string]bool) bool {
	if locked[rel] {
		return true
	}
	for k := range locked {
		if strings.HasSuffix(k, "/") && strings.HasPrefix(rel, k) {
			return true
		}
	}
	return false
}

// Edit is one accepted machine fix, addressed by slice-relative file.
type Edit struct {
	File   string
	RuleID string
	Fix    diag.Fix
}

// Plan is the outcome of a dry run: the machine edits that would be applied,
// suggested edits listed for review only (never applied automatically), fixes
// refused because they touch L0-locked files, and human-readable reasons for
// every fix that was dropped.
type Plan struct {
	Edits     []Edit
	Suggested []Edit
	Locked    []diag.Diagnostic
	Skipped   []string
	// NoMechanical lists occurrences that carry a fix of applicability none
	// with a reason, among them every occurrence a producer declined (CP 8.18).
	NoMechanical []NoFix
}

// NoFix is one occurrence left for a person: no edit is unambiguous.
type NoFix struct {
	File   string `json:"file"`
	RuleID string `json:"rule_id"`
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// Build selects the machine-applicable fixes of rep into Plan.Edits and
// suggested fixes into Plan.Suggested (dry-run review only; never applied by
// Apply). Machine fixes on locked files are refused with a T-FIX-LOCKED
// diagnostic; an overlapping fix in the same file is skipped so report order
// always wins. The fix producers (producers.go) run first, over a copy of
// rep, for rules whose findings come without a fix of their own.
func Build(rep diag.Report, dir string, locked map[string]bool) Plan {
	plan := Plan{}
	attachProducerFixes(&rep, dir)
	for _, d := range rep.Diagnostics {
		for _, f := range d.Fixes {
			if f.Applicability == diag.ApplicabilityNone && f.NoMechanicalFixReason != "" {
				plan.NoMechanical = append(plan.NoMechanical, NoFix{File: RelPath(dir, d.File), RuleID: d.RuleID,
					Line: f.Range.StartLine, Reason: f.NoMechanicalFixReason})
			}
		}
	}
	accepted := make(map[string][]diag.Range, 8)
	acceptedSuggested := make(map[string][]diag.Range, 8)
	for _, d := range rep.Diagnostics {
		for _, f := range d.Fixes {
			if f.Applicability != diag.ApplicabilityMachine {
				continue
			}
			rel := RelPath(dir, d.File)
			if rel == "" || rel == "." {
				plan.Skipped = append(plan.Skipped, fmt.Sprintf(
					"fix %s for %s: diagnostic has no resolvable file", f.ID, d.RuleID))
				continue
			}
			if isLockedPath(rel, locked) {
				plan.Locked = append(plan.Locked, diag.Diagnostic{
					Gate:     "fix",
					Tool:     "tartarus",
					RuleID:   LockedRuleID,
					Severity: "error",
					File:     rel,
					Line:     f.Range.StartLine,
					Message: fmt.Sprintf("Refusing to apply fix %s for %s: %s is locked by the L0 contract.",
						f.ID, d.RuleID, rel),
				})
				continue
			}
			if prior, clash := firstOverlap(accepted[rel], f.Range); clash {
				plan.Skipped = append(plan.Skipped, fmt.Sprintf(
					"fix %s for %s in %s: range overlaps an earlier machine fix at %d:%d",
					f.ID, d.RuleID, rel, prior.StartLine, prior.StartCol))
				continue
			}
			accepted[rel] = append(accepted[rel], f.Range)
			plan.Edits = append(plan.Edits, Edit{File: rel, RuleID: d.RuleID, Fix: f})
		}
	}
	for _, d := range rep.Diagnostics {
		for _, f := range d.Fixes {
			if f.Applicability != diag.ApplicabilitySuggested {
				continue
			}
			rel := RelPath(dir, d.File)
			if rel == "" || rel == "." {
				plan.Skipped = append(plan.Skipped, fmt.Sprintf(
					"suggested fix %s for %s: diagnostic has no resolvable file", f.ID, d.RuleID))
				continue
			}
			if prior, clash := firstOverlap(accepted[rel], f.Range); clash {
				plan.Skipped = append(plan.Skipped, fmt.Sprintf(
					"suggested fix %s for %s in %s: range overlaps an earlier machine fix at %d:%d",
					f.ID, d.RuleID, rel, prior.StartLine, prior.StartCol))
				continue
			}
			if prior, clash := firstOverlap(acceptedSuggested[rel], f.Range); clash {
				plan.Skipped = append(plan.Skipped, fmt.Sprintf(
					"suggested fix %s for %s in %s: range overlaps an earlier suggested fix at %d:%d",
					f.ID, d.RuleID, rel, prior.StartLine, prior.StartCol))
				continue
			}
			acceptedSuggested[rel] = append(acceptedSuggested[rel], f.Range)
			plan.Suggested = append(plan.Suggested, Edit{File: rel, RuleID: d.RuleID, Fix: f})
		}
	}
	sortEdits(plan.Edits)
	sortEdits(plan.Suggested)
	return plan
}

func sortEdits(edits []Edit) {
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].File != edits[j].File {
			return edits[i].File < edits[j].File
		}
		si, ei := rangeBounds(edits[i].Fix.Range)
		sj, ej := rangeBounds(edits[j].Fix.Range)
		if si != sj {
			return si.less(sj)
		}
		return ei.less(ej)
	})
}

// Diff renders a unified diff of what Apply would write, computed in memory.
// It returns "" when the plan has no machine edits and never touches the workspace.
func (p Plan) Diff(dir string) (string, error) {
	return diffEdits(dir, p.Edits)
}

// SuggestedDiff renders a unified diff of suggested (non-machine) fixes in
// memory for dry-run review. Apply never writes these edits to disk.
func (p Plan) SuggestedDiff(dir string) (string, error) {
	return diffEdits(dir, p.Suggested)
}

func diffEdits(dir string, edits []Edit) (string, error) {
	names, byFile := groupEdits(edits)
	if len(names) == 0 {
		return "", nil
	}
	var out strings.Builder
	for _, name := range names {
		orig, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return "", fmt.Errorf("read %s: %w", name, err)
		}
		updated, err := applyToContent(orig, byFile[name])
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		out.WriteString(fileDiff(name, splitLines(string(orig)), splitLines(string(updated))))
	}
	return out.String(), nil
}

// Apply writes the plan to disk. Per file the edits are applied bottom-up so
// earlier positions stay valid, then the result is written to a temp file in
// the same directory, chmod'ed to the original mode and renamed into place.
func (p Plan) Apply(dir string) error {
	names, byFile := p.grouped()
	for _, name := range names {
		full := filepath.Join(dir, filepath.FromSlash(name))
		orig, err := os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		updated, err := applyToContent(orig, byFile[name])
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := writeAtomic(full, updated); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	return nil
}

// grouped returns the edited files in sorted order with their fixes.
func (p Plan) grouped() ([]string, map[string][]diag.Fix) {
	return groupEdits(p.Edits)
}

func groupEdits(edits []Edit) ([]string, map[string][]diag.Fix) {
	byFile := make(map[string][]diag.Fix, len(edits))
	var names []string
	for _, e := range edits {
		if _, seen := byFile[e.File]; !seen {
			names = append(names, e.File)
		}
		byFile[e.File] = append(byFile[e.File], e.Fix)
	}
	sort.Strings(names)
	return names, byFile
}

// --- positions -------------------------------------------------------------

// position is a 1-based (line, column) point in a file.
type position struct {
	line int
	col  int
}

func (p position) less(q position) bool {
	if p.line != q.line {
		return p.line < q.line
	}
	return p.col < q.col
}

// rangeBounds normalizes a diag.Range into a half-open [start, end) interval.
func rangeBounds(r diag.Range) (position, position) {
	s := position{line: max(1, r.StartLine), col: max(1, r.StartCol)}
	e := position{line: max(1, r.EndLine), col: max(1, r.EndCol)}
	if e.less(s) {
		s, e = e, s
	}
	return s, e
}

// rangesOverlap reports whether two half-open ranges touch the same source.
// Two insertions overlap only when they sit at exactly the same point; a range
// and an insertion overlap when the insertion falls inside it.
func rangesOverlap(a, b diag.Range) bool {
	aS, aE := rangeBounds(a)
	bS, bE := rangeBounds(b)
	aEmpty := aS == aE
	bEmpty := bS == bE
	switch {
	case aEmpty && bEmpty:
		return aS == bS
	case aEmpty:
		return !aS.less(bS) && aS.less(bE)
	case bEmpty:
		return !bS.less(aS) && bS.less(aE)
	default:
		return aS.less(bE) && bS.less(aE)
	}
}

// firstOverlap returns the first accepted range that clashes with r.
func firstOverlap(existing []diag.Range, r diag.Range) (diag.Range, bool) {
	for _, prev := range existing {
		if rangesOverlap(prev, r) {
			return prev, true
		}
	}
	return diag.Range{}, false
}

// --- content application ---------------------------------------------------

// lineStarts returns the byte offset at which each line begins (1-based lines).
func lineStarts(content []byte) []int {
	starts := make([]int, 0, 16)
	starts = append(starts, 0)
	for i, b := range content {
		if b == '\n' && i+1 < len(content) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// offsetOf converts a 1-based line/column to a byte offset. Columns are byte
// columns and end-exclusive; a column past the end of its line clamps to the
// last byte of that line, so EndCol = len(line)+1 means "up to the newline".
func offsetOf(starts []int, total, line, col int) int {
	if line < 1 {
		line = 1
	}
	if line > len(starts) {
		return total
	}
	base := starts[line-1]
	end := total
	if line < len(starts) {
		end = starts[line] - 1
	}
	if col < 1 {
		col = 1
	}
	off := base + col - 1
	if off > end {
		off = end
	}
	return off
}

// applyToContent applies every fix for one file bottom-up.
func applyToContent(content []byte, fixes []diag.Fix) ([]byte, error) {
	if len(fixes) == 0 {
		return content, nil
	}
	starts := lineStarts(content)
	total := len(content)

	type span struct {
		start int
		end   int
		repl  string
	}
	spans := make([]span, 0, len(fixes))
	for _, f := range fixes {
		s := offsetOf(starts, total, f.Range.StartLine, f.Range.StartCol)
		e := offsetOf(starts, total, f.Range.EndLine, f.Range.EndCol)
		if e < s {
			s, e = e, s
		}
		spans = append(spans, span{start: s, end: e, repl: f.Replacement})
	}
	bottomUp := func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start > spans[j].start
		}
		return spans[i].end > spans[j].end
	}
	if !sort.SliceIsSorted(spans, bottomUp) {
		sort.SliceStable(spans, bottomUp)
	}

	out := content
	for _, sp := range spans {
		if sp.start < 0 || sp.end > len(out) || sp.start > sp.end {
			return nil, fmt.Errorf("fix range out of bounds (file has %d bytes)", len(out))
		}
		next := make([]byte, 0, len(out)-(sp.end-sp.start)+len(sp.repl))
		next = append(next, out[:sp.start]...)
		next = append(next, sp.repl...)
		next = append(next, out[sp.end:]...)
		out = next
	}
	return out, nil
}

// writeAtomic replaces path with content via a temp file in the same directory,
// preserving the original permission bits.
func writeAtomic(path string, content []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tartarus-fix-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(name)
	}
	if _, err := tmp.Write(content); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// --- unified diff ----------------------------------------------------------

// diffOp is one line of an edit script: ' ' unchanged, '-' removed, '+' added.
type diffOp struct {
	kind byte
	text string
}

// firstLine returns the text of line 1 of s (without its newline).
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// splitLines splits s into lines, dropping the empty element produced by a
// trailing newline.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if n := len(lines); lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

// diffLines produces an LCS-based edit script between two line arrays.
func diffLines(a, b []string) []diffOp {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix &&
		a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	ops := make([]diffOp, 0, len(a)+len(b))
	for _, l := range a[:prefix] {
		ops = append(ops, diffOp{kind: ' ', text: l})
	}
	ops = append(ops, lcsOps(a[prefix:len(a)-suffix], b[prefix:len(b)-suffix])...)
	for _, l := range a[len(a)-suffix:] {
		ops = append(ops, diffOp{kind: ' ', text: l})
	}
	return ops
}

// lcsOps is the plain LCS dynamic-programming diff of two line slices.
func lcsOps(a, b []string) []diffOp {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	ops := make([]diffOp, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{kind: ' ', text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ops = append(ops, diffOp{kind: '-', text: a[i]})
			i++
		default:
			ops = append(ops, diffOp{kind: '+', text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{kind: '-', text: a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{kind: '+', text: b[j]})
	}
	return ops
}

// fileDiff renders the unified diff of one file, "" when nothing changed.
func fileDiff(name string, a, b []string) string {
	if len(a) == len(b) {
		same := true
		for i := range a {
			if a[i] != b[i] {
				same = false
				break
			}
		}
		if same {
			return ""
		}
	}
	ops := diffLines(a, b)
	var changes []int
	for i, op := range ops {
		if op.kind != ' ' {
			changes = append(changes, i)
		}
	}
	if len(changes) == 0 {
		return ""
	}

	// aBefore[i]/bBefore[i]: how many a/b lines are consumed by ops[:i].
	aBefore := make([]int, len(ops)+1)
	bBefore := make([]int, len(ops)+1)
	for i, op := range ops {
		aBefore[i+1] = aBefore[i]
		bBefore[i+1] = bBefore[i]
		if op.kind != '+' {
			aBefore[i+1]++
		}
		if op.kind != '-' {
			bBefore[i+1]++
		}
	}

	var out strings.Builder
	fmt.Fprintf(&out, "--- a/%s\n+++ b/%s\n", name, name)
	for idx := 0; idx < len(changes); {
		lo := max(0, changes[idx]-diffContext)
		hi := min(len(ops), changes[idx]+1+diffContext)
		next := idx + 1
		for next < len(changes) {
			nlo := max(0, changes[next]-diffContext)
			if nlo > hi {
				break
			}
			hi = max(hi, min(len(ops), changes[next]+1+diffContext))
			next++
		}
		aStart := aBefore[lo] + 1
		aCount := aBefore[hi] - aBefore[lo]
		bStart := bBefore[lo] + 1
		bCount := bBefore[hi] - bBefore[lo]
		if aCount == 0 {
			aStart = aBefore[lo]
		}
		if bCount == 0 {
			bStart = bBefore[lo]
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", aStart, aCount, bStart, bCount)
		for _, op := range ops[lo:hi] {
			out.WriteByte(op.kind)
			out.WriteString(op.text)
			out.WriteByte('\n')
		}
		idx = next
	}
	return out.String()
}
