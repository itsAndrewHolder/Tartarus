/* @tartarus-file version=0.3.0 schema=2 env=kernel mem=no_alloc compliance=non_portable profile=gnu11_kernel reason="Kernel profile gnu11_kernel integer-only fixture" */
#include "kok.h"

int main(void) {
    typeof(kok_align_up(1U, 4U)) r1 = kok_align_up(5U, 4U);
    t_u32 r2 = kok_align_up(8U, 4U);
    T_ASSERT(r1 == 8U);
    T_ASSERT(r2 == 8U);
    return 0;
}
