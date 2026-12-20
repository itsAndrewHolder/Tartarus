package diag

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	// RulesDocBeginMarker and RulesDocEndMarker bound the generated body of
	// docs/rules.md (CP 7.19i, Rev 8.3 Q17).
	RulesDocBeginMarker = "<!-- BEGIN GENERATED: rule-reference (source: internal/diag/rules.go ruleRegistry; generator: scripts/gen-rules-md.sh; do not edit) -->"
	RulesDocEndMarker   = "<!-- END GENERATED: rule-reference -->"
)

type dynamicRuleFamily struct {
	Pattern string
	Layer   string
	Cause   string
	Fix     string
}

var dynamicRuleFamilies = []dynamicRuleFamily{
	{
		Pattern: "T-MISRA-<X.Y> / T-MISRA-DIR-<X.Y>",
		Layer:   "L1",
		Cause:   "MISRA C:2025 guideline violation reported by the static analyzer (re-keyed to MISRA C:2025 numbers; zero copyrighted MISRA prose).",
		Fix:     "Run `tartarus explain <RULE_ID>` or `tartarus explain --misra <id>` for Tartarus's engineering hint and coverage row; see `docs/misra/gep.md`.",
	},
	{
		Pattern: "T-CPPCHECK-<id>",
		Layer:   "L1",
		Cause:   "Cppcheck dataflow, null-pointer, dead-store, or scope finding.",
		Fix:     "Run `tartarus explain T-CPPCHECK-<id>` and fix the underlying C89 dataflow or block scope.",
	},
	{
		Pattern: "T-CLANG-TIDY-<check>",
		Layer:   "L1",
		Cause:   "Clang-Tidy static analysis finding.",
		Fix:     "Run `tartarus explain T-CLANG-TIDY-<check>` and address the reported C89 bug or conversion issue.",
	},
	{
		Pattern: "T-GCC-<flag>",
		Layer:   "L1",
		Cause:   "Strict C89 GCC compile or warning-as-error finding.",
		Fix:     "Run `tartarus explain T-GCC-<flag>` and fix the strict C89 diagnostic.",
	},
	{
		Pattern: "T-CLANG-<flag> / T-CLANG++-<flag>",
		Layer:   "L1",
		Cause:   "Strict C89 Clang or C++ polyglot header diagnostic.",
		Fix:     "Run `tartarus explain T-CLANG-<flag>` and fix the reported compiler error or warning.",
	},
	{
		Pattern: "T-L4-<GATE>-COMPILE",
		Layer:   "L4",
		Cause:   "Compilation failed while building a Layer 4 lane or sanitizer target.",
		Fix:     "Fix the compiler error reported in the diagnostic message, then rerun the failed gate via its `repro` command.",
	},
}

// EscapeMDCell normalizes text for a single GFM table cell.
func EscapeMDCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.TrimSpace(s)
}

func layerOrderKey(layer string) (int, string) {
	switch layer {
	case "L0":
		return 0, layer
	case "L1":
		return 1, layer
	case "L2":
		return 2, layer
	case "L3":
		return 3, layer
	case "L4":
		return 4, layer
	case "L5":
		return 5, layer
	default:
		return 10, layer
	}
}

