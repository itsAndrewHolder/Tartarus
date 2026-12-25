/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

/* @tartarus-inline */
/* @tartarus-hot */
t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)
{
    t_u32 rem = (t_u32)0xFFFFFFFFUL - a;
    if (b > rem) {
        return (b - rem) - (t_u32)1U;
    }
    return a + b;
}

/* @tartarus-inline */
t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)
{
    if (a >= b) {
        return a - b;
    }
    return ((t_u32)0xFFFFFFFFUL - (b - a)) + (t_u32)1U;
}

/* @tartarus-inline */
t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)
{
    t_u32 a_lo = a & (t_u32)0xFFFFU;
    t_u32 a_hi = (a >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 b_lo = b & (t_u32)0xFFFFU;
    t_u32 b_hi = (b >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 lo = a_lo * b_lo;
    t_u32 mid = t_wrap_add_u32(a_hi * b_lo, a_lo * b_hi);
    t_u32 mid_hi = (mid & (t_u32)0xFFFFU) << (t_u32)16U;
    return t_wrap_add_u32(lo, mid_hi);
}

/* @tartarus-inline */
t_u32 t_rotl_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    t_u32 shift_r;
    if (s == (t_u32)0U) {
        return x;
    }
    shift_r = (t_u32)32U - s;
    return (t_u32)(((x & (((t_u32)1U << shift_r) - (t_u32)1U)) << s) | (x >> shift_r));
}

/* @tartarus-inline */
t_u32 t_rotr_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    if (s == (t_u32)0U) {
        return x;
    }
    return t_rotl_u32(x, (t_u32)32U - s);
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u16 t_le16_read(const t_u8 *p)
{
    return (t_u16)((t_u16)p[0] | (t_u16)((t_u16)p[1] << (t_u16)8U));
}

/* @tartarus-inline */
/* @tartarus-hot */
void t_le16_write(t_u8 *p, t_u16 v)
{
    p[0] = (t_u8)(v & (t_u16)0xFFU);
    p[1] = (t_u8)((v >> (t_u16)8U) & (t_u16)0xFFU);
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u32 t_le32_read(const t_u8 *p)
{
    return (t_u32)p[0] | ((t_u32)p[1] << (t_u32)8U) |
           ((t_u32)p[2] << (t_u32)16U) | ((t_u32)p[3] << (t_u32)24U);
}

/* @tartarus-inline */
/* @tartarus-hot */
void t_le32_write(t_u8 *p, t_u32 v)
{
    p[0] = (t_u8)(v & (t_u32)0xFFUL);
    p[1] = (t_u8)((v >> (t_u32)8U) & (t_u32)0xFFUL);
    p[2] = (t_u8)((v >> (t_u32)16U) & (t_u32)0xFFUL);
    p[3] = (t_u8)((v >> (t_u32)24U) & (t_u32)0xFFUL);
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u16 t_be16_read(const t_u8 *p)
{
    return (t_u16)((t_u16)((t_u16)p[0] << (t_u16)8U) | (t_u16)p[1]);
}

/* @tartarus-inline */
/* @tartarus-hot */
void t_be16_write(t_u8 *p, t_u16 v)
{
    p[0] = (t_u8)((v >> (t_u16)8U) & (t_u16)0xFFU);
    p[1] = (t_u8)(v & (t_u16)0xFFU);
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u32 t_be32_read(const t_u8 *p)
{
    return ((t_u32)p[0] << (t_u32)24U) | ((t_u32)p[1] << (t_u32)16U) |
           ((t_u32)p[2] << (t_u32)8U) | (t_u32)p[3];
}

/* @tartarus-inline */
/* @tartarus-hot */
void t_be32_write(t_u8 *p, t_u32 v)
{
    p[0] = (t_u8)((v >> (t_u32)24U) & (t_u32)0xFFUL);
    p[1] = (t_u8)((v >> (t_u32)16U) & (t_u32)0xFFUL);
    p[2] = (t_u8)((v >> (t_u32)8U) & (t_u32)0xFFUL);
    p[3] = (t_u8)(v & (t_u32)0xFFUL);
}

/*
 * Bit primitives (CP 6.3). The field helpers accept width in 1..32 and
 * lsb + width <= 32; anything else is a t_assert failure and returns x
 * unchanged. Every shift count stays in 0..31. The four
 * functions holding a t_assert are hot but not @tartarus-inline: the C99/C++
 * export copies inline bodies raw into the consumer header, where the
 * slice-private assertion runtime is not visible.
 */
/* room is what a field of width bits leaves of a word: 0..31, and more than 31
 * for a width that is 0 or, by wrapping, over 32. */
/* @tartarus-hot */
t_u32 t_bits_get_u32(t_u32 x, t_u32 lsb, t_u32 width)
{
    t_u32 r = x;
    t_u32 room;
    t_assert(((width <= (t_u32)32U) && (width != (t_u32)0U) && (lsb <= ((t_u32)32U - width)))
             ? T_TRUE : T_FALSE);
    room = (t_u32)32U - width;
    if ((room < (t_u32)32U) && (lsb <= room)) {
        r = (x << (room - lsb)) >> room;
    }
    return r;
}

/* @tartarus-hot */
t_u32 t_bits_set_u32(t_u32 x, t_u32 lsb, t_u32 width, t_u32 v)
{
    t_u32 r = x;
    t_u32 room;
    t_assert(((width <= (t_u32)32U) && (width != (t_u32)0U) && (lsb <= ((t_u32)32U - width)))
             ? T_TRUE : T_FALSE);
    room = (t_u32)32U - width;
    if ((room < (t_u32)32U) && (lsb <= room)) {
        t_u32 field = ((t_u32)0xFFFFFFFFUL >> room) << lsb;
        r = (x & ~field) | ((v << lsb) & field);
    }
    return r;
}

/* @tartarus-hot */
t_u32 t_clz_u32(t_u32 x)
{
    t_u32 n = (t_u32)32U;
    t_u32 y = x;
    t_u32 s = (t_u32)16U;
    while (s != (t_u32)0U) {
        t_u32 t = y >> s;
        if (t != (t_u32)0U) {
            n -= s;
            y = t;
        }
        s >>= (t_u32)1U;
    }
    /* The search leaves y at the top set bit (1), or 0 when x is 0. */
    t_assert(y <= (t_u32)1U);
    return n - y;
}

/* @tartarus-hot */
t_u32 t_ctz_u32(t_u32 x)
{
    t_u32 n = (t_u32)0U;
    t_u32 y = x;
    t_u32 s = (t_u32)16U;
    t_u32 m = (t_u32)0xFFFFU;
    if (y == (t_u32)0U) {
        return (t_u32)32U;
    }
    while (s != (t_u32)0U) {
        if ((y & m) == (t_u32)0U) {
            n += s;
            y >>= s;
        }
        s >>= (t_u32)1U;
        m >>= s;
    }
    /* x is non-zero here, so the search stops on its lowest set bit. */
    t_assert((y & (t_u32)1U) != (t_u32)0U);
    return n;
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u32 t_popcnt_u32(t_u32 x)
{
    t_u32 y = x - ((x >> (t_u32)1U) & (t_u32)0x55555555UL);
    y = (y & (t_u32)0x33333333UL) + ((y >> (t_u32)2U) & (t_u32)0x33333333UL);
    y = (y + (y >> (t_u32)4U)) & (t_u32)0x0F0F0F0FUL;
    y = y + (y >> (t_u32)8U);
    y = y + (y >> (t_u32)16U);
    return y & (t_u32)0x3FU;
}

/*
 * Non-aliasing promise (CP 6.7). t_ranges_disjoint compares offsets within
 * one caller-known object, never pointers into unrelated objects (Rule 18.3
 * family), and subtracts only the smaller offset from the larger, so no
 * step wraps. An empty range is disjoint from every range.
 */
/* @tartarus-inline */
/* @tartarus-hot */
t_bool t_ranges_disjoint(t_u32 a_off, t_u32 a_len, t_u32 b_off, t_u32 b_len)
{
    t_u32 gap = (a_off <= b_off) ? (b_off - a_off) : (a_off - b_off);
    t_u32 first_len = (a_off <= b_off) ? a_len : b_len;
    t_bool disjoint = T_FALSE;
    if ((a_len == (t_u32)0U) || (b_len == (t_u32)0U) || (first_len <= gap)) {
        disjoint = T_TRUE;
    }
    return disjoint;
}

/*
 * The CP 6.7 demonstration: both pointers carry the restrict annotation,
 * which only export --std c99 --restrict turns into the C99 qualifier (Tier 0
 * source never spells it, Rule 8.14), and the entry assert checks the
 * promise on the offsets. Hot but not @tartarus-inline: it holds a t_assert.
 */
/* @tartarus-hot */
void t_rtmath_vec_add_u32(t_u32 * /* @tartarus-restrict */ dst,
                          const t_u32 * /* @tartarus-restrict */ src,
                          t_u32 dst_off, t_u32 src_off, t_u32 n)
{
    t_u32 i;
    t_assert(t_ranges_disjoint(dst_off, n, src_off, n));
    for (i = (t_u32)0U; i < n; ++i) {
        dst[i] = t_wrap_add_u32(dst[i], src[i]);
    }
}
