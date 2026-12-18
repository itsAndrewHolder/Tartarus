/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <string.h>
#include "r21_15.h"

void r21_15_copy(r21_15_rec_t *to, const r21_15_rec_t *from)
{
    (void)memcpy(to, from, sizeof(*to));
}

void r21_15_shift(t_u32 *values)
{
    t_u32 kept[3];

    (void)memcpy(kept, values, sizeof(kept));
    (void)memmove(&values[1], kept, sizeof(kept));
    t_assert(values[0] == values[1]);
}

t_bool r21_15_same(const t_u8 *a, const t_u8 *b, t_u32 n)
{
    t_assert(n < 1000U);
    return (memcmp(a, b, n) == 0) ? T_TRUE : T_FALSE;
}
