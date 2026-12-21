/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_ring.h"

/* Exercise invalid arguments, uninitialized rings, and corrupted-state guards. */
static t_i16 test_bad_args(void)
{
    t_u8 buf[8];
    t_u8 tmp[4];
    t_ring_t r;
    t_ring_t bad;
    t_u8 *wslot;
    const t_u8 *rslot;

    r.storage = NULL;
    r.capacity = 99U;
    r.elem_size = 7U;
    t_atomic_u32_init(&r.write_idx, 3U);
    t_atomic_u32_init(&r.read_idx, 1U);
    r.write_reserved = T_TRUE;

    if (t_ring_init(NULL, buf, 4U, 1U) != T_RING_BAD_ARG) {
        return 1;
    }
    if (t_ring_init(&r, NULL, 4U, 1U) != T_RING_BAD_ARG) {
        return 2;
    }
    if (t_ring_init(&r, buf, 0U, 1U) != T_RING_BAD_ARG) {
        return 3;
    }
    if (t_ring_init(&r, buf, (t_u32)T_RING_MAX_CAPACITY + 1U, 1U) != T_RING_BAD_ARG) {
        return 4;
    }
    if (t_ring_init(&r, buf, 4U, 0U) != T_RING_BAD_ARG) {
        return 5;
    }
    if (t_ring_init(&r, buf, 4U, (t_u32)T_RING_MAX_ELEM_SIZE + 1U) != T_RING_BAD_ARG) {
        return 6;
    }
    /* Failed init must leave *r untouched. */
    if ((r.capacity != 99U) || (r.elem_size != 7U)
        || (t_atomic_u32_load_relaxed(&r.write_idx) != 3U)) {
        return 7;
    }

    /* Zeroed / uninitialized ring and NULL pointer queries. */
    bad.storage = NULL;
    bad.capacity = 0U;
    bad.elem_size = 0U;
    t_atomic_u32_init(&bad.write_idx, 0U);
    t_atomic_u32_init(&bad.read_idx, 0U);
    bad.write_reserved = T_FALSE;

    wslot = buf;
    rslot = buf;
    if ((t_ring_reserve(NULL, &wslot) != T_RING_BAD_ARG) || (wslot != NULL)) {
        return 8;
    }
    if (t_ring_reserve(&bad, NULL) != T_RING_BAD_ARG) {
        return 9;
    }
    if ((t_ring_peek(NULL, &rslot) != T_RING_BAD_ARG) || (rslot != NULL)) {
        return 10;
    }
    if (t_ring_peek(&bad, NULL) != T_RING_BAD_ARG) {
        return 11;
    }
    if ((t_ring_commit(&bad) != T_RING_BAD_ARG) || (t_ring_release(&bad) != T_RING_BAD_ARG)) {
        return 12;
    }
    if ((t_ring_push(&bad, tmp) != T_RING_BAD_ARG) || (t_ring_pop(&bad, tmp) != T_RING_BAD_ARG)) {
        return 13;
    }
    if ((t_ring_count(NULL) != 0U) || (t_ring_capacity(NULL) != 0U)
        || (t_ring_elem_size(NULL) != 0U)) {
        return 14;
    }
    if ((t_ring_is_empty(NULL) != T_TRUE) || (t_ring_is_full(NULL) != T_FALSE)) {
        return 15;
    }

    /* Out-of-range indices and corrupted distance (> capacity) rejected. */
    bad.storage = buf;
    bad.capacity = 4U;
    bad.elem_size = 1U;
    t_atomic_u32_init(&bad.write_idx, 8U);
    t_atomic_u32_init(&bad.read_idx, 0U);
    if (t_ring_count(&bad) != 0U) {
        return 16;
    }
    t_atomic_u32_init(&bad.write_idx, 6U);
    t_atomic_u32_init(&bad.read_idx, 1U);
    if (t_ring_is_empty(&bad) != T_TRUE) {
        return 17;
    }

    /* Defensive full+reserved commit path clears write_reserved so ring cannot wedge. */
    t_atomic_u32_init(&bad.write_idx, 4U);
    t_atomic_u32_init(&bad.read_idx, 0U);
    bad.write_reserved = T_TRUE;
    if ((t_ring_commit(&bad) != T_RING_FULL) || (bad.write_reserved != T_FALSE)) {
        return 18;
    }

    return 0;
}

