/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
/*
 * CBMC model of the probe (CP 9.14, formal_models): it loses the row it is told
 * to forget, as the assembly has to. The first probe of the near side starts
 * the other one, which stops for good in its last probe. Whether the assembly
 * does this is what the test shows, on every lane.
 */
#include "ctx_clobber.h"

t_u32 ctx_clobber_probe(ctx_clobber_probe_t *probe)
{
    /* SAFETY: a proof only asks whether sp is NULL; no memory is read there. */
    probe->self->sp = (t_u8 *)probe->self;
    if ((probe->side == 0U) && (probe->which == 0U)) {
        t_ctx_enter(probe->peer);
    }
    if ((probe->which == 0U) || (probe->which > ctx_clobber_rows())) {
        return 0U;
    }
    return 1U << (probe->which - 1U);
}

t_u32 ctx_clobber_rows(void)
{
    return 3U;
}

t_u32 ctx_clobber_shared(void)
{
    return 4U;
}

t_u32 ctx_clobber_misaligned(void)
{
    return 0U;
}

t_u32 ctx_clobber_control(void)
{
    return 0x0F3FU;
}
