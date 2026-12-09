package gates

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestF32DoubleRounding (CP 6.10b): on x87 lanes a float operation rounds
// to 53 bits in the register and to 24 on the store. With 53 >= 2*24 + 2
// that double rounding should never change + - * / results; the test runs
// 9,000,484 vectors (subnormal floats included) on the host x87 at control
// word 0x127F and with SSE, and requires identical results. A difference
// would extend T-L1-F64-OP to float and call for t_f32_* references.
func TestF32DoubleRounding(t *testing.T) {
	t.Run("bound_holds", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		dir := t.TempDir()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		run := func(name string, flags ...string) []byte {
			bin := filepath.Join(dir, name)
			args := append(append([]string{"-m32"}, flags...), "-O2", fpContractOff,
				filepath.Join("testdata", "f32dr_harness.c"), "-o", bin)
			if out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput(); err != nil {
				if strings.Contains(string(out), "cannot find") || strings.Contains(string(out), "bits/") {
					t.Skipf("host gcc cannot link -m32: %s", out)
				}
				t.Fatalf("build %s: %v\n%s", name, err, out)
			}
			res := filepath.Join(dir, name+".bin")
			if out, err := exec.CommandContext(ctx, bin, res).CombinedOutput(); err != nil {
				t.Fatalf("run %s: %v\n%s", name, err, out)
			} else {
				t.Logf("%s: %s", name, strings.TrimSpace(string(out)))
			}
			b, err := os.ReadFile(res)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		sse := run("sse", "-msse2", "-mfpmath=sse")
		x87 := run("x87", "-mfpmath=387", "-DX87")
		// Control: each build really used its unit (objdump of check()).
		for _, c := range []struct{ bin, want, not string }{{"sse", "divss", "fdiv"}, {"x87", "fdiv", "divss"}} {
			out, err := exec.Command("objdump", "-d", "--no-show-raw-insn", filepath.Join(dir, c.bin)).Output()
			if err != nil {
				t.Skipf("objdump: %v", err)
			}
			body := strings.Join(objdumpFunc(string(out), "check"), "\n")
			if !strings.Contains(body, c.want) || strings.Contains(body, c.not) {
				t.Fatalf("%s build: check() lacks %s or uses %s:\n%s", c.bin, c.want, c.not, body)
			}
		}
		if len(sse) != len(x87) || len(sse) < 4*4*9000000 {
			t.Fatalf("result sizes %d and %d; want equal and >= %d", len(sse), len(x87), 4*4*9000000)
		}
		if bytes.Equal(sse, x87) {
			return
		}
		ops := []string{"+", "-", "*", "/"}
		diffs := 0
		for i := 0; i+4 <= len(sse); i += 4 {
			s, x := binary.LittleEndian.Uint32(sse[i:]), binary.LittleEndian.Uint32(x87[i:])
			if s != x {
				if diffs < 10 {
					t.Errorf("vector %d op %s: sse %08x x87 %08x", i/16, ops[(i/4)%4], s, x)
				}
				diffs++
			}
		}
		t.Fatalf("%d float results differ between x87 (0x127F) and SSE", diffs)
	})
}
