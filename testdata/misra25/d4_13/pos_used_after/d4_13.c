/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_pool_status_t d4_13_look(t_pool_t *p, t_u32 h, t_u32 *value)
{
    const t_u32 *rec = NULL;
    t_pool_status_t result = t_pool_get_read(p, h, &rec);

    if (result == T_POOL_OK) {
        *value = *rec;
        result = t_pool_release(p, h);
    }
    return result;
}
