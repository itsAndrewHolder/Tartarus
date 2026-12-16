package slicetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestBitPrimitiveVectors builds the real core/t_rtmath/t_rtmath.c with the
// host C compiler under strict C89 and checks the CP 6.3 bit primitives
// (t_bits_get_u32, t_bits_set_u32, t_clz_u32, t_ctz_u32, t_popcnt_u32) on
// the edge words 0, 1, 0x80000000 and 0xFFFFFFFF, including clz/ctz of 0
// (32), whole-word and single-bit fields, and v masked to the field width.
// The same edges run on the DOS and LEON3 lanes as part of test_t_rtmath.c
// under `tartarus check core/t_rtmath`; CBMC proves all inputs.
func TestBitPrimitiveVectors(t *testing.T) {
	t.Run("edges", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("gcc not on PATH")
		}
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		driver := filepath.Join(dir, "bits_vectors.c")
		if err := os.WriteFile(driver, []byte(bitsVectorDriver), 0o600); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(dir, "bits_vectors")
		args := []string{"-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Wconversion", "-Wmissing-prototypes", "-Werror",
			"-I" + filepath.Join(root, "include", "lanes", "x86_64-gcc"),
			"-I" + filepath.Join(root, "include"),
			"-I" + filepath.Join(root, "core", "t_rtmath"),
			filepath.Join(root, "core", "t_rtmath", "t_rtmath.c"), driver, "-o", bin}
		if out, err := exec.Command(gcc, args...).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, out)
		}
		out, err := exec.Command(bin).CombinedOutput()
		if err != nil {
			t.Fatalf("run: %v\n%s", err, out)
		}
		if string(out) != bitsVectorWant {
			t.Fatalf("bit vectors:\n got:\n%s\nwant:\n%s", out, bitsVectorWant)
		}
	})
}

const bitsVectorWant = "" +
	"clz_0 32\n" +
	"clz_1 31\n" +
	"clz_high 0\n" +
	"clz_all 0\n" +
	"ctz_0 32\n" +
	"ctz_1 0\n" +
	"ctz_high 31\n" +
	"ctz_all 0\n" +
	"popcnt_0 0\n" +
	"popcnt_1 1\n" +
	"popcnt_high 1\n" +
	"popcnt_all 32\n" +
	"get_all ffffffff\n" +
	"get_none 00000000\n" +
	"get_high_bit 00000001\n" +
	"get_low31_of_high 00000000\n" +
	"get_nibble_mid 000000f0\n" +
	"set_all ffffffff\n" +
	"set_clear_all 00000000\n" +
	"set_byte 0000ff00\n" +
	"set_clear_byte ffff00ff\n" +
	"set_high_bit 80000000\n" +
	"set_clear_high_bit 00000000\n" +
	"set_nibbles fffff0ff\n" +
	"set_v_masked 0000000f\n" +
	"get_set_roundtrip 00000000\n" +
	"set_high_v_mid fff5a5a5\n" +
	"get_straddle 00000003\n"

const bitsVectorDriver = `#include <stdio.h>
#include <stdlib.h>
#include "t_rtmath.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

int main(void)
{
    printf("clz_0 %lu\n", (unsigned long)t_clz_u32((t_u32)0x00000000UL));
    printf("clz_1 %lu\n", (unsigned long)t_clz_u32((t_u32)0x00000001UL));
    printf("clz_high %lu\n", (unsigned long)t_clz_u32((t_u32)0x80000000UL));
    printf("clz_all %lu\n", (unsigned long)t_clz_u32((t_u32)0xFFFFFFFFUL));
    printf("ctz_0 %lu\n", (unsigned long)t_ctz_u32((t_u32)0x00000000UL));
    printf("ctz_1 %lu\n", (unsigned long)t_ctz_u32((t_u32)0x00000001UL));
    printf("ctz_high %lu\n", (unsigned long)t_ctz_u32((t_u32)0x80000000UL));
    printf("ctz_all %lu\n", (unsigned long)t_ctz_u32((t_u32)0xFFFFFFFFUL));
    printf("popcnt_0 %lu\n", (unsigned long)t_popcnt_u32((t_u32)0x00000000UL));
    printf("popcnt_1 %lu\n", (unsigned long)t_popcnt_u32((t_u32)0x00000001UL));
    printf("popcnt_high %lu\n", (unsigned long)t_popcnt_u32((t_u32)0x80000000UL));
    printf("popcnt_all %lu\n", (unsigned long)t_popcnt_u32((t_u32)0xFFFFFFFFUL));

    printf("get_all %08lx\n", (unsigned long)t_bits_get_u32((t_u32)0xFFFFFFFFUL, (t_u32)0U, (t_u32)32U));
    printf("get_none %08lx\n", (unsigned long)t_bits_get_u32((t_u32)0x00000000UL, (t_u32)0U, (t_u32)32U));
    printf("get_high_bit %08lx\n", (unsigned long)t_bits_get_u32((t_u32)0x80000000UL, (t_u32)31U, (t_u32)1U));
    printf("get_low31_of_high %08lx\n", (unsigned long)t_bits_get_u32((t_u32)0x80000000UL, (t_u32)0U, (t_u32)31U));
    printf("get_nibble_mid %08lx\n", (unsigned long)t_bits_get_u32((t_u32)0x0F0F0F0FUL, (t_u32)4U, (t_u32)8U));

    printf("set_all %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0x00000000UL, (t_u32)0U, (t_u32)32U, (t_u32)0xFFFFFFFFUL));
    printf("set_clear_all %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0xFFFFFFFFUL, (t_u32)0U, (t_u32)32U, (t_u32)0U));
    printf("set_byte %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0x00000000UL, (t_u32)8U, (t_u32)8U, (t_u32)0xFFUL));
    printf("set_clear_byte %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0xFFFFFFFFUL, (t_u32)8U, (t_u32)8U, (t_u32)0U));
    printf("set_high_bit %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0x00000000UL, (t_u32)31U, (t_u32)1U, (t_u32)1U));
    printf("set_clear_high_bit %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0x80000000UL, (t_u32)31U, (t_u32)1U, (t_u32)0U));
    printf("set_nibbles %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0xFFFFFFFFUL, (t_u32)4U, (t_u32)8U, (t_u32)0x0FUL));
    /* t_bits_set_u32 keeps only the low width bits of v. */
    printf("set_v_masked %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0x00000000UL, (t_u32)0U, (t_u32)4U, (t_u32)0xFFFFFFFFUL));
    printf("get_set_roundtrip %08lx\n", (unsigned long)t_bits_get_u32(
        t_bits_set_u32((t_u32)0xFFFFFFFFUL, (t_u32)4U, (t_u32)8U, (t_u32)0U), (t_u32)4U, (t_u32)8U));
    printf("set_high_v_mid %08lx\n", (unsigned long)t_bits_set_u32((t_u32)0xA5A5A5A5UL, (t_u32)20U, (t_u32)12U, (t_u32)0xFFFFFFFFUL));
    printf("get_straddle %08lx\n", (unsigned long)t_bits_get_u32((t_u32)0x0F0F0F0FUL, (t_u32)26U, (t_u32)6U));
    return 0;
}
`
