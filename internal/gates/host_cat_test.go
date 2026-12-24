package gates

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHostCatByteForByte(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "cat")
	host := filepath.Join(f64Repo, "core", "t_host")
	cat := filepath.Join(f64Repo, "examples", "host_cat")
	args := append(osHostFlags("c89"), osHostSources(t, "t_os_posix.c")...)
	args = append(args, "-I"+host, filepath.Join(host, "t_host.c")) // CP 8.21b: t_host_env_entry is in the CPU file osHostSources links
	build := func(files ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "gcc", append(append(args, files...), "-o", bin)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
	}
	build(filepath.Join(cat, "host_cat.c"), filepath.Join(cat, "main.c"))
	path := filepath.Join(dir, "binary file")
	check := func(status int, want []byte, argv ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, bin, argv...)
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != status || !bytes.Equal(want, out) {
			t.Fatalf("argv %q: %v (%v), got %d bytes, want code %d and %d bytes", argv, err, cmd.ProcessState, len(out), status, len(want))
		}
	}
	check(1, nil)
	check(3, nil, path)
	data := make([]byte, 4097)
	for i := range data {
		data[i] = byte(i)
	}
	for _, n := range []int{0, 1, 4095, 4096, 4097} {
		if err := os.WriteFile(path, data[:n], 0600); err != nil {
			t.Fatal(err)
		}
		if n > 4096 {
			check(2, nil, path)
		} else {
			check(0, data[:n], path)
		}
	}
	build(filepath.Join("testdata", "host_io.c"), filepath.Join(host, "fuzz_t_host.c"))
	cmd := exec.CommandContext(ctx, bin, path)
	// CP 9.13j: a variable of any length before KEY does not hide it.
	cmd.Env = []string{"KEY2=other", "LONG=" + strings.Repeat("x", 32768), "KE", "KEY=abc", "EMPTY="}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("host I/O: %v %s", err, out)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, []byte{0, 255, 1}) {
		t.Fatalf("write: %v %x", err, got)
	}
}
