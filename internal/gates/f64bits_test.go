package gates

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/export"
)

// f64BitsMain emits known doubles through t_emit_f64_bits (CP 6.10). The
// harness is host test code, not Tier 0: it builds the NaN inputs from bit
// patterns with memcpy. The runtime under test never sees a union or a
// pointer cast.
const f64BitsMain = `#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "tartarus.h"

static double from_bits(unsigned long hi, unsigned long lo)
{
    unsigned long long u = ((unsigned long long)hi << 32) | (unsigned long long)lo;
    double d;
    memcpy(&d, &u, sizeof d);
    return d;
}

int main(int argc, char **argv)
{
    /* A run-time zero (never folded): inf and NaN below come from dividing by it. */
    double zero = strtod((argc > 1) ? argv[1] : "0", NULL);
    double one = 1.0;
    double h52 = 1.0;
    double sub = 1.0;
    int i;
    for (i = 0; i < 52; ++i) {
        h52 *= 0.5;
    }
    for (i = 0; i < 1074; ++i) {
        sub *= 0.5;
    }
    t_emit_f64_bits("one", one);
    t_emit_f64_bits("tenth", 0.1);
    t_emit_f64_bits("neg_zero", -zero);
    t_emit_f64_bits("pos_zero", zero);
    t_emit_f64_bits("inf", one / zero);
    t_emit_f64_bits("neg_inf", -one / zero);
    t_emit_f64_bits("min_sub", sub);
    t_emit_f64_bits("max", from_bits(0x7FEFFFFFUL, 0xFFFFFFFFUL));
    t_emit_f64_bits("eps", h52);
    t_emit_f64_bits("qnan", zero / zero);
    t_emit_f64_bits("nan_payload", from_bits(0x7FF80000UL, 0x0000DEADUL));
    t_emit_f64_bits("snan", from_bits(0x7FF00000UL, 0x00000001UL));
    t_emit_f64_bits("neg_nan", from_bits(0xFFF80000UL, 0x00000000UL));
    t_emit_f64_bits("nan_top_frac", from_bits(0x7FF80000UL, 0x00000000UL));
    t_emit_f64_bits("nan_low_frac", from_bits(0x7FF00000UL, 0x00000100UL));
    t_emit_f64_bits((const char *)0, -2.5);
    fflush(stdout);
    return 0;
}
`

// f64BitsWant is the trace f64BitsMain must print: exact IEEE 754 binary64
// patterns, most significant hex digit first, and "nan" for every NaN.
const f64BitsWant = "T_DIFF:one=3ff0000000000000\n" +
	"T_DIFF:tenth=3fb999999999999a\n" +
	"T_DIFF:neg_zero=8000000000000000\n" +
	"T_DIFF:pos_zero=0000000000000000\n" +
	"T_DIFF:inf=7ff0000000000000\n" +
	"T_DIFF:neg_inf=fff0000000000000\n" +
	"T_DIFF:min_sub=0000000000000001\n" +
	"T_DIFF:max=7fefffffffffffff\n" +
	"T_DIFF:eps=3cb0000000000000\n" +
	"T_DIFF:qnan=nan\n" +
	"T_DIFF:nan_payload=nan\n" +
	"T_DIFF:snan=nan\n" +
	"T_DIFF:neg_nan=nan\n" +
	"T_DIFF:nan_top_frac=nan\n" +
	"T_DIFF:nan_low_frac=nan\n" +
	"T_DIFF:anon=c004000000000000\n"

// f64BitsWrite is the host stand-in for the lane's isolated t_rt_write.
const f64BitsWrite = `#include <stdio.h>
#include <stdlib.h>
#include "tartarus_rt_asm.h"

long t_rt_write(int fd, const char *buf, unsigned long n)
{
    (void)fd;
    return (long)fwrite(buf, 1U, (size_t)n, stdout);
}

void t_rt_trap(void)
{
    abort();
}
`

