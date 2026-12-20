/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 Rule 22.14 negative fixture" */
// C11 fixture
#include "c11_22_14.h"

int main(void) {
    t_u32 r = c11_22_14_run(11U);
    t_assert(r == 12U);
    t_emit_u32("r", r);
    return 0;
}
