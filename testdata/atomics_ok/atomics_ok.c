/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomics_ok.h"

/* A forwarding helper may wrap one operation when its name keeps the order. */
static t_u32 atomics_ok_flag_acquire(const t_atomic_u32 *a)
{
    return t_atomic_u32_load_acquire(a);
}

void atomics_ok_init(atomics_ok_box *box)
{
    if (box != NULL) {
        box->data = 0U;
        t_atomic_u32_init(&box->ready, 0U);
    }
}

void atomics_ok_put(atomics_ok_box *box, t_u32 v)
{
    if (box != NULL) {
        box->data = v;
        /* Release order publishes box->data to the acquiring reader. */
        t_atomic_u32_store_release(&box->ready, 1U);
    }
}

t_bool atomics_ok_get(const atomics_ok_box *box, t_u32 *out)
{
    t_bool ok = T_FALSE;

    if ((box != NULL) && (out != NULL)) {
        if (atomics_ok_flag_acquire(&box->ready) == 1U) {
            *out = box->data;
            ok = T_TRUE;
        }
    }
    return ok;
}
