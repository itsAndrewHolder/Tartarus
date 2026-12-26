/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef CTX_HOSTED_H
#define CTX_HOSTED_H

#include "tartarus.h"
#include "t_ctx.h"

/*
 * A hosted user of core/t_ctx (CP 9.14): a generator that walks a table row by
 * row and gives out one cell at a time. The loops stay loops; without a
 * coroutine they would have to be taken apart into saved positions.
 */

enum {
    CTX_HOSTED_ROWS = 3,
    CTX_HOSTED_COLS = 4
};

/* One walk, owned by the caller. cell is what the last ctx_hosted_next gave. */
typedef struct ctx_hosted_walk_s {
    t_ctx_coro_t co;
    struct t_ctx_arg_s *arg;
    const t_u32 *table;
    t_u32 cell;
} ctx_hosted_walk_t;

/* What the body of the walk gets (t_ctx.h leaves this to its user). */
struct t_ctx_arg_s {
    ctx_hosted_walk_t *walk;
};

/* Start a walk over table (CTX_HOSTED_ROWS * CTX_HOSTED_COLS cells) on the given stack. */
t_ctx_status_t ctx_hosted_start(ctx_hosted_walk_t *walk, struct t_ctx_arg_s *arg,
                                const t_u32 *table, t_u8 *stack, t_u32 stack_bytes);

/* Go to the next non-zero cell; T_FALSE when there is none left. */
t_bool ctx_hosted_next(ctx_hosted_walk_t *walk);

#endif /* CTX_HOSTED_H */
