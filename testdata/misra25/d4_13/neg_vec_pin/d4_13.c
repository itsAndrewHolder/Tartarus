/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_vec_status_t d4_13_double(t_vec_t *v, t_u32 i)
{
    t_u32 *slot = NULL;
    t_vec_status_t result = t_vec_pin_write(v, i, &slot);

    if (result != T_VEC_OK) {
        return result;
    }
    if (*slot > 0x7FFFFFFFU) {
        return T_VEC_RANGE;
    }
    *slot *= 2U;
    t_assert(((*slot & 1U) == 0U) ? T_TRUE : T_FALSE);
    return t_vec_unpin(v, i);
}
