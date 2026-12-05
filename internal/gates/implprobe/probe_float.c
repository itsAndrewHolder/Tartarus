/* CP 2.10 probe: floating-point representation (Dir 1.1). Kept apart from
 * probe.c so a lane without a floating-point library still probes every
 * integer item; that lane links probe_nofloat.c instead. */
#include "probe_ext.h"

struct probe_align_double { char c; double v; };
struct probe_align_ldouble { char c; long double v; };

/* 1 when the object's bytes, in memory order, equal want[] read in
 * big-endian order (big = 1) or reversed (big = 0). */
static int probe_bytes_are(const volatile void *obj, const unsigned char *want, unsigned n, int big)
{
    const volatile unsigned char *p = (const volatile unsigned char *)obj;
    unsigned i;
    int same = 1;
    for (i = 0U; i < n; i++) {
        unsigned char expect = big ? want[i] : want[(n - 1U) - i];
        if (p[i] != expect) {
            same = 0;
        }
    }
    return same;
}

void probe_float(int big)
{
    static const unsigned char f_one[4] = { 0x3FU, 0x80U, 0x00U, 0x00U };
    static const unsigned char f_mtwo[4] = { 0xC0U, 0x00U, 0x00U, 0x00U };
    static const unsigned char d_one[8] = { 0x3FU, 0xF0U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U };
    static const unsigned char d_mtwo[8] = { 0xC0U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U, 0x00U };
    struct probe_align_double ad;
    struct probe_align_ldouble ald;
    volatile float f1 = 1.0F;
    volatile float fm2 = -2.0F;
    volatile double d1 = 1.0;
    volatile double dm2 = -2.0;

    t_emit_u32("float_available", 1UL);
    t_emit_u32("float_size", (t_u32)sizeof(float));
    t_emit_u32("double_size", (t_u32)sizeof(double));
    t_emit_u32("double_align", probe_offset(&ad, &ad.v));
    t_emit_u32("long_double_size", (t_u32)sizeof(long double));
    t_emit_u32("long_double_align", probe_offset(&ald, &ald.v));
    t_emit_u32("float_binary32",
        (sizeof(float) == 4U && probe_bytes_are(&f1, f_one, 4U, big)
            && probe_bytes_are(&fm2, f_mtwo, 4U, big)) ? 1UL : 0UL);
    t_emit_u32("double_binary64",
        (sizeof(double) == 8U && probe_bytes_are(&d1, d_one, 8U, big)
            && probe_bytes_are(&dm2, d_mtwo, 8U, big)) ? 1UL : 0UL);
}
