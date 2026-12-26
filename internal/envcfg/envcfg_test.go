package envcfg

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

func TestFormalTimeout(t *testing.T) {
	tests := []struct {
		env  string
		want time.Duration
	}{
		{"", 30 * time.Second},
		{"120", 120 * time.Second},
		{" 90 ", 90 * time.Second},
		{"5", 30 * time.Second},
		{"-1", 30 * time.Second},
		{"9999", 600 * time.Second},
		{"abc", 30 * time.Second},
	}
	for _, tc := range tests {
		t.Setenv(FormalTimeoutEnv, tc.env)
		if got := FormalTimeout(); got != tc.want {
			t.Errorf("FormalTimeout(%q) = %v, want %v", tc.env, got, tc.want)
		}
		if got := FormalTimeoutExtra(); got != tc.want-30*time.Second {
			t.Errorf("FormalTimeoutExtra(%q) = %v", tc.env, got)
		}
	}
}

// TestSandboxTimeout (CP 9.14a): a whole check has five minutes, and eight with the
// 210 s for one proof that this repo's own checks set (Andrew, 2026-12-25).
func TestSandboxTimeout(t *testing.T) {
	for env, want := range map[string]time.Duration{"": 300 * time.Second, "210": 480 * time.Second} {
		t.Setenv(FormalTimeoutEnv, env)
		if got := SandboxTimeout(); got != want {
			t.Errorf("SandboxTimeout with %q = %v, want %v", env, got, want)
		}
	}
}

// TestRepoFormalTimeout (CP 8.28b) holds every place that sets this repo's own
// CBMC limit, or the share of it after which a slow proof gets a note, to the
// Makefile's numbers. nightly.yml is changed on its own (a workflow push).
func TestRepoFormalTimeout(t *testing.T) {
	places := []struct {
		file, limit, share string // share "" = the file must not set one
	}{
		{"Makefile", `(?m)^TARTARUS_FORMAL_TIMEOUT \?= (\d+)\nexport TARTARUS_FORMAL_TIMEOUT$`, `(?m)^TARTARUS_L5_BUDGET_SHARE \?= (\d+)\nexport TARTARUS_L5_BUDGET_SHARE$`},
		{"scripts/card-verify.sh", `(?m)^: "\$\{TARTARUS_FORMAL_TIMEOUT:=(\d+)\}"\nexport TARTARUS_FORMAL_TIMEOUT$`, `(?m)^: "\$\{TARTARUS_L5_BUDGET_SHARE:=(\d+)\}"\nexport TARTARUS_L5_BUDGET_SHARE$`},
		{"scripts/card-preflight.sh", `(?m)^: "\$\{TARTARUS_FORMAL_TIMEOUT:=(\d+)\}"\nexport TARTARUS_FORMAL_TIMEOUT$`, `(?m)^: "\$\{TARTARUS_L5_BUDGET_SHARE:=(\d+)\}"\nexport TARTARUS_L5_BUDGET_SHARE$`},
		{"scripts/measure-assert-forms.sh", `(?m)^FORMAL_TIMEOUT="\$\{TARTARUS_FORMAL_TIMEOUT:-(\d+)\}"$`, ""},
		{"internal/diag/replacement_test.go", `"TARTARUS_FORMAL_TIMEOUT=(\d+)"`, ""},
	}
	var limit, share string
	root := scripttest.Stage(t, "../..", "Makefile", "scripts", "internal/diag/replacement_test.go")
	for _, p := range places {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p.file)))
		if err != nil {
			t.Fatal(err)
		}
		one := func(name, pattern string) string {
			m := regexp.MustCompile(pattern).FindAllSubmatch(data, -1)
			if len(m) != 1 {
				t.Fatalf("%s: %d places set and export %s, want 1", p.file, len(m), name)
			}
			return string(m[0][1])
		}
		got := one(FormalTimeoutEnv, p.limit)
		if limit == "" {
			limit = got
		}
		if got != limit {
			t.Errorf("%s: %s is %s, the Makefile says %s", p.file, FormalTimeoutEnv, got, limit)
		}
		if p.share == "" {
			if regexp.MustCompile(L5BudgetShareEnv).Match(data) {
				t.Errorf("%s sets %s: add its pattern here", p.file, L5BudgetShareEnv)
			}
			continue
		}
		got = one(L5BudgetShareEnv, p.share)
		if share == "" {
			share = got
		}
		if got != share {
			t.Errorf("%s: %s is %s, the Makefile says %s", p.file, L5BudgetShareEnv, got, share)
		}
	}
	// CP 9.13c: the numbers themselves (L-071), not only their agreement. The
	// note of a slow proof then names 28% of 3m30s.
	if limit != "210" || share != "28" {
		t.Errorf("the CBMC limit is %s s and the slow-proof share %s%%, want 210 and 28", limit, share)
	}
}

