/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "ctx_hosted.h"

static void walk_run(t_ctx_coro_t *co, struct t_ctx_arg_s *arg)
{
    ctx_hosted_walk_t *walk = arg->walk;
    t_u32 row;
    t_u32 col;

    t_assert((&walk->co == co) ? T_TRUE : T_FALSE);
    for (row = 0U; row < (t_u32)CTX_HOSTED_ROWS; ++row) {
        for (col = 0U; col < (t_u32)CTX_HOSTED_COLS; ++col) {
            const t_u32 cell = walk->table[(row * (t_u32)CTX_HOSTED_COLS) + col];

            if (cell != 0U) {
                walk->cell = cell;
                (void)t_ctx_coro_yield(co);
            }
        }
    }
}

t_ctx_status_t ctx_hosted_start(ctx_hosted_walk_t *walk, struct t_ctx_arg_s *arg,
                                const t_u32 *table, t_u8 *stack, t_u32 stack_bytes)
{
    static const t_ctx_body_t body = { &walk_run };

    t_assert(((walk != NULL) && (arg != NULL) && (table != NULL)) ? T_TRUE : T_FALSE);
    if ((walk == NULL) || (arg == NULL) || (table == NULL)) {
        return T_CTX_BAD_ARG;
    }
    walk->table = table;
    walk->cell = 0U;
    walk->arg = arg;
    arg->walk = walk;
    return t_ctx_coro_init(&walk->co, stack, stack_bytes, &body, arg);
}

t_bool ctx_hosted_next(ctx_hosted_walk_t *walk)
{
    t_assert((walk != NULL) ? T_TRUE : T_FALSE);
    return ((walk != NULL) && (t_ctx_coro_resume(&walk->co) == T_CTX_OK)) ? T_TRUE : T_FALSE;
}
