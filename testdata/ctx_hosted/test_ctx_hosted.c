/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "ctx_hosted.h"

enum {
    TEST_STACK = 4096
};

int main(void)
{
    static const t_u32 table[CTX_HOSTED_ROWS * CTX_HOSTED_COLS] = { 0U, 5U, 0U, 7U,  0U, 0U,
                                                                    0U, 0U, 9U, 11U, 0U, 13U };
    static const t_u32 want[5] = { 5U, 7U, 9U, 11U, 13U };
    static t_u8 stacks[2][TEST_STACK];
    ctx_hosted_walk_t a;
    ctx_hosted_walk_t b;
    struct t_ctx_arg_s arg_a;
    struct t_ctx_arg_s arg_b;
    t_u32 sum = 0U;
    t_u32 i;

    if ((ctx_hosted_start(&a, &arg_a, table, stacks[0], (t_u32)TEST_STACK) != T_CTX_OK)
        || (ctx_hosted_start(&b, &arg_b, table, stacks[1], (t_u32)TEST_STACK) != T_CTX_OK)) {
        return 1;
    }
    /* b runs one cell ahead of a: neither walk disturbs the other. */
    if (ctx_hosted_next(&b) != T_TRUE) {
        return 2;
    }
    for (i = 0U; i < 5U; ++i) {
        if ((ctx_hosted_next(&a) != T_TRUE) || (a.cell != want[i])) {
            return 3;
        }
        if (ctx_hosted_next(&b) != ((i < 4U) ? T_TRUE : T_FALSE)) {
            return 4;
        }
        sum = t_wrap_add_u32(t_wrap_mul_u32(sum, 31U), a.cell ^ b.cell);
    }
    t_emit_u32("ctx_hosted_sum", sum);
    if ((ctx_hosted_next(&a) != T_FALSE) || (ctx_hosted_next(&a) != T_FALSE)) {
        return 5;
    }
    return (ctx_hosted_start(&a, &arg_a, table, stacks[0], 1U) == T_CTX_BAD_STACK) ? 0 : 6;
}
