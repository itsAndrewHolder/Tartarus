/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "atomic_unordered.h"

int main(void)
{
    t_u32 got = atomic_unordered_run(21U);

    t_assert((got == 42U) ? T_TRUE : T_FALSE);
    t_emit_u32("atomic_unordered_run_21", got);
    return (got == 42U) ? 0 : 1;
}
