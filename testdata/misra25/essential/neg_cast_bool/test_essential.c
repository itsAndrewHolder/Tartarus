/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "essential.h"

int main(void)
{
    t_u32 n = essential_count(3U, 3U);

    t_assert(n == 1U);
    return (n == 1U) ? 0 : 1;
}
