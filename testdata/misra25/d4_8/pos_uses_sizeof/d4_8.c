/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_8.h"

t_i32 d4_8_roundtrip(d4_8_box_t *box, t_i32 value)
{
    t_assert(box != NULL);
    d4_8_set(box, value);
    return d4_8_get(box);
}

t_u32 d4_8_box_size(void)
{
    return (t_u32)sizeof(d4_8_box_t);
}
