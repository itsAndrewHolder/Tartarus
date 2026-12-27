/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_pool_status_t d4_13_add(t_pool_t *p, const t_u32 *value, t_u32 *h)
{
    t_u32 made = 0U;
    t_pool_status_t result = t_pool_alloc(p, &made);

    if (result == T_POOL_OK) {
        result = t_pool_put(p, made, value);
        if (result == T_POOL_OK) {
            t_assert(t_pool_is_live(p, made));
            *h = made;
        } else {
            (void)t_pool_free(p, made);
        }
    }
    return result;
}
