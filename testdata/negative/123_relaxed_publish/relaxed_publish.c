/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "relaxed_publish.h"

void relaxed_publish_init(relaxed_publish_box *box)
{
    if (box != NULL) {
        box->data = 0U;
        t_atomic_u32_init(&box->ready, 0U);
    }
}

void relaxed_publish_put(relaxed_publish_box *box, t_u32 v)
{
    if (box != NULL) {
        box->data = v;
        /* Defect: relaxed order does not publish box->data to the reader. */
        t_atomic_u32_store_relaxed(&box->ready, 1U);
    }
}

t_bool relaxed_publish_get(const relaxed_publish_box *box, t_u32 *out)
{
    t_bool ok = T_FALSE;

    if ((box != NULL) && (out != NULL)) {
        if (t_atomic_u32_load_acquire(&box->ready) == 1U) {
            *out = box->data;
            ok = T_TRUE;
        }
    }
    return ok;
}
