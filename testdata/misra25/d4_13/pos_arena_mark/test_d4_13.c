/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

int main(void)
{
    static t_u8 buf[64];
    t_arena_t a;
    t_u32 used = 0U;

    t_assert(t_arena_init(&a, buf, 64U) == T_ARENA_OK);
    t_assert(d4_13_peak(&a, 8U, &used) == T_ARENA_OK);
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
