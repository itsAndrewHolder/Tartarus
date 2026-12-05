/* CP 2.10 implementation-defined profile probe (Dir 1.1).
 *
 * Built and run by every lane that executes code, through that lane's own
 * build and run path. Prints each measured property as a T_DIFF:key=value
 * line through the lane runtime (stdout, COM1 or the LEON3 UART). Nothing
 * here is assumed: every value is measured on the target. Strict C89, no
 * feature macros, no library calls beyond the Tartarus runtime. */
#include <limits.h>
#include "probe_ext.h"

struct probe_align_long { char c; long v; };
struct probe_align_ptr { char c; void *v; };

int main(void)
{
    struct probe_align_long al;
    struct probe_align_ptr ap;
    volatile int neg7 = -7;
    volatile int neg8 = -8;
    volatile int two = 2;
    volatile t_u32 order = 0x01020304UL;
    const volatile unsigned char *ob = (const volatile unsigned char *)&order;

    t_emit_u32("char_bits", (t_u32)CHAR_BIT);
    t_emit_i32("char_min", (t_i32)CHAR_MIN);
    t_emit_u32("short_size", (t_u32)sizeof(short));
    t_emit_u32("int_size", (t_u32)sizeof(int));
    t_emit_u32("long_size", (t_u32)sizeof(long));
    t_emit_u32("pointer_size", (t_u32)sizeof(void *));
    t_emit_u32("size_t_size", (t_u32)sizeof(sizeof(int)));

    t_emit_i32("shift_neg8_right1", (t_i32)(neg8 >> 1));
    t_emit_i32("div_neg7_by2", (t_i32)(neg7 / two));
    t_emit_i32("mod_neg7_by2", (t_i32)(neg7 % two));

    t_emit_u32("long_align", probe_offset(&al, &al.v));
    t_emit_u32("pointer_align", probe_offset(&ap, &ap.v));

    /* 1 = most significant byte first (big-endian), 4 = little-endian. */
    t_emit_u32("first_byte_of_0x01020304", (t_u32)ob[0]);

    /* probe_float.c, or probe_nofloat.c on a lane that links no
     * floating-point library (doctor records the link error as evidence). */
    probe_float((ob[0] == 1U) ? 1 : 0);

    /* Names in probe_ext.c are 31 characters and differ only at the 31st. */
    t_emit_u32("ext_name_31_distinct",
        (t_probe_extern_name_signif_ab_a == 11L && t_probe_extern_name_signif_ab_b == 22L) ? 1UL : 0UL);
    t_emit_u32("ext_name_31_case_distinct",
        (t_probe_extern_name_signif_ab_b == 22L && t_probe_extern_name_signif_ab_B == 33L) ? 1UL : 0UL);
    return 0;
}
