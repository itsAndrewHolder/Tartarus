/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r21_18.h"

int main(void)
{
    t_u8 dst[4] = { 0U };
    t_u8 src[8] = { 1U };
    t_u32 count = 4U + (nondet_uint() & 1U);

    r21_18_copy(dst, src, count);
    return 0;
}
