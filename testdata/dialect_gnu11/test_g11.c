/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=gnu11_linux reason="Tier 3 gnu11_linux fixture using __attribute__ and typeof" */
#include "g11.h"

int main(void) {
    typeof(g11_add(1U, 2U)) r1 = g11_add(3U, 4U);
    t_u32 r2 = g11_add(0U, 0U);
    t_assert(r1 == 7U);
    t_assert(r2 == 0U);
    return 0;
}
