package envcfg

import (
	"testing"
	"time"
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

func TestSandboxResources(t *testing.T) {
	const g = int64(1) << 30
	tests := []struct {
		name      string
		host      Host
		cpus, mem string
		wantCPUs  int
		wantMem   int64
		wantJobs  int
		programs  int
		jobsEnv   string
	}{
		{name: "defaults on a 16-core 32g host", host: Host{16, 32 * g}, wantCPUs: 8, wantMem: 8 * g, programs: 10, wantJobs: 4},
		{name: "4-CPU 16g CI runner", host: Host{4, 16 * g}, wantCPUs: 4, wantMem: 8 * g, programs: 10, wantJobs: 2},
		{name: "4-CPU runner asks for 64 CPUs", host: Host{4, 16 * g}, cpus: "64", mem: "64g", wantCPUs: 4, wantMem: 8 * g, programs: 10, wantJobs: 2},
		{name: "small host: memory clamped to half", host: Host{8, 6 * g}, wantCPUs: 8, wantMem: 3 * g, programs: 10, wantJobs: 1},
		{name: "tiny host: half its memory", host: Host{2, 3 * g}, wantCPUs: 2, wantMem: 3 * g / 2, programs: 10, wantJobs: 1},
		{name: "explicit small values", host: Host{16, 32 * g}, cpus: "2", mem: "2048m", wantCPUs: 2, wantMem: 2 * g, programs: 10, wantJobs: 1},
		{name: "garbage gives defaults", host: Host{16, 32 * g}, cpus: "-3", mem: "lots", wantCPUs: 8, wantMem: 8 * g, programs: 10, wantJobs: 4},
		{name: "unknown host memory keeps the default", host: Host{16, 0}, wantCPUs: 8, wantMem: 8 * g, programs: 3, wantJobs: 3},
		{name: "one program never fans out", host: Host{16, 32 * g}, wantCPUs: 8, wantMem: 8 * g, programs: 1, wantJobs: 1},
		{name: "TARTARUS_L5_JOBS=1 is the serial path", host: Host{16, 32 * g}, wantCPUs: 8, wantMem: 8 * g, programs: 10, jobsEnv: "1", wantJobs: 1},
		{name: "TARTARUS_L5_JOBS above programs", host: Host{16, 32 * g}, wantCPUs: 8, wantMem: 8 * g, programs: 3, jobsEnv: "9", wantJobs: 3},
		{name: "TARTARUS_L5_JOBS invalid", host: Host{16, 32 * g}, wantCPUs: 8, wantMem: 8 * g, programs: 10, jobsEnv: "0", wantJobs: 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(L5JobsEnv, tc.jobsEnv)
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
