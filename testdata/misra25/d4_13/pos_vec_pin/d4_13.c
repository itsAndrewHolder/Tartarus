/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_vec_status_t d4_13_double(t_vec_t *v, t_u32 i)
{
    t_u32 *slot = NULL;
    t_vec_status_t result = t_vec_pin_write(v, i, &slot);

    if (result == T_VEC_OK) {
        const t_bool fits = (*slot <= 0x7FFFFFFFU) ? T_TRUE : T_FALSE;

        if (fits == T_TRUE) {
            *slot *= 2U;
        }
        result = t_vec_unpin(v, i);
        t_assert((result == T_VEC_OK) ? T_TRUE : T_FALSE);
        if (fits != T_TRUE) {
            result = T_VEC_RANGE;
        }
    }
    return result;
}
