/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "ctx_clobber.h"

enum {
    TEST_STACK = 4096,
    TEST_SHIFTS = 16, /* the widest alignment of a stack in arch/abi/conventions.json */
    TEST_FILL = 0x5A
};

/* Two contexts that look once with the real switch. */
struct t_ctx_arg_s {
    t_ctx_t near_side;
    t_ctx_t far_side;
    t_u32 lost;
};

static void far_run(struct t_ctx_arg_s *arg)
{
    ctx_clobber_probe_t probe;

    probe.self = &arg->far_side;
    probe.peer = &arg->near_side;
    probe.which = 0U;
    probe.side = 1U;
    arg->lost = ctx_clobber_probe(&probe);
    t_ctx_switch(&arg->far_side, &arg->near_side);
}

/* A look, and then a plain switch into a context that stopped in one. */
static t_i32 test_probe(t_u8 *stack)
{
    static const t_ctx_entry_t entry = { &far_run };
    struct t_ctx_arg_s arg;
    ctx_clobber_probe_t probe;

    arg.lost = 1U;
    if (t_ctx_make(&arg.far_side, stack, (t_u32)TEST_STACK, &entry, &arg) != T_CTX_OK) {
        return 1;
    }
    probe.self = &arg.near_side;
    probe.peer = &arg.far_side;
    probe.which = 0U;
    probe.side = 0U;
    if (ctx_clobber_probe(&probe) != 0U) {
        return 2;
    }
    t_ctx_switch(&arg.near_side, &arg.far_side);
    return (arg.lost == 0U) ? 0 : 3;
}

/*
 * A new context on a stack that begins and ends at any address, with old bytes
 * in it: what t_ctx_frame forgets to write is then not zero by luck.
 */
static t_i32 test_starts(t_u8 *memory)
{
    t_u32 shift;

    for (shift = 0U; shift < (t_u32)TEST_SHIFTS; ++shift) {
        ctx_clobber_loss_t loss;
        t_u32 i;

        for (i = 0U; i < ((t_u32)TEST_STACK + (t_u32)TEST_SHIFTS); ++i) {
            memory[i] = (t_u8)TEST_FILL;
        }
        if (ctx_clobber_look(&loss, &memory[shift], (t_u32)TEST_STACK, 0U) != T_CTX_OK) {
            return 1;
        }
        if ((loss.here != 0U) || (loss.there != 0U)) {
            return 2;
        }
        if ((loss.misaligned != 0U) || (loss.control != 0U)) {
            return 3;
        }
    }
    return 0;
}

int main(void)
{
    static t_u8 stack[TEST_STACK + TEST_SHIFTS];
    const t_u32 last = ctx_clobber_rows();
    const t_u32 control = ctx_clobber_control();
    ctx_clobber_loss_t loss;
    t_u32 bit;
    t_u32 wrong;

    if ((ctx_clobber_misaligned() != 0U) || (last == 0U)) {
        return 1; /* the probe itself is wrong about this lane */
    }
    bit = 1U << (last - 1U);
    if (test_probe(stack) != 0) {
        return 2;
    }
    if (test_starts(stack) != 0) {
        return 3;
    }
    if ((ctx_clobber_look(&loss, stack, (t_u32)TEST_STACK, last) != T_CTX_OK)
        || (loss.here != bit) || (loss.there != bit)) {
        return 4;
    }
    /* No row has the number after the last: a probe that reports one is wrong. */
    if ((ctx_clobber_look(&loss, stack, (t_u32)TEST_STACK, last + 1U) != T_CTX_OK)
        || ((loss.here | loss.there) != 0U)) {
        return 7;
    }
    if (ctx_clobber_look(&loss, stack, 1U, 0U) != T_CTX_BAD_STACK) {
        return 5;
    }
    wrong = ctx_clobber_all(stack, (t_u32)TEST_STACK, 0U);
    t_emit_u32("ctx_clobber_wrong", wrong);
    if (ctx_clobber_control() != control) {
        return 8; /* the probes did not give the caller its own words back */
    }
    return (wrong == 0U) ? 0 : 6;
}
