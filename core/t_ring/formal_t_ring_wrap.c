/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_ring.h"

/*
 * CBMC proof 2 (CP 7.23): arbitrary reachable wrap-around transitions.
 * Starts from ANY valid reachable state (cap in 1..4 including non-power-of-two
 * cap=3, rd in 0..2*cap-1, cnt in 0..cap, w = (rd + cnt) mod 2*cap) and runs
 * two symbolic operations across both the cap and 2*cap -> 0 boundaries,
 * proving exact count, index bounds, slot mapping, and FIFO preservation.
 */

enum {
    WRAP_MAX_CAP = 4
};

static t_u32 wrap_slot(t_u32 idx, t_u32 cap)
{
    return (idx < cap) ? idx : (idx - cap);
}

static t_u32 wrap_adv_2cycle(t_u32 idx, t_u32 cap2)
{
    t_u32 next = idx + 1U;
    if (next >= cap2) {
        next = 0U;
    }
    return next;
}

int main(void)
{
    t_u8 backing[WRAP_MAX_CAP];
    t_u8 ghost[WRAP_MAX_CAP];
    t_ring_t r;
    t_u32 cap = (t_nondet_u32() & 3U) + 1U;
    t_u32 cap2 = cap + cap;
    t_u32 rd = t_nondet_u32() & 7U;
    t_u32 cnt = t_nondet_u32() & 7U;
    t_u32 w;
    t_u32 k;
    t_u32 step;
    t_u32 g_rd = 0U;
    t_u32 g_wr = 0U;

    if ((rd >= cap2) || (cnt > cap)) {
        return 0;
    }
    w = rd + cnt;
    if (w >= cap2) {
        w = w - cap2;
    }

    t_assert((t_ring_init(&r, backing, cap, 1U) == T_RING_OK) ? T_TRUE : T_FALSE);
    t_atomic_u32_init(&r.read_idx, rd);
    t_atomic_u32_init(&r.write_idx, w);

    /* Populate the cnt live slots with distinct symbolic bytes. */
    {
        t_u32 cur = rd;
        for (k = 0U; k < (t_u32)WRAP_MAX_CAP; ++k) {
            if (k < cnt) {
                t_u32 s = wrap_slot(cur, cap);
                t_u8 b = t_nondet_u8();
                backing[s] = b;
                ghost[g_wr] = b;
                g_wr = g_wr + 1U;
                cur = wrap_adv_2cycle(cur, cap2);
            }
        }
    }

    t_assert((t_ring_count(&r) == cnt) ? T_TRUE : T_FALSE);

    for (step = 0U; step < 2U; ++step) {
        t_u32 op = t_nondet_u32() & 1U;
        if (op == 0U) {
            t_u8 v = t_nondet_u8();
            t_ring_status_t st = t_ring_push(&r, &v);
            if (cnt == cap) {
                t_assert((st == T_RING_FULL) ? T_TRUE : T_FALSE);
            } else {
                t_u32 expected_w = wrap_adv_2cycle(w, cap2);
                t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.write_idx) == expected_w)
                         ? T_TRUE : T_FALSE);
                w = expected_w;
                ghost[g_wr % (t_u32)WRAP_MAX_CAP] = v;
                g_wr = g_wr + 1U;
                cnt = cnt + 1U;
            }
        } else {
            t_u8 got = 0U;
            t_ring_status_t st = t_ring_pop(&r, &got);
            if (cnt == 0U) {
                t_assert((st == T_RING_EMPTY) ? T_TRUE : T_FALSE);
            } else {
                t_u32 expected_rd = wrap_adv_2cycle(rd, cap2);
                t_assert((st == T_RING_OK) ? T_TRUE : T_FALSE);
                t_assert((t_atomic_u32_load_relaxed(&r.read_idx) == expected_rd)
                         ? T_TRUE : T_FALSE);
                t_assert((got == ghost[g_rd % (t_u32)WRAP_MAX_CAP]) ? T_TRUE : T_FALSE);
                rd = expected_rd;
                g_rd = g_rd + 1U;
                cnt = cnt - 1U;
            }
        }
        t_assert((t_atomic_u32_load_relaxed(&r.write_idx) < cap2) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_relaxed(&r.read_idx) < cap2) ? T_TRUE : T_FALSE);
        t_assert((t_ring_count(&r) == cnt) ? T_TRUE : T_FALSE);
    }

    return 0;
}
