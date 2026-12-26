#include <stdio.h>
#include "tartarus.h"

t_u32 t_ctx_fuzz_model(t_u32 seed, t_u32 steps);

/* 20000 random programs of 64 steps over three coroutines (core/t_ctx/fuzz_t_ctx.c). */
int main(void)
{
    t_u32 bad = t_ctx_fuzz_model(914U, 20000U);

    if (bad != 0U) {
        printf("program %lu disagrees with the model\n", (unsigned long)bad);
        return 1;
    }
    return 0;
}
