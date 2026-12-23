/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "failedcas.h"

void failedcas_init(failedcas_t *box)
{
    t_assert(box != NULL);
    t_atomic_u32_init(&box->gate, 0U);
    t_atomic_u32_init(&box->done, 0U);
    box->payload = 0U;
}

void failedcas_write(failedcas_t *box)
{
    t_u32 expected = 5U;

    t_assert(box != NULL);
    box->payload = 7U;
    /* gate holds 0, so the swap fails and publishes nothing. */
    (void)t_atomic_u32_cas_acqrel(&box->gate, &expected, 6U);
    t_atomic_u32_store_relaxed(&box->done, 1U);
}

t_u32 failedcas_read(const failedcas_t *box)
{
    t_assert(box != NULL);
    (void)t_atomic_u32_load_acquire(&box->gate);
    return box->payload;
}
