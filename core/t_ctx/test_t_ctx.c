/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_ctx.h"

/*
 * Every stack here is TEST_STACK bytes: T_CTX_STACK_MIN for the switch and
 * TEST_BODY for the entry function, which is the stack_budget of tartarus.json;
 * L1 checks the worst case of every entry against that budget
 * (TestCtxStackFitsBudget keeps the two numbers equal).
 */
enum {
    TEST_BODY = 2048,
    TEST_STACK = T_CTX_STACK_MIN + TEST_BODY,
    TEST_GUARD = 16,
    TEST_HALF = 20000,
    TEST_FILL = 0xA5,
    TEST_ROUNDS = 1000,
    TEST_ITEMS = 100
};

/* A stack between two guards. */
typedef struct test_stack_s {
    t_u8 below[TEST_GUARD];
    t_u8 bytes[TEST_STACK];
    t_u8 above[TEST_GUARD];
} test_stack_t;

/* What the entries and bodies of this file share. */
struct t_ctx_arg_s {
    t_ctx_t home; /* two contexts that give one value to each other */
    t_ctx_t left;
    t_ctx_t right;
    t_u32 value; /* what a generator hands out, too */
    t_u32 rounds;
    t_u32 trace;
    t_ctx_coro_t outer; /* a coroutine that drives another one */
    t_ctx_coro_t inner;
    test_stack_t *inner_stack;
    t_u32 steps;
    t_ctx_status_t busy;
};

/* Nothing has happened yet. The contexts are filled by the calls under test. */
static void arg_clear(struct t_ctx_arg_s *arg)
{
    arg->home.sp = NULL; /* test_parts leaves it without t_ctx_switch */
    arg->value = 0U;
    arg->rounds = 0U;
    arg->trace = 0U;
    arg->inner_stack = NULL;
    arg->steps = 0U;
    arg->busy = T_CTX_OK;
}

static void guard_stack(test_stack_t *s)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)TEST_GUARD; ++i) {
        s->below[i] = (t_u8)TEST_FILL;
        s->above[i] = (t_u8)TEST_FILL;
    }
}

static t_bool guards_whole(const test_stack_t *s)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)TEST_GUARD; ++i) {
        if ((s->below[i] != (t_u8)TEST_FILL) || (s->above[i] != (t_u8)TEST_FILL)) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static void left_run(struct t_ctx_arg_s *arg)
{
    while (arg->rounds < (t_u32)TEST_ROUNDS) {
        arg->value = t_wrap_add_u32(t_wrap_mul_u32(arg->value, (t_u32)1664525UL), 1U);
        arg->rounds += 1U;
        t_ctx_switch(&arg->left, &arg->right);
    }
    t_ctx_switch(&arg->left, &arg->home);
}

static void right_run(struct t_ctx_arg_s *arg)
{
    while (arg->rounds <= (t_u32)TEST_ROUNDS) {
        arg->trace = t_wrap_add_u32(t_wrap_mul_u32(arg->trace, 31U), arg->value);
        arg->value ^= arg->rounds;
        t_ctx_switch(&arg->right, &arg->left);
    }
}

/* Two contexts exchange TEST_ROUNDS values; the trace is the same on every lane. */
static t_i32 test_ping_pong(test_stack_t *a, test_stack_t *b)
{
    static const t_ctx_entry_t left = { &left_run };
    static const t_ctx_entry_t right = { &right_run };
    struct t_ctx_arg_s p;

    arg_clear(&p);
    p.value = 7U;
    if ((t_ctx_make(&p.left, a->bytes, (t_u32)TEST_STACK, &left, &p) != T_CTX_OK)
        || (t_ctx_make(&p.right, b->bytes, (t_u32)TEST_STACK, &right, &p) != T_CTX_OK)) {
        return 1;
    }
    t_ctx_switch(&p.home, &p.left);
    t_emit_u32("ctx_rounds", p.rounds);
    t_emit_u32("ctx_value", p.value);
    t_emit_u32("ctx_trace", p.trace);
    if ((p.rounds != (t_u32)TEST_ROUNDS) || (p.home.sp != NULL) || (p.right.sp == NULL)) {
        return 2;
    }
    return 0;
}

static void gen_run(t_ctx_coro_t *co, struct t_ctx_arg_s *arg)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)TEST_ITEMS; ++i) {
        arg->value = i;
        if (i == 5U) {
            arg->busy = t_ctx_coro_resume(co); /* a coroutine cannot resume itself */
        }
        if (t_ctx_coro_yield(co) != T_CTX_OK) {
            return;
        }
    }
}

