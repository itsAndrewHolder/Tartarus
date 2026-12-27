/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "d4_13.h"

static void idle(t_threads_ctx_t *ctx)
{
    t_assert((ctx != NULL) ? T_TRUE : T_FALSE);
}

int main(void)
{
    static t_threads_pool_t pool;
    static const t_threads_entry_t entry = { &idle };

    t_assert(d4_13_both(&pool, entry, entry) != T_THREADS_OK);
    return 0;
}
