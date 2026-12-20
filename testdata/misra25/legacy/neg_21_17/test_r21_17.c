/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r21_17.h"

int main(void)
{
    t_u8 src[4] = {1U, 2U, 3U, 4U};
    t_u8 dst[8] = {0U, 0U, 0U, 0U, 0U, 0U, 0U, 0U};
    r21_17_copy(dst, src, 8U);
    t_assert(dst[0] == 1U);
    return (dst[0] == 1U) ? 0 : 1;
}
