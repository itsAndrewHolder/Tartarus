/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_8.h"

int main(void)
{
    d4_8_box_t box;
    t_i32 v = d4_8_roundtrip(&box, 7);
    t_assert(v == 7);
    d4_8_set(&box, 9);
    t_assert(d4_8_get(&box) == 9);
    t_assert(d4_8_box_size() >= 4U);
    return (v == 7) ? 0 : 1;
}
