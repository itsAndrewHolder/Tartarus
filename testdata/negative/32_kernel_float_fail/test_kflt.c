/* @tartarus-file version=0.3.0 schema=2 env=kernel mem=no_alloc compliance=non_portable profile=gnu11_kernel reason="Negative fixture: float multiply in gnu11_kernel" */
#include "kflt.h"

int main(void) {
    T_ASSERT(kflt_scale(2U) == 3U);
    return 0;
}
