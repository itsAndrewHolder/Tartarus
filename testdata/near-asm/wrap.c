/* Control (CP 8.21f, Andrew's scope of 2026-12-16): the bignum twins with
 * every carry in the wrapping form, s = a + b; c = (s < a). The Tier 0
 * no-wrap rule forbids it; this file measures what the rule costs. The
 * algorithm is the twin's (twin.c), including its wrap-free 16-bit-half
 * mul_wide, so the row isolates the carry form alone. Test data only. */
#include "na.h"

enum { WRAP_LIMBS = 8 };

t_u32 na_add8_wrap(t_u32 *r, const t_u32 *a, const t_u32 *b)
{
    t_u32 carry = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)WRAP_LIMBS; ++i) {
        t_u32 s = a[i] + b[i];
        t_u32 c1 = (s < a[i]) ? 1U : 0U;
        t_u32 t = s + carry;
        t_u32 c2 = (t < s) ? 1U : 0U;

        r[i] = t;
        carry = c1 | c2;
    }
    return carry;
}

/* hi:lo = x * y from 16-bit halves, as twin_mul_wide. */
static void wrap_mul_wide(t_u32 x, t_u32 y, t_u32 *hi, t_u32 *lo)
{
    t_u32 xl = x & 0xFFFFU;
    t_u32 xh = x >> 16;
    t_u32 yl = y & 0xFFFFU;
    t_u32 yh = y >> 16;
    t_u32 ll = xl * yl;
    t_u32 lh = xl * yh;
    t_u32 hl = xh * yl;
    t_u32 hh = xh * yh;
    t_u32 mid = (ll >> 16) + (lh & 0xFFFFU) + (hl & 0xFFFFU);

    *lo = (ll & 0xFFFFU) | ((mid & 0xFFFFU) << 16);
    *hi = hh + (lh >> 16) + (hl >> 16) + (mid >> 16);
}

t_u32 na_addmul8_wrap(t_u32 *r, const t_u32 *a, t_u32 m)
{
    t_u32 carry = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)WRAP_LIMBS; ++i) {
        t_u32 hi;
        t_u32 lo;
        t_u32 s;
        t_u32 t;

        wrap_mul_wide(a[i], m, &hi, &lo);
        s = lo + r[i];
        hi += (s < lo) ? 1U : 0U;
        t = s + carry;
        hi += (t < s) ? 1U : 0U;
        r[i] = t;
        carry = hi;
    }
    return carry;
}
