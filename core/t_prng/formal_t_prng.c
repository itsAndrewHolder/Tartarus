/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_prng.h"

int main(void)
{
    t_prng_t p;
    t_prng_t q;
    t_u32 bound = t_nondet_u32();
    t_u32 n = t_nondet_u32() & 7U;
    t_u32 i;
    t_u32 value;

    t_prng_seed(&p, t_u64_from_u32(42U), t_u64_from_u32(54U));
    if (bound != 0U) {
        value = t_prng_below(&p, bound);
        t_assert(value < bound);
        value = t_prng_below(&p, (t_u32)0x80000001UL);
        t_assert(value == (t_u32)0x3A1D332FUL);
    }
    t_prng_seed(&p, t_u64_from_u32(42U), t_u64_from_u32(54U));
    q = p;
    t_prng_advance(&p, t_u64_from_u32(n));
    for (i = 0U; i < n; ++i) {
        (void)t_prng_u32(&q);
    }
    t_assert(t_u64_eq(p.state, q.state));
    t_assert(t_u64_eq(p.inc, q.inc));
    return 0;
}
