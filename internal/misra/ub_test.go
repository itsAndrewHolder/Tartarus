package misra_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

func loadUB(t *testing.T) *misra.UBLedger {
	t.Helper()
	l, err := misra.LoadUBLedger()
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Items) == 0 {
		t.Fatal("docs/misra/ub-ledger.json has no items")
	}
	return l
}

// TestUBDescriptionLength (CP 2.15): every description is Tartarus's own
// short line: non-empty, at most 12 words, one line.
func TestUBDescriptionLength(t *testing.T) {
	for _, it := range loadUB(t).Items {
		words := strings.Fields(it.Description)
		if it.Precision != "item" && it.Precision != "area" {
			t.Errorf("UB %d: description_precision must be item or area, got %q", it.Number, it.Precision)
		}
		if len(words) == 0 || len(words) > 12 || strings.ContainsAny(it.Description, "\n\"") {
			t.Errorf("UB %d: description must be 1-12 words on one line, got %d: %q", it.Number, len(words), it.Description)
		}
	}
}

// TestUBRefsResolve (CP 2.15): numbers are unique and ascending, every
// guideline exists in the facts table and applies to C90, every gate is a
// known family, and every covered item names concrete evidence that exists:
// a registered rule, a fixture or proof path, or a flag a gate really passes.
func TestUBRefsResolve(t *testing.T) {
	l := loadUB(t)
	tb, err := misra.Load()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..")
	var gateSrc strings.Builder
	files, _ := filepath.Glob(filepath.Join(root, "internal", "gates", "*.go"))
	// CP 6.8: the L5 property flags live in hotproof (they are part of the proof key).
	hot, _ := filepath.Glob(filepath.Join(root, "internal", "hotproof", "*.go"))
	files = append(files, hot...)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		gateSrc.Write(b)
	}
	known := map[string]bool{}
	for _, g := range misra.UBGates {
		known[g] = true
	}
	prev := 0
	for _, it := range l.Items {
		if it.Number <= prev {
			t.Errorf("UB %d: numbers must be unique and ascending (after %d)", it.Number, prev)
		}
		prev = it.Number
		for _, g := range it.Guidelines {
			if gl, ok := tb.Lookup(g); !ok || !gl.AppliesTo.C90 {
				t.Errorf("UB %d: guideline %q is not a C90 guideline in the facts table", it.Number, g)
			}
		}
		for _, g := range it.Gates {
			if !known[g] {
				t.Errorf("UB %d: unknown gate %q", it.Number, g)
			}
		}
		if it.Residual {
			if len(it.Gates) > 0 {
				t.Errorf("UB %d: residual items name no catching gate", it.Number)
			}
			continue
		}
		if len(it.Gates) == 0 || len(it.Evidence) == 0 {
			t.Errorf("UB %d: a covered item needs gates and concrete evidence", it.Number)
		}
		for _, ev := range it.Evidence {
			kind, ref, _ := strings.Cut(ev, ":")
			switch kind {
			case "rule":
				if _, ok := diag.LookupRule(ref); !ok {
					t.Errorf("UB %d: rule %q is not registered", it.Number, ref)
				}
			case "fixture", "proof":
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(ref))); err != nil {
					t.Errorf("UB %d: %s %q does not exist", it.Number, kind, ref)
				}
			case "flag":
				if !strings.Contains(gateSrc.String(), `"`+ref) {
					t.Errorf("UB %d: no gate passes flag %q", it.Number, ref)
				}
			default:
				t.Errorf("UB %d: evidence %q must be rule:, fixture:, proof: or flag:", it.Number, ev)
			}
		}
	}
	covered, residual := l.Split()
	t.Logf("UB ledger: %d items, covered %d, residual %d", len(l.Items), len(covered), len(residual))
}
