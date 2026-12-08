package gates

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// signalRun runs a tiny shell that kills itself with sig.
func signalRun(t *testing.T, sig string) cmdResult {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not found")
	}
	return runCmd(context.Background(), 10*time.Second, nil, "", "sh", "-c", "kill -"+sig+" $$")
}

// TestSignalSegv (CP 3.6): a process killed by SIGSEGV decodes to the signal,
// keeps Go's exit code -1, and classifies as signal_segv.
func TestSignalSegv(t *testing.T) {
	res := signalRun(t, "SEGV")
	if !res.Signaled || res.Signal != int(syscall.SIGSEGV) || res.ExitCode != -1 {
		t.Fatalf("got signaled=%v signal=%d (%s) exit=%d", res.Signaled, res.Signal, res.SignalName, res.ExitCode)
	}
	if c := runFaultClass(res, false); c != diag.FaultSignalSegv {
		t.Fatalf("class %q, want %q", c, diag.FaultSignalSegv)
	}
}

// TestSignalAbrt (CP 3.6): SIGABRT decodes to signal_abrt.
func TestSignalAbrt(t *testing.T) {
	res := signalRun(t, "ABRT")
	if !res.Signaled || res.Signal != int(syscall.SIGABRT) || res.SignalName == "" {
		t.Fatalf("got signaled=%v signal=%d (%s)", res.Signaled, res.Signal, res.SignalName)
	}
	if c := runFaultClass(res, false); c != diag.FaultSignalAbrt {
		t.Fatalf("class %q, want %q", c, diag.FaultSignalAbrt)
	}
}

// TestSignalExitCodeKept: a normal non-zero exit is not a signal.
func TestSignalExitCodeKept(t *testing.T) {
	res := runCmd(context.Background(), 10*time.Second, nil, "", "sh", "-c", "exit 3")
	if res.Signaled || res.ExitCode != 3 || runFaultClass(res, false) != "" {
		t.Fatalf("got signaled=%v exit=%d", res.Signaled, res.ExitCode)
	}
	if c := runFaultClass(cmdResult{TimedOut: true, ExitCode: -1}, true); c != diag.FaultTimeout {
		t.Fatalf("timeout class %q", c)
	}
	if c := runFaultClass(cmdResult{ExitCode: 1}, true); c != diag.FaultSanitizer {
		t.Fatalf("sanitizer class %q", c)
	}
}

// TestAssertTrapIsAssertClass (CP 3.6): a host binary stopped by the CP 3.5
// assert trap (ud2 on x86_64, so SIGILL) prints its marker first and is
// classed assert, not signal_ill.
func TestAssertTrapIsAssertClass(t *testing.T) {
	cc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not found")
	}
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	dir := t.TempDir()
	src := filepath.Join(dir, "fires.c")
	if err := os.WriteFile(src, []byte("#include \"tartarus.h\"\nint main(void)\n{\n    t_assert(1 == 2);\n    return 0;\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "fires")
	out, err := exec.Command(cc, "-std=c89", "-pedantic-errors", "-I"+filepath.Join(root, "include"),
		filepath.Join(root, "include", "tartarus_rt_assert.c"),
		filepath.Join(root, "include", "tartarus_runtime.c"),
		filepath.Join(root, "arch", "linux", "t_rt_asm.x86_64.S"), src, "-o", bin).CombinedOutput()
	if err != nil {
		t.Skipf("host is not x86_64 or the build failed: %v\n%s", err, out)
	}
	res := runCmd(context.Background(), 10*time.Second, nil, dir, bin)
	if !res.Signaled || res.Signal != int(syscall.SIGILL) {
		t.Fatalf("want the ud2 trap (SIGILL), got signaled=%v signal=%d exit=%d", res.Signaled, res.Signal, res.ExitCode)
	}
	if !hasAssertMarker(res) {
		t.Fatalf("no TARTARUS_ASSERT site= marker in %q / %q", res.Stdout, res.Stderr)
	}
	d := withFaultClass(sanitizerDiagnostic("L4-gcc-O2", "gcc", "T-L4-GCC-O2", res.Stdout, res.Stderr, res.ExitCode, dir),
		runFaultClass(res, false))
	if d.FaultClass != diag.FaultAssert || d.Line != 0 || d.File != "" {
		t.Fatalf("class %q at %s:%d, want %q with the raw-build site zero", d.FaultClass, d.File, d.Line, diag.FaultAssert)
	}
}

// TestFaultClassDefaults (CP 3.6): every rule in the registry has a default
// class from the closed set, and every rule ID literal the gates emit
// resolves to one, so no emitted error falls back to the infrastructure gap.
func TestFaultClassDefaults(t *testing.T) {
	for _, r := range diag.AllRules() {
		if !diag.ValidFaultClass(r.FaultClass) {
			t.Errorf("registry %s: class %q", r.ID, r.FaultClass)
		}
	}
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`RuleID:\s*"(T-[A-Za-z0-9.+-]+)"`)
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
			n++
			doc, ok := diag.LookupRule(m[1])
			if !ok || !diag.ValidFaultClass(doc.FaultClass) {
				t.Errorf("%s emits %s: not in the registry or no valid class (%q)", f, m[1], doc.FaultClass)
			}
		}
	}
	if n < 50 {
		t.Errorf("found only %d emitted rule IDs; the scan is broken", n)
	}
}

// TestSignalNotDecodedOnCancel: a run cancelled from outside (CommandContext
// kills it) is not reported as a signal crash of the program.
func TestSignalNotDecodedOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	res := runCmd(ctx, 10*time.Second, nil, "", "sleep", "5")
	if res.Signaled || runFaultClass(res, false) != "" {
		t.Fatalf("cancelled run decoded as signal %d (%s)", res.Signal, res.SignalName)
	}
	// A killed full-system emulator is a harness failure, not a guest crash.
	killed := cmdResult{ExitCode: -1, Signaled: true, Signal: int(syscall.SIGKILL), SignalName: "killed"}
	if emulatorFaultClass(killed) != diag.FaultInfrastructure || emulatorFaultClass(cmdResult{ExitCode: 1}) != "" {
		t.Fatal("emulatorFaultClass")
	}
	if signalSuffix(killed) != ", killed by signal killed" || signalSuffix(cmdResult{}) != "" {
		t.Fatal("signalSuffix")
	}
}
