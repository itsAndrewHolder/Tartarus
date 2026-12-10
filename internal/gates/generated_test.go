package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/compliance"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestGeneratedQuarantineDeclared verifies CP 4.7 (Q7):
//  1. Generated outputs are treated as slice sources at the declared tier and
//     diagnostics on them name the generator input.
//  2. Per-file quarantine/exemption on a generated[] entry is forbidden.
//  3. Tartarus-owned generators ("tartarus gen") may never be quarantined.
//  4. Declaring quarantine moves the whole slice out of its compliance tier
//     (tier="quarantine", portable=false, claim="none") and triggers tier
//     contagion for any non-quarantine dependent.
func TestGeneratedQuarantineDeclared(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "testdata", "generated_bison")

	// 1. Fixture loads as portable Tier 0 and includes parser.c as a slice source.
	m, err := contract.LoadManifest(fixtureDir)
	if err != nil {
		t.Fatalf("LoadManifest(%s): %v", fixtureDir, err)
	}
	srcs := sliceSourcePaths(fixtureDir, m, "")
	foundParser := false
	for _, s := range srcs {
		if filepath.Base(s) == "parser.c" {
			foundParser = true
		}
	}
	if !foundParser {
		t.Fatalf("sliceSourcePaths(%s) = %v, want parser.c included", fixtureDir, srcs)
	}

	// Diagnostics on parser.c are annotated with the generator tool and input parser.y.
	diags := []diag.Diagnostic{
		{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-GOTO", Severity: "error", File: "/workspace/src/parser.c", Line: 42, Message: "goto is forbidden in Tier 0"},
		{Gate: "L1-tartarus-lint", Tool: "tartarus-lint", RuleID: "T-L1-LINE-LEN", Severity: "error", File: "parser.h", Line: 1, Message: "line too long"},
	}
	annotateGeneratedDiagnostics(fixtureDir, m, diags)
	if !strings.Contains(diags[0].Message, "parser.y") || !strings.Contains(diags[0].Message, "bison") {
		t.Fatalf("expected parser.c diagnostic message to name bison and parser.y, got %q", diags[0].Message)
	}
	if !strings.Contains(diags[0].Hint, "parser.y") || !strings.Contains(diags[0].Hint, "foreign_quarantine") {
		t.Fatalf("expected parser.c diagnostic hint to name parser.y and whole-slice quarantine, got %q", diags[0].Hint)
	}
	if strings.Contains(diags[1].Message, "parser.y") {
		t.Fatalf("non-generated header diagnostic must not be annotated: %q", diags[1].Message)
	}

	// Copy fixture into a temp dir for quarantine / rejection mutations.
	copyFixture := func(t *testing.T, manifestJSON string) string {
		t.Helper()
		dir := t.TempDir()
		for _, name := range []string{"parser.h", "parser.y", "parser.c", "test_parser.c"} {
			raw, rerr := os.ReadFile(filepath.Join(fixtureDir, name))
			if rerr != nil {
				t.Fatalf("read %s: %v", name, rerr)
			}
			if werr := os.WriteFile(filepath.Join(dir, name), raw, 0o644); werr != nil {
				t.Fatalf("write %s: %v", name, werr)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(manifestJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	// 2. Per-file exemption inside generated[] is rejected.
	perFileDir := copyFixture(t, `{
  "schema_version": 2,
  "name": "gbp",
  "mode": "brownfield",
  "triage": "tartarus_core",
  "purpose": "Per-file exemption attempt",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "parser.h",
  "sources": [],
  "generated": [{
    "tool": "bison",
    "version": "2:3.8.2+dfsg-1+b2",
    "inputs": ["parser.y"],
    "outputs": ["parser.c"],
    "command": "bison --no-lines -o parser.c parser.y",
    "quarantine": true
  }],
  "tests": ["test_parser.c"],
  "unverified_boundary": "none"
}`)
	if _, err := contract.LoadManifest(perFileDir); err == nil || !strings.Contains(err.Error(), "per-file") {
		t.Fatalf("expected per-file quarantine rejection, got %v", err)
	}

	// 3. Tartarus-owned generator ("tartarus gen") may never be quarantined (Q7).
	tgenDir := copyFixture(t, `{
  "schema_version": 2,
  "name": "gbp",
  "mode": "brownfield",
  "triage": "foreign_quarantine",
  "purpose": "Attempt to quarantine tartarus gen output",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "foreign_dialect": "gnu11",
  "header": "parser.h",
  "sources": [],
  "generated": [{
    "tool": "tartarus gen",
    "version": "0.4.0",
    "inputs": ["parser.y"],
    "outputs": ["parser.c"],
    "command": "tartarus gen parser.y"
  }],
  "tests": ["test_parser.c"],
  "unverified_boundary": "none"
}`)
	if _, err := contract.LoadManifest(tgenDir); err == nil || !strings.Contains(err.Error(), "Tartarus-owned") {
		t.Fatalf("expected tartarus gen quarantine rejection, got %v", err)
	}

	// 4. Whole-slice quarantine forfeits the slice's compliance tier and triggers tier contagion.
	qWithTierDir := copyFixture(t, `{
  "schema_version": 2,
  "name": "gbp",
  "mode": "brownfield",
  "triage": "foreign_quarantine",
  "purpose": "Cannot keep portable tier while quarantined",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "foreign_dialect": "gnu11",
  "header": "parser.h",
  "sources": [],
  "generated": [{
    "tool": "bison",
    "version": "2:3.8.2+dfsg-1+b2",
    "inputs": ["parser.y"],
    "outputs": ["parser.c"],
    "command": "bison --no-lines -o parser.c parser.y"
  }],
  "tests": ["test_parser.c"],
  "unverified_boundary": "Bison-generated LALR parser skeleton"
}`)
	if _, err := contract.LoadManifest(qWithTierDir); err == nil {
		t.Fatalf("expected foreign_quarantine with explicit compliance tier to be rejected")
	}

	qDir := copyFixture(t, `{
  "schema_version": 2,
  "name": "gbp",
  "mode": "brownfield",
  "triage": "foreign_quarantine",
  "purpose": "Whole-slice quarantined Bison parser",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "foreign_dialect": "gnu11",
  "header": "parser.h",
  "sources": [],
  "generated": [{
    "tool": "bison",
    "version": "2:3.8.2+dfsg-1+b2",
    "inputs": ["parser.y"],
    "outputs": ["parser.c"],
    "command": "bison --no-lines -o parser.c parser.y"
  }],
  "tests": ["test_parser.c"],
  "unverified_boundary": "Bison-generated LALR parser skeleton"
}`)
	qm, err := contract.LoadManifest(qDir)
	if err != nil {
		t.Fatalf("LoadManifest(quarantined): %v", err)
	}

	// Lock pins generated inputs/outputs and records compliance="quarantine".
	qlf, err := contract.ComputeLock(qDir, qm)
	if err != nil {
		t.Fatalf("ComputeLock(quarantined): %v", err)
	}
	if qlf.Compliance != "quarantine" {
		t.Fatalf("quarantined v2 lock compliance = %q, want %q", qlf.Compliance, "quarantine")
	}
	if qlf.GeneratedInputHashes["parser.y"] == "" || qlf.GeneratedOutputHashes["parser.c"] == "" {
		t.Fatalf("missing generated hashes in lock: in=%v out=%v", qlf.GeneratedInputHashes, qlf.GeneratedOutputHashes)
	}
	if err := contract.WriteLock(qDir, qlf); err != nil {
		t.Fatalf("WriteLock(quarantined): %v", err)
	}
	if err := contract.VerifyLock(qDir, qm); err != nil {
		t.Fatalf("VerifyLock(quarantined): %v", err)
	}

	// Compliance report and verify floor/claim confirm the slice lost its tier.
	cr := compliance.Compute(qDir, qm, compliance.Options{})
	if cr.Tier != "quarantine" || cr.Portable || cr.PortableRatio != 0 || !strings.HasPrefix(cr.Claim, "none") {
		t.Fatalf("quarantined slice must lose its tier: %+v", cr)
	}
	var rep diag.Report
	applyFloorAndClaim(&rep, qm)
	if rep.Claim != "none" || rep.Coverage == nil || rep.Coverage.Claim != "none" {
		t.Fatalf("quarantined slice verify claim must be none: claim=%q cov=%+v", rep.Claim, rep.Coverage)
	}

	// Tier contagion: a Tier 0 portable slice cannot depend on the quarantined generated slice.
	portableCaller := &contract.Manifest{
		SchemaVersion: 2,
		Name:          "app",
		Triage:        "tartarus_core",
		Compliance:    contract.CompliancePortable,
	}
	edges := contract.CheckDepEdge(portableCaller, qm)
	if len(edges) != 1 || !edges[0].Quarantine {
		t.Fatalf("expected quarantine contagion error for portable caller -> quarantined generated slice, got %+v", edges)
	}
	quarantineCaller := &contract.Manifest{
		SchemaVersion: 2,
		Name:          "q_caller",
		Triage:        "foreign_quarantine",
	}
	if qEdges := contract.CheckDepEdge(quarantineCaller, qm); len(qEdges) != 0 {
		t.Fatalf("foreign_quarantine caller should be allowed to depend on quarantined generated slice, got %+v", qEdges)
	}
}
