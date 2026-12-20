/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "r18_2_3.h"

t_i32 r18_2_3_diff(void)
{
    const t_u32 a[4] = {1U, 2U, 3U, 4U};
    const t_u32 b[4] = {5U, 6U, 7U, 8U};
    const t_u32 *pa = &a[1];
    const t_u32 *pb = &b[1];
    ptrdiff_t d;

    t_assert((pa != NULL) && (pb != NULL));
    d = pb - pa;
    return (t_i32)d;
}
