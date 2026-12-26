/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_CTX_H
#define T_CTX_H

#include "tartarus.h"

/*
 * Execution contexts on stacks that the caller supplies, and coroutines on
 * top of them (CP 9.14).
 *
 * The switch is cooperative: a context runs until it switches to another one.
 * A context stays on the thread that first ran it. An entry function never
 * returns; it switches away for the last time. A coroutine's body may return.
 *
 * The stack is memory that a stack may lie in: it stays valid and is used for
 * nothing else until the context is abandoned, it has room for the entry
 * function's own need and for the signal or interrupt frames of the target,
 * and some systems want it mapped as a stack. In the 16-bit DOS model it is an
 * object in DGROUP. The slice never allocates one.
 */

/* The smallest stack that t_ctx_make takes: the switch and its first frame. */
enum {
    T_CTX_STACK_MIN = 2048
};

/* Status codes returned by t_ctx operations. */
typedef enum t_ctx_status_e {
    T_CTX_OK,
    T_CTX_BAD_ARG,
    T_CTX_BAD_STACK,
    T_CTX_DONE,
    T_CTX_BUSY,
    T_CTX_NOT_RUNNING
} t_ctx_status_t;

/* Life of a coroutine. */
typedef enum t_ctx_coro_state_e {
    T_CTX_CORO_NEW,
    T_CTX_CORO_SUSPENDED,
    T_CTX_CORO_RUNNING,
    T_CTX_CORO_DONE
} t_ctx_coro_state_t;

/*
 * What an entry or a body gets. The slice only passes the pointer on: the C
 * file that has the entry functions defines this structure with the members
 * it needs, so that no pointer to void has to be converted.
 */
struct t_ctx_arg_s;

struct t_ctx_coro_s;

/* The first function of a context; it never returns. */
typedef struct t_ctx_entry_s {
    void (*const run)(struct t_ctx_arg_s *arg);
} t_ctx_entry_t;

/* The body of a coroutine; when it returns, the coroutine is done. */
typedef struct t_ctx_body_s {
    void (*const run)(struct t_ctx_coro_s *co, struct t_ctx_arg_s *arg);
} t_ctx_body_t;

/*
 * One context, owned by the caller. The assembly reads and writes the first
 * three members, so their order is fixed. sp is NULL while the context runs,
 * when it has ended, and before it was made. coro is NULL for a context that
 * is no coroutine's.
 */
typedef struct t_ctx_s {
    t_u8 *sp;
    t_u8 *low;
    t_u32 bytes;
    const t_ctx_entry_t *entry;
    struct t_ctx_arg_s *arg;
    struct t_ctx_coro_s *coro;
} t_ctx_t;

/* One coroutine, owned by the caller. */
typedef struct t_ctx_coro_s {
    t_ctx_t self;
    t_ctx_t caller;
    const t_ctx_body_t *body;
    t_ctx_coro_state_t state;
} t_ctx_coro_t;

/* Prepare ctx to run entry->run(arg) on the given stack at the first switch to it. */
t_ctx_status_t t_ctx_make(t_ctx_t *ctx, t_u8 *stack, t_u32 stack_bytes,
                          const t_ctx_entry_t *entry, struct t_ctx_arg_s *arg);

/* Stop the running context in from and go on with to; returns when something switches back. */
void t_ctx_switch(t_ctx_t *from, t_ctx_t *to);

/*
 * Prepare co to run body->run(co, arg) on the given stack at the first resume.
 * co may hold anything before, so a coroutine that runs or is suspended is not
 * noticed: it is forgotten, and the caller answers for that.
 */
t_ctx_status_t t_ctx_coro_init(t_ctx_coro_t *co, t_u8 *stack, t_u32 stack_bytes,
                               const t_ctx_body_t *body, struct t_ctx_arg_s *arg);

/*
 * Run co until it yields (T_CTX_OK) or its body has returned (T_CTX_DONE, also
 * for every later call). A coroutine that runs is refused with T_CTX_BUSY: it
 * cannot resume itself, nor a coroutine that waits for it. T_CTX_BAD_STACK is
 * for one whose t_ctx_coro_init refused the stack, T_CTX_BAD_ARG for NULL.
 */
t_ctx_status_t t_ctx_coro_resume(t_ctx_coro_t *co);

/*
 * Go back to the resume call that runs co; returns T_CTX_OK at the next
 * resume, T_CTX_NOT_RUNNING at once when co does not run, and T_CTX_BAD_ARG for
 * NULL. Called deeper, from a coroutine that co resumed, it suspends all of
 * them together.
 */
t_ctx_status_t t_ctx_coro_yield(t_ctx_coro_t *co);

/* Return the state of co; co points to a coroutine that was initialized. */
t_ctx_coro_state_t t_ctx_coro_status(const t_ctx_coro_t *co);

/* Assembly: store the running context in from, load to, and return in it. */
void t_ctx_swap(t_ctx_t *from, t_ctx_t *to);

/* Assembly: build the first frame of ctx; T_FALSE when its stack cannot be one here. */
t_bool t_ctx_frame(t_ctx_t *ctx);

/* Run ctx from its beginning on the stack in use: the frame of t_ctx_frame calls it. */
void t_ctx_enter(t_ctx_t *ctx);

#endif /* T_CTX_H */
