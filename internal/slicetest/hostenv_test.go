package slicetest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestHostEnvEntryReadsLaunchEnvironment (CP 8.21b): t_host_env_entry, now
// in the CPU's generated file arch/linux/t_os_sys.<cpu>.S beside a weak
// environ, returns exactly the environment the process was launched with,
// in order, then NULL: on x86_64 and, where the host links -m32, on i386
// (the SPARC lanes run t_host's test in the image). An empty environment
// gives NULL at index 0.
func TestHostEnvEntryReadsLaunchEnvironment(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the probe needs a Linux x86_64 host")
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	dir := t.TempDir()
	probe := filepath.Join(dir, "env_probe.c")
	if err := os.WriteFile(probe, []byte(`#include <stdio.h>
extern const unsigned char *t_host_env_entry(unsigned int index);
int main(void)
{
    unsigned int i = 0U;
    const unsigned char *e;
    while ((e = t_host_env_entry(i)) != NULL) {
        printf("%s\n", (const char *)e);
        i++;
    }
    printf("end %u\n", i);
    return 0;
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"ALPHA=1", "BETA=two words", "EMPTY="}
	for _, tc := range osOracleCPUs {
		t.Run(tc.cpu, func(t *testing.T) {
			if tc.flags != nil && !hostLinksM32(t, gcc) {
				t.Skip("host gcc cannot link -m32")
			}
			bin := filepath.Join(dir, "env_"+tc.cpu)
			args := append(append([]string{}, tc.flags...), "-std=gnu99", "-O1", "-Wall", "-Werror", probe,
				filepath.Join(f64Repo, "arch", "linux", "t_os_sys."+tc.cpu+".S"), "-o", bin)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			for _, e := range [][]string{env, {}} {
				cmd := exec.CommandContext(ctx, bin)
				cmd.Env = e
				out, err := cmd.Output()
				if err != nil {
					t.Fatalf("run: %v", err)
				}
				want := strings.Join(append(append([]string{}, e...), "end "+strconv.Itoa(len(e))), "\n") + "\n"
				if string(out) != want {
					t.Errorf("environment %q: got\n%s\nwant\n%s", e, out, want)
				}
			}
		})
	}
}

func hostLinksM32(t *testing.T, gcc string) bool {
	t.Helper()
	d := t.TempDir()
	src := filepath.Join(d, "p.c")
	if err := os.WriteFile(src, []byte("int main(void) { return 0; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return exec.Command(gcc, "-m32", src, "-o", filepath.Join(d, "p")).Run() == nil
}
