/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "r19_1.h"

int main(void)
{
    t_u8 bytes[8] = { 0U };
    t_u32 offset = 3U + (nondet_uint() & 1U);

    r19_1_copy(&bytes[offset], &bytes[0]);
    return 0;
}
