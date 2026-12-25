/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason="The _Pragma operator of C99 (CP 9.13m)" */
#include "mute.h"

int main(void)
{
    // 259 is 0x103.
    return ((mute_low(259U) == 3U) && (mute_is(0U) == T_TRUE)) ? 0 : 1;
}
