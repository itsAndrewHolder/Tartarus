/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_ctx.h"
#include "tartarus_bench.h"

/* The stack of the one coroutine. */
enum { CTX_BENCH_STACK = 16384 };

static void bench_body(t_ctx_coro_t *co, struct t_ctx_arg_s *arg)
{
    (void)arg;
    while (t_ctx_coro_yield(co) == T_CTX_OK) {
        /* one resume and one yield: two switches */
    }
}

/* Measures count round trips into a coroutine and back. A trip is two switches,
 * and the bench counts one byte for each, so ticks per byte are ticks per switch. */
static void ctx_bench_ops(void *ctx, t_u32 count)
{
    /* SAFETY: main passes the address of its initialized t_ctx_coro_t. */
    t_ctx_coro_t *co = (t_ctx_coro_t *)ctx;
    t_u32 i;

    t_assert((co != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        (void)t_ctx_coro_resume(co);
    }
}

int main(void)
{
    enum {
        CTX_BENCH_SAMPLES = 21
    };
    static const t_ctx_body_t body = { &bench_body };
    static t_u32 samples[CTX_BENCH_SAMPLES];
    static t_u8 stack[CTX_BENCH_STACK];
    t_ctx_coro_t co;
    t_bench_result result;
    const t_bench_config config = {
        &ctx_bench_ops, (t_u32)100000UL, (t_u32)4U, (t_u32)200000UL
    };

    if (t_ctx_coro_init(&co, stack, (t_u32)CTX_BENCH_STACK, &body, NULL) != T_CTX_OK) {
        return 1;
    }
    if (!t_bench_run(&config, &co, samples, (t_u32)CTX_BENCH_SAMPLES, &result)) {
        return 1;
    }
    return t_bench_emit("ctx", &result) ? 0 : 1;
}
