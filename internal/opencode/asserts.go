package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/linttool"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// Overlay carries the lowered export inputs and their original site metadata.
type Overlay struct {
	Sources map[string][]byte `json:"sources"`
	Table   *sites.Table      `json:"table"`
	// Removed (CP 6.8, --release-hotpath) holds the t_hot_assert sites the
	// pass deleted, keyed by site id; they are absent from Table.
	Removed map[string]sites.Site `json:"removed,omitempty"`
	// Kept holds requested deletions the pass refused.
	Kept map[string]KeptSite `json:"kept,omitempty"`
}

// KeptSite is a requested t_hot_assert deletion that was refused.
type KeptSite struct {
	Reason string   `json:"reason"`
	Unused []string `json:"unused,omitempty"`
}

type assertRange struct {
	sites.Site
	Begin int  `json:"begin"`
	End   int  `json:"end"`
	Block bool `json:"block"`
}

func MayContainAssertions(source []byte) bool {
	return bytes.Contains(source, []byte("t_assert")) || bytes.Contains(source, []byte("t_hot_assert"))
}

// FormalAssertForm selects how L5 rewrites t_assert and t_hot_assert for CBMC
// (CP 7.19g, Rev 8.3 Q5).
type FormalAssertForm string

const (
	// FormalAssertHalting evaluates the condition once, asserts it, then assumes
	// it so impossible post-failure continuations are pruned (CP 7.19a). Default.
	FormalAssertHalting FormalAssertForm = "halting"
	// FormalAssertBare emits a bare __CPROVER_assert without assuming it
	// afterward; faster where the added assume hurts the solver.
	FormalAssertBare FormalAssertForm = "bare"
)

// ParseFormalAssertForm parses a form name ("bare" or "halting").
func ParseFormalAssertForm(s string) (FormalAssertForm, bool) {
	switch FormalAssertForm(strings.TrimSpace(s)) {
	case FormalAssertHalting:
		return FormalAssertHalting, true
	case FormalAssertBare:
		return FormalAssertBare, true
	default:
		return "", false
	}
}

// NormalizeFormalAssertForm returns FormalAssertBare for "bare" and
// FormalAssertHalting for anything else.
func NormalizeFormalAssertForm(form FormalAssertForm) FormalAssertForm {
	if form == FormalAssertBare {
		return FormalAssertBare
	}
	return FormalAssertHalting
}

// OpenCodeAssertFile lowers AST-identified assertion statements and returns
// their original locations. rel is the stable slash-separated source path.
//
// With wrap a statement over 100 columns takes three lines, as in the text an
// export ships. A build that a gate runs must not wrap: every later line would
// move, and with it the place that a sanitizer names (CP 9.13h).
func OpenCodeAssertFile(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int, wrap bool) ([]byte, []sites.Site, error) {
	return rewriteAssertFile(ctx, path, rel, source, flags, salts, false, FormalAssertHalting, nil, wrap)
}

// DeleteAndOpenCodeAssertFile is OpenCodeAssertFile that deletes, whole and
// in source form, every t_hot_assert statement whose site id is in del
// (CP 6.8). The deleted statement keeps its line count, so later lines keep
// their numbers. Deleted sites are returned with Kind "removed".
func DeleteAndOpenCodeAssertFile(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int, del map[uint32]bool, wrap bool) ([]byte, []sites.Site, error) {
	return rewriteAssertFile(ctx, path, rel, source, flags, salts, false, FormalAssertHalting, del, wrap)
}

// FormalAssertFile rewrites the same AST statements as the native lowering
// using the default halting form.
func FormalAssertFile(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int) ([]byte, []sites.Site, error) {
	return FormalAssertFileWithForm(ctx, path, rel, source, flags, salts, FormalAssertHalting)
}

// FormalAssertFileWithForm rewrites AST assertion statements for CBMC using
// the selected form (FormalAssertBare or FormalAssertHalting; CP 7.19g).
func FormalAssertFileWithForm(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int, form FormalAssertForm) ([]byte, []sites.Site, error) {
	return rewriteAssertFile(ctx, path, rel, source, flags, salts, true, NormalizeFormalAssertForm(form), nil, false)
}

