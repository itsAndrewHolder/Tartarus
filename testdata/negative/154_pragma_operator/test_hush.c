/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="The _Pragma operator of C99 (CP 9.13l)" */
#include "hush.h"

int main(void)
{
    // 259 is 0x103.
    return ((hush_low(259U) == 3U) && (hush_is(0U) == T_TRUE)) ? 0 : 1;
}
