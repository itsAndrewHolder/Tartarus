/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_ctx.h"

/*
 * Random programs of resume and yield over three coroutines, against a model
 * that knows only the header: the state of each coroutine and who resumed whom.
 * Every byte is one step of the coroutine that runs then, or of the caller:
 * resume one of the three, yield, or end the body.
 */

enum {
    FUZZ_CO = 3,
    FUZZ_STACK = 65536,
    FUZZ_OUT = 3 /* nobody: the program itself runs */
};

struct t_ctx_arg_s {
    t_ctx_coro_t co[FUZZ_CO];
    t_u32 model[FUZZ_CO];     /* a t_ctx_coro_state_t of each */
    t_u32 resumed_by[FUZZ_CO];
    t_u32 now;                /* who runs, by the model */
    const t_u8 *data;
    size_t size;
    size_t at;
    t_bool bad;
};

t_u32 t_ctx_fuzz_model(t_u32 seed, t_u32 steps);
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

static void expect(struct t_ctx_arg_s *r, t_bool ok)
{
    if (!ok) {
        r->bad = T_TRUE;
    }
}

/* Resume coroutine who, and compare what comes back with the model. */
static void do_resume(struct t_ctx_arg_s *r, t_u32 who)
{
    const t_u32 me = r->now;
    const t_u32 state = r->model[who];
    t_ctx_status_t got;

    if (state == (t_u32)T_CTX_CORO_DONE) {
        expect(r, (t_ctx_coro_resume(&r->co[who]) == T_CTX_DONE) ? T_TRUE : T_FALSE);
    } else if (state == (t_u32)T_CTX_CORO_RUNNING) {
        expect(r, (t_ctx_coro_resume(&r->co[who]) == T_CTX_BUSY) ? T_TRUE : T_FALSE);
    } else {
        r->model[who] = (t_u32)T_CTX_CORO_RUNNING;
        r->resumed_by[who] = me;
        r->now = who;
        got = t_ctx_coro_resume(&r->co[who]);
        /* The body set the model before it came back. */
        expect(r, (r->now == me) ? T_TRUE : T_FALSE);
        expect(r, ((got == T_CTX_DONE) == (r->model[who] == (t_u32)T_CTX_CORO_DONE)) ? T_TRUE
                                                                                      : T_FALSE);
    }
    expect(r, ((t_u32)t_ctx_coro_status(&r->co[who]) == r->model[who]) ? T_TRUE : T_FALSE);
}

/* Take steps until the input ends (T_FALSE) or a step ends the body (T_TRUE). */
static t_bool run_steps(struct t_ctx_arg_s *r, t_u32 me)
{
    while (r->at < r->size) {
        const t_u32 op = (t_u32)r->data[r->at] & 7U;

        r->at += 1U;
        if (op < (t_u32)FUZZ_CO) {
            do_resume(r, op);
        } else if (me == (t_u32)FUZZ_OUT) {
            const t_u32 who = op % (t_u32)FUZZ_CO;

            if (r->model[who] != (t_u32)T_CTX_CORO_RUNNING) {
                expect(r, (t_ctx_coro_yield(&r->co[who]) == T_CTX_NOT_RUNNING) ? T_TRUE : T_FALSE);
            }
        } else if (op == 7U) {
            return T_TRUE;
        } else {
            r->model[me] = (t_u32)T_CTX_CORO_SUSPENDED;
            r->now = r->resumed_by[me];
            expect(r, (t_ctx_coro_yield(&r->co[me]) == T_CTX_OK) ? T_TRUE : T_FALSE);
            expect(r, (r->now == me) ? T_TRUE : T_FALSE);
        }
    }
    return T_FALSE;
}

static void fuzz_body(t_ctx_coro_t *co, struct t_ctx_arg_s *r)
{
    const t_u32 me = r->now;

    expect(r, (co == &r->co[me]) ? T_TRUE : T_FALSE);
    (void)run_steps(r, me);
    r->model[me] = (t_u32)T_CTX_CORO_DONE;
    r->now = r->resumed_by[me];
}

static t_i32 run_trial(const t_u8 *data, size_t size)
{
    static const t_ctx_body_t body = { &fuzz_body };
    static t_u8 stacks[FUZZ_CO][FUZZ_STACK];
    static struct t_ctx_arg_s r;
    t_u32 i;

    if (data == NULL) {
        return 0;
    }
    r.now = (t_u32)FUZZ_OUT;
    r.data = data;
    r.size = size;
    r.at = 0U;
    r.bad = T_FALSE;
    for (i = 0U; i < (t_u32)FUZZ_CO; ++i) {
        r.model[i] = (t_u32)T_CTX_CORO_NEW;
        r.resumed_by[i] = (t_u32)FUZZ_OUT;
        if (t_ctx_coro_init(&r.co[i], stacks[i], (t_u32)FUZZ_STACK, &body, &r) != T_CTX_OK) {
            return 1;
        }
    }
    (void)run_steps(&r, (t_u32)FUZZ_OUT);
    /* Let every coroutine come to its end: the input is used up. */
    for (i = 0U; i < (t_u32)FUZZ_CO; ++i) {
        do_resume(&r, i);
        expect(&r, (t_ctx_coro_status(&r.co[i]) == T_CTX_CORO_DONE) ? T_TRUE : T_FALSE);
    }
    return r.bad ? 2 : 0;
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_i32 rc = run_trial(data, size);

    t_assert((rc == 0) ? T_TRUE : T_FALSE);
    return 0;
}

t_u32 t_ctx_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_u32 state = seed;
    t_u32 i;
    t_u8 buf[64];

    for (i = 0U; i < steps; ++i) {
        t_u32 j;

        for (j = 0U; j < 64U; ++j) {
            state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                                   (t_u32)1013904223UL);
            buf[j] = (t_u8)((state >> 16U) & 0xFFU);
        }
        if (run_trial(buf, 64U) != 0) {
            return i + 1U;
        }
    }
    return 0U;
}
