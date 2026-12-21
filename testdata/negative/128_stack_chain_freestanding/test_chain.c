/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "stack_chain_fs.h"

int main(void)
{
    t_u32 v;

    v = stack_chain_fs_entry(1U);
    t_assert(v > 0U);
    return 0;
}
