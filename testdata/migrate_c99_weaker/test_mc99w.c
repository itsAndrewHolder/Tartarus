/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="Attempting to downgrade a previously portable slice back to c99_strict" */
#include "mc99w.h"

int main(void) {
    t_assert(mc99w_add(1U, 2U) == 3U);
    return 0;
}
