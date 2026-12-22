package gates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

func threadTestSite(caller, callee string) threadCreateSite {
	return threadCreateSite{
		CallerID: caller, Callee: callee, Kind: "call",
		File: "worker.c", Line: 17, Column: 8,
	}
}

func requireThreadFinding(t *testing.T, ds []diag.Diagnostic, site threadCreateSite, gate, severity, want string) {
	t.Helper()
	if len(ds) != 1 {
		t.Fatalf("want one finding, got %+v", ds)
	}
	d := ds[0]
	if d.Gate != gate || d.RuleID != "T-L1-THREAD-CREATE" || d.Severity != severity ||
		d.File != site.File || d.Line != site.Line || d.Column != site.Column ||
		!strings.Contains(d.Message, site.Callee) || !strings.Contains(d.Message, want) {
		t.Fatalf("unexpected finding %+v for %+v, want %s %s containing %q", d, site, gate, severity, want)
	}
}

func TestThreadCreateNative(t *testing.T) {
	for _, tier := range []string{
		contract.CompliancePortable, contract.ComplianceC89LP64, contract.ComplianceC99Strict,
		contract.ComplianceC11Strict, contract.ComplianceC17Strict, contract.ComplianceC23Strict,
		contract.ComplianceGNU11Linux, contract.ComplianceGNU11Kernel,
	} {
		for _, name := range []string{"pthread_create", "thrd_create", "CreateThread", "_beginthread", "_beginthreadex", "clone"} {
			t.Run(tier+"/"+name, func(t *testing.T) {
				m := &contract.Manifest{Name: "app", Compliance: tier, Concurrency: "pure"}
				site := threadTestSite("init", name)
				ds := checkThreadCreation(m, nil, []threadCreateSite{site})
				requireThreadFinding(t, ds, site, "L1-tartarus-lint", "error", "core/t_os")
				m.Name = "t_os"
				if ds := checkThreadCreation(m, nil, []threadCreateSite{site}); len(ds) != 0 {
					t.Fatalf("adapter rejected: %+v", ds)
				}
			})
		}
	}
	// Tier 4-5 C++ consumer/adopted sibling slices are outside the C Tiers 0-3 policy.
	if ds := checkThreadCreation(&contract.Manifest{Name: "app", Compliance: contract.ComplianceCxx17Strict}, nil, []threadCreateSite{threadTestSite("init", "pthread_create")}); len(ds) != 0 {
		t.Fatalf("Tier 4 C++ should not be rejected: %+v", ds)
	}
}

func TestThreadCreateAddressAndNonCreators(t *testing.T) {
	m := &contract.Manifest{Name: "app"}
	site := threadTestSite("", "pthread_create")
	site.Kind = "address"
	sites := []threadCreateSite{site}
	for _, name := range []string{"fork", "vfork", "posix_spawn", "CreateProcess", "t_threads_start", "t_threads_init", "my_clone"} {
		sites = append(sites, threadTestSite("main", name))
	}
	requireThreadFinding(t, checkThreadCreation(m, nil, sites), site, "L1-tartarus-lint", "error", "address")
}

func TestThreadCreatePool(t *testing.T) {
	const initID, startID = "t_threads_init", "t_threads_start"
	const osCreate = "t_os_thread_create"
	for _, tc := range []struct {
		desc, slice, caller, callee string
		initEdges, startEdges       []string
		want                        string
	}{
		{"init", "t_threads", initID, osCreate, nil, nil, ""},
		{"init helper", "t_threads", "spawn", osCreate, []string{"spawn"}, nil, ""},
		{"reinit delegates", "t_threads", initID, osCreate, nil, nil, ""},
		{"reinit itself", "t_threads", "t_threads_reinit_after_fork", osCreate, nil, nil, "not reachable from t_threads_init"},
		{"unreachable", "t_threads", "spawn", osCreate, nil, nil, "not reachable from t_threads_init"},
		{"global", "t_threads", "", osCreate, nil, nil, "not reachable from t_threads_init"},
		{"start", "t_threads", startID, osCreate, nil, nil, "t_threads_start -> t_os_thread_create"},
		{"late", "t_threads", "spawn", osCreate, nil, []string{"spawn"}, "t_threads_start -> spawn -> t_os_thread_create"},
		{"shared", "t_threads", "spawn", osCreate, []string{"spawn"}, []string{"spawn"}, "t_threads_start -> spawn -> t_os_thread_create"},
		{"late init", "t_threads", initID, osCreate, nil, []string{initID}, "t_threads_start -> t_threads_init -> t_os_thread_create"},
		{"other slice", "app", initID, osCreate, nil, nil, "only core/t_threads"},
		{"adapter wrapper", "t_os", initID, osCreate, nil, nil, "only core/t_threads"},
		{"other late", "app", "spawn", osCreate, nil, []string{"spawn"}, "t_threads_start -> spawn -> t_os_thread_create"},
		{"native in pool", "t_threads", initID, "pthread_create", nil, nil, "core/t_os"},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			adj := map[string][]string{initID: tc.initEdges, startID: tc.startEdges, "spawn": {"spawn"}}
			if tc.desc == "reinit delegates" || tc.caller == "t_threads_reinit_after_fork" {
				adj["t_threads_reinit_after_fork"] = []string{initID}
			}
			site := threadTestSite(tc.caller, tc.callee)
			ds := checkThreadCreation(&contract.Manifest{Name: tc.slice}, adj, []threadCreateSite{site})
			if tc.want != "" {
				requireThreadFinding(t, ds, site, "L1-tartarus-lint", "error", tc.want)
			} else if len(ds) != 0 {
				t.Fatalf("unexpected finding %+v", ds)
			}
		})
	}
	t.Run("escaped address in init", func(t *testing.T) {
		adj := map[string][]string{initID: nil, startID: nil}
		site := threadTestSite(initID, osCreate)
		site.Kind = "address"
		ds := checkThreadCreation(&contract.Manifest{Name: "t_threads"}, adj, []threadCreateSite{site})
		requireThreadFinding(t, ds, site, "L1-tartarus-lint", "error", "must not escape")
	})
}