/* Exercise byte ring matching examples/ringbuf plus reserve/commit/peek/release. */
static t_i16 test_byte_ring(void)
{
    t_u8 buf[4];
    t_ring_t r;
    t_u8 out;
    t_u8 in_b;
    t_u32 i;
    t_u8 *w1;
    t_u8 *w2;
    const t_u8 *p1;

    if (t_ring_init(&r, buf, 4U, 1U) != T_RING_OK) {
        return 20;
    }
    if ((t_ring_is_empty(&r) != T_TRUE) || (t_ring_is_full(&r) != T_FALSE)
        || (t_ring_capacity(&r) != 4U) || (t_ring_elem_size(&r) != 1U)
        || (t_ring_count(&r) != 0U)) {
        return 21;
    }
    if ((t_ring_pop(&r, &out) != T_RING_EMPTY) || (t_ring_release(&r) != T_RING_EMPTY)) {
        return 22;
    }
    if ((t_ring_peek(&r, &p1) != T_RING_EMPTY) || (p1 != NULL)) {
        return 23;
    }
    if (t_ring_commit(&r) != T_RING_BAD_ARG) {
        return 24;
    }
    if ((t_ring_push(&r, NULL) != T_RING_BAD_ARG) || (t_ring_pop(&r, NULL) != T_RING_BAD_ARG)) {
        return 25;
    }

    /* Reserve idempotence and push-while-reserved guard. */
    if ((t_ring_reserve(&r, &w1) != T_RING_OK) || (w1 == NULL)) {
        return 26;
    }
    if ((t_ring_reserve(&r, &w2) != T_RING_OK) || (w2 != w1)) {
        return 27;
    }
    in_b = 77U;
    if (t_ring_push(&r, &in_b) != T_RING_BAD_ARG) {
        return 28;
    }
    /* Uncommitted reservation is not visible to consumer. */
    if ((t_ring_count(&r) != 0U) || (t_ring_is_empty(&r) != T_TRUE)) {
        return 29;
    }
    *w1 = 10U;
    if (t_ring_commit(&r) != T_RING_OK) {
        return 30;
    }
    /* Double commit without reserve is rejected. */
    if (t_ring_commit(&r) != T_RING_BAD_ARG) {
        return 31;
    }

    for (i = 1U; i < 4U; ++i) {
        in_b = (t_u8)((10U + i) & 0xFFU);
        if (t_ring_push(&r, &in_b) != T_RING_OK) {
            return 32;
        }
    }
    if ((t_ring_is_full(&r) != T_TRUE) || (t_ring_count(&r) != 4U)) {
        return 33;
    }
    t_emit_u32("ring_full_cnt", t_ring_count(&r));

    in_b = 99U;
    if (t_ring_push(&r, &in_b) != T_RING_FULL) {
        return 34;
    }
    if ((t_ring_reserve(&r, &w1) != T_RING_FULL) || (w1 != NULL)) {
        return 35;
    }
    if ((t_ring_peek(&r, &p1) != T_RING_OK) || (p1 == NULL) || (*p1 != 10U)) {
        return 36;
    }
    t_emit_u32("ring_peek0", (t_u32)(*p1));
    if (t_ring_release(&r) != T_RING_OK) {
        return 37;
    }
    if ((t_ring_pop(&r, &out) != T_RING_OK) || (out != 11U)) {
        return 38;
    }
    in_b = 42U;
    if (t_ring_push(&r, &in_b) != T_RING_OK) {
        return 39;
    }
    in_b = 43U;
    if (t_ring_push(&r, &in_b) != T_RING_OK) {
        return 40;
    }
    if ((t_ring_pop(&r, &out) != T_RING_OK) || (out != 12U)) {
        return 41;
    }
    if ((t_ring_pop(&r, &out) != T_RING_OK) || (out != 13U)) {
        return 42;
    }
    if ((t_ring_pop(&r, &out) != T_RING_OK) || (out != 42U)) {
        return 43;
    }
    if ((t_ring_pop(&r, &out) != T_RING_OK) || (out != 43U)) {
        return 44;
    }
    t_emit_u32("ring_last_pop", (t_u32)out);
    if (t_ring_is_empty(&r) != T_TRUE) {
        return 45;
    }
    return 0;
}

