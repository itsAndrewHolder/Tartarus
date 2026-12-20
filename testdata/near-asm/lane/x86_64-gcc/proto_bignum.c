/* (c) Proto-Ambrosia bignum kernels for LP64 lanes (CP 8.21f).
 *
 * The limbs are stated as 32 bits; the target fact "the machine word is
 * 64 bits" lets the lowering carry in a wider word, where no sum or
 * product can wrap: add_with_carry and mul_wide become plain 64-bit
 * arithmetic with an explicit shift for the carry. Bounded loops of 8. */
#include "na.h"

enum { PROTO_LIMBS = 8 };

t_u32 na_add8_proto(t_u32 *r, const t_u32 *a, const t_u32 *b)
{
    t_u64n acc = 0UL;
    t_u32 i;

    for (i = 0U; i < (t_u32)PROTO_LIMBS; ++i) {
        acc += (t_u64n)a[i] + (t_u64n)b[i];
        r[i] = (t_u32)(acc & 0xFFFFFFFFUL);
        acc >>= 32;
    }
    return (t_u32)acc;
}

t_u32 na_addmul8_proto(t_u32 *r, const t_u32 *a, t_u32 m)
{
    t_u64n acc = 0UL;
    t_u32 i;

    for (i = 0U; i < (t_u32)PROTO_LIMBS; ++i) {
        acc += ((t_u64n)a[i] * (t_u64n)m) + (t_u64n)r[i];
        r[i] = (t_u32)(acc & 0xFFFFFFFFUL);
        acc >>= 32;
    }
    return (t_u32)acc;
}
