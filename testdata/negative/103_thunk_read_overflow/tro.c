/* @tartarus-file version=0.4.0 schema=2 env=hosted mem=static compliance=portable */
#include "tro.h"

t_u32 t_tro_sum(const t_u8 *p, t_u32 n)
{
    t_u32 sum = 0U;

    t_assert(((p != NULL) || (n == 0U)) ? T_TRUE : T_FALSE);
    if (p != NULL) {
        t_u32 i;

        for (i = 0U; i < n; ++i) {
            sum = t_wrap_add_u32(sum, (t_u32)p[i]);
        }
    }
    return sum;
}
