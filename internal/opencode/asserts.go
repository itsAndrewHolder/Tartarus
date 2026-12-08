package opencode

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// AssertSite describes a statement in the original source. The generated
// site number and source offsets are build-local.
type AssertSite struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Function string `json:"function"`
	Ordinal  int    `json:"ordinal"`
	CondText string `json:"cond_text"`
	Kind     string `json:"kind"`
	ID       uint32 `json:"id"`
}

type assertRange struct {
	AssertSite
	Begin int  `json:"begin"`
	End   int  `json:"end"`
	Block bool `json:"block"`
}

func MayContainAssertions(source []byte) bool {
	return bytes.Contains(source, []byte("t_assert")) || bytes.Contains(source, []byte("t_hot_assert"))
}

// OpenCodeAssertFile lowers AST-identified assertion statements and returns
// their original locations. rel is the stable slash-separated source path.
func OpenCodeAssertFile(ctx context.Context, path, rel string, source []byte, flags []string) ([]byte, []AssertSite, error) {
	args := append([]string{"--opencode-asserts", path, "--"}, flags...)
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
	var sites []AssertSite
	var rewritten bytes.Buffer
	offset := 0
	for _, span := range ranges {
		if span.Begin < offset || span.End <= span.Begin || span.End > len(source) {
			return nil, nil, fmt.Errorf("invalid or overlapping assertion range in %s", rel)
		}
		site := span.AssertSite
		site.File = rel
		ordinals[site.Function]++
		site.Ordinal = ordinals[site.Function]
		key := strings.Join([]string{
			rel, site.Function, strconv.Itoa(site.Ordinal), strings.Join(strings.Fields(site.CondText), " "),
		}, "\x00")
		sum := sha256.Sum256([]byte(key))
		site.ID = binary.BigEndian.Uint32(sum[:4])
		if site.ID == 0 {
			return nil, nil, fmt.Errorf("reserved assertion site zero in %s:%d", rel, site.Line)
		}

		rewritten.Write(source[offset:span.Begin])
		start := rewritten.Len()
		if span.Block {
			rewritten.WriteString("{ ")
		}
		head := fmt.Sprintf("if (!(%s)) {", site.CondText)
		tail := fmt.Sprintf("t_assert_fail_at(0x%08xUL);", site.ID)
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
			fmt.Fprintf(&rewritten, "%s\n%s    %s\n%s}", head, indent, tail, indent)
		} else {
			fmt.Fprintf(&rewritten, "%s %s }", head, tail)
		}
		if span.Block {
			rewritten.WriteString(" }")
		}
		// Preserve following line numbers when the generated statement fits in
		// the original line span.
		for i := bytes.Count(rewritten.Bytes()[start:], []byte{'\n'}); i < bytes.Count(source[span.Begin:span.End], []byte{'\n'}); i++ {
			rewritten.WriteByte('\n')
		}
		offset = span.End
		sites = append(sites, site)
	}
	rewritten.Write(source[offset:])
	return rewritten.Bytes(), sites, nil
}
