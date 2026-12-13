package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func firstLineDiff(a, b string) string {
	la := strings.Split(a, "\n")
	lb := strings.Split(b, "\n")
	n := len(la)
	if len(lb) > n {
		n = len(lb)
	}
	for i := 0; i < n; i++ {
		var sa, sb string
		if i < len(la) {
			sa = la[i]
		}
		if i < len(lb) {
			sb = lb[i]
		}
		if sa != sb {
			return "line " + strconv.Itoa(i+1) + ":\n  have: " + sa + "\n  want: " + sb
		}
	}
	return "files differ"
}

// TestHelpCoversRunCLI verifies that every command dispatched in runCLI
// appears in cliCommands or hiddenCLICommands, and every cliCommands entry is
// dispatched in runCLI (CP 7.19i).
func TestHelpCoversRunCLI(t *testing.T) {
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, "main.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse main.go: %v", err)
	}
	dispatched := map[string]bool{}
	flagAliases := map[string]bool{"-h": true, "--help": true, "-v": true, "--version": true}
	foundRunCLI := false
	for _, decl := range af.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Name.Name != "runCLI" {
			continue
		}
		foundRunCLI = true
		for _, stmt := range fd.Body.List {
			sw, ok := stmt.(*ast.SwitchStmt)
			if !ok {
				continue
			}
			for _, c := range sw.Body.List {
				cc, ok := c.(*ast.CaseClause)
				if !ok {
					continue
				}
				for _, expr := range cc.List {
					lit, ok := expr.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					name, err := strconv.Unquote(lit.Value)
					if err != nil || flagAliases[name] {
						continue
					}
					dispatched[name] = true
				}
			}
		}
	}
	if !foundRunCLI {
		t.Fatalf("runCLI not found in main.go")
	}

	seen := map[string]bool{}
	for _, c := range cliCommands {
		if c.Name == "" || c.Summary == "" || len(c.Usage) == 0 {
			t.Errorf("cliCommands entry %+v missing name, summary, or usage", c)
		}
		if seen[c.Name] {
			t.Errorf("duplicate cliCommands entry %q", c.Name)
		}
		seen[c.Name] = true
		if hiddenCLICommands[c.Name] {
			t.Errorf("command %q is listed in both cliCommands and hiddenCLICommands", c.Name)
		}
		if !dispatched[c.Name] {
			t.Errorf("cliCommands entry %q is not dispatched in runCLI", c.Name)
		}
	}
	for name := range dispatched {
		if !seen[name] && !hiddenCLICommands[name] {
			t.Errorf("runCLI dispatches %q, which is missing from cliCommands (and not in hiddenCLICommands)", name)
		}
	}
	for name := range hiddenCLICommands {
		if !dispatched[name] {
			t.Errorf("hiddenCLICommands lists %q, which is not dispatched in runCLI", name)
		}
	}
}

func TestHelpJSON(t *testing.T) {
	out, rc := captureStdout(t, func() int {
		return runCLI([]string{"help", "--json"})
	})
	if rc != 0 {
		t.Fatalf("help --json returned %d, want 0", rc)
	}
	var payload helpJSON
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("unmarshal help --json: %v\noutput:\n%s", err, out)
	}
	if payload.SchemaVersion != 1 {
		t.Fatalf("schema_version = %d, want 1", payload.SchemaVersion)
	}
	if len(payload.Commands) != len(cliCommands) {
		t.Fatalf("commands = %d, want %d", len(payload.Commands), len(cliCommands))
	}
	for _, c := range payload.Commands {
		if hiddenCLICommands[c.Name] {
			t.Errorf("hidden command %q leaked into help --json", c.Name)
		}
		if c.Name == "" || c.Summary == "" || len(c.Usage) == 0 {
			t.Errorf("incomplete command doc in help --json: %+v", c)
		}
	}

	// Single command JSON works.
	oneOut, rc := captureStdout(t, func() int {
		return runCLI([]string{"help", "check", "--json"})
	})
	if rc != 0 {
		t.Fatalf("help check --json returned %d, want 0", rc)
	}
	var one cliCommandDoc
	if err := json.Unmarshal([]byte(oneOut), &one); err != nil {
		t.Fatalf("unmarshal help check --json: %v", err)
	}
	if one.Name != "check" || len(one.Usage) == 0 {
		t.Fatalf("unexpected single command doc: %+v", one)
	}

	// Unknown command with --json returns exit 2.
	if _, rc := captureStdout(t, func() int {
		return runCLI([]string{"help", "no-such-cmd", "--json"})
	}); rc != 2 {
		t.Fatalf("help no-such-cmd --json returned %d, want 2", rc)
	}
	// Unknown flag returns exit 2.
	if _, rc := captureStdout(t, func() int {
		return runCLI([]string{"help", "--bogus"})
	}); rc != 2 {
		t.Fatalf("help --bogus returned %d, want 2", rc)
	}
	// Extra positional returns exit 2.
	if _, rc := captureStdout(t, func() int {
		return runCLI([]string{"help", "check", "extra"})
	}); rc != 2 {
		t.Fatalf("help check extra returned %d, want 2", rc)
	}
}

