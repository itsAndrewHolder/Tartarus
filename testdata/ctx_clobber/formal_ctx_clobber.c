/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "ctx_clobber.h"

/*
 * CBMC proof that a look answers a status of t_ctx_make or what the probe said
 * (CP 9.14). The probe is a C model here (ctx_clobber_cbmc.c).
 */
int main(void)
{
    static t_u8 stack[T_CTX_STACK_MIN];
    ctx_clobber_loss_t loss;
    t_u32 row = t_nondet_u32();
    t_ctx_status_t got;

    t_assume((row <= ctx_clobber_rows()) ? T_TRUE : T_FALSE);
    got = ctx_clobber_look(&loss, stack, (t_u32)T_CTX_STACK_MIN, row);
    t_assert(((got == T_CTX_OK) || (got == T_CTX_BAD_STACK)) ? T_TRUE : T_FALSE);
    if (got == T_CTX_OK) {
        t_assert((loss.here == ((row == 0U) ? 0U : (1U << (row - 1U)))) ? T_TRUE : T_FALSE);
        t_assert(((loss.misaligned == 0U) && (loss.control == 0U)) ? T_TRUE : T_FALSE);
    }
    t_assert((ctx_clobber_all(stack, 0U, ctx_clobber_shared()) == (ctx_clobber_rows() + 1U))
                 ? T_TRUE
                 : T_FALSE);
    return 0;
}
