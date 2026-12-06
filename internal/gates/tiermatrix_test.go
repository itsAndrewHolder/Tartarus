package gates

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// TestTierMatrix checks the shape of the matrix: every catalogue gate has one
// cell per compliance tier, every cell has a valid mode, every skip/advisory has
// a reason in our own words, and portable (Tier 0) never skips.
func TestTierMatrix(t *testing.T) {
	comps := contract.ComplianceNames
	if len(comps) != 16 {
		t.Fatalf("expected the sixteen compliance names, got %d: %v", len(comps), comps)
	}
	names := AllGateNames()
	if len(names) == 0 {
		t.Fatal("AllGateNames() is empty")
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("AllGateNames() is not sorted: %v", names)
	}
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		if seen[n] {
			t.Fatalf("duplicate gate %q in AllGateNames()", n)
		}
		seen[n] = true
	}

	skips, advisories := 0, 0
	for _, gate := range names {
		row, ok := Matrix[gate]
		if !ok {
			t.Fatalf("gate %q has no matrix row", gate)
		}
		if len(row) != len(comps) {
			t.Errorf("gate %q has %d cells, want %d", gate, len(row), len(comps))
		}
		for _, comp := range comps {
			cell, ok := row[comp]
			if !ok {
				t.Errorf("gate %q has no cell for compliance %q", gate, comp)
				continue
			}
			switch cell.Mode {
			case ModeRequired:
				if cell.Reason != "" {
					t.Errorf("gate %q/%s is required but carries reason %q", gate, comp, cell.Reason)
				}
			case ModeAdvisory:
				advisories++
				requireReason(t, gate, comp, cell)
			case ModeSkip:
				skips++
				requireReason(t, gate, comp, cell)
				if comp == "portable" {
					t.Errorf("gate %q is skipped in portable: Tier 0 must not skip anything", gate)
				}
			default:
				t.Errorf("gate %q/%s has invalid mode %q", gate, comp, cell.Mode)
			}
			if got := Classify(gate, comp); got != cell {
				t.Errorf("Classify(%q, %q) = %+v, matrix says %+v", gate, comp, got, cell)
			}
		}
		if Classify(gate, "") != Classify(gate, "portable") {
			t.Errorf("gate %q: empty compliance does not mean portable", gate)
		}
	}

	if skips == 0 {
		t.Error("no skip cells at all: the C89-pinned lanes and the C23 MISRA floor must skip somewhere")
	}
	if advisories != 0 {
		t.Errorf("no existing gate only reports extra information; got %d advisory cells", advisories)
	}
	if got := Classify("L9-not-a-gate", "c99_strict"); got.Mode != ModeRequired {
		t.Errorf("unknown gate must be required, got %+v", got)
	}
}

func requireReason(t *testing.T, gate, comp string, cell Cell) {
	t.Helper()
	reason := strings.TrimSpace(cell.Reason)
	if reason == "" {
		t.Errorf("gate %q/%s is %s without a reason", gate, comp, cell.Mode)
		return
	}
	if strings.EqualFold(reason, "n/a") || strings.EqualFold(reason, "na") || strings.EqualFold(reason, "none") {
		t.Errorf("gate %q/%s uses a placeholder reason %q", gate, comp, reason)
		return
	}
	if len(reason) < 10 {
		t.Errorf("gate %q/%s reason %q is too short to explain anything", gate, comp, reason)
	}
}

// TestEveryGateIsClassified parses the non-test sources of this package and
// collects every string literal that looks like a gate name (values of Name:/Gate:
// fields, const/var initialisers and plain assignments). Anything found there must
// be in AllGateNames(). Prefix fragments such as "L4-gcc-" are not complete names
// and are ignored by the pattern, which must end in an alphanumeric character.
func TestEveryGateIsClassified(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob package sources: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no Go files found in the package directory")
	}
	nameRE := regexp.MustCompile(`^L[0-5]-[A-Za-z0-9_+-]*[A-Za-z0-9_+]$`)

	known := make(map[string]bool, len(AllGateNames()))
	for _, n := range AllGateNames() {
		known[n] = true
	}

	found := make(map[string]string, 64) // gate -> first position, for error messages
	remember := func(fset *token.FileSet, pos token.Pos, val string) {
		if !nameRE.MatchString(val) {
			return
		}
		if _, ok := found[val]; !ok {
			found[val] = fset.Position(pos).String()
		}
	}
	stringLit := func(expr ast.Expr) (string, bool) {
		lit, ok := expr.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return "", false
		}
		val, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", false
		}
		return val, true
	}

	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.KeyValueExpr:
				key, ok := node.Key.(*ast.Ident)
				if !ok || (key.Name != "Name" && key.Name != "Gate") {
					return true
				}
				if val, ok := stringLit(node.Value); ok {
					remember(fset, node.Value.Pos(), val)
				}
			case *ast.GenDecl:
				if node.Tok != token.CONST && node.Tok != token.VAR {
					return true
				}
				for _, spec := range node.Specs {
					valueSpec, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, value := range valueSpec.Values {
						if val, ok := stringLit(value); ok {
							remember(fset, value.Pos(), val)
						}
					}
				}
			case *ast.AssignStmt:
				for i, lhs := range node.Lhs {
					if i >= len(node.Rhs) {
						continue
					}
					if _, ok := lhs.(*ast.Ident); !ok {
						continue
					}
					if val, ok := stringLit(node.Rhs[i]); ok {
						remember(fset, node.Rhs[i].Pos(), val)
					}
				}
			}
			return true
		})
	}

	// A parse or pattern regression must not turn this into a vacuous pass.
	if len(found) < 25 {
		t.Fatalf("only %d gate literals collected from %d files; the AST scan looks broken", len(found), len(files))
	}

	var missing []string
	for name, pos := range found {
		if !known[name] {
			missing = append(missing, name+" ("+pos+")")
			continue
		}
		if row, ok := Matrix[name]; !ok || len(row) != len(contract.ComplianceNames) {
			t.Errorf("gate %q (%s) is not fully classified", name, pos)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("gate literals missing from AllGateNames(): %s", strings.Join(missing, ", "))
	}
}