func TestThreadCreateForeignProfiles(t *testing.T) {
	for _, tc := range []struct {
		m    contract.Manifest
		gate string
	}{
		{contract.Manifest{Name: "t_os", Triage: "foreign_quarantine"}, "L1-quarantine-shell"},
		{contract.Manifest{Name: "t_threads", Mode: contract.ModeAdopted}, "adopt-thread-create"},
	} {
		for _, name := range []string{"pthread_create", "t_os_thread_create"} {
			site := threadTestSite("worker", name)
			ds := checkThreadCreation(&tc.m, nil, []threadCreateSite{site})
			requireThreadFinding(t, ds, site, tc.gate, "info", "Dir 5.3")
		}
	}
}

func writeThreadTestFile(t *testing.T, dir, base, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, base), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestThreadCreateMergedReachability(t *testing.T) {
	// The init path crosses a TU boundary. The start path dispatches
	// indirectly via a signature whose address is taken only in worker.c.
	const helper = "static:worker.c:spawn"
	dir := t.TempDir()
	m := &contract.Manifest{Name: "t_threads", Sources: []string{"src/pool.c", "worker.c"}, Tests: []string{"test.c"}}
	pool := tuStackGraphFile{
		TU: "src/pool.c",
		Functions: []tuStackFunction{
			{Name: "t_threads_init", External: true, DirectCallees: []string{"prepare"}},
			{Name: "t_threads_start", External: true, DirectCallees: []string{"static:src/pool.c:spawn"}},
			{Name: "spawn"},
		},
	}
	worker := tuStackGraphFile{
		TU: "worker.c",
		Functions: []tuStackFunction{
			{Name: "prepare", External: true, DirectCallees: []string{helper}},
			{Name: "spawn"},
		},
		AddressTaken: []tuStackAddrTaken{{ID: helper, Sig: "void()"}},
	}
	writeStackGraphFile(t, dir, "stackgraph.worker.c.json", worker)
	writeThreadTestFile(t, dir, "threadcreate.src__pool.c.json", `{"tu":"src/pool.c","sites":[]}`)
	site := threadTestSite(helper, "t_os_thread_create")
	raw, err := json.Marshal(tuThreadCreateFile{TU: "worker.c", Sites: []threadCreateSite{site}})
	if err != nil {
		t.Fatal(err)
	}
	writeThreadTestFile(t, dir, "threadcreate.worker.c.json", string(raw))
	run := func() []diag.Diagnostic {
		t.Helper()
		writeStackGraphFile(t, dir, "stackgraph.src__pool.c.json", pool)
		graph, err := loadCallGraph(dir, true)
		if err != nil {
			t.Fatal(err)
		}
		ds, err := runThreadCreateMerge(dir, dir, m, graph.conservativeAdj)
		if err != nil {
			t.Fatal(err)
		}
		return ds
	}
	if ds := run(); len(ds) != 0 {
		t.Fatalf("different static helpers aliased or cross-TU init missed: %+v", ds)
	}
	// Even when pool.c has its own local address-taken callback with the same
	// signature, conservative cross-TU reachability must still catch worker.c's
	// address-taken creation helper.
	pool.AddressTaken = []tuStackAddrTaken{{ID: "static:src/pool.c:spawn", Sig: "void()"}}
	pool.Functions[1].IndirectSigs = []string{"void()"}
	requireThreadFinding(t, run(), site, "L1-tartarus-lint", "error", "t_threads_start -> spawn -> t_os_thread_create")
	pool.AddressTaken = nil
	pool.Functions[1].IndirectSigs = nil
	pool.Functions[1].DirectCallees = []string{"prepare"}
	requireThreadFinding(t, run(), site, "L1-tartarus-lint", "error", "t_threads_start -> prepare -> spawn -> t_os_thread_create")
}

