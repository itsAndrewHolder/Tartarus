/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "look.h"

t_u32 look_at(t_u32 i)
{
    static const t_u32 table[16] = {
        1U, 2U, 3U, 5U, 7U, 11U, 13U, 17U,
        19U, 23U, 29U, 31U, 37U, 41U, 43U, 47U
    };

    return table[i];
}
