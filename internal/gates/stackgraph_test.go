package gates

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/arch"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

func writeStackGraphFile(t *testing.T, dir, name string, doc tuStackGraphFile) {
	t.Helper()
	if doc.CallOverheadBytes == 0 {
		doc.CallOverheadBytes = contract.StackCallOverheadBytes
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func stackTestManifest(env, compliance string) *contract.Manifest {
	return &contract.Manifest{
		SchemaVersion: contract.ManifestSchemaV2,
		Env:           env,
		Triage:        "tartarus_core",
		Concurrency:   "pure",
		Compliance:    compliance,
	}
}

func TestStackChainFreestandingPassAndFail(t *testing.T) {
	dir := t.TempDir()
	var funcs []tuStackFunction
	for i := 1; i <= 6; i++ {
		id := fmt.Sprintf("static:chain.c:step%d", i)
		name := fmt.Sprintf("step%d", i)
		ext := false
		if i == 1 {
			id = "entry"
			name = "entry"
			ext = true
		}
		var callees []string
		if i < 6 {
			callees = []string{fmt.Sprintf("static:chain.c:step%d", i+1)}
		}
		funcs = append(funcs, tuStackFunction{
			ID: id, Name: name, File: "chain.c", Line: i * 10,
			External: ext, FrameBytes: 1800, DirectCallees: callees,
		})
	}
	writeStackGraphFile(t, dir, "stackgraph.chain.c.json", tuStackGraphFile{
		TU:        "chain.c",
		Functions: funcs,
	})
	rep, diags, err := runStackGraphMerge(dir, stackTestManifest("freestanding", contract.CompliancePortable), true)
	if err != nil {
		t.Fatalf("runStackGraphMerge: %v", err)
	}
	wantBytes := uint64(6 * (1800 + 32))
	if len(rep.ByEntry) != 1 || rep.ByEntry[0].WorstBytes != wantBytes {
		t.Fatalf("ByEntry = %+v, want worst %d", rep.ByEntry, wantBytes)
	}
	if len(diags) != 1 || diags[0].RuleID != "T-L1-STACK-CALLGRAPH" {
		t.Fatalf("expected 1 T-L1-STACK-CALLGRAPH diag, got %+v", diags)
	}
	if !strings.Contains(diags[0].Message, "entry(1832B)") || !strings.Contains(diags[0].Message, "step6(1832B)") {
		t.Fatalf("expected full chain in message, got %q", diags[0].Message)
	}
	if len(diags[0].Related) != 6 {
		t.Fatalf("expected 6 related frames, got %d", len(diags[0].Related))
	}

	dirOk := t.TempDir()
	writeStackGraphFile(t, dirOk, "stackgraph.ok.c.json", tuStackGraphFile{
		TU: "ok.c",
		Functions: []tuStackFunction{
			{ID: "entry", Name: "entry", File: "ok.c", Line: 10, External: true, FrameBytes: 1800, DirectCallees: []string{"static:ok.c:leaf"}},
			{ID: "static:ok.c:leaf", Name: "leaf", File: "ok.c", Line: 2, External: false, FrameBytes: 1800},
		},
	})
	repOk, diagsOk, err := runStackGraphMerge(dirOk, stackTestManifest("freestanding", contract.CompliancePortable), true)
	if err != nil {
		t.Fatalf("runStackGraphMerge ok: %v", err)
	}
	if len(diagsOk) != 0 {
		t.Fatalf("expected pass, got %+v", diagsOk)
	}
	if repOk.ByEntry[0].WorstBytes != 2*(1800+32) {
		t.Fatalf("WorstBytes = %d, want %d", repOk.ByEntry[0].WorstBytes, 2*(1800+32))
	}
}

func TestStackChainHostedPassAndFail(t *testing.T) {
	makeHostedChain := func(depth int) string {
		dir := t.TempDir()
		funcs := make([]tuStackFunction, 0, depth)
		for i := 1; i <= depth; i++ {
			id := fmt.Sprintf("static:h.c:s%d", i)
			name := fmt.Sprintf("s%d", i)
			ext := false
			if i == 1 {
				id, name, ext = "h_entry", "h_entry", true
			}
			var callees []string
			if i < depth {
				callees = []string{fmt.Sprintf("static:h.c:s%d", i+1)}
			}
			funcs = append(funcs, tuStackFunction{
				ID: id, Name: name, File: "h.c", Line: i * 10,
				External: ext, FrameBytes: 1800, DirectCallees: callees,
			})
		}
		writeStackGraphFile(t, dir, "stackgraph.h.c.json", tuStackGraphFile{TU: "h.c", Functions: funcs})
		return dir
	}

	m := stackTestManifest("hosted", contract.ComplianceC89LP64)
	repFail, diagsFail, err := runStackGraphMerge(makeHostedChain(10), m, true)
	if err != nil {
		t.Fatal(err)
	}
	if repFail.BudgetBytes != 16384 || len(diagsFail) != 1 || diagsFail[0].RuleID != "T-L1-STACK-CALLGRAPH" {
		t.Fatalf("expected hosted failure at 16384 B, rep=%+v diags=%+v", repFail, diagsFail)
	}

	repOk, diagsOk, err := runStackGraphMerge(makeHostedChain(8), m, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(diagsOk) != 0 || repOk.ByEntry[0].WorstBytes != 8*(1800+32) {
		t.Fatalf("expected hosted 8-deep chain (14656 B) to pass, rep=%+v diags=%+v", repOk, diagsOk)
	}
}

func TestStackCrossTUMergeAndStaticIsolation(t *testing.T) {
	dir := t.TempDir()
	writeStackGraphFile(t, dir, "stackgraph.a.c.json", tuStackGraphFile{
		TU: "a.c",
		Functions: []tuStackFunction{
			{ID: "api_a", Name: "api_a", File: "a.c", Line: 10, External: true, FrameBytes: 500, DirectCallees: []string{"static:a.c:helper", "api_b"}},
			{ID: "static:a.c:helper", Name: "helper", File: "a.c", Line: 2, External: false, FrameBytes: 100},
		},
	})
	writeStackGraphFile(t, dir, "stackgraph.b.c.json", tuStackGraphFile{
		TU: "b.c",
		Functions: []tuStackFunction{
			{ID: "api_b", Name: "api_b", File: "b.c", Line: 12, External: true, FrameBytes: 600, DirectCallees: []string{"static:b.c:helper"}},
			{ID: "static:b.c:helper", Name: "helper", File: "b.c", Line: 3, External: false, FrameBytes: 900},
		},
	})

	rep, diags, err := runStackGraphMerge(dir, stackTestManifest("freestanding", contract.CompliancePortable), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) != 0 {
		t.Fatalf("expected pass, got %+v", diags)
	}
	if len(rep.ByEntry) != 2 {
		t.Fatalf("expected 2 external entries, got %+v", rep.ByEntry)
	}
	// api_a -> api_b -> static:b.c:helper = (500+32)+(600+32)+(900+32) = 2096
	if rep.ByEntry[0].Entry != "api_a" || rep.ByEntry[0].WorstBytes != 2096 {
		t.Fatalf("api_a = %+v, want 2096", rep.ByEntry[0])
	}
	// api_b -> static:b.c:helper = (600+32)+(900+32) = 1564
	if rep.ByEntry[1].Entry != "api_b" || rep.ByEntry[1].WorstBytes != 1564 {
		t.Fatalf("api_b = %+v, want 1564", rep.ByEntry[1])
	}
}

func TestStackDuplicateSourceWhenBackendsTakeMax(t *testing.T) {
	dir := t.TempDir()
	writeStackGraphFile(t, dir, "stackgraph.t_os_uart.c.json", tuStackGraphFile{
		TU: "t_os_uart.c",
		Functions: []tuStackFunction{
			{ID: "t_os_write", Name: "t_os_write", File: "t_os_uart.c", Line: 15, External: true, FrameBytes: 64},
		},
	})
	writeStackGraphFile(t, dir, "stackgraph.t_os_posix.c.json", tuStackGraphFile{
		TU: "t_os_posix.c",
		Functions: []tuStackFunction{
			{ID: "t_os_write", Name: "t_os_write", File: "t_os_posix.c", Line: 42, External: true, FrameBytes: 400},
		},
	})
	rep, diags, err := runStackGraphMerge(dir, stackTestManifest("freestanding", contract.CompliancePortable), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) != 0 || len(rep.ByEntry) != 1 {
		t.Fatalf("unexpected result: rep=%+v diags=%+v", rep, diags)
	}
	if rep.ByEntry[0].WorstBytes != 432 || rep.ByEntry[0].File != "t_os_posix.c" || rep.ByEntry[0].Line != 42 {
		t.Fatalf("expected winning backend t_os_posix.c:42 (432B), got %+v", rep.ByEntry[0])
	}
}

func TestStackIndirectCallsMaxAndUnresolvedNote(t *testing.T) {
	dir := t.TempDir()
	writeStackGraphFile(t, dir, "stackgraph.a.c.json", tuStackGraphFile{
		TU: "a.c",
		Functions: []tuStackFunction{
			{
				ID: "dispatch", Name: "dispatch", File: "a.c", Line: 20, External: true, FrameBytes: 200,
				IndirectSigs: []string{"int(int)", "void(void *)"},
			},
			{ID: "static:a.c:cb_small", Name: "cb_small", File: "a.c", Line: 4, External: false, FrameBytes: 300},
			{ID: "static:a.c:cb_big", Name: "cb_big", File: "a.c", Line: 10, External: false, FrameBytes: 1500},
		},
		AddressTaken: []tuStackAddrTaken{
			{ID: "static:a.c:cb_small", Sig: "int(int)"},
			{ID: "static:a.c:cb_big", Sig: "int(int)"},
		},
	})

	rep, diags, err := runStackGraphMerge(dir, stackTestManifest("freestanding", contract.CompliancePortable), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) != 0 {
		t.Fatalf("expected pass, got %+v", diags)
	}
	// dispatch (200+32) + cb_big (1500+32) = 1764
	if rep.ByEntry[0].WorstBytes != 1764 {
		t.Fatalf("WorstBytes = %d, want 1764", rep.ByEntry[0].WorstBytes)
	}
	if len(rep.Notes) != 1 || !strings.Contains(rep.Notes[0], "void(void *)") {
		t.Fatalf("expected unresolved indirect note, got %+v", rep.Notes)
	}
}

func TestStackCrossTUCycleAndVLAUnbounded(t *testing.T) {
	dir := t.TempDir()
	writeStackGraphFile(t, dir, "stackgraph.a.c.json", tuStackGraphFile{
		TU: "a.c",
		Functions: []tuStackFunction{
			{ID: "ping", Name: "ping", File: "a.c", Line: 5, External: true, FrameBytes: 64, DirectCallees: []string{"pong"}},
			{ID: "vla_fn", Name: "vla_fn", File: "a.c", Line: 20, External: true, FrameBytes: 32, HasVLA: true},
		},
	})
	writeStackGraphFile(t, dir, "stackgraph.b.c.json", tuStackGraphFile{
		TU: "b.c",
		Functions: []tuStackFunction{
			{ID: "pong", Name: "pong", File: "b.c", Line: 7, External: true, FrameBytes: 64, DirectCallees: []string{"ping"}},
		},
	})

	rep, diags, err := runStackGraphMerge(dir, stackTestManifest("hosted", contract.ComplianceC89LP64), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.ByEntry) != 3 || len(diags) != 3 {
		t.Fatalf("expected 3 unbounded entries & diags, rep=%+v diags=%+v", rep.ByEntry, diags)
	}
	byName := make(map[string]diag.StackEntry)
	for _, e := range rep.ByEntry {
		byName[e.Entry] = e
	}
	if !byName["ping"].Unbounded || byName["ping"].UnboundedReason != "recursion cycle" {
		t.Fatalf("ping = %+v, want recursion cycle", byName["ping"])
	}
	if !byName["vla_fn"].Unbounded || byName["vla_fn"].UnboundedReason != "VLA" {
		t.Fatalf("vla_fn = %+v, want VLA", byName["vla_fn"])
	}
}

func TestStackManifestBudgetLowered(t *testing.T) {
	dir := t.TempDir()
	writeStackGraphFile(t, dir, "stackgraph.a.c.json", tuStackGraphFile{
		TU: "a.c",
		Functions: []tuStackFunction{
			{ID: "entry", Name: "entry", File: "a.c", Line: 4, External: true, FrameBytes: 600},
		},
	})
	m := stackTestManifest("freestanding", contract.CompliancePortable)
	b := 512
	m.StackBudget = &b
	rep, diags, err := runStackGraphMerge(dir, m, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.BudgetBytes != 512 || rep.CeilingBytes != 4096 || len(diags) != 1 {
		t.Fatalf("expected lowered budget failure, rep=%+v diags=%+v", rep, diags)
	}
}

func TestParseLeon3StackBytesAndLaneStackBoundsA4(t *testing.T) {
	// Verify real embedded arch/leon3/leon3.ld parses cleanly (A4).
	mainB, trapB, err := parseLeon3StackBytes(arch.Leon3LinkerScript)
	if err != nil {
		t.Fatalf("parseLeon3StackBytes(arch.Leon3LinkerScript): %v", err)
	}
	if mainB != 65536 || trapB != 4096 {
		t.Fatalf("leon3.ld stack = (%d, %d), want (65536, 4096)", mainB, trapB)
	}

	// Verify malformed linker scripts fail loudly.
	if _, _, err := parseLeon3StackBytes([]byte("_stack_limit = .; . += 0;")); err == nil {
		t.Fatal("expected error for zero/missing trap stack")
	}
	if _, _, err := parseLeon3StackBytes([]byte("MEMORY { RAM : ORIGIN = 0, LENGTH = 1M }")); err == nil {
		t.Fatal("expected error for missing stack symbols")
	}

	// Verify applicableLaneStackBounds reads dos16 (8192) and leon3-bare (65536) for freestanding portable.
	fsBounds, err := applicableLaneStackBounds(stackTestManifest("freestanding", contract.CompliancePortable))
	if err != nil {
		t.Fatal(err)
	}
	if len(fsBounds) != 2 || fsBounds[0].Lane != lanes.LaneDOS16 || fsBounds[0].StackBytes != dos16StackBytes ||
		fsBounds[1].Lane != lanes.LaneLeon3Bare || fsBounds[1].StackBytes != 65536 {
		t.Fatalf("unexpected freestanding lane bounds: %+v", fsBounds)
	}

	// Hosted c89_lp64 skips both dos16 and leon3-bare.
	lp64Bounds, err := applicableLaneStackBounds(stackTestManifest("hosted", contract.ComplianceC89LP64))
	if err != nil {
		t.Fatal(err)
	}
	if len(lp64Bounds) != 0 {
		t.Fatalf("expected no fixed bare/dos16 lane bounds for c89_lp64 hosted, got %+v", lp64Bounds)
	}

	// A portable hosted slice still runs dos16 (8192 B), so a 10000 B chain
	// under the 16384 B hosted budget must fail against the dos16 lane bound!
	dir := t.TempDir()
	writeStackGraphFile(t, dir, "stackgraph.big.c.json", tuStackGraphFile{
		TU: "big.c",
		Functions: []tuStackFunction{
			{ID: "entry", Name: "entry", File: "big.c", Line: 5, External: true, FrameBytes: 10000},
		},
	})
	rep, diags, err := runStackGraphMerge(dir, stackTestManifest("hosted", contract.CompliancePortable), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) != 1 || diags[0].RuleID != "T-L1-STACK-CALLGRAPH" || !strings.Contains(diags[0].Message, "lane 'dos16'") {
		t.Fatalf("expected dos16 lane stack bound diagnostic, rep=%+v diags=%+v", rep, diags)
	}

	// Custom tight lane bound (< freestanding 4096 B ceiling) fails naming the lane.
	dirTight := t.TempDir()
	writeStackGraphFile(t, dirTight, "stackgraph.small.c.json", tuStackGraphFile{
		TU: "small.c",
		Functions: []tuStackFunction{
			{ID: "entry", Name: "entry", File: "small.c", Line: 5, External: true, FrameBytes: 2500},
		},
	})
	_, tightDiags, err := mergeStackGraphWithBounds(dirTight, stackTestManifest("freestanding", contract.CompliancePortable), []diag.StackLaneBound{
		{Lane: "avr-tiny", StackBytes: 2048, Source: "arch/avr/avr.ld:_stack_limit"},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(tightDiags) != 1 || !strings.Contains(tightDiags[0].Message, "lane 'avr-tiny'") || !strings.Contains(tightDiags[0].Message, "2048 bytes") {
		t.Fatalf("expected tight lane bound failure, got %+v", tightDiags)
	}

	// Empty outDir must fail closed when production sources are expected.
	if _, _, err := runStackGraphMerge(t.TempDir(), stackTestManifest("freestanding", contract.CompliancePortable), true); err == nil {
		t.Fatal("expected fail-closed error when stackgraph artifacts are missing")
	}
}
