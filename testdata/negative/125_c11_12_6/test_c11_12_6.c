/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Direct access to atomic struct and union members" */
// C11 fixture
#include "c11_12_6.h"

int main(void) {
    t_u32 r = c11_12_6_run(1U);
    t_assert(r == 1U);
    t_emit_u32("r", r);
    return 0;
}
