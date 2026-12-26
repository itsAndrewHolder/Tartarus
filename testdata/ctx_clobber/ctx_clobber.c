/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "ctx_clobber.h"

enum {
    CTX_CLOBBER_TURNS = 3
};

/* The two contexts and what the other side finds. */
struct t_ctx_arg_s {
    t_ctx_t here;
    t_ctx_t there;
    t_u32 row;
    t_u32 lost;
    t_u32 misaligned;
    t_u32 control;
};

/*
 * The other side. Each turn ends in the probe, and the last one never comes
 * back. A forgetful switch damages registers only between two probes, so this
 * C code never runs with a register that was lost.
 */
static void there_run(struct t_ctx_arg_s *arg)
{
    ctx_clobber_probe_t probe;
    t_u32 i;

    arg->control = ctx_clobber_control();
    t_assert((arg->there.sp == NULL) ? T_TRUE : T_FALSE);
    arg->misaligned = ctx_clobber_misaligned();
    probe.self = &arg->there;
    probe.peer = &arg->here;
    probe.side = 1U;
    for (i = 0U; i < (t_u32)CTX_CLOBBER_TURNS; ++i) {
        probe.which = arg->row;
        arg->lost = ctx_clobber_probe(&probe);
    }
}

t_ctx_status_t ctx_clobber_look(ctx_clobber_loss_t *out, t_u8 *stack, t_u32 stack_bytes,
                                t_u32 row)
{
    static const t_ctx_entry_t there = { &there_run };
    struct t_ctx_arg_s arg;
    const t_u32 control = ctx_clobber_control();
    ctx_clobber_probe_t probe;
    t_ctx_status_t got;
    t_u32 first;

    t_assert(((out != NULL) && (stack != NULL)) ? T_TRUE : T_FALSE);
    arg.row = 0U;
    arg.lost = 0U;
    arg.misaligned = 0U;
    arg.control = 0U;
    got = t_ctx_make(&arg.there, stack, stack_bytes, &there, &arg);
    if (got != T_CTX_OK) {
        return got;
    }
    probe.self = &arg.here;
    probe.peer = &arg.there;
    probe.side = 0U;
    /* The real switch starts the other side; the next two leave and enter with row. */
    probe.which = 0U;
    first = ctx_clobber_probe(&probe);
    arg.row = row;
    probe.which = row;
    (void)ctx_clobber_probe(&probe);
    out->here = first | ctx_clobber_probe(&probe);
    out->there = arg.lost;
    out->misaligned = arg.misaligned;
    out->control = arg.control ^ control;
    return T_CTX_OK;
}

t_u32 ctx_clobber_all(t_u8 *stack, t_u32 stack_bytes, t_u32 ignore)
{
    const t_u32 rows = ctx_clobber_rows();
    ctx_clobber_loss_t loss;
    t_u32 wrong = 0U;
    t_u32 want = 0U;
    t_u32 row;

    t_assert(((rows > 0U) && (rows <= 16U)) ? T_TRUE : T_FALSE);
    for (row = 0U; row <= rows; ++row) {
        if (ctx_clobber_look(&loss, stack, stack_bytes, row) != T_CTX_OK) {
            wrong += 1U;
        } else if (((((loss.here ^ want) | (loss.there ^ want)) & ~ignore) != 0U)
                   || (loss.misaligned != 0U) || (loss.control != 0U)) {
            wrong += 1U;
        } else {
            /* This look saw what it had to. */
        }
        want = (row == 0U) ? 1U : (want << 1);
    }
    return wrong;
}
