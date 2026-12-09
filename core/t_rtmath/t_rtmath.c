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
