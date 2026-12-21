/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "stack_ok_fs.h"

int main(void)
{
    t_u32 leaf_v;
    t_u32 entry_v;

    leaf_v = stack_ok_fs_leaf(2U);
    entry_v = stack_ok_fs_entry(1U);
    t_assert(leaf_v == 6U);
    t_assert(entry_v == 9U);
    return 0;
}
