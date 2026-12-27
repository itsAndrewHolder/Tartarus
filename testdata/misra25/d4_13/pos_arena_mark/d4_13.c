/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

t_arena_status_t d4_13_peak(t_arena_t *a, t_u32 n, t_u32 *used)
{
    t_arena_mark_t mark;
    t_arena_status_t result = t_arena_mark(a, &mark);

    if (result == T_ARENA_OK) {
        t_u8 *block = NULL;
        t_arena_status_t back;

        result = t_arena_alloc_zero(a, n, &block);
        if (result == T_ARENA_OK) {
            t_assert((block[0] == 0U) ? T_TRUE : T_FALSE);
            *used = t_arena_used(a);
        }
        back = t_arena_rewind(a, mark);
        if (result == T_ARENA_OK) {
            result = back;
        }
    }
    return result;
}
