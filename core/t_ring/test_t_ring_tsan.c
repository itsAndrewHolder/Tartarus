/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include <pthread.h>
#include "t_ring.h"

/*
 * Multi-threaded SPSC TSan test (CP 9.5, moved from CP 7.23; posix lanes only
 * via source_when): one producer thread and one consumer thread transfer
 * 100,000 4-byte sequence numbers across a bounded 64-slot ring, exercising
 * both push/pop and split reserve/commit + peek/release publication paths.
 * Verifies exact count, strict FIFO order, and zero races under L4-tsan.
 */

enum {
    RING_TSAN_CAP = 64,
    RING_TSAN_ELEM = 4,
    RING_TSAN_BACKING = RING_TSAN_CAP * RING_TSAN_ELEM
};

typedef struct ring_tsan_ctx_s {
    t_u8 backing[RING_TSAN_BACKING];
    t_ring_t ring;
    t_atomic_u32 abort_flag;
    t_u32 prod_err;
    t_u32 cons_err;
    t_u32 cons_count;
} ring_tsan_ctx_t;

static void encode_u32_le(t_u8 *dst, t_u32 v)
{
    dst[0] = (t_u8)(v & 0xFFU);
    dst[1] = (t_u8)((v >> 8U) & 0xFFU);
    dst[2] = (t_u8)((v >> 16U) & 0xFFU);
    dst[3] = (t_u8)((v >> 24U) & 0xFFU);
}

static t_u32 decode_u32_le(const t_u8 *src)
{
    t_u32 b0 = (t_u32)src[0];
    t_u32 b1 = ((t_u32)src[1]) << 8U;
    t_u32 b2 = ((t_u32)src[2]) << 16U;
    t_u32 b3 = ((t_u32)src[3]) << 24U;
    return b0 | b1 | b2 | b3;
}

static void *producer_worker(void *arg)
{
    /* SAFETY: main passes the address of its live ring_tsan_ctx_t. */
    ring_tsan_ctx_t *ctx = (ring_tsan_ctx_t *)arg;
    t_u32 i;

    t_assert((ctx != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)100000UL; ++i) {
        t_u32 spin;
        t_bool sent = T_FALSE;
        for (spin = 0U; spin < (t_u32)50000000UL; ++spin) {
            if (t_atomic_u32_load_acquire(&ctx->abort_flag) != 0U) {
                return NULL;
            }
            if ((i & 1U) == 0U) {
                t_u8 buf[RING_TSAN_ELEM];
                t_ring_status_t st;
                encode_u32_le(buf, i);
                st = t_ring_push(&ctx->ring, buf);
                if (st == T_RING_OK) {
                    sent = T_TRUE;
                    break;
                }
                if (st != T_RING_FULL) {
                    ctx->prod_err = 1U;
                    t_atomic_u32_store_release(&ctx->abort_flag, 1U);
                    return NULL;
                }
            } else {
                t_u8 *slot = NULL;
                t_ring_status_t st = t_ring_reserve(&ctx->ring, &slot);
                if (st == T_RING_OK) {
                    if (slot == NULL) {
                        ctx->prod_err = 2U;
                        t_atomic_u32_store_release(&ctx->abort_flag, 1U);
                        return NULL;
                    }
                    encode_u32_le(slot, i);
                    if (t_ring_commit(&ctx->ring) != T_RING_OK) {
                        ctx->prod_err = 3U;
                        t_atomic_u32_store_release(&ctx->abort_flag, 1U);
                        return NULL;
                    }
                    sent = T_TRUE;
                    break;
                }
                if (st != T_RING_FULL) {
                    ctx->prod_err = 4U;
                    t_atomic_u32_store_release(&ctx->abort_flag, 1U);
                    return NULL;
                }
            }
        }
        if (sent != T_TRUE) {
            ctx->prod_err = 5U;
            t_atomic_u32_store_release(&ctx->abort_flag, 1U);
            return NULL;
        }
    }
    return NULL;
}

