/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 exec_oracle fixture slice" */
#include "eo.h"

// C99 test
int main(void) {
    t_assert(eo_add(3U, 4U) == 7U);
    t_u32 zero = eo_add(0U, 0U);
    t_assert(zero == 0U);
    return 0;
}
