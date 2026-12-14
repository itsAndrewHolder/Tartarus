/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_6.h"

int main(void)
{
    t_u32 ok = r18_6_bad_global(3U);
    t_assert(ok == 1U);
    return (ok == 1U) ? 0 : 1;
}
