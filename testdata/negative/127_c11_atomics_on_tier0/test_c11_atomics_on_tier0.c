/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "c11_atomics_on_tier0.h"

int main(void) {
    t_u32 r = c11_atomics_on_tier0_run(1U);
    t_assert(r == 1U);
    t_emit_u32("r", r);
    return 0;
}
