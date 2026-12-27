/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_list_status_t d4_13_has(t_list_t *l, t_u32 h, t_u32 want, t_bool *found)
{
    const t_u32 *val = NULL;
    t_list_status_t result = t_list_get_read(l, h, &val);

    if (result == T_LIST_OK) {
        if (*val == want) {
            *found = T_TRUE;
        }
        result = t_list_release(l, h);
        t_assert((result == T_LIST_OK) ? T_TRUE : T_FALSE);
    }
    return result;
}