// TestMisraFloorGatesRequired pins Q6: the MISRA floor is required everywhere.
// The single documented exception is c23_strict, where the skip reason must name
// the C23 incompatibility. No floor gate may ever be advisory.
func TestMisraFloorGatesRequired(t *testing.T) {
	floor := MisraFloorGates()
	if len(floor) < 2 {
		t.Fatalf("MISRA floor list looks empty: %v", floor)
	}
	known := make(map[string]bool, len(AllGateNames()))
	for _, n := range AllGateNames() {
		known[n] = true
	}
	for _, gate := range floor {
		if !known[gate] {
			t.Fatalf("MISRA floor gate %q is not in AllGateNames()", gate)
		}
		for _, comp := range contract.ComplianceNames {
			cell := Classify(gate, comp)
			switch cell.Mode {
			case ModeRequired:
			case ModeAdvisory:
				t.Errorf("MISRA floor gate %q must never be advisory (%s)", gate, comp)
			case ModeSkip:
				if gate != misraCheckerGate {
					t.Errorf("MISRA floor gate %q must never skip (skipped for %s)", gate, comp)
				} else if comp == "c23_strict" {
					if !strings.Contains(cell.Reason, "C23") {
						t.Errorf("MISRA floor skip for %q/%s must name the C23 incompatibility, got %q", gate, comp, cell.Reason)
					}
				} else if contract.IsCxxTier(comp) {
					if !strings.Contains(cell.Reason, "C++") {
						t.Errorf("MISRA floor skip for %q/%s must name the C++ incompatibility, got %q", gate, comp, cell.Reason)
					}
				} else {
					t.Errorf("MISRA floor gate %q may only skip for c23_strict or C++ tiers, skipped for %s", gate, comp)
				}
			default:
				t.Errorf("MISRA floor gate %q/%s has invalid mode %q", gate, comp, cell.Mode)
			}
		}
	}
}

// TestExplainTiersCountsAllGates guards the explain --tiers payload: one row per
// catalogue gate, valid JSON with all ten columns, and text output that names
// every gate.
func TestExplainTiersCountsAllGates(t *testing.T) {
	names := AllGateNames()
	if len(names) == 0 {
		t.Fatal("AllGateNames() is empty")
	}
	report := BuildTierMatrixReport()
	if len(report.Gates) != len(names) {
		t.Fatalf("report has %d gates, catalogue has %d", len(report.Gates), len(names))
	}
	if len(report.Compliances) != len(contract.ComplianceNames) {
		t.Fatalf("report lists %d compliances, want %d", len(report.Compliances), len(contract.ComplianceNames))
	}
	for i, row := range report.Gates {
		if row.Name != names[i] {
			t.Fatalf("report gate %d is %q, want %q", i, row.Name, names[i])
		}
		if len(row.Cells) != len(contract.ComplianceNames) {
			t.Errorf("report gate %q has %d cells, want %d", row.Name, len(row.Cells), len(contract.ComplianceNames))
		}
	}

	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal tier matrix: %v", err)
	}
	if !json.Valid(raw) {
		t.Fatal("tier matrix JSON is invalid")
	}
	var back TierMatrixReport
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("unmarshal tier matrix: %v", err)
	}
	if len(back.Gates) != len(names) || back.Schema != report.Schema {
		t.Fatalf("round trip lost data: %d gates schema %d", len(back.Gates), back.Schema)
	}

	var buf bytes.Buffer
	if err := report.WriteText(&buf); err != nil {
		t.Fatalf("WriteText: %v", err)
	}
	text := buf.String()
	for _, name := range names {
		if !strings.Contains(text, name) {
			t.Errorf("WriteText output is missing gate %q", name)
		}
	}
	if !strings.Contains(text, "Legend") {
		t.Error("WriteText output has no legend")
	}
	if !strings.Contains(text, "Skipped cells") {
		t.Error("WriteText output has no skip reason section")
	}
	for _, name := range MisraFloorGates() {
		cell := Classify(name, "c23_strict")
		if cell.Mode == ModeSkip && !strings.Contains(text, cell.Reason) {
			t.Errorf("WriteText output does not print the skip reason for %q", name)
		}
	}
}