// TestRepoGoTestTimeout (CP 8.28b) holds the two scripts that raise go's
// 10-minute limit on a test binary to one number.
func TestRepoGoTestTimeout(t *testing.T) {
	re := regexp.MustCompile(`(?m)^\*\) export GOFLAGS="\$\{GOFLAGS:\+\$GOFLAGS \}-timeout=(\w+)" ;;$`)
	var want string
	root := scripttest.Stage(t, "../..", "scripts")
	for _, file := range []string{"host-bounded.sh", "card-verify.sh"} {
		data, err := os.ReadFile(filepath.Join(root, "scripts", file))
		if err != nil {
			t.Fatal(err)
		}
		m := re.FindAllSubmatch(data, -1)
		if len(m) != 1 {
			t.Fatalf("scripts/%s: %d places set the go test limit, want 1", file, len(m))
		}
		if want == "" {
			want = string(m[0][1])
		}
		if got := string(m[0][1]); got != want {
			t.Errorf("scripts/%s: the go test limit is %s, host-bounded.sh says %s", file, got, want)
		}
	}
}

func TestSandboxResources(t *testing.T) {
	const g = int64(1) << 30
	const third = (17*g-HostScopeMemory)/3 - ((17*g-HostScopeMemory)/3)%SandboxMemoryStep // 4352 MiB
	tests := []struct {
		name      string
		host      Host
		cpus, mem string
		wantCPUs  int
		wantMem   int64
		wantJobs  int
		programs  int
		jobsEnv   string
		checkJobs string
	}{
		{name: "defaults on a 16-core 32g host: three hands on the 12-CPU island", host: Host{16, 32 * g}, wantCPUs: 4, wantMem: 6 * g, programs: 10, wantJobs: 2},
		{name: "TARTARUS_CHECK_JOBS=2: two hands", host: Host{16, 32 * g}, wantCPUs: 6, wantMem: 8 * g, programs: 10, wantJobs: 3, checkJobs: "2"},
		{name: "TARTARUS_CHECK_JOBS=1: one full-size sandbox", host: Host{16, 32 * g}, wantCPUs: 8, wantMem: 8 * g, programs: 10, wantJobs: 4, checkJobs: "1"},
		{name: "a 27g host splits the memory budget, in whole steps", host: Host{16, 27 * g}, wantCPUs: 4, wantMem: third, programs: 10, wantJobs: 2},
		{name: "an 8-CPU island holds two", host: Host{12, 32 * g}, wantCPUs: 4, wantMem: 8 * g, programs: 10, wantJobs: 2},
		{name: "4-CPU 16g CI runner", host: Host{4, 16 * g}, wantCPUs: 4, wantMem: 8 * g, programs: 10, wantJobs: 2},
		{name: "4-CPU runner asks for 64 CPUs", host: Host{4, 16 * g}, cpus: "64", mem: "64g", wantCPUs: 4, wantMem: 8 * g, programs: 10, wantJobs: 2},
		{name: "small host: memory clamped to half", host: Host{8, 6 * g}, wantCPUs: 8, wantMem: 3 * g, programs: 10, wantJobs: 1},
		{name: "tiny host: half its memory", host: Host{2, 3 * g}, wantCPUs: 2, wantMem: 3 * g / 2, programs: 10, wantJobs: 1},
		{name: "explicit small values", host: Host{16, 32 * g}, cpus: "2", mem: "2048m", wantCPUs: 2, wantMem: 2 * g, programs: 10, wantJobs: 1},
		{name: "garbage gives defaults", host: Host{16, 32 * g}, cpus: "-3", mem: "lots", wantCPUs: 4, wantMem: 6 * g, programs: 10, wantJobs: 2},
		{name: "a size asked for just under the host's limit is used as given", host: Host{16, 29205184512}, mem: "14040350720", wantCPUs: 4, wantMem: 14040350720, programs: 10, wantJobs: 2},
		{name: "a size above the limit gets the limit, in whole steps", host: Host{16, 29205184512}, mem: "20g", wantCPUs: 4, wantMem: 13312 << 20, programs: 10, wantJobs: 2},
		{name: "a size asked for is used as given", host: Host{16, 32 * g}, mem: "5000000001", wantCPUs: 4, wantMem: 5000000001, programs: 10, wantJobs: 2},
		{name: "unknown host memory keeps the default", host: Host{16, 0}, wantCPUs: 4, wantMem: 8 * g, programs: 3, wantJobs: 2},
		{name: "one program never fans out", host: Host{16, 32 * g}, wantCPUs: 4, wantMem: 6 * g, programs: 1, wantJobs: 1},
		{name: "TARTARUS_L5_JOBS=1 is the serial path", host: Host{16, 32 * g}, wantCPUs: 4, wantMem: 6 * g, programs: 10, jobsEnv: "1", wantJobs: 1},
		{name: "TARTARUS_L5_JOBS above programs", host: Host{16, 32 * g}, wantCPUs: 4, wantMem: 6 * g, programs: 3, jobsEnv: "9", wantJobs: 3},
		{name: "TARTARUS_L5_JOBS invalid", host: Host{16, 32 * g}, wantCPUs: 4, wantMem: 6 * g, programs: 10, jobsEnv: "0", wantJobs: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(L5JobsEnv, tc.jobsEnv)
			t.Setenv(CheckJobsEnv, tc.checkJobs)
			got := SandboxFor(tc.host, tc.cpus, tc.mem)
			if got.CPUs != tc.wantCPUs || got.MemoryBytes != tc.wantMem {
				t.Fatalf("SandboxFor = %+v, want cpus %d mem %d", got, tc.wantCPUs, tc.wantMem)
			}
			if tc.host.MemoryBytes > 0 && got.MemoryBytes > tc.host.MemoryBytes/2 || got.CPUs > tc.host.CPUs {
				t.Fatalf("SandboxFor = %+v exceeds host %+v", got, tc.host)
			}
			if jobs := L5Jobs(tc.programs, got); jobs != tc.wantJobs {
				t.Fatalf("L5Jobs(%d) = %d, want %d", tc.programs, jobs, tc.wantJobs)
			}
		})
	}
	for in, want := range map[string]int64{"8g": 8 * g, "512M": 512 << 20, "1024k": 1 << 20, "4096": 4096, "2gb": 2 * g, "": 0, "0": 0, "x": 0} {
		got, ok := ParseMemory(in)
		if ok != (want != 0) || got != want {
			t.Errorf("ParseMemory(%q) = %d, %v", in, got, ok)
		}
	}
	t.Setenv(L5SkipUnreachedEnv, "0")
	if L5SkipUnreached() {
		t.Error("TARTARUS_L5_SKIP_UNREACHED=0 must disable the skip")
	}
	t.Setenv(L5SkipUnreachedEnv, "")
	if !L5SkipUnreached() {
		t.Error("the skip is on by default")
	}
}