static void *consumer_worker(void *arg)
{
    /* SAFETY: main passes the address of its live ring_tsan_ctx_t. */
    ring_tsan_ctx_t *ctx = (ring_tsan_ctx_t *)arg;
    t_u32 i;

    t_assert((ctx != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)100000UL; ++i) {
        t_u32 spin;
        t_bool got_one = T_FALSE;
        t_u32 got = 0U;
        for (spin = 0U; spin < (t_u32)50000000UL; ++spin) {
            if (t_atomic_u32_load_acquire(&ctx->abort_flag) != 0U) {
                return NULL;
            }
            if ((i & 1U) == 0U) {
                t_u8 buf[RING_TSAN_ELEM];
                t_ring_status_t st = t_ring_pop(&ctx->ring, buf);
                if (st == T_RING_OK) {
                    got = decode_u32_le(buf);
                    got_one = T_TRUE;
                    break;
                }
                if (st != T_RING_EMPTY) {
                    ctx->cons_err = 1U;
                    t_atomic_u32_store_release(&ctx->abort_flag, 1U);
                    return NULL;
                }
            } else {
                const t_u8 *slot = NULL;
                t_ring_status_t st = t_ring_peek(&ctx->ring, &slot);
                if (st == T_RING_OK) {
                    if (slot == NULL) {
                        ctx->cons_err = 2U;
                        t_atomic_u32_store_release(&ctx->abort_flag, 1U);
                        return NULL;
                    }
                    got = decode_u32_le(slot);
                    if (t_ring_release(&ctx->ring) != T_RING_OK) {
                        ctx->cons_err = 3U;
                        t_atomic_u32_store_release(&ctx->abort_flag, 1U);
                        return NULL;
                    }
                    got_one = T_TRUE;
                    break;
                }
                if (st != T_RING_EMPTY) {
                    ctx->cons_err = 4U;
                    t_atomic_u32_store_release(&ctx->abort_flag, 1U);
                    return NULL;
                }
            }
        }
        if (got_one != T_TRUE) {
            ctx->cons_err = 5U;
            t_atomic_u32_store_release(&ctx->abort_flag, 1U);
            return NULL;
        }
        if (got != i) {
            ctx->cons_err = 6U;
            t_atomic_u32_store_release(&ctx->abort_flag, 1U);
            return NULL;
        }
        ctx->cons_count = ctx->cons_count + 1U;
    }
    return NULL;
}

int main(void)
{
    pthread_t prod;
    pthread_t cons;
    ring_tsan_ctx_t ctx;
    void *res = NULL;

    t_atomic_u32_init(&ctx.abort_flag, 0U);
    ctx.prod_err = 0U;
    ctx.cons_err = 0U;
    ctx.cons_count = 0U;
    if (t_ring_init(&ctx.ring, ctx.backing, (t_u32)RING_TSAN_CAP,
                    (t_u32)RING_TSAN_ELEM) != T_RING_OK) {
        return 1;
    }
    if (pthread_create(&prod, NULL, &producer_worker, &ctx) != 0) {
        return 2;
    }
    if (pthread_create(&cons, NULL, &consumer_worker, &ctx) != 0) {
        (void)pthread_join(prod, &res);
        return 3;
    }
    if (pthread_join(prod, &res) != 0) {
        (void)pthread_join(cons, &res);
        return 4;
    }
    if (pthread_join(cons, &res) != 0) {
        return 5;
    }
    t_assert((ctx.cons_count == (t_u32)100000UL) ? T_TRUE : T_FALSE);
    if ((ctx.prod_err != 0U) || (ctx.cons_err != 0U)
        || (ctx.cons_count != (t_u32)100000UL)) {
        return 6;
    }
    if ((t_ring_is_empty(&ctx.ring) != T_TRUE)
        || (t_ring_count(&ctx.ring) != 0U)) {
        return 7;
    }
    t_emit_u32("ring_tsan_count", ctx.cons_count);
    t_emit_u32("ring_tsan_empty",
               (t_ring_is_empty(&ctx.ring) == T_TRUE) ? 1U : 0U);
    return 0;
}
