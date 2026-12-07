package contract

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func TestC23RejectsMisraClaim(t *testing.T) {
	// 1. StdFlag maps c23_strict to -std=c23 with pedantic-errors.
	flag, pedantic := StdFlag(&Manifest{Compliance: ComplianceC23Strict})
	if flag != "-std=c23" || !pedantic {
		t.Fatalf("StdFlag(c23_strict) = (%q, %v), want (-std=c23, true)", flag, pedantic)
	}

	// 2. A c23_strict manifest with a MISRA-claim / deviation key is rejected.
	tmp := t.TempDir()
	badManifest := fmt.Sprintf(`{
  "schema_version": 2,
  "tartarus_version": %q,
  "name": "badc23",
  "purpose": "C23 slice attempting to declare a MISRA claim",
  "unverified_boundary": "none",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "compliance": "c23_strict",
  "compliance_reason": "Testing rejection of MISRA claim on C23",
  "misra_claim": "MISRA C:2025",
  "concurrency": "pure",
  "env": "freestanding",
  "memory": "no_alloc",
  "header": "badc23.h",
  "sources": ["badc23.c"],
  "tests": ["test_badc23.c"]
}`, version.Number)
	if err := os.WriteFile(filepath.Join(tmp, "tartarus.json"), []byte(badManifest), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(tmp); err == nil {
		t.Fatal("expected LoadManifest to reject c23_strict manifest with misra_claim field")
	}

	// 3. testdata/dialect_c23/ exercises C23 features (nullptr, constexpr, typeof,
	// [[attributes]], digit separators, binary literal, bool/true/false).
	c23Src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dialect_c23", "d23.c"))
	if err != nil {
		t.Fatalf("read testdata/dialect_c23/d23.c: %v", err)
	}
	src := string(c23Src)
	for _, tok := range []string{"nullptr", "constexpr", "[[maybe_unused]]", "0b1010U", "bool", "true", "false"} {
		if !strings.Contains(src, tok) {
			t.Errorf("testdata/dialect_c23/d23.c missing C23 construct %q", tok)
		}
	}
}
