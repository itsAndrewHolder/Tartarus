package slicetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWireKnownVectors builds the real core/t_rtmath/t_rtmath.c with the host
// C compiler under strict C89 and checks the CP 6.2 wire primitives against
// known vectors, including the 0xA5 guard bytes around every write. The same
// vectors run on the DOS and LEON3 lanes as part of test_t_rtmath.c under
// `tartarus check core/t_rtmath`.
func TestWireKnownVectors(t *testing.T) {
	t.Run("le_be_32", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("gcc not on PATH")
		}
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		driver := filepath.Join(dir, "wire_vectors.c")
		if err := os.WriteFile(driver, []byte(wireVectorDriver), 0o600); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(dir, "wire_vectors")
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
		want := strings.Join([]string{
			"le32_read 04030201", "be32_read 01020304",
			"le16_read 0201", "be16_read 0102",
			"le32_read_high 80fdfeff", "be32_read_high fffefd80",
			"le32_write a5 04 03 02 01 a5", "be32_write a5 01 02 03 04 a5",
			"le16_write a5 04 03 a5 a5 a5", "be16_write a5 03 04 a5 a5 a5",
		}, "\n") + "\n"
		if string(out) != want {
			t.Fatalf("wire vectors:\n got:\n%s\nwant:\n%s", out, want)
		}
	})
}

const wireVectorDriver = `#include <stdio.h>
#include <stdlib.h>
#include "t_rtmath.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

static void fill(t_u8 *buf)
{
    int i;
    for (i = 0; i < 6; ++i) {
        buf[i] = (t_u8)0xA5U;
    }
}

static void dump(const char *name, const t_u8 *buf)
{
    printf("%s %02x %02x %02x %02x %02x %02x\n", name, (unsigned)buf[0], (unsigned)buf[1],
           (unsigned)buf[2], (unsigned)buf[3], (unsigned)buf[4], (unsigned)buf[5]);
}

int main(void)
{
    static const t_u8 src[4] = { 0x01U, 0x02U, 0x03U, 0x04U };
    static const t_u8 high[4] = { 0xFFU, 0xFEU, 0xFDU, 0x80U };
    t_u8 buf[6];

    printf("le32_read %08lx\n", (unsigned long)t_le32_read(src));
    printf("be32_read %08lx\n", (unsigned long)t_be32_read(src));
    printf("le16_read %04x\n", (unsigned)t_le16_read(src));
    printf("be16_read %04x\n", (unsigned)t_be16_read(src));
    printf("le32_read_high %08lx\n", (unsigned long)t_le32_read(high));
    printf("be32_read_high %08lx\n", (unsigned long)t_be32_read(high));
    fill(buf);
    t_le32_write(&buf[1], (t_u32)0x01020304UL);
    dump("le32_write", buf);
    fill(buf);
    t_be32_write(&buf[1], (t_u32)0x01020304UL);
    dump("be32_write", buf);
    fill(buf);
    t_le16_write(&buf[1], (t_u16)0x0304U);
    dump("le16_write", buf);
    fill(buf);
    t_be16_write(&buf[1], (t_u16)0x0304U);
    dump("be16_write", buf);
    return 0;
}
`
