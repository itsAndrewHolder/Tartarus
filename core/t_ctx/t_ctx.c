/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_ctx.h"

/* Fill ctx and build its first frame; entry or coro says what it runs. */
static t_ctx_status_t ctx_prepare(t_ctx_t *ctx, t_u8 *stack, t_u32 stack_bytes)
{
    t_assert(((ctx != NULL) && (stack != NULL)) ? T_TRUE : T_FALSE);
    ctx->sp = NULL;
    ctx->low = stack;
    ctx->bytes = stack_bytes;
    if (stack_bytes < (t_u32)T_CTX_STACK_MIN) {
        return T_CTX_BAD_STACK;
    }
    return (t_ctx_frame(ctx) == T_TRUE) ? T_CTX_OK : T_CTX_BAD_STACK;
}

/* Run the body of a coroutine, then leave its stack for good. */
static void coro_run(t_ctx_coro_t *co)
{
    t_ctx_t gone = { NULL, NULL, 0U, NULL, NULL, NULL };

    co->body->run(co, co->self.arg);
    /* self.sp stays NULL, which tells the resume call that nothing is left. */
    t_ctx_switch(&gone, &co->caller);
}

t_ctx_status_t t_ctx_make(t_ctx_t *ctx, t_u8 *stack, t_u32 stack_bytes,
                          const t_ctx_entry_t *entry, struct t_ctx_arg_s *arg)
{
    if ((ctx == NULL) || (stack == NULL) || (entry == NULL)) {
        return T_CTX_BAD_ARG;
    }
    ctx->entry = entry;
    ctx->arg = arg;
    ctx->coro = NULL;
    return ctx_prepare(ctx, stack, stack_bytes);
}

void t_ctx_switch(t_ctx_t *from, t_ctx_t *to)
{
    t_assert(((from != NULL) && (to != NULL)) ? T_TRUE : T_FALSE);
    t_assert(((from != to) && (to->sp != NULL)) ? T_TRUE : T_FALSE);
    /* Written here first: a sanitizer does not see what the assembly stores. */
    from->sp = NULL;
    t_ctx_swap(from, to);
    /* Something switched back: from runs again. */
    from->sp = NULL;
}

void t_ctx_enter(t_ctx_t *ctx)
{
    t_assert((ctx != NULL) ? T_TRUE : T_FALSE);
    if (ctx == NULL) {
        return;
    }
    ctx->sp = NULL;
    if (ctx->coro != NULL) {
        coro_run(ctx->coro);
    } else {
        ctx->entry->run(ctx->arg);
        /* An entry that returns has nowhere to go. */
        t_assert((ctx->sp != NULL) ? T_TRUE : T_FALSE);
    }
}

t_ctx_status_t t_ctx_coro_init(t_ctx_coro_t *co, t_u8 *stack, t_u32 stack_bytes,
                               const t_ctx_body_t *body, struct t_ctx_arg_s *arg)
{
    if ((co == NULL) || (stack == NULL) || (body == NULL)) {
        return T_CTX_BAD_ARG;
    }
    co->caller.sp = NULL;
    co->body = body;
    co->state = T_CTX_CORO_NEW;
    co->self.entry = NULL;
    co->self.arg = arg;
    co->self.coro = co;
    t_assert((co->self.coro->body == body) ? T_TRUE : T_FALSE);
    return ctx_prepare(&co->self, stack, stack_bytes);
}

t_ctx_status_t t_ctx_coro_resume(t_ctx_coro_t *co)
{
    if (co == NULL) {
        return T_CTX_BAD_ARG;
    }
    if (co->state == T_CTX_CORO_DONE) {
        return T_CTX_DONE;
    }
    if (co->state == T_CTX_CORO_RUNNING) {
        return T_CTX_BUSY;
    }
    if (co->self.sp == NULL) {
        return T_CTX_BAD_STACK;
    }
    co->state = T_CTX_CORO_RUNNING;
    t_ctx_switch(&co->caller, &co->self);
    t_assert((co->state == T_CTX_CORO_RUNNING) ? T_TRUE : T_FALSE);
    co->state = (co->self.sp == NULL) ? T_CTX_CORO_DONE : T_CTX_CORO_SUSPENDED;
    return (co->state == T_CTX_CORO_DONE) ? T_CTX_DONE : T_CTX_OK;
}

t_ctx_status_t t_ctx_coro_yield(t_ctx_coro_t *co)
{
    if (co == NULL) {
        return T_CTX_BAD_ARG;
    }
    if (co->state != T_CTX_CORO_RUNNING) {
        return T_CTX_NOT_RUNNING;
    }
    t_ctx_switch(&co->self, &co->caller);
    return T_CTX_OK;
}

t_ctx_coro_state_t t_ctx_coro_status(const t_ctx_coro_t *co)
{
    t_assert((co != NULL) ? T_TRUE : T_FALSE);
    return (co != NULL) ? co->state : T_CTX_CORO_DONE;
}
