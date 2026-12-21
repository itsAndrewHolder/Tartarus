/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_ring.h"

t_u32 t_ring_fuzz_model(t_u32 seed, t_u32 steps);
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

enum {
    FUZZ_MAX_CAP = 32,
    FUZZ_MAX_ELEM = 16,
    FUZZ_BACKING_BYTES = FUZZ_MAX_CAP * FUZZ_MAX_ELEM
};

static t_u8 g_backing[FUZZ_BACKING_BYTES];
static t_u8 g_ref[FUZZ_MAX_CAP][FUZZ_MAX_ELEM];
static t_bool g_written[FUZZ_MAX_CAP];

static t_u32 pick_cap_from_byte(t_u8 b)
{
    static const t_u32 caps[10] = { 1U, 2U, 3U, 4U, 5U, 7U, 8U, 16U, 17U, 32U };
    return caps[((t_u32)(b & 0xFFU)) % 10U];
}

static t_u32 pick_elem_from_byte(t_u8 b)
{
    static const t_u32 elems[7] = { 1U, 2U, 3U, 4U, 7U, 8U, 16U };
    return elems[((t_u32)(b & 0xFFU)) % 7U];
}

static t_i32 run_trial(const t_u8 *data, size_t size)
{
    t_ring_t r;
    t_u32 cap;
    t_u32 es;
    t_u32 ref_rd = 0U;
    t_u32 ref_wr = 0U;
    t_u32 writes = 0U;
    t_u32 reads = 0U;
    t_bool reserved = T_FALSE;
    t_u8 *reserved_slot = NULL;
    t_u8 pending_bytes[FUZZ_MAX_ELEM];
    t_u32 i;
    size_t pos = 0U;

    if ((data == NULL) || (size < 2U)) {
        return 0;
    }
    cap = pick_cap_from_byte(data[0]);
    es = pick_elem_from_byte(data[1]);
    pos = 2U;

    for (i = 0U; i < cap; ++i) {
        g_written[i] = T_FALSE;
    }
    if (t_ring_init(&r, g_backing, cap, es) != T_RING_OK) {
        return 1;
    }
    if ((t_ring_capacity(&r) != cap) || (t_ring_elem_size(&r) != es)) {
        return 2;
    }

    while (pos < size) {
        t_u32 op = ((t_u32)(data[pos] & 0xFFU)) % 7U;
        t_u32 occ = writes - reads;
        t_u8 seed_b;
        pos += 1U;
        seed_b = (pos < size) ? (t_u8)(data[pos] & 0xFFU) : (t_u8)(pos & 0xFFU);
        if (pos < size) {
            pos += 1U;
        }

        if (op == 0U) {
            /* Push */
            t_u8 in_buf[FUZZ_MAX_ELEM];
            t_ring_status_t st;
            for (i = 0U; i < es; ++i) {
                in_buf[i] = (t_u8)(((t_u32)seed_b + (i * 17U)) & 0xFFU);
            }
            st = t_ring_push(&r, in_buf);
            if (reserved == T_TRUE) {
                if (st != T_RING_BAD_ARG) {
                    return 10;
                }
            } else if (occ == cap) {
                if (st != T_RING_FULL) {
                    return 11;
                }
            } else {
                if (st != T_RING_OK) {
                    return 12;
                }
                for (i = 0U; i < es; ++i) {
                    g_ref[ref_wr][i] = in_buf[i];
                }
                g_written[ref_wr] = T_TRUE;
                ref_wr = (ref_wr + 1U >= cap) ? 0U : (ref_wr + 1U);
                writes += 1U;
            }
        } else if (op == 1U) {
            /* Reserve */
            t_u8 *ws = NULL;
            t_ring_status_t st = t_ring_reserve(&r, &ws);
            if (occ == cap) {
                if ((st != T_RING_FULL) || (ws != NULL)) {
                    return 20;
                }
            } else {
                if ((st != T_RING_OK) || (ws == NULL)) {
                    return 21;
                }
                if ((reserved == T_TRUE) && (ws != reserved_slot)) {
                    return 22;
                }
                for (i = 0U; i < es; ++i) {
                    t_u8 b = (t_u8)(((t_u32)seed_b + (i * 29U) + 3U) & 0xFFU);
                    ws[i] = b;
                    pending_bytes[i] = b;
                }
                reserved = T_TRUE;
                reserved_slot = ws;
            }
        } else if (op == 2U) {
            /* Commit */
            t_ring_status_t st = t_ring_commit(&r);
            if (reserved == T_FALSE) {
                if (st != T_RING_BAD_ARG) {
                    return 30;
                }
            } else {
                if (st != T_RING_OK) {
                    return 31;
                }
                for (i = 0U; i < es; ++i) {
                    g_ref[ref_wr][i] = pending_bytes[i];
                }
                g_written[ref_wr] = T_TRUE;
                ref_wr = (ref_wr + 1U >= cap) ? 0U : (ref_wr + 1U);
                writes += 1U;
                reserved = T_FALSE;
                reserved_slot = NULL;
            }
        } else if (op == 3U) {
            /* Peek */
            const t_u8 *rs = NULL;
            t_ring_status_t st = t_ring_peek(&r, &rs);
            if (occ == 0U) {
                if ((st != T_RING_EMPTY) || (rs != NULL)) {
                    return 40;
                }
            } else {
                if ((st != T_RING_OK) || (rs == NULL) || (g_written[ref_rd] != T_TRUE)) {
                    return 41;
                }
                for (i = 0U; i < es; ++i) {
                    if (rs[i] != g_ref[ref_rd][i]) {
                        return 42;
                    }
                }
            }
        } else if (op == 4U) {
            /* Release */
            t_ring_status_t st = t_ring_release(&r);
            if (occ == 0U) {
                if (st != T_RING_EMPTY) {
                    return 50;
                }
            } else {
                if ((st != T_RING_OK) || (g_written[ref_rd] != T_TRUE)) {
                    return 51;
                }
                g_written[ref_rd] = T_FALSE;
                ref_rd = (ref_rd + 1U >= cap) ? 0U : (ref_rd + 1U);
                reads += 1U;
            }
        } else if (op == 5U) {
            /* Pop */
            t_u8 out_buf[FUZZ_MAX_ELEM];
            t_ring_status_t st = t_ring_pop(&r, out_buf);
            if (occ == 0U) {
                if (st != T_RING_EMPTY) {
                    return 60;
                }
            } else {
                if ((st != T_RING_OK) || (g_written[ref_rd] != T_TRUE)) {
                    return 61;
                }
                for (i = 0U; i < es; ++i) {
                    if (out_buf[i] != g_ref[ref_rd][i]) {
                        return 62;
                    }
                }
                g_written[ref_rd] = T_FALSE;
                ref_rd = (ref_rd + 1U >= cap) ? 0U : (ref_rd + 1U);
                reads += 1U;
            }
        } else {
            /* Peek + release combo */
            const t_u8 *rs = NULL;
            t_ring_status_t st = t_ring_peek(&r, &rs);
            if (occ == 0U) {
                if (st != T_RING_EMPTY) {
                    return 70;
                }
            } else {
                if ((st != T_RING_OK) || (rs == NULL) || (g_written[ref_rd] != T_TRUE)) {
                    return 71;
                }
                for (i = 0U; i < es; ++i) {
                    if (rs[i] != g_ref[ref_rd][i]) {
                        return 72;
                    }
                }
                if (t_ring_release(&r) != T_RING_OK) {
                    return 73;
                }
                g_written[ref_rd] = T_FALSE;
                ref_rd = (ref_rd + 1U >= cap) ? 0U : (ref_rd + 1U);
                reads += 1U;
            }
        }

        if ((t_atomic_u32_load_relaxed(&r.write_idx) >= (cap + cap))
            || (t_atomic_u32_load_relaxed(&r.read_idx) >= (cap + cap))) {
            return 83;
        }
        if (r.write_reserved != reserved) {
            return 84;
        }
        if (t_ring_count(&r) != (writes - reads)) {
            return 80;
        }
        if (t_ring_is_empty(&r) != ((writes == reads) ? T_TRUE : T_FALSE)) {
            return 81;
        }
        if (t_ring_is_full(&r) != (((writes - reads) == cap) ? T_TRUE : T_FALSE)) {
            return 82;
        }
    }
    if (reserved == T_TRUE) {
        if ((t_ring_commit(&r) != T_RING_OK) || (r.write_reserved != T_FALSE)) {
            return 85;
        }
        writes += 1U;
        if (t_ring_count(&r) != (writes - reads)) {
            return 86;
        }
    }
    return 0;
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_i32 rc = run_trial(data, size);
    t_assert((rc == 0) ? T_TRUE : T_FALSE);
    return 0;
}

t_u32 t_ring_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_u32 state = seed;
    t_u32 i;
    t_u8 buf[130];

    for (i = 0U; i < steps; ++i) {
        t_u32 nb;
        t_u32 j;
        state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                               (t_u32)1013904223UL);
        nb = ((state >> 24U) & 0x7FU) + 2U;
        for (j = 0U; j < nb; ++j) {
            state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                                   (t_u32)1013904223UL);
            buf[j] = (t_u8)((state >> 16U) & 0xFFU);
        }
        if (run_trial(buf, (size_t)nb) != 0) {
            return i + 1U;
        }
    }
    return 0U;
}