/* A generator yields 0 to 99 in order, then it is done for good. */
static t_i32 test_generator(test_stack_t *a)
{
    static const t_ctx_body_t body = { &gen_run };
    struct t_ctx_arg_s g;
    t_ctx_coro_t co;
    t_u32 sum = 0U;
    t_u32 i;

    arg_clear(&g);
    if (t_ctx_coro_init(&co, a->bytes, (t_u32)TEST_STACK, &body, &g) != T_CTX_OK) {
        return 1;
    }
    if ((t_ctx_coro_status(&co) != T_CTX_CORO_NEW)
        || (t_ctx_coro_yield(&co) != T_CTX_NOT_RUNNING)) {
        return 2;
    }
    for (i = 0U; i < (t_u32)TEST_ITEMS; ++i) {
        if ((t_ctx_coro_resume(&co) != T_CTX_OK) || (g.value != i)
            || (t_ctx_coro_status(&co) != T_CTX_CORO_SUSPENDED)) {
            return 3;
        }
        sum = t_wrap_add_u32(t_wrap_mul_u32(sum, 33U), g.value);
    }
    t_emit_u32("ctx_generator", sum);
    if ((g.busy != T_CTX_BUSY) || (t_ctx_coro_yield(&co) != T_CTX_NOT_RUNNING)) {
        return 4;
    }
    if ((t_ctx_coro_resume(&co) != T_CTX_DONE) || (t_ctx_coro_status(&co) != T_CTX_CORO_DONE)) {
        return 5;
    }
    /* Resumed after its end, it says so again and runs nothing. */
    g.value = (t_u32)TEST_FILL;
    if ((t_ctx_coro_resume(&co) != T_CTX_DONE) || (g.value != (t_u32)TEST_FILL)
        || (t_ctx_coro_yield(&co) != T_CTX_NOT_RUNNING)) {
        return 6;
    }
    return 0;
}

static void inner_run(t_ctx_coro_t *co, struct t_ctx_arg_s *arg)
{
    arg->steps += 1U;
    (void)t_ctx_coro_yield(co); /* back to outer_run */
    arg->steps += 10U;
    arg->busy = t_ctx_coro_resume(&arg->outer); /* it waits for this one */
    (void)t_ctx_coro_yield(&arg->outer); /* both stop; back to test_nested */
    arg->steps += 100U;
}

static void outer_run(t_ctx_coro_t *co, struct t_ctx_arg_s *arg)
{
    static const t_ctx_body_t body = { &inner_run };

    (void)co;
    if (t_ctx_coro_init(&arg->inner, arg->inner_stack->bytes, (t_u32)TEST_STACK, &body, arg)
        != T_CTX_OK) {
        return;
    }
    while (t_ctx_coro_resume(&arg->inner) == T_CTX_OK) {
        arg->steps += 1000U;
    }
}

/* A coroutine inside a coroutine; the inner one suspends the outer one with it. */
static t_i32 test_nested(test_stack_t *a, test_stack_t *b)
{
    static const t_ctx_body_t body = { &outer_run };
    struct t_ctx_arg_s n;

    arg_clear(&n);
    n.inner_stack = b;
    if (t_ctx_coro_init(&n.outer, a->bytes, (t_u32)TEST_STACK, &body, &n) != T_CTX_OK) {
        return 1;
    }
    if ((t_ctx_coro_resume(&n.outer) != T_CTX_OK) || (n.steps != 1011U) || (n.busy != T_CTX_BUSY)) {
        return 2;
    }
    if ((t_ctx_coro_status(&n.inner) != T_CTX_CORO_RUNNING)
        || (t_ctx_coro_resume(&n.inner) != T_CTX_BUSY)) {
        return 3;
    }
    if ((t_ctx_coro_resume(&n.outer) != T_CTX_DONE) || (n.steps != 1111U)
        || (t_ctx_coro_status(&n.inner) != T_CTX_CORO_DONE)) {
        return 4;
    }
    return 0;
}

/* Runs on the stack of left, which has already left its own entry. */
static void parts_second(struct t_ctx_arg_s *arg)
{
    arg->steps += 10U;
    t_ctx_switch(&arg->right, &arg->home);
}

static void parts_first(struct t_ctx_arg_s *arg)
{
    arg->steps += 1U;
    t_ctx_enter(&arg->right);
}

