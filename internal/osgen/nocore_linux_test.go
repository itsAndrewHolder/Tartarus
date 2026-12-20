package osgen

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// Direct go test runs may bypass host-bounded.sh. A sandbox can link an
// i386 trace but reject its first syscall with SIGSYS. Keep the fatal exit
// visible to traceRun without invoking the host's piped core handler.
func TestMain(m *testing.M) {
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 1, Max: 1}); err != nil {
		fmt.Fprintln(os.Stderr, "osgen: cannot protect trace children from core dumps:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func TestTraceChildCoreLimit(t *testing.T) {
	out, err := exec.Command("cat", "/proc/self/limits").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "Max core file size") {
			fields := strings.Fields(line)
			if len(fields) != 7 || fields[4] != "1" || fields[5] != "1" || fields[6] != "bytes" {
				t.Fatalf("unexpected trace child limits: %s", line)
			}
			return
		}
	}
	t.Fatal("trace child has no core limit entry")
}
