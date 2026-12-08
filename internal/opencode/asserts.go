package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

// Overlay carries the lowered export inputs and their original site metadata.
type Overlay struct {
	Sources map[string][]byte `json:"sources"`
	Table   *sites.Table      `json:"table"`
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

// OpenCodeAssertFile lowers AST-identified assertion statements and returns
// their original locations. rel is the stable slash-separated source path.
func OpenCodeAssertFile(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int) ([]byte, []sites.Site, error) {
	return rewriteAssertFile(ctx, path, rel, source, flags, salts, false)
}

// FormalAssertFile rewrites the same AST statements as the native lowering.
func FormalAssertFile(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int) ([]byte, []sites.Site, error) {
	return rewriteAssertFile(ctx, path, rel, source, flags, salts, true)
}

func rewriteAssertFile(ctx context.Context, path, rel string, source []byte, flags []string, salts map[string]int, formal bool) ([]byte, []sites.Site, error) {
	args := []string{"--opencode-asserts"}
	if formal {
		args = append(args, "--formal-asserts")
	}
	args = append(args, path, "--")
	args = append(args, flags...)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "tartarus-lint", args...)
	cmd.Stderr = &stderr
	report, err := cmd.Output()
	if err != nil {
		return nil, nil, fmt.Errorf("open-code %s: %w: %s", rel, err, stderr.String())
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
		if formal {
			fmt.Fprintf(&rewritten, "__CPROVER_assert((%s), \"tartarus-site-%08x\");", site.CondText, site.ID)
		} else {
			writeNativeAssertion(&rewritten, span, site, source)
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

func writeNativeAssertion(rewritten *bytes.Buffer, span assertRange, site sites.Site, source []byte) {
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
	if width > 100 {
		indent := linePrefix[:len(linePrefix)-len(bytes.TrimLeft(linePrefix, " \t"))]
		fmt.Fprintf(rewritten, "%s\n%s    %s\n%s}", head, indent, tail, indent)
	} else {
		fmt.Fprintf(rewritten, "%s %s }", head, tail)
	}
	if span.Block {
		rewritten.WriteString(" }")
	}
}