// TestSandboxSizeIsOne (CP 9.13b): a check, and each sandbox of a run that
// holds CheckJobs of them side by side, take one size; and a few pages more or
// less of host memory do not change it. The size is part of every gate key.
func TestSandboxSizeIsOne(t *testing.T) {
	const g = int64(1) << 30
	for _, k := range []string{CheckJobsEnv, HostReserveCPUsEnv, HostReserveMemoryEnv} {
		t.Setenv(k, "")
	}
	for _, h := range []Host{
		{16, 29205184512}, // the host the two sizes were seen on
		{16, 32*g - 700<<20}, {32, 64*g - 1300<<20}, {8, 16*g - 300<<20}, {4, 16*g - 300<<20}, {4, 8*g - 200<<20},
	} {
		budget := func(h Host) Budget {
			ids := make([]int, h.CPUs)
			for i := range ids {
				ids[i] = i
			}
			return BudgetFor(ids, h.MemoryBytes, "", "", "")
		}
		one := SandboxFor(h, "", "")
		if one.MemoryBytes%SandboxMemoryStep != 0 {
			t.Errorf("%+v: %d bytes is no whole number of steps", h, one.MemoryBytes)
		}
		if err := CheckPlan(budget(h), one); err != nil {
			t.Errorf("%+v: %v", h, err)
		}
		for n := 1; n <= CheckJobs(budget(h)); n++ {
			if got := splitFor(one, budget(h), n); got != one {
				t.Errorf("%+v: one of %d side by side is %+v, a check is %+v", h, n, got, one)
			}
		}
		for _, less := range []int64{4 << 10, 64 << 10, 1 << 20} {
			if got := SandboxFor(Host{h.CPUs, h.MemoryBytes - less}, "", ""); got != one {
				t.Errorf("%+v less %d bytes: %+v, want %+v", h, less, got, one)
			}
		}
	}
	// More side by side than the size allows: each takes a smaller share, and
	// all of them still fit.
	b := Budget{CPUs: 12, MemoryBytes: 17 * g}
	if got := splitFor(Sandbox{CPUs: 8, MemoryBytes: 8 * g}, b, 3); got.CPUs != 4 || got.MemoryBytes != 4352<<20 || 3*got.MemoryBytes+HostScopeMemory > b.MemoryBytes {
		t.Errorf("a third of 12 CPUs and 17g = %+v", got)
	}
}

