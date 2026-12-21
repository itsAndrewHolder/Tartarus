/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_ring.h"

/*
 * CBMC proof 1 (CP 7.23): core FIFO invariants and split reservation state
 * machine over 6 symbolic operations. Symbolic capacity in 1..4, concrete
 * elem_size = 2. Proves:
 *   - write_idx < 2*cap, read_idx < 2*cap, physical slots < cap
 *   - t_ring_count == writes - reads, is_empty and is_full exact
 *   - write_reserved matches ghost reservation state across step boundaries
 *   - push while reserved returns T_RING_BAD_ARG; commit without reserve
 *     returns T_RING_BAD_ARG; repeated reserve is idempotent
 *   - no read of an unwritten slot (ghost slot_written[] checked on peek/pop)
 *   - every peek and pop returns the exact ghost FIFO payload bytes
 *   - FULL/EMPTY return status leaves indices and count unchanged
 */

enum {
    FORMAL_MAX_CAP = 4,
    FORMAL_ELEM = 2,
    FORMAL_STEPS = 6
};

static t_u32 pick_cap(void)
{
    t_u32 c = (t_nondet_u32() & 3U) + 1U;
    return c;
}

static t_u32 pick_op(void)
{
    t_u32 op = t_nondet_u32() & 7U;
    if (op >= 6U) {
        op = op - 6U;
    }
    return op;
}

static t_u32 ghost_adv_phys(t_u32 idx, t_u32 cap)
{
    t_u32 next = idx + 1U;
    if (next >= cap) {
        next = 0U;
    }
    return next;
}