func rewriteAssertFile(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int, formal bool, form FormalAssertForm, del map[uint32]bool, wrap bool) ([]byte, []sites.Site, error) {
	mode := []string{"--opencode-asserts"}
	if formal {
		mode = append(mode, "--formal-asserts")
	}
	report, stderr, err := linttool.Output(ctx, mode, []string{path}, flags)
	if err != nil {
		return nil, nil, lintError("open-code "+rel, err, stderr)
	}
	var ranges []assertRange
	if err := json.Unmarshal(report, &ranges); err != nil {
		return nil, nil, fmt.Errorf("read assertion sites for %s: %w", rel, err)
	}
	slices.SortFunc(ranges, func(a, b assertRange) int { return a.Begin - b.Begin })
	ordinals := make(map[string]int)
	var found []sites.Site
	var rewritten bytes.Buffer
	offset := 0
	for _, span := range ranges {
		if span.Begin < offset || span.End <= span.Begin || span.End > len(source) {
			return nil, nil, fmt.Errorf("invalid or overlapping assertion range in %s", rel)
		}
		site := span.Site
		site.File = rel
		if site.Kind == "t_hot_assert" {
			site.Kind = "hot"
		} else {
			site.Kind = "assert"
		}
		ordinals[site.Function]++
		site.Ordinal = ordinals[site.Function]
		site.ID = sites.SaltedID(rel, site.Function, site.Ordinal, []byte(site.CondText), salts)

		rewritten.Write(source[offset:span.Begin])
		start := rewritten.Len()
		if site.Kind == "hot" && del[site.ID] {
			if span.Block {
				rewritten.WriteString(";")
			} else if b := rewritten.Bytes(); len(bytes.TrimRight(b, " \t")) < len(b) {
				// Drop the statement's indentation when it stood alone.
				if trimmed := bytes.TrimRight(b, " \t"); len(trimmed) == 0 || trimmed[len(trimmed)-1] == '\n' {
					rewritten.Truncate(len(trimmed))
					start = rewritten.Len()
				}
			}
			site.Kind = "removed"
		} else if formal {
			writeFormalAssertion(&rewritten, site, form)
		} else {
			writeNativeAssertion(&rewritten, span, site, source, wrap)
		}
		// Preserve following line numbers when the generated statement fits in
		// the original line span.
		for i := bytes.Count(rewritten.Bytes()[start:], []byte{'\n'}); i < bytes.Count(source[span.Begin:span.End], []byte{'\n'}); i++ {
			rewritten.WriteByte('\n')
		}
		offset = span.End
		found = append(found, site)
	}
	rewritten.Write(source[offset:])
	return rewritten.Bytes(), found, nil
}

// writeFormalAssertion writes a site for CBMC under form (CP 7.19a, CP 7.19g):
// neither form evaluates the condition twice. Under halting (the default), a
// false condition fails the site's property and ends the path with
// __CPROVER_assume, matching the native trap (t_rt_trap). Under bare, the
// condition is passed straight to __CPROVER_assert without pruning later paths;
// pass and fail verdicts agree with halting, and L5 re-runs any bare failure
// under halting so reported sites name the true first failure. In both forms
// the assertion stays on the reaching path, so hot-assert coverage
// (--cover assertion) reaches every site whose statement is reached.
func writeFormalAssertion(rewritten *bytes.Buffer, site sites.Site, form FormalAssertForm) {
	if form == FormalAssertBare {
		fmt.Fprintf(rewritten, "__CPROVER_assert((%s), \"tartarus-site-%08x\");", site.CondText, site.ID)
		return
	}
	fmt.Fprintf(rewritten, "{ int t_site_%08x = (%s) ? 1 : 0; __CPROVER_assert(t_site_%08x != 0, \"tartarus-site-%08x\"); __CPROVER_assume(t_site_%08x != 0); }",
		site.ID, site.CondText, site.ID, site.ID, site.ID)
}

func writeNativeAssertion(rewritten *bytes.Buffer, span assertRange, site sites.Site, source []byte, wrap bool) {
	if span.Block {
		rewritten.WriteString("{ ")
	}
	head := fmt.Sprintf("if (!(%s)) {", site.CondText)
	tail := fmt.Sprintf("t_assert_fail(0x%08xUL);", site.ID)
	linePrefix := source[bytes.LastIndexByte(source[:span.Begin], '\n')+1 : span.Begin]
	lastHeadLine := head[strings.LastIndexByte(head, '\n')+1:]
	width := len(lastHeadLine) + len(tail) + len("  }")
	if lastHeadLine == head {
		width += len(linePrefix)
		if span.Block {
			width += 2
		}
	}
	if span.Block {
		width += 2
	}
	if wrap && width > 100 {
		indent := linePrefix[:len(linePrefix)-len(bytes.TrimLeft(linePrefix, " \t"))]
		fmt.Fprintf(rewritten, "%s\n%s    %s\n%s}", head, indent, tail, indent)
	} else {
		fmt.Fprintf(rewritten, "%s %s }", head, tail)
	}
	if span.Block {
		rewritten.WriteString(" }")
	}
}
