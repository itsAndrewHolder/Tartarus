/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Operations of <stdatomic.h> without a lock (CP 9.13l)" */
#include "c11free.h"

int main(void)
{
    // The word ends odd for either value, and nobody holds the flag.
    return ((c11free_run(1U) == 1U) && (c11free_run(0U) == 1U) &&
            (c11free_flag() == 1U) && (c11free_word() == 1U)) ? 0 : 1;
}
