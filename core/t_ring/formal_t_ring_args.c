/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_ring.h"

/*
 * CBMC proof 3 (CP 7.23): argument validation, init bounds, and reservation
 * misuse guards.
 */

int main(void)
{
    t_u8 buf[8];
    t_u8 elem[2];
    t_ring_t r;
    t_ring_t zeroed;
    t_u8 *w1 = NULL;
    t_u8 *w2 = NULL;
    const t_u8 *p1 = NULL;
    t_u32 bad_cap = t_nondet_u32();
    t_u32 bad_es = t_nondet_u32();

    /* Sentinel state must remain unchanged when t_ring_init fails. */
    r.storage = NULL;
    r.capacity = 77U;
    r.elem_size = 5U;
    t_atomic_u32_init(&r.write_idx, 2U);
    t_atomic_u32_init(&r.read_idx, 1U);
    r.write_reserved = T_TRUE;

    t_assert((t_ring_init(NULL, buf, 4U, 2U) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_init(&r, NULL, 4U, 2U) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    if ((bad_cap == 0U) || (bad_cap > (t_u32)T_RING_MAX_CAPACITY)) {
        t_assert((t_ring_init(&r, buf, bad_cap, 2U) == T_RING_BAD_ARG)
                 ? T_TRUE : T_FALSE);
        t_assert((r.capacity == 77U) ? T_TRUE : T_FALSE);
        t_assert((r.elem_size == 5U) ? T_TRUE : T_FALSE);
    }
    if ((bad_es == 0U) || (bad_es > (t_u32)T_RING_MAX_ELEM_SIZE)) {
        t_assert((t_ring_init(&r, buf, 4U, bad_es) == T_RING_BAD_ARG)
                 ? T_TRUE : T_FALSE);
        t_assert((r.capacity == 77U) ? T_TRUE : T_FALSE);
    }

    /* Zeroed / uninitialized ring and NULL pointer queries. */
    zeroed.storage = NULL;
    zeroed.capacity = 0U;
    zeroed.elem_size = 0U;
    t_atomic_u32_init(&zeroed.write_idx, 0U);
    t_atomic_u32_init(&zeroed.read_idx, 0U);
    zeroed.write_reserved = T_FALSE;

    t_assert((t_ring_reserve(NULL, &w1) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_reserve(&zeroed, &w1) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_commit(&zeroed) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_peek(&zeroed, &p1) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_release(&zeroed) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_push(&zeroed, elem) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_pop(&zeroed, elem) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_count(&zeroed) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_ring_capacity(&zeroed) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_ring_elem_size(&zeroed) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_ring_is_empty(&zeroed) == T_TRUE) ? T_TRUE : T_FALSE);
    t_assert((t_ring_is_full(&zeroed) == T_FALSE) ? T_TRUE : T_FALSE);

    /* Reservation protocol invariants on a valid ring. */
    t_assert((t_ring_init(&r, buf, 4U, 2U) == T_RING_OK) ? T_TRUE : T_FALSE);
    t_assert((t_ring_commit(&r) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_atomic_u32_load_relaxed(&r.write_idx) == 0U) ? T_TRUE : T_FALSE);

    t_assert((t_ring_reserve(&r, NULL) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_peek(&r, NULL) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);

    t_assert((t_ring_reserve(&r, &w1) == T_RING_OK) ? T_TRUE : T_FALSE);
    t_assert((t_ring_reserve(&r, &w2) == T_RING_OK) ? T_TRUE : T_FALSE);
    t_assert((w1 == w2) ? T_TRUE : T_FALSE);
    t_assert((t_ring_count(&r) == 0U) ? T_TRUE : T_FALSE);

    elem[0] = t_nondet_u8();
    elem[1] = t_nondet_u8();
    t_assert((t_ring_push(&r, elem) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    w1[0] = elem[0];
    w1[1] = elem[1];
    t_assert((t_ring_commit(&r) == T_RING_OK) ? T_TRUE : T_FALSE);
    t_assert((t_ring_commit(&r) == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ring_count(&r) == 1U) ? T_TRUE : T_FALSE);

    return 0;
}