// TestCheckJobsDefault holds the preflight's job count to the default that
// sizes the sandboxes it starts.
func TestCheckJobsDefault(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(scripttest.Stage(t, "../..", "scripts"), "scripts", "preflight-slices.sh"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^PREFLIGHT_JOBS_DEFAULT=(\d+)$`).FindAllSubmatch(data, -1)
	if len(m) != 1 || string(m[0][1]) != strconv.Itoa(DefaultCheckJobs) {
		t.Fatalf("preflight-slices.sh sets %q, envcfg's DefaultCheckJobs is %d", m, DefaultCheckJobs)
	}
}

// TestHostBudget (CP 7.15a): Tartarus keeps to the island, the desktop keeps
// the reserve, and a host too small for the reserve keeps today's sizes.
func TestHostBudget(t *testing.T) {
	const g = int64(1) << 30
	seq := func(n int) []int {
		ids := make([]int, n)
		for i := range ids {
			ids[i] = i
		}
		return ids
	}
	tests := []struct {
		name              string
		online            []int
		mem               int64
		res, resMem, bnch string
		wantIsland        string
		wantMem           int64
		wantBench         int
		wantFloored       bool
	}{
		{name: "this desktop: 16 CPUs, 27g", online: seq(16), mem: 27 * g, wantIsland: "0-11", wantMem: 17 * g, wantBench: 11},
		{name: "reserve 0 keeps every CPU", online: seq(16), mem: 27 * g, res: "0", resMem: "0", wantIsland: "0-15", wantMem: 27 * g, wantBench: 15},
		{name: "4-CPU 16g CI runner keeps its size", online: seq(4), mem: 16 * g, wantIsland: "0-3", wantMem: 12 * g, wantBench: 3, wantFloored: true},
		{name: "12-CPU host floors at the sandbox default", online: seq(12), mem: 64 * g, wantIsland: "0-7", wantMem: 54 * g, wantBench: 7},
		{name: "sparse online list", online: []int{0, 1, 2, 3, 8, 9, 10, 11, 12, 13, 14, 15}, mem: 32 * g, wantIsland: "0-3,8-11", wantMem: 22 * g, wantBench: 11},
		{name: "explicit bench CPU inside the island", online: seq(16), mem: 27 * g, bnch: "5", wantIsland: "0-11", wantMem: 17 * g, wantBench: 5},
		{name: "bench CPU outside the island is not used", online: seq(16), mem: 27 * g, bnch: "15", wantIsland: "0-11", wantMem: 17 * g, wantBench: 11},
		{name: "garbage reserve gives the default", online: seq(16), mem: 27 * g, res: "x", resMem: "lots", wantIsland: "0-11", wantMem: 17 * g, wantBench: 11},
		{name: "unknown memory", online: seq(16), wantIsland: "0-11", wantBench: 11},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := BudgetFor(tc.online, tc.mem, tc.res, tc.resMem, tc.bnch)
			if b.IslandList() != tc.wantIsland || b.CPUs != len(b.Island) || b.MemoryBytes != tc.wantMem || b.BenchCPU != tc.wantBench || b.Floored != tc.wantFloored {
				t.Fatalf("BudgetFor = %+v (island %s), want island %s mem %d bench %d floored %v",
					b, b.IslandList(), tc.wantIsland, tc.wantMem, tc.wantBench, tc.wantFloored)
			}
		})
	}
	desk := BudgetFor(seq(16), 27*g, "", "", "")
	if err := CheckPlan(desk, Sandbox{CPUs: 8, MemoryBytes: 8 * g}); err != nil {
		t.Fatalf("the default plan must fit this desktop: %v", err)
	}
	if err := CheckPlan(desk, Sandbox{CPUs: 13, MemoryBytes: 8 * g}); err == nil {
		t.Fatal("13 CPUs must not fit a 12-CPU island")
	}
	if err := CheckPlan(desk, Sandbox{CPUs: 8, MemoryBytes: 14 * g}); err == nil {
		t.Fatal("14g + the 4g host scope must not fit a 17g budget")
	}
	for in, want := range map[string]string{"0-15\n": "0-15", "0,2-3": "0,2-3", "7": "7"} {
		ids, ok := ParseCPUList(in)
		if !ok || FormatCPUList(ids) != want {
			t.Errorf("ParseCPUList(%q) = %v, %v", in, ids, ok)
		}
	}
	for _, bad := range []string{"a", "3-1", "-2"} {
		if _, ok := ParseCPUList(bad); ok {
			t.Errorf("ParseCPUList(%q) accepted", bad)
		}
	}
	// SandboxFor clamps to the island, not to the whole host.
	t.Setenv(HostReserveCPUsEnv, "")
	if got := SandboxFor(Host{16, 27 * g}, "16", ""); got.CPUs != 12 {
		t.Fatalf("SandboxFor asked 16 CPUs on a 16-CPU host = %d, want the 12-CPU island", got.CPUs)
	}
	if got := SandboxFor(Host{16, 27 * g}, "", "100g"); got.MemoryBytes != 13*g || CheckPlan(desk, got) != nil {
		t.Fatalf("100g on this desktop = %d, want the 17g budget less the 4g scope, accepted by CheckPlan", got.MemoryBytes)
	}
	t.Setenv(HostReserveCPUsEnv, "0")
	if got := SandboxFor(Host{16, 27 * g}, "16", ""); got.CPUs != 16 {
		t.Fatalf("reserve 0: SandboxFor = %d, want 16", got.CPUs)
	}
}

// TestL5BudgetShare (CP 7.19f): a whole percentage clamped to [1, 100],
// the default when unset or unparsable.
func TestL5BudgetShare(t *testing.T) {
	for in, want := range map[string]int{"": DefaultL5BudgetShare, "x": DefaultL5BudgetShare, "25": 25, " 80 ": 80, "0": 1, "-5": 1, "250": 100} {
		t.Setenv(L5BudgetShareEnv, in)
		if got := L5BudgetShare(); got != want {
			t.Fatalf("%s=%q: got %d, want %d", L5BudgetShareEnv, in, got, want)
		}
	}
}

func TestL5AssertFormEnv(t *testing.T) {
	for in, want := range map[string]string{"": "", "bare": "bare", " halting ": "halting", "other": ""} {
		t.Setenv(L5AssertFormEnv, in)
		if got := L5AssertForm(); got != want {
			t.Fatalf("%s=%q: got %q, want %q", L5AssertFormEnv, in, got, want)
		}
	}
}

// TestToolSlots (CP 8.30): one tool per sandbox CPU, at least one, and never
// more than Go may use.
func TestToolSlots(t *testing.T) {
	usable := runtime.GOMAXPROCS(0)
	for env, want := range map[string]int{
		"1": 1, "": usable, "0": usable, "x": usable, "100000": usable,
	} {
		t.Setenv(SandboxCPUsEnv, env)
		if got := ToolSlots(); got != want {
			t.Errorf("ToolSlots with %q CPUs = %d, want %d", env, got, want)
		}
	}
}
