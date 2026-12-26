/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "ctx_hosted.h"

/*
 * CBMC proof for a user of core/t_ctx (CP 9.14). The model of the switch runs
 * no body, so the proof does it: it puts the coroutine where its first resume
 * would, and enters it. A yield comes back at once.
 */
int main(void)
{
    static t_u8 stack[T_CTX_STACK_MIN];
    t_u32 table[CTX_HOSTED_ROWS * CTX_HOSTED_COLS];
    ctx_hosted_walk_t walk;
    struct t_ctx_arg_s arg;
    t_u32 i;

    for (i = 0U; i < (t_u32)(CTX_HOSTED_ROWS * CTX_HOSTED_COLS); ++i) {
        table[i] = t_nondet_u32();
    }
    if (ctx_hosted_start(&walk, &arg, table, stack, (t_u32)T_CTX_STACK_MIN) != T_CTX_OK) {
        return 0;
    }
    if (t_nondet_bool() == T_TRUE) {
        const t_bool more = ctx_hosted_next(&walk);

        t_assert(((more == T_TRUE) == (t_ctx_coro_status(&walk.co) == T_CTX_CORO_SUSPENDED))
                     ? T_TRUE
                     : T_FALSE);
    } else {
        walk.co.state = T_CTX_CORO_RUNNING;
        /* SAFETY: a proof only compares sp; no memory is read there. */
        walk.co.caller.sp = (t_u8 *)&walk.co.caller;
        t_ctx_enter(&walk.co.self);
        t_assert(((walk.cell != 0U) || (table[0] == 0U)) ? T_TRUE : T_FALSE);
    }
    return 0;
}