// TestEmitF64Bits (CP 6.10): t_emit_f64_bits prints exact bit patterns and
// "nan" for every NaN, through the one definition every lane links
// (include/tartarus_rt_f64.c, host gcc -O0 and -O2 with the lanes'
// -ffp-contract=off) and through the exported runtime's printf copy. The
// cross-lane run (native, DOS, LEON3, SPARC user) is
// TestF64BitsDiffExecE2E on the testdata/f64_bits_ok fixture.
func TestEmitF64Bits(t *testing.T) {
	t.Run("known_patterns_and_nan", func(t *testing.T) {
		cc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("gcc not found")
		}
		root, _ := filepath.Abs(filepath.Join("..", ".."))
		inc := filepath.Join(root, "include")
		dir := t.TempDir()
		mainC := filepath.Join(dir, "main.c")
		writeC := filepath.Join(dir, "write.c")
		if err := os.WriteFile(mainC, []byte(f64BitsMain), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(writeC, []byte(f64BitsWrite), 0o644); err != nil {
			t.Fatal(err)
		}
		run := func(name string, args ...string) {
			t.Helper()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			bin := filepath.Join(dir, name)
			args = append(args, "-o", bin)
			if out, err := exec.CommandContext(ctx, cc, args...).CombinedOutput(); err != nil {
				t.Fatalf("%s build: %v\n%s", name, err, out)
			}
			got, err := exec.CommandContext(ctx, bin).Output()
			if err != nil {
				t.Fatalf("%s run: %v", name, err)
			}
			if string(got) != f64BitsWant {
				t.Errorf("%s: got\n%s\nwant\n%s", name, got, f64BitsWant)
			}
		}
		for _, opt := range []string{"-O0", "-O2"} {
			// The runtime is strict C89 as on the lanes; the harness is C99
			// (unsigned long long), so the two are compiled apart.
			var objs []string
			for i, src := range []string{"tartarus_rt_f64.c", "tartarus_rt_assert.c", "tartarus_runtime.c"} {
				c := struct{ src, obj string }{filepath.Join(inc, src), filepath.Join(dir, fmt.Sprintf("rt%d%s.o", i, opt))}
				objs = append(objs, c.obj)
				if out, err := exec.Command(cc, "-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
					opt, fpContractOff, "-I"+inc, "-c", c.src, "-o", c.obj).CombinedOutput(); err != nil {
					t.Fatalf("runtime %s: %v\n%s", opt, err, out)
				}
			}
			run("rt"+opt, append([]string{"-std=c99", opt, fpContractOff, "-I" + inc, mainC, writeC}, objs...)...)
		}

		// The modular export's runtime copy (printf) must print the same.
		exp := filepath.Join(dir, "export")
		if err := os.MkdirAll(exp, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{
			"tartarus.h":    export.TartarusH,
			"tartarus_rt.c": export.TartarusRuntimeCBase + export.ExportSiteRuntime,
		} {
			if err := os.WriteFile(filepath.Join(exp, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run("export-rt", "-std=c99", "-O2", fpContractOff, "-I"+exp, "-I"+inc, mainC, filepath.Join(exp, "tartarus_rt.c"))
	})
}

// TestFpContractPerLane (CP 6.10): every GCC and Clang lane forbids fused
// multiply-add contraction with -ffp-contract=off, and the Open Watcom lanes,
// which have no such flag, carry the Dir 1.1 no-contraction record that the
// asm check's fused-op scan backs.
func TestFpContractPerLane(t *testing.T) {
	t.Run("gcc_clang_flag", func(t *testing.T) {
		has := func(args []string) bool {
			for _, a := range args {
				if a == fpContractOff {
					return true
				}
			}
			return false
		}
		if fpContractOff != "-ffp-contract=off" {
			t.Fatalf("fpContractOff = %q", fpContractOff)
		}
		for _, p := range layer4Profiles() {
			if !has(p.CompileArgs) {
				t.Errorf("L4 profile %s (%s): no %s in %v", p.Gate, p.Compiler, fpContractOff, p.CompileArgs)
			}
		}
		for name, args := range map[string][]string{
			"L3-sparc-leon3": leon3CFlags(),
			"L3-sparc-user":  sparcUserCFlags(),
			sparc64UserGate:  sparc64UserCFlags(),
		} {
			if !has(args) {
				t.Errorf("%s: no %s in %v", name, fpContractOff, args)
			}
		}
		if export.ExportFpContractFlag != fpContractOff {
			t.Errorf("export build flag %q, want %q", export.ExportFpContractFlag, fpContractOff)
		}
		// Command lines built inline: each must name the flag (the
		// clang-cl lane through /clang:).
		root, _ := filepath.Abs(filepath.Join("..", ".."))
		for file, wants := range map[string][]string{
			"internal/gates/layer4.go": {
				`tsanArgs := append(cStdArgs(m), fpContractOff,`,
				`mgwArgs := append(cStdArgs(m), fpContractOff,`,
				`"/clang:" + fpContractOff`,
				`args = append(args, fpContractOff,`, // winMSVCSyntaxArgs (CP 8.11c)
				`compArgs := append(cStdArgs(m), fpContractOff, "-O0"`,
			},
			"internal/gates/build.go":  {`flags = append(flags, fpContractOff, "-Wall"`},
			"internal/gates/bench.go":  {`common := append(cStdArgs(m), fpContractOff,`},
			"internal/gates/asmhot.go": {`args = append(args, fpContractOff, "-O2"`, `args = append(append(args, "-m32"), i386FloatArgs...)`},
			// CP 6.10a: the i386-gcc lane says float_eval=binary64, so every
			// compile for it evaluates doubles in SSE2.
			"internal/gates/staticchecks.go": {`args = append(append(args, "-m32"), i386FloatArgs...)`},
			"internal/gates/layer0.go":       {`compArgs := append(cStdArgs(m), fpContractOff, "-Wall"`},
			"internal/gates/doctor.go":       {`"-O2", fpContractOff, "-ffreestanding"`, `cStdArgs(nil)[0], "-O2", fpContractOff, "-I"+laneIncludeDir(t.lane)`},
			"internal/export/export.go":      {`"-O2", ExportFpContractFlag, "-I" + outDir}`},
		} {
			b, err := os.ReadFile(filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range wants {
				if !strings.Contains(string(b), w) {
					t.Errorf("%s: no %q", file, w)
				}
			}
		}
	})
	t.Run("watcom_profile_record", func(t *testing.T) {
		probed := 0
		for _, spec := range implLanes() {
			watcom := strings.Contains(spec.Toolchain, "Open Watcom")
			switch {
			case watcom && spec.FpContract != fpContractRecordWatcom:
				t.Errorf("%s: Watcom lane record %q, want the no-contraction record", spec.Lane, spec.FpContract)
			case watcom:
				probed++
			case !strings.Contains(spec.FpContract, fpContractOff):
				t.Errorf("%s: GCC/Clang lane record %q does not name %s", spec.Lane, spec.FpContract, fpContractOff)
			}
		}
		if probed != 2 {
			t.Errorf("want the dos16 and dos32 Watcom lanes, found %d", probed)
		}
		if !strings.Contains(fpContractRecordWatcom, "no FMA contraction (x87, no fused operations)") {
			t.Errorf("Watcom record %q", fpContractRecordWatcom)
		}
		// The rendered Dir 1.1 doc carries the record.
		doc := RenderImplDoc(ImplLane{Lane: "l2-dos16", Values: &ImplValues{}, FpContract: fpContractRecordWatcom})
		if !strings.Contains(doc, "- Float contraction (CP 6.10): no FMA contraction (x87, no fused operations)") {
			t.Errorf("rendered doc lacks the record:\n%s", doc)
		}
		// The DOS lanes link include/tartarus_rt_f64.c only for a caller
		// (a double in any Watcom object pulls in the x87 emulator).
		dir := t.TempDir()
		for name, body := range map[string]string{
			"call.c":   "void f(void) { t_emit_f64_bits (\"x\", 1.0); }\n",
			"prefix.c": "void g(void) { t_emit_f64_bits_x(1); }\n",
			"none.c":   "void h(void) { t_emit_u32(\"x\", 1U); }\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		at := func(n ...string) []string {
			out := make([]string, len(n))
			for i, x := range n {
				out[i] = filepath.Join(dir, x)
			}
			return out
		}
		if !f64RuntimeNeeded(at("none.c", "call.c")) || f64RuntimeNeeded(at("none.c", "prefix.c")) ||
			!f64RuntimeNeeded(at("missing.c")) {
			t.Error("f64RuntimeNeeded: want a call (or an unreadable file) to link the float runtime, a longer name not")
		}
		// The asm check's fused-op scan: x87 code (wdis listing) passes, a
		// fused instruction on either listing format is reported.
		x87 := "Routine Size: 20 bytes\n" +
			"0000                          f64_mul_add_:\n" +
			"0000    DD 47 08                  fld       qword ptr 0x8[bx]\n" +
			"0003    DC 4F 10                  fmul      qword ptr 0x10[bx]\n" +
			"0006    DC 47 18                  fadd      qword ptr 0x18[bx]\n"
		if got := parseAsmFusedOps(x87, true); len(got) != 0 {
			t.Errorf("x87 listing reported fused ops %v", got)
		}
		// objdump -dr --no-show-raw-insn, as disassembleAsm runs it.
		fused := "0000000000000000 <f64_mul_add>:\n" +
			"   0:\tvfmadd213sd %xmm2,%xmm1,%xmm0\n" +
			"   5:\tret\n"
		got := parseAsmFusedOps(fused, false)
		if len(got) != 1 || got[0].Symbol != "f64_mul_add" || got[0].Op != "vfmadd213sd" {
			t.Errorf("fused listing: got %v, want one vfmadd213sd in f64_mul_add", got)
		}
		for _, op := range []string{"fmaddd", "fnmsubs", "vfnmadd231pd", "vfmsubadd132ps", "vfma.f64", "fmla", "fmls"} {
			if !asmFusedOp(op) {
				t.Errorf("%s not recognised as fused", op)
			}
		}
		for _, op := range []string{"fmul", "fadd", "fmax", "fmov", "mulsd", "addsd", "faddd"} {
			if asmFusedOp(op) {
				t.Errorf("%s wrongly recognised as fused", op)
			}
		}
	})
}