int main(void)
{
    t_u8 backing[FORMAL_MAX_CAP * FORMAL_ELEM];
    t_u8 ref[FORMAL_MAX_CAP][FORMAL_ELEM];
    t_bool slot_written[FORMAL_MAX_CAP];
    t_u8 pending[FORMAL_ELEM];
    t_ring_t r;
    t_u32 cap = pick_cap();
    t_u32 cap2 = cap + cap;
    t_u32 ref_rd = 0U;
    t_u32 ref_wr = 0U;
    t_u32 writes = 0U;
    t_u32 reads = 0U;
    t_bool reserved = T_FALSE;
    t_u8 *res_ptr = NULL;
    t_u32 step;
    t_u32 i;

    pending[0] = 0U;
    pending[1] = 0U;
    for (i = 0U; i < (t_u32)FORMAL_MAX_CAP; ++i) {
        slot_written[i] = T_FALSE;
    }
    t_assert((t_ring_init(&r, backing, cap, (t_u32)FORMAL_ELEM) == T_RING_OK)
             ? T_TRUE : T_FALSE);

    for (step = 0U; step < (t_u32)FORMAL_STEPS; ++step) {
        t_u32 op = pick_op();
        t_u32 prev_w = t_atomic_u32_load_relaxed(&r.write_idx);
        t_u32 prev_rd = t_atomic_u32_load_relaxed(&r.read_idx);
        t_u32 occ = writes - reads;

        if (op == 0U) {
            /* Push */
            t_u8 val[FORMAL_ELEM];
            t_ring_status_t st;
            val[0] = t_nondet_u8();
            val[1] = t_nondet_u8();
            st = t_ring_push(&r, val);
            if (reserved == T_TRUE) {
                t_assert((st == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.write_idx) == prev_w)
                         ? T_TRUE : T_FALSE);
            } else if (occ == cap) {
                t_assert((st == T_RING_FULL) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.write_idx) == prev_w)
                         ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.read_idx) == prev_rd)
                         ? T_TRUE : T_FALSE);
            } else {
                t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
                ref[ref_wr][0] = val[0];
                ref[ref_wr][1] = val[1];
                slot_written[ref_wr] = T_TRUE;
                ref_wr = ghost_adv_phys(ref_wr, cap);
                writes = writes + 1U;
            }
        } else if (op == 1U) {
            /* Reserve-only (may span across steps; idempotent when reserved) */
            t_u8 *ws = NULL;
            t_ring_status_t st = t_ring_reserve(&r, &ws);
            if (occ == cap) {
                t_assert((st == T_RING_FULL) ? T_TRUE : T_FALSE);
                t_assert((ws == NULL) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.write_idx) == prev_w)
                         ? T_TRUE : T_FALSE);
            } else {
                t_u8 b0 = t_nondet_u8();
                t_u8 b1 = t_nondet_u8();
                t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
                t_assert((ws != NULL) ? T_TRUE : T_FALSE);
                if (reserved == T_TRUE) {
                    t_assert((ws == res_ptr) ? T_TRUE : T_FALSE);
                }
                ws[0] = b0;
                ws[1] = b1;
                pending[0] = b0;
                pending[1] = b1;
                reserved = T_TRUE;
                res_ptr = ws;
                t_assert((t_atomic_u32_load_relaxed(&r.write_idx) == prev_w)
                         ? T_TRUE : T_FALSE);
            }
        } else if (op == 2U) {
            /* Commit-only */
            t_ring_status_t st = t_ring_commit(&r);
            if (reserved == T_FALSE) {
                t_assert((st == T_RING_BAD_ARG) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.write_idx) == prev_w)
                         ? T_TRUE : T_FALSE);
            } else {
                t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
                ref[ref_wr][0] = pending[0];
                ref[ref_wr][1] = pending[1];
                slot_written[ref_wr] = T_TRUE;
                ref_wr = ghost_adv_phys(ref_wr, cap);
                writes = writes + 1U;
                reserved = T_FALSE;
                res_ptr = NULL;
            }
        } else if (op == 3U) {
            /* Peek */
            const t_u8 *rs = NULL;
            t_ring_status_t st = t_ring_peek(&r, &rs);
            if (occ == 0U) {
                t_assert((st == T_RING_EMPTY) ? T_TRUE : T_FALSE);
                t_assert((rs == NULL) ? T_TRUE : T_FALSE);
            } else {
                t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
                t_assert((rs != NULL) ? T_TRUE : T_FALSE);
                t_assert((slot_written[ref_rd] == T_TRUE) ? T_TRUE : T_FALSE);
                t_assert((rs[0] == ref[ref_rd][0]) ? T_TRUE : T_FALSE);
                t_assert((rs[1] == ref[ref_rd][1]) ? T_TRUE : T_FALSE);
            }
            t_assert((t_atomic_u32_load_relaxed(&r.read_idx) == prev_rd)
                     ? T_TRUE : T_FALSE);
        } else if (op == 4U) {
            /* Release */
            t_ring_status_t st = t_ring_release(&r);
            if (occ == 0U) {
                t_assert((st == T_RING_EMPTY) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.read_idx) == prev_rd)
                         ? T_TRUE : T_FALSE);
            } else {
                t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
                t_assert((slot_written[ref_rd] == T_TRUE) ? T_TRUE : T_FALSE);
                slot_written[ref_rd] = T_FALSE;
                ref_rd = ghost_adv_phys(ref_rd, cap);
                reads = reads + 1U;
            }
        } else {
            /* Pop */
            t_u8 got[FORMAL_ELEM];
            t_ring_status_t st = t_ring_pop(&r, got);
            if (occ == 0U) {
                t_assert((st == T_RING_EMPTY) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.read_idx) == prev_rd)
                         ? T_TRUE : T_FALSE);
            } else {
                t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
                t_assert((slot_written[ref_rd] == T_TRUE) ? T_TRUE : T_FALSE);
                t_assert((got[0] == ref[ref_rd][0]) ? T_TRUE : T_FALSE);
                t_assert((got[1] == ref[ref_rd][1]) ? T_TRUE : T_FALSE);
                slot_written[ref_rd] = T_FALSE;
                ref_rd = ghost_adv_phys(ref_rd, cap);
                reads = reads + 1U;
            }
        }

        /* Post-step invariants. */
        t_assert((t_atomic_u32_load_relaxed(&r.write_idx) < cap2) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_relaxed(&r.read_idx) < cap2) ? T_TRUE : T_FALSE);
        t_assert((r.write_reserved == reserved) ? T_TRUE : T_FALSE);
        t_assert((t_ring_count(&r) == (writes - reads)) ? T_TRUE : T_FALSE);
        t_assert((t_ring_is_empty(&r) == ((writes == reads) ? T_TRUE : T_FALSE))
                 ? T_TRUE : T_FALSE);
        t_assert((t_ring_is_full(&r) == (((writes - reads) == cap) ? T_TRUE : T_FALSE))
                 ? T_TRUE : T_FALSE);
    }

    return 0;
}