func TestThreadCreateArtifactCoverage(t *testing.T) {
	dir := t.TempDir()
	m := &contract.Manifest{Sources: []string{"a.c", "b.cpp"}}
	writeThreadTestFile(t, dir, "threadcreate.a.c.json", `{"tu":"a.c","sites":[]}`)
	for _, bad := range []string{
		"", "{", `{"tu":"b.cpp"}`, `{"tu":"b.cpp","sites":null}`, `{"tu":"a.c","sites":[]}`,
		`{"tu":"b.cpp","sites":[{}]}`,
	} {
		if bad != "" {
			writeThreadTestFile(t, dir, "threadcreate.b.cpp.json", bad)
		}
		if _, err := runThreadCreateMerge(dir, dir, m, nil); err == nil {
			t.Fatalf("accepted missing or corrupt second TU %q", bad)
		}
	}
	m.Triage = "foreign_quarantine"
	writeThreadTestFile(t, dir, "threadcreate.b.cpp.json",
		`{"tu":"b.cpp","sites":[{"caller_id":"","callee":"pthread_create","kind":"address","file":"b.cpp","line":2,"column":9}]}`)
	ds, err := runThreadCreateMerge(dir, dir, m, nil)
	if err != nil {
		t.Fatal(err)
	}
	site := threadCreateSite{Callee: "pthread_create", File: "b.cpp", Line: 2, Column: 9}
	requireThreadFinding(t, ds, site, "L1-quarantine-shell", "info", "address")
}

func TestThreadCreateAdoptedInventory(t *testing.T) {
	dir := t.TempDir()
	writeThreadTestFile(t, dir, "app.c", `extern int pthread_create(void);
/* thrd_create(
   CreateThread(); */
void run(void) {
    puts("clone("); // _beginthread();
    fork(); posix_spawn(); my_pthread_create();
    pthread_create /* split */
        ();
    p = &thrd_create;
    q = t_os_thread_create;
}
`)
	tu := adoptTU{lang: "c", absFile: filepath.Join(dir, "app.c"), relFile: "app.c"}
	cxx := tu
	cxx.lang, cxx.relFile = "c++", "other.cpp"
	rep := AdoptReport{Status: diag.StatusPass, RuleCounts: map[string]int{"existing": 2}}
	reportAdoptedThreadCreation(&rep, []adoptTU{cxx, tu, tu})
	rep = finalizeAdoptReport(rep)
	if rep.Status != diag.StatusPass || len(rep.Gates) != 1 || rep.Gates[0].Status != diag.StatusPass ||
		len(rep.RuleCounts) != 1 || rep.Baseline().RuleCounts["existing"] != 2 {
		t.Fatalf("inventory affected verdict or debt: %+v", rep)
	}
	want := map[int]string{7: "pthread_create", 9: "thrd_create", 10: "t_os_thread_create"}
	for _, d := range rep.Diagnostics {
		name, ok := want[d.Line]
		if !ok || d.File != tu.relFile || d.RuleID != "T-L1-THREAD-CREATE" || d.Severity != "info" ||
			d.Gate != "adopt-thread-create" || !strings.Contains(d.Message, name) {
			t.Fatalf("unexpected adopted finding %+v", d)
		}
		delete(want, d.Line)
	}
	if len(want) > 0 {
		t.Fatalf("missing adopted findings %v", want)
	}
}

func TestThreadCreateLintSeverity(t *testing.T) {
	for _, tc := range []struct {
		gate, rule, sev string
		wantNonBlocking bool
	}{
		{"L1-quarantine-shell", "T-L1-THREAD-CREATE", "info", true},
		{"L1-quarantine-shell", "T-L1-THREAD-CREATE", "error", false},
		{"L1-quarantine-shell", "T-L1-QUARANTINE-LOC", "info", false},
		{"L1-tartarus-lint", "T-L1-THREAD-CREATE", "info", false},
		{"L1-gnu-inventory", "T-L1-GNU-INVENTORY", "info", false},
		{"L1-tartarus-lint", "T-L1-MUTEX-IDENTITY", "note", false},
	} {
		d := diag.Diagnostic{Gate: tc.gate, RuleID: tc.rule, Severity: tc.sev}
		if got := isNonBlockingThreadInfo(d); got != tc.wantNonBlocking {
			t.Errorf("%+v: isNonBlockingThreadInfo = %v, want %v", tc, got, tc.wantNonBlocking)
		}
	}
}
