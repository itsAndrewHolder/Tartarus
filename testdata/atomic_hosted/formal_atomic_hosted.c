/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomic_hosted.h"

int main(void)
{
    t_u32 seed = t_nondet_u32();
    t_u32 delta = t_nondet_u32();
    t_u32 got = atomic_hosted_roundtrip(seed, delta);
    t_u32 expected = t_wrap_sub_u32(
        ((t_wrap_add_u32(seed, delta) ^ (t_u32)0x5A5AU) | 3U) & (t_u32)0xFFFFFFFEUL,
        1U);

    t_assert((got == expected) ? T_TRUE : T_FALSE);
    return 0;
}
