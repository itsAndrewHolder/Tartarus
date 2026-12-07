/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 exec_oracle fixture slice" */
#include "eo.h"

// C99 test
int main(void) {
    T_ASSERT(eo_add(3U, 4U) == 7U);
    t_u32 zero = eo_add(0U, 0U);
    T_ASSERT(zero == 0U);
    return 0;
}
