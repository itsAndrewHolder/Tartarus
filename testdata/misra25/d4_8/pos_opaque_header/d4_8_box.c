/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "d4_8_impl.h"

void d4_8_set(d4_8_box_t *box, t_i32 value)
{
    if (box != NULL) {
        box->value = value;
    }
}

t_i32 d4_8_get(const d4_8_box_t *box)
{
    t_i32 out = 0;
    if (box != NULL) {
        out = box->value;
    }
    return out;
}