/* Exercise capacity=1 and non-power-of-two capacity=3 with multi-byte elements. */
static t_i16 test_wrap_multibyte(void)
{
    t_u8 buf1[4];
    t_u8 buf3[36];
    t_ring_t r1;
    t_ring_t r3;
    t_u32 i;
    t_u32 acc = 0U;

    /* Capacity 1, elem_size 4, 7 full wrap cycles. */
    if (t_ring_init(&r1, buf1, 1U, 4U) != T_RING_OK) {
        return 50;
    }
    for (i = 0U; i < 7U; ++i) {
        t_u8 w[4];
        t_u8 got[4];
        t_u32 k;
        for (k = 0U; k < 4U; ++k) {
            w[k] = (t_u8)(((i * 13U) + k + 1U) & 0xFFU);
        }
        if (t_ring_push(&r1, w) != T_RING_OK) {
            return 51;
        }
        if ((t_ring_is_full(&r1) != T_TRUE) || (t_ring_push(&r1, w) != T_RING_FULL)) {
            return 52;
        }
        if (t_ring_pop(&r1, got) != T_RING_OK) {
            return 53;
        }
        for (k = 0U; k < 4U; ++k) {
            if (got[k] != w[k]) {
                return 54;
            }
            acc = acc + (t_u32)got[k];
        }
        if (t_ring_is_empty(&r1) != T_TRUE) {
            return 55;
        }
    }
    t_emit_u32("ring_cap1_acc", acc);

    /* Non-power-of-two capacity 3, elem_size 12, reserve/commit & peek/release. */
    if (t_ring_init(&r3, buf3, 3U, 12U) != T_RING_OK) {
        return 60;
    }
    acc = 0U;
    {
        t_u32 next_pop = 0U;
        for (i = 0U; i < 15U; ++i) {
            t_u8 *ws = NULL;
            const t_u8 *rs = NULL;
            t_u32 k;
            if (t_ring_reserve(&r3, &ws) != T_RING_OK) {
                return 61;
            }
            for (k = 0U; k < 12U; ++k) {
                ws[k] = (t_u8)(((i * 7U) + k) & 0xFFU);
            }
            if (t_ring_commit(&r3) != T_RING_OK) {
                return 62;
            }
            if ((i % 2U) == 1U) {
                if (t_ring_peek(&r3, &rs) != T_RING_OK) {
                    return 63;
                }
                for (k = 0U; k < 12U; ++k) {
                    t_u8 expect = (t_u8)(((next_pop * 7U) + k) & 0xFFU);
                    if (rs[k] != expect) {
                        return 64;
                    }
                    acc = acc + (t_u32)rs[k];
                }
                if (t_ring_release(&r3) != T_RING_OK) {
                    return 65;
                }
                next_pop = next_pop + 1U;
            }
            if (t_ring_is_full(&r3) == T_TRUE) {
                t_u8 tmp[12];
                if (t_ring_pop(&r3, tmp) != T_RING_OK) {
                    return 66;
                }
                for (k = 0U; k < 12U; ++k) {
                    t_u8 expect = (t_u8)(((next_pop * 7U) + k) & 0xFFU);
                    if (tmp[k] != expect) {
                        return 68;
                    }
                }
                acc = acc + (t_u32)tmp[0];
                next_pop = next_pop + 1U;
            }
        }
        while (t_ring_is_empty(&r3) != T_TRUE) {
            t_u8 tmp[12];
            t_u32 k;
            if (t_ring_pop(&r3, tmp) != T_RING_OK) {
                return 67;
            }
            for (k = 0U; k < 12U; ++k) {
                t_u8 expect = (t_u8)(((next_pop * 7U) + k) & 0xFFU);
                if (tmp[k] != expect) {
                    return 69;
                }
            }
            acc = acc + (t_u32)tmp[11];
            next_pop = next_pop + 1U;
        }
        if (next_pop != 15U) {
            return 70;
        }
    }
    t_emit_u32("ring_cap3_acc", acc);
    return 0;
}

int main(void)
{
    t_i16 rc;

    rc = test_bad_args();
    if (rc != 0) {
        return rc;
    }
    rc = test_byte_ring();
    if (rc != 0) {
        return rc;
    }
    rc = test_wrap_multibyte();
    if (rc != 0) {
        return rc;
    }
    t_emit_u32("ring_done", 1U);
    return 0;
}