/* The parts that t_ctx_make and t_ctx_switch are made of, one by one. */
static t_i32 test_parts(test_stack_t *a, test_stack_t *b)
{
    static const t_ctx_entry_t first = { &parts_first };
    static const t_ctx_entry_t second = { &parts_second };
    struct t_ctx_arg_s p;

    arg_clear(&p);
    if ((t_ctx_make(&p.left, a->bytes, (t_u32)TEST_STACK, &first, &p) != T_CTX_OK)
        || (t_ctx_make(&p.right, b->bytes, (t_u32)TEST_STACK, &second, &p) != T_CTX_OK)) {
        return 1;
    }
    p.left.sp = NULL;
    if ((t_ctx_frame(&p.left) != T_TRUE) || (p.left.sp == NULL)) {
        return 2;
    }
    t_ctx_swap(&p.home, &p.left);
    if ((p.steps != 11U) || (p.left.sp != NULL) || (p.right.sp == NULL)) {
        return 3;
    }
    return 0;
}

/*
 * An object of 40000 bytes has a segment of its own in the 16-bit DOS model,
 * where a stack has to be in DGROUP: it is refused there, and any stack that is
 * taken has to work.
 */
static t_i32 test_large_object(void)
{
    static const t_ctx_entry_t second = { &parts_second };
    static t_u8 large[2][TEST_HALF];
    struct t_ctx_arg_s p;
    t_ctx_status_t got;

    arg_clear(&p);
    got = t_ctx_make(&p.right, large[0], (t_u32)TEST_STACK, &second, &p);
    if (got == T_CTX_BAD_STACK) {
        return (p.right.sp == NULL) ? 0 : 1;
    }
    if (got != T_CTX_OK) {
        return 2;
    }
    t_ctx_switch(&p.home, &p.right);
    return (p.steps == 10U) ? 0 : 3;
}

/* What the calls refuse. */
static t_i32 test_refused(test_stack_t *a)
{
    static const t_ctx_entry_t entry = { &left_run };
    static const t_ctx_body_t body = { &gen_run };
    t_ctx_t ctx;
    t_ctx_coro_t co;
    t_u8 *stack = a->bytes;
    t_u32 bytes = (t_u32)TEST_STACK;

    if ((t_ctx_make(NULL, stack, bytes, &entry, NULL) != T_CTX_BAD_ARG)
        || (t_ctx_make(&ctx, NULL, bytes, &entry, NULL) != T_CTX_BAD_ARG)
        || (t_ctx_make(&ctx, stack, bytes, NULL, NULL) != T_CTX_BAD_ARG)) {
        return 1;
    }
    if ((t_ctx_make(&ctx, stack, (t_u32)T_CTX_STACK_MIN - 1U, &entry, NULL) != T_CTX_BAD_STACK)
        || (ctx.sp != NULL)
        || (t_ctx_make(&ctx, stack, (t_u32)T_CTX_STACK_MIN, &entry, NULL) != T_CTX_OK)
        || (ctx.sp == NULL)) {
        return 2;
    }
    if ((t_ctx_coro_init(NULL, stack, bytes, &body, NULL) != T_CTX_BAD_ARG)
        || (t_ctx_coro_init(&co, stack, bytes, NULL, NULL) != T_CTX_BAD_ARG)
        || (t_ctx_coro_resume(NULL) != T_CTX_BAD_ARG)
        || (t_ctx_coro_yield(NULL) != T_CTX_BAD_ARG)) {
        return 3;
    }
    if ((t_ctx_coro_init(&co, stack, 1U, &body, NULL) != T_CTX_BAD_STACK)
        || (t_ctx_coro_resume(&co) != T_CTX_BAD_STACK)
        || (t_ctx_coro_status(&co) != T_CTX_CORO_NEW)) {
        return 4;
    }
    return 0;
}

int main(void)
{
    static test_stack_t stacks[2];
    t_i32 rc;

    guard_stack(&stacks[0]);
    guard_stack(&stacks[1]);
    rc = test_refused(&stacks[0]);
    if (rc != 0) {
        return (int)rc;
    }
    rc = test_ping_pong(&stacks[0], &stacks[1]);
    if (rc != 0) {
        return 10 + (int)rc;
    }
    rc = test_generator(&stacks[0]);
    if (rc != 0) {
        return 20 + (int)rc;
    }
    rc = test_nested(&stacks[0], &stacks[1]);
    if (rc != 0) {
        return 30 + (int)rc;
    }
    rc = test_parts(&stacks[0], &stacks[1]);
    if (rc != 0) {
        return 50 + (int)rc;
    }
    rc = test_large_object();
    if (rc != 0) {
        return 60 + (int)rc;
    }
    if (!guards_whole(&stacks[0]) || !guards_whole(&stacks[1])) {
        return 40;
    }
    /* The look at the guards sees one byte that is not theirs, at either end. */
    stacks[0].below[0] = 0U;
    stacks[1].above[TEST_GUARD - 1] = 0U;
    if (guards_whole(&stacks[0]) || guards_whole(&stacks[1])) {
        return 41;
    }
    return 0;
}