func TestCommandUsageVarsNonEmpty(t *testing.T) {
	for name, val := range map[string]string{
		"guideUsage": guideUsage,
		"genUsage":   genUsage,
		"diffUsage":  diffUsage,
	} {
		if !strings.HasPrefix(val, "usage: tartarus ") {
			t.Errorf("%s = %q, want prefix \"usage: tartarus \"", name, val)
		}
	}
	for _, c := range cliCommands {
		if got := commandUsageText(c.Name); !strings.HasPrefix(got, "usage: tartarus ") {
			t.Errorf("commandUsageText(%q) = %q, want prefix \"usage: tartarus \"", c.Name, got)
		}
	}
}

// TestSkillCommandsInSync verifies that the generated CLI command table in
// skills/tartarus/SKILL.md matches `tartarus help --json` (CP 7.19i).
// Set TARTARUS_UPDATE_SKILL_COMMANDS=1 (via scripts/gen-skill-commands.sh) to
// update the generated section in place.
func TestSkillCommandsInSync(t *testing.T) {
	raw, rc := captureStdout(t, func() int {
		return runCLI([]string{"help", "--json"})
	})
	if rc != 0 {
		t.Fatalf("help --json returned %d, want 0", rc)
	}
	body, err := renderSkillCommandsFromJSON([]byte(raw))
	if err != nil {
		t.Fatalf("renderSkillCommandsFromJSON: %v", err)
	}

	skillPath := filepath.Join("..", "..", "skills", "tartarus", "SKILL.md")
	curBytes, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("read %s: %v", skillPath, err)
	}
	cur := string(curBytes)
	want, err := diag.UpdateMarkedSection(cur, skillCommandsBeginMarker, skillCommandsEndMarker, body)
	if err != nil {
		t.Fatalf("update markers in %s: %v", skillPath, err)
	}

	if os.Getenv("TARTARUS_UPDATE_SKILL_COMMANDS") == "1" {
		if cur != want {
			tmp, err := os.CreateTemp(filepath.Dir(skillPath), ".SKILL.md.tmp.*")
			if err != nil {
				t.Fatalf("create temp file: %v", err)
			}
			tmpPath := tmp.Name()
			if _, err := tmp.WriteString(want); err != nil {
				_ = tmp.Close()
				_ = os.Remove(tmpPath)
				t.Fatalf("write temp file: %v", err)
			}
			if err := tmp.Close(); err != nil {
				_ = os.Remove(tmpPath)
				t.Fatalf("close temp file: %v", err)
			}
			if err := os.Rename(tmpPath, skillPath); err != nil {
				_ = os.Remove(tmpPath)
				t.Fatalf("rename temp file: %v", err)
			}
		}
		return
	}

	if cur != want {
		t.Fatalf("skills/tartarus/SKILL.md generated command list is out of sync with `tartarus help --json` (%s)\nRun scripts/gen-skill-commands.sh to regenerate.", firstLineDiff(cur, want))
	}
}

func TestSkillCommandsDriftDetected(t *testing.T) {
	raw, rc := captureStdout(t, func() int {
		return runCLI([]string{"help", "--json"})
	})
	if rc != 0 {
		t.Fatalf("help --json returned %d, want 0", rc)
	}
	body, err := renderSkillCommandsFromJSON([]byte(raw))
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	base := "# Header\n\n" + skillCommandsBeginMarker + "\n<!-- stale -->\n" + skillCommandsEndMarker + "\n\nFooter prose stays untouched.\n"
	updated, err := diag.UpdateMarkedSection(base, skillCommandsBeginMarker, skillCommandsEndMarker, body)
	if err != nil {
		t.Fatalf("UpdateMarkedSection: %v", err)
	}
	if !strings.HasPrefix(updated, "# Header\n\n") || !strings.HasSuffix(updated, "\n\nFooter prose stays untouched.\n") {
		t.Fatalf("content outside markers was altered")
	}
	// Seeding a hand edit inside markers causes mismatch against fresh generation.
	tampered := strings.Replace(updated, "| `doctor` |", "| `doctor-edited` |", 1)
	if tampered == updated {
		t.Fatalf("failed to seed hand edit inside generated section")
	}
	regenerated, err := diag.UpdateMarkedSection(tampered, skillCommandsBeginMarker, skillCommandsEndMarker, body)
	if err != nil {
		t.Fatalf("UpdateMarkedSection(tampered): %v", err)
	}
	if tampered == regenerated {
		t.Fatalf("seeded hand edit was not detected as drift")
	}
	// Missing markers fail loudly.
	if _, err := diag.UpdateMarkedSection("# No markers here\n", skillCommandsBeginMarker, skillCommandsEndMarker, body); err == nil {
		t.Fatalf("expected error when markers are missing")
	}
}
