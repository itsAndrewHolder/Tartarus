/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_prng.h"

/* Truncate the product modulo 2^64. The high-high term vanishes. */
static t_u64 product(t_u64 a, t_u64 b)
{
    t_u64 low = t_u64_mul_32x32(t_u64_lo(a), t_u64_lo(b));
    t_u64 left = t_u64_mul_32x32(t_u64_hi(a), t_u64_lo(b));
    t_u64 right = t_u64_mul_32x32(t_u64_lo(a), t_u64_hi(b));

    return t_u64_add(low, t_u64_shl(t_u64_add(left, right), 32U));
}

static t_u64 multiplier(void)
{
    t_u64 high = t_u64_from_u32((t_u32)0x5851F42DUL);
    return t_u64_add(t_u64_shl(high, 32U), t_u64_from_u32((t_u32)0x4C957F2DUL));
}

void t_prng_seed(t_prng_t *p, t_u64 seed, t_u64 stream)
{
    if (p == NULL) {
        return;
    }
    p->inc = t_u64_add(t_u64_shl(stream, 1U), t_u64_from_u32(1U));
    p->state = t_u64_add(product(t_u64_add(p->inc, seed), multiplier()), p->inc);
}

t_u32 t_prng_u32(t_prng_t *p)
{
    t_u32 bits;
    t_u32 rotation;

    if (p == NULL) {
        return 0U;
    }
    bits = t_u64_lo(t_u64_shr(p->state, 45U)) ^ t_u64_lo(t_u64_shr(p->state, 27U));
    rotation = t_u64_hi(p->state) >> 27U;
    t_assert(rotation < 32U);
    p->state = t_u64_add(product(p->state, multiplier()), p->inc);
    return t_rotr_u32(bits, rotation);
}

t_u32 t_prng_below(t_prng_t *p, t_u32 bound)
{
    t_u32 threshold;
    t_u32 word;

    if ((p == NULL) || (bound == 0U)) {
        return 0U;
    }
    /* Drop the short residue prefix so every outcome has equal multiplicity.
     * An odd increment gives a full period, which includes acceptable words. */
    threshold = t_wrap_sub_u32(0U, bound) % bound;
    t_assert(threshold < bound);
    word = t_prng_u32(p);
    while (word < threshold) {
        word = t_prng_u32(p);
    }
    return word % bound;
}

void t_prng_fill(t_prng_t *p, t_bytes_mut_t bytes)
{
    t_u32 i;
    t_u32 word = 0U;

    if ((p == NULL) || (bytes.ptr == NULL)) {
        return;
    }
    t_assert((t_u64_lo(p->inc) & 1U) != 0U);
    for (i = 0U; i < bytes.len; ++i) {
        if ((i % 4U) == 0U) {
            word = t_prng_u32(p);
        }
        bytes.ptr[i] = (t_u8)(word & 0xFFU);
        word >>= 8U;
    }
}

void t_prng_advance(t_prng_t *p, t_u64 delta)
{
    t_u64 factor = multiplier();
    t_u64 offset;
    t_u64 remaining = delta;
    t_u32 i;

    if (p == NULL) {
        return;
    }
    t_assert((t_u64_lo(p->inc) & 1U) != 0U);
    offset = p->inc;
    /* Apply each selected power directly, then square the affine map. */
    for (i = 0U; i < 64U; ++i) {
        if (t_u64_eq(remaining, t_u64_from_u32(0U)) != T_FALSE) {
            break;
        }
        if ((t_u64_lo(remaining) & 1U) != 0U) {
            p->state = t_u64_add(product(p->state, factor), offset);
        }
        remaining = t_u64_shr(remaining, 1U);
        offset = t_u64_add(product(offset, factor), offset);
        factor = product(factor, factor);
    }
}
