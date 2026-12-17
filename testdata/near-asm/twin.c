/* (a) Plain Tier 0 C89 twins for copy and the bignum kernels (CP 8.21f).
 * The reference every other implementation is diff-executed against.
 * No unsigned operation wraps (the Tier 0 rule t_sha256's sha_add follows). */
#include "na.h"

enum { NA_LIMBS = 8 };

static const t_u32 na_twin_max = 0xFFFFFFFFU;

void na_copy_twin(t_u8 *dst, const t_u8 *src, t_u32 n)
{
    t_u32 i;

    for (i = 0U; i < n; ++i) {
        dst[i] = src[i];
    }
}

/* a + b + *carry, wrap-free; *carry becomes the carry out. */
static t_u32 twin_adc(t_u32 a, t_u32 b, t_u32 *carry)
{
    t_u32 sum;
    t_u32 out = 0U;

    if (b > (na_twin_max - a)) {
        sum = b - (na_twin_max - a) - 1U;
        out = 1U;
    } else {
        sum = a + b;
    }
    if (*carry != 0U) {
        if (sum == na_twin_max) {
            sum = 0U;
            out = 1U;
        } else {
            sum += 1U;
        }
    }
    *carry = out;
    return sum;
}

t_u32 na_add8_twin(t_u32 *r, const t_u32 *a, const t_u32 *b)
{
    t_u32 carry = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)NA_LIMBS; ++i) {
        r[i] = twin_adc(a[i], b[i], &carry);
    }
    return carry;
}

/* hi:lo = x * y from 16-bit halves; no product or sum wraps. */
static void twin_mul_wide(t_u32 x, t_u32 y, t_u32 *hi, t_u32 *lo)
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

t_u32 na_addmul8_twin(t_u32 *r, const t_u32 *a, t_u32 m)
{
    t_u32 carry = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)NA_LIMBS; ++i) {
        t_u32 hi;
        t_u32 lo;
        t_u32 c = 0U;

        twin_mul_wide(a[i], m, &hi, &lo);
        lo = twin_adc(lo, r[i], &c);
        hi += c;
        c = 0U;
        r[i] = twin_adc(lo, carry, &c);
        carry = hi + c;
    }
    return carry;
}
