/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_ctx.h"

/*
 * CBMC proof of the contexts and of the coroutine state machine (CP 9.14),
 * with the C model of the switch in t_ctx_cbmc.c:
 *   - t_ctx_make answers one of three statuses, and the context has a stack
 *     pointer, without which t_ctx_switch stops, only when the answer is OK;
 *   - t_ctx_switch leaves the context that runs again without a stack pointer;
 *   - t_ctx_enter calls the entry with its argument;
 *   - from every state a coroutine can have, resume and yield answer what the
 *     header says: RUNNING is never resumed, only RUNNING yields, and DONE is
 *     for good.
 * Not shown: what the other context does while this one is stopped, and the
 * assembly (unverified_boundary in tartarus.json).
 */

enum { PROOF_STEPS = 5 };

/* What the entry and the body below are called with. */
struct t_ctx_arg_s {
    t_ctx_t *ctx;
    t_u32 calls;
};

static void proof_entry(struct t_ctx_arg_s *arg)
{
    t_assert((arg->ctx->sp == NULL) ? T_TRUE : T_FALSE);
    arg->calls += 1U;
    /* As a context that was stopped: an entry that returns is an error. */
    arg->ctx->sp = arg->ctx->low;
}

static void proof_body(t_ctx_coro_t *co, struct t_ctx_arg_s *arg)
{
    /* The context is a coroutine's, and the argument is the one of init. */
    t_assert((arg->ctx == &co->self) ? T_TRUE : T_FALSE);
    t_assert((t_ctx_coro_status(co) == T_CTX_CORO_RUNNING) ? T_TRUE : T_FALSE);
    arg->calls += 1U;
}

static void check_make(void)
{
    static const t_ctx_entry_t entry = { &proof_entry };
    static t_u8 stack[T_CTX_STACK_MIN];
    t_ctx_t ctx;
    struct t_ctx_arg_s arg;
    t_u32 bytes = t_nondet_u32();
    t_ctx_status_t got;

    t_assume((bytes <= (t_u32)T_CTX_STACK_MIN) ? T_TRUE : T_FALSE);
    arg.ctx = &ctx;
    arg.calls = 0U;
    got = t_ctx_make(&ctx, stack, bytes, &entry, &arg);
    if (bytes < (t_u32)T_CTX_STACK_MIN) {
        t_assert((got == T_CTX_BAD_STACK) ? T_TRUE : T_FALSE);
    }
    t_assert(((got == T_CTX_OK) || (got == T_CTX_BAD_STACK)) ? T_TRUE : T_FALSE);
    t_assert(((ctx.sp != NULL) == (got == T_CTX_OK)) ? T_TRUE : T_FALSE);
    t_assert((t_ctx_make(NULL, stack, bytes, &entry, NULL) == T_CTX_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ctx_make(&ctx, NULL, bytes, &entry, NULL) == T_CTX_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ctx_make(&ctx, stack, bytes, NULL, NULL) == T_CTX_BAD_ARG) ? T_TRUE : T_FALSE);

    if (got == T_CTX_OK) {
        t_ctx_t home;

        t_ctx_switch(&home, &ctx);
        t_assert((home.sp == NULL) ? T_TRUE : T_FALSE);
        /* That the other one is stopped now is what the model says, not a result. */
        t_ctx_switch(&home, &ctx);
        t_assert((home.sp == NULL) ? T_TRUE : T_FALSE);
        t_ctx_enter(&ctx);
        t_assert((arg.calls == 1U) ? T_TRUE : T_FALSE);
    }
}

/* One call from outside the coroutine, in any state but RUNNING. */
static void step_outside(t_ctx_coro_t *co)
{
    const t_ctx_coro_state_t before = t_ctx_coro_status(co);

    if (t_nondet_bool() == T_TRUE) {
        t_assert((t_ctx_coro_yield(co) == T_CTX_NOT_RUNNING) ? T_TRUE : T_FALSE);
        t_assert((t_ctx_coro_status(co) == before) ? T_TRUE : T_FALSE);
    } else {
        const t_ctx_status_t got = t_ctx_coro_resume(co);
        const t_ctx_coro_state_t after = t_ctx_coro_status(co);

        t_assert(((got == T_CTX_OK) || (got == T_CTX_DONE)) ? T_TRUE : T_FALSE);
        t_assert(((got == T_CTX_DONE) == (after == T_CTX_CORO_DONE)) ? T_TRUE : T_FALSE);
        t_assert(((got == T_CTX_OK) == (after == T_CTX_CORO_SUSPENDED)) ? T_TRUE : T_FALSE);
        if (before == T_CTX_CORO_DONE) {
            t_assert((got == T_CTX_DONE) ? T_TRUE : T_FALSE);
        }
    }
}

static void check_coro(void)
{
    static const t_ctx_body_t body = { &proof_body };
    static t_u8 stack[T_CTX_STACK_MIN];
    t_ctx_coro_t co;
    struct t_ctx_arg_s arg;
    t_ctx_status_t got;
    t_u32 i;

    arg.ctx = &co.self;
    arg.calls = 0U;
    got = t_ctx_coro_init(&co, stack, (t_u32)T_CTX_STACK_MIN, &body, &arg);
    t_assert((t_ctx_coro_status(&co) == T_CTX_CORO_NEW) ? T_TRUE : T_FALSE);
    if (got != T_CTX_OK) {
        t_assert((got == T_CTX_BAD_STACK) ? T_TRUE : T_FALSE);
        t_assert((t_ctx_coro_resume(&co) == T_CTX_BAD_STACK) ? T_TRUE : T_FALSE);
        return;
    }
    for (i = 0U; i < (t_u32)PROOF_STEPS; ++i) {
        step_outside(&co);
    }

    /* Inside the coroutine: its resume call waits in caller. */
    co.state = T_CTX_CORO_RUNNING;
    co.self.sp = NULL;
    /* SAFETY: a proof only compares sp; no memory is read there. */
    co.caller.sp = (t_u8 *)&co.caller;
    t_assert((t_ctx_coro_resume(&co) == T_CTX_BUSY) ? T_TRUE : T_FALSE);
    t_assert((t_ctx_coro_status(&co) == T_CTX_CORO_RUNNING) ? T_TRUE : T_FALSE);
    if (t_nondet_bool() == T_TRUE) {
        t_assert((t_ctx_coro_yield(&co) == T_CTX_OK) ? T_TRUE : T_FALSE);
        t_assert((co.self.sp == NULL) ? T_TRUE : T_FALSE);
    } else {
        t_ctx_enter(&co.self);
        t_assert((arg.calls == 1U) ? T_TRUE : T_FALSE);
    }
    t_assert((t_ctx_coro_init(NULL, stack, 0U, &body, NULL) == T_CTX_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ctx_coro_init(&co, stack, 0U, NULL, NULL) == T_CTX_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ctx_coro_resume(NULL) == T_CTX_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_ctx_coro_yield(NULL) == T_CTX_BAD_ARG) ? T_TRUE : T_FALSE);
}

int main(void)
{
    if (t_nondet_bool() == T_TRUE) {
        check_make();
    } else {
        check_coro();
    }
    return 0;
}
