/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Orders of C11 atomic operations (CP 9.13l)" */
#include "c11more.h"

int main(void)
{
    // Two rows read one or zero.
    return (c11more_run(1U) > 0U) ? 0 : 1;
}
