/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "badge.h"

t_u32 badge_sum(const t_u8 *bytes, t_u32 n)
{
    t_u32 sum = 5381U;
    t_u32 i;

    if (bytes != NULL) {
        for (i = 0U; i < n; ++i) {
            sum = (sum * 33U) ^ (t_u32)bytes[i];
        }
    }
    return sum;
}

t_u32 badge_seal(t_bytes_t name)
{
    t_u8 line[BADGE_NAME];
    t_u32 len = (name.len < (t_u32)BADGE_NAME) ? name.len : (t_u32)BADGE_NAME;
    t_u32 i;

    t_assert(((name.ptr != NULL) || (name.len == 0U)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < len; ++i) {
        line[i] = name.ptr[i];
    }
    return badge_sum(line, (t_u32)sizeof(line));
}
