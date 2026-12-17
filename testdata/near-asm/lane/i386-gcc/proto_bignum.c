/* (c) Proto-Ambrosia bignum kernels for ILP32 lanes (CP 8.21f).
 *
 * No C89 type is wider than the 32-bit limb here, so add_with_carry is
 * lowered to the wrap-free compare form (proto_adc: each carry is the
 * "b > max - a" test GCC reads as the carry flag) and mul_wide to four
 * 16-bit partial products. Bounded loops of 8. */
#include "na.h"

enum { PROTO_LIMBS = 8 };

static const t_u32 proto_max = 0xFFFFFFFFU;

/* (a + b) mod 2^32, wrap-free. */
static t_u32 proto_add(t_u32 a, t_u32 b)
{
    t_u32 sum = a;

    if (b > (proto_max - a)) {
        sum -= (proto_max - b) + 1U;
    } else {
        sum += b;
    }
    return sum;
}

/* add_with_carry: a + b + *carry; *carry (0 or 1) becomes the carry out. */
static t_u32 proto_adc(t_u32 a, t_u32 b, t_u32 *carry)
{
    t_u32 cin = *carry;
    t_u32 s = proto_add(a, b);
    t_u32 c1 = (b > (proto_max - a)) ? 1U : 0U;
    t_u32 c2 = (cin > (proto_max - s)) ? 1U : 0U;

    *carry = c1 | c2;
    return proto_add(s, cin);
}

/* mul_wide: hi:lo = x * y from 16-bit halves; no product or sum wraps. */
static void proto_mul_wide(t_u32 x, t_u32 y, t_u32 *hi, t_u32 *lo)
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

t_u32 na_add8_proto(t_u32 *r, const t_u32 *a, const t_u32 *b)
{
    t_u32 carry = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)PROTO_LIMBS; ++i) {
        r[i] = proto_adc(a[i], b[i], &carry);
    }
    return carry;
}

t_u32 na_addmul8_proto(t_u32 *r, const t_u32 *a, t_u32 m)
{
    t_u32 carry = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)PROTO_LIMBS; ++i) {
        t_u32 hi;
        t_u32 lo;
        t_u32 c = carry;

        proto_mul_wide(a[i], m, &hi, &lo);
        carry = 0U;
        lo = proto_adc(lo, r[i], &carry);
        r[i] = proto_add(lo, c);
        carry = proto_add(hi, carry);
        if (lo > (proto_max - c)) {
            carry = proto_add(carry, 1U);
        }
    }
    return carry;
}
