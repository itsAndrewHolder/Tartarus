package misra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type ownFinding = OwnFinding

// TestOwnFindings (CP 2.12, Q39): every recorded finding in Tartarus's own
// non-slice C is complete, points at a real file line, and has an owning
// checkpoint that exists in the checkpoint index.
func TestOwnFindings(t *testing.T) {
	root := filepath.Join("..", "..")
	b, err := os.ReadFile(filepath.Join(root, "docs", "misra", "own-findings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		SchemaVersion int          `json:"schema_version"`
		Description   string       `json:"description"`
		Entries       []ownFinding `json:"entries"`
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != 1 || len(doc.Entries) == 0 {
		t.Fatalf("schema_version %d, %d entries", doc.SchemaVersion, len(doc.Entries))
	}
	idx, err := os.ReadFile(filepath.Join(root, "docs", "v0.4.0", "checkpoints", "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\| (\d+\.\d+) \|`).FindAllStringSubmatch(string(idx), -1) {
		ids[m[1]] = true
	}
	guideline := regexp.MustCompile(`^((Rule|Dir) \d+\.\d+|T-L1-[A-Z0-9-]+)$`)
	seen := map[string]bool{}
	lines := map[string][]string{}
	for i, e := range doc.Entries {
		where := e.File + ":" + e.Guideline
		if !ids[e.OwnerCheckpoint] {
			t.Errorf("entry %d (%s): owner_checkpoint %q is not in checkpoints/index.md", i, where, e.OwnerCheckpoint)
		}
		if !guideline.MatchString(e.Guideline) {
			t.Errorf("entry %d (%s): guideline %q", i, where, e.Guideline)
		}
		switch e.ToolOrManual {
		case "cppcheck", "tartarus-lint", "manual":
		default:
			t.Errorf("entry %d (%s): tool_or_manual %q", i, where, e.ToolOrManual)
		}
		if strings.TrimSpace(e.Note) == "" {
			t.Errorf("entry %d (%s): empty note", i, where)
		}
		if strings.HasPrefix(e.File, "testdata/") || strings.HasPrefix(e.File, "examples/") {
			t.Errorf("entry %d (%s): slices are never baselined", i, where)
		}
		if _, ok := lines[e.File]; !ok {
			src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.File)))
			if err != nil {
				t.Errorf("entry %d: %v", i, err)
				lines[e.File] = nil
				continue
			}
			lines[e.File] = strings.Split(string(src), "\n")
		}
		if e.Line < 1 || e.Line > len(lines[e.File]) {
			t.Errorf("entry %d (%s): line %d outside the file", i, where, e.Line)
		}
		key := e.File + "|" + e.Guideline + "|" + e.ToolOrManual + "|" + strconv.Itoa(e.Line)
		if seen[key] {
			t.Errorf("entry %d (%s:%d): duplicate", i, where, e.Line)
		}
		seen[key] = true
	}
	// CP 3.5 retired t_assert_fail's fprintf (21.6) and abort (21.8): no entry
	// is owned by 3.5 and the runtime lists no Rule 21.8 finding.
	for _, e := range doc.Entries {
		if e.OwnerCheckpoint == "3.5" {
			t.Errorf("%s:%d %s is still owned by 3.5, which retired it", e.File, e.Line, e.Guideline)
		}
		if e.File == "include/tartarus_runtime.c" && e.Guideline == "Rule 21.8" {
			t.Errorf("include/tartarus_runtime.c:%d lists Rule 21.8; t_assert_fail no longer calls abort", e.Line)
		}
	}
}
