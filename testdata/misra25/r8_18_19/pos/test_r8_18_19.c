/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r8_18_19.h"

int main(void)
{
    t_u32 v = r8_18_19_read(5U);
    t_assert(v == (5U + r8_18_19_val));
    return (v == (5U + r8_18_19_val)) ? 0 : 1;
}
