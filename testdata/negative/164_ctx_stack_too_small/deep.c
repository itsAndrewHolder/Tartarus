/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "deep.h"

enum {
    DEEP_COUNT = 1900
};

struct t_ctx_arg_s {
    t_u32 sum;
};

static void deep_run(t_ctx_coro_t *co, struct t_ctx_arg_s *arg)
{
    t_u8 held[DEEP_COUNT];
    t_u32 i;

    t_assert((arg->sum == 0U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)DEEP_COUNT; ++i) {
        held[i] = (t_u8)(i % 251U);
    }
    (void)t_ctx_coro_yield(co);
    for (i = 0U; i < (t_u32)DEEP_COUNT; ++i) {
        arg->sum += (t_u32)held[i];
    }
}

t_u32 deep_sum(t_u8 *stack, t_u32 stack_bytes)
{
    static const t_ctx_body_t body = { &deep_run };
    struct t_ctx_arg_s arg;
    t_ctx_coro_t co;
    t_u32 turns = 0U;

    t_assert((stack != NULL) ? T_TRUE : T_FALSE);
    arg.sum = 0U;
    if (t_ctx_coro_init(&co, stack, stack_bytes, &body, &arg) != T_CTX_OK) {
        return 0U;
    }
    while ((turns < 2U) && (t_ctx_coro_resume(&co) == T_CTX_OK)) {
        turns += 1U;
    }
    return arg.sum;
}