// RenderRulesMarkdown renders the generated body of docs/rules.md from the
// static rule registry (`AllRules()`) and the dynamic rule family summary.
// It emits only Tartarus's own engineering text (id, layer, cause, fix) and
// never includes copyrighted MISRA prose.
func RenderRulesMarkdown(rules []RuleDoc) (string, error) {
	sorted := make([]RuleDoc, len(rules))
	copy(sorted, rules)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ID < sorted[j].ID
	})

	canon, err := json.Marshal(sorted)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canon)

	byLayer := map[string][]RuleDoc{}
	var layers []string
	for _, r := range sorted {
		if _, seen := byLayer[r.Layer]; !seen {
			layers = append(layers, r.Layer)
		}
		byLayer[r.Layer] = append(byLayer[r.Layer], r)
	}
	sort.Slice(layers, func(i, j int) bool {
		oi, li := layerOrderKey(layers[i])
		oj, lj := layerOrderKey(layers[j])
		if oi != oj {
			return oi < oj
		}
		return li < lj
	})

	var b bytes.Buffer
	fmt.Fprintf(&b, "<!-- source-sha256: %s -->\n\n", hex.EncodeToString(sum[:]))
	fmt.Fprintf(&b, "Generated from `internal/diag/rules.go` (`ruleRegistry`): **%d static rules** across **%d layers**, plus **%d dynamic rule families**. For full rationale, C89 examples, and machine-fix metadata run `tartarus explain <RULE_ID>` or `tartarus explain --list [--json]`.\n\n", len(sorted), len(layers), len(dynamicRuleFamilies))

	fmt.Fprintln(&b, "## Dynamic Rule Families")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "| Pattern | Layer | Cause | Fix |")
	fmt.Fprintln(&b, "| :--- | :--- | :--- | :--- |")
	for _, fam := range dynamicRuleFamilies {
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | %s |\n",
			EscapeMDCell(fam.Pattern),
			EscapeMDCell(fam.Layer),
			EscapeMDCell(fam.Cause),
			EscapeMDCell(fam.Fix),
		)
	}

	for _, layer := range layers {
		group := byLayer[layer]
		fmt.Fprintf(&b, "\n## Layer %s (%d rules)\n\n", EscapeMDCell(layer), len(group))
		fmt.Fprintln(&b, "| Rule ID | Layer | Cause | Fix | CWE |")
		fmt.Fprintln(&b, "| :--- | :--- | :--- | :--- | :--- |")
		for _, r := range group {
			fixText := EscapeMDCell(r.Hint)
			if r.FixKind != "" {
				fixText = fmt.Sprintf("%s _(fix: `%s`)_", fixText, EscapeMDCell(r.FixKind))
			}
			fmt.Fprintf(&b, "| `%s` | `%s` | %s | %s | %s |\n",
				EscapeMDCell(r.ID),
				EscapeMDCell(r.Layer),
				EscapeMDCell(r.Summary),
				fixText,
				ruleCWECell(r),
			)
		}
	}

	return b.String(), nil
}

// UpdateMarkedSection replaces the content strictly between beginMarker and
// endMarker in doc. Both markers must appear exactly once and in order.
func UpdateMarkedSection(doc, beginMarker, endMarker, body string) (string, error) {
	beginIdx := strings.Index(doc, beginMarker)
	if beginIdx < 0 {
		return "", fmt.Errorf("missing begin marker %q", beginMarker)
	}
	if strings.Count(doc, beginMarker) != 1 {
		return "", fmt.Errorf("duplicate begin marker %q", beginMarker)
	}
	endIdx := strings.Index(doc, endMarker)
	if endIdx < 0 {
		return "", fmt.Errorf("missing end marker %q", endMarker)
	}
	if strings.Count(doc, endMarker) != 1 {
		return "", fmt.Errorf("duplicate end marker %q", endMarker)
	}
	afterBegin := beginIdx + len(beginMarker)
	if endIdx < afterBegin {
		return "", fmt.Errorf("end marker appears before begin marker")
	}
	trimmed := strings.TrimRight(body, "\n")
	return doc[:afterBegin] + "\n" + trimmed + "\n" + doc[endIdx:], nil
}

// ruleCWECell renders a rule's CWE tags for docs/rules.md (CP 8.17): MISRA
// C:2025 Addendum 5 ids marked "(M)", Tartarus's fixture-proven ids "(T)".
func ruleCWECell(r RuleDoc) string {
	if len(r.CWE) == 0 {
		return "-"
	}
	misraSet := map[string]bool{}
	for _, id := range r.CWEMisra {
		misraSet[id] = true
	}
	ownSet := map[string]bool{}
	for _, c := range r.CWETartarus {
		ownSet[c.CWE] = true
	}
	parts := make([]string, 0, len(r.CWE))
	for _, id := range r.CWE {
		var src []string
		if misraSet[id] {
			src = append(src, "M")
		}
		if ownSet[id] {
			src = append(src, "T")
		}
		if len(src) == 0 {
			parts = append(parts, id)
			continue
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", id, strings.Join(src, ",")))
	}
	return strings.Join(parts, ", ")
}
