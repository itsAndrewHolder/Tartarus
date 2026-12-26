/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
/*
 * CBMC model of the switch (CP 9.14, formal_models), in place of the assembly
 * on every lane.
 *
 * t_ctx_swap returns when something has switched back. The context that was
 * switched to is then stopped again; only a coroutine can also be done, and its
 * sp is NULL then. The model changes nothing else: what the other context
 * writes into the program's own memory is outside it (unverified_boundary in
 * tartarus.json), and it never runs an entry or a body. A proof runs those with
 * t_ctx_enter, as formal_t_ctx.c does.
 */
#include "t_ctx.h"

void t_ctx_swap(t_ctx_t *from, t_ctx_t *to)
{
    t_assert((to->sp != NULL) ? T_TRUE : T_FALSE);
    /* SAFETY: a proof only compares sp; no memory is read there. */
    from->sp = (t_u8 *)from;
    /* SAFETY: compared only. One that is stopped by a switch and was never made has no coro. */
    if ((to->sp != (t_u8 *)to) && (to->coro != NULL)) {
        if ((to->coro->state == T_CTX_CORO_RUNNING) && ((t_nondet_u32() & 1U) != 0U)) {
            to->sp = NULL;
        }
    }
}

t_bool t_ctx_frame(t_ctx_t *ctx)
{
    if ((t_nondet_u32() & 1U) != 0U) {
        return T_FALSE;
    }
    ctx->sp = ctx->low;
    return T_TRUE;
}
